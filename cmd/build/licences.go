// Copyright (C) 2019-2026 Chrystian Huot <chrystian.huot@saubeo.solutions>
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU General Public License for more details.
//
// You should have received a copy of the GNU General Public License
// along with this program.  If not, see <http://www.gnu.org/licenses/>

package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"rdio-scanner/internal/infrastructure/ffmpeg/bundle"
)

// thirdPartyLicencesFile is the generated file at the repository root: every
// third-party licence the shipped artifacts depend on, the embedded ffmpeg's
// included, and the full text of each one's licence. It is checked in the way
// a source file is checked in — the generator writes it, the owner commits it
// — and a release refuses a copy that has drifted from the dependency graph.
const thirdPartyLicencesFile = "LICENSES.txt"

// theLicencesRunCommand is the one command that writes the file, named by
// every refusal that meets a drift or a missing copy.
const theLicencesRunCommand = "go run ./cmd/build licences"

// licenceEntry is one package of the generated file: its name, the version
// the build resolves, the copyright notice its licence carries — which may be
// no notice at all — and the full text of its licence.
type licenceEntry struct {
	name    string
	version string
	notice  string
	text    string
}

// linkedModule is one Go module a release target links into the binary: the
// path and version the graph resolves, and the directory the module cache
// holds it in.
type linkedModule struct {
	path    string
	version string
	dir     string
}

// theLicencePatterns are the licence file names the discovery reads, in the
// order it reads them: LICENSE first, then the British spelling, then the GNU
// convention, then the lower-case one a handful of projects use. The first
// pattern family a directory answers wins, and within a family the sorted
// matches decide, so the reading is deterministic.
var theLicencePatterns = []string{"LICENSE*", "LICENCE*", "COPYING*", "license*"}

// thirdPartyLicences is every licence the shipped artifacts depend on: the
// ffmpeg the server binary embeds, every Go module any release target links
// into the server binary — the union across the matrix, wider than the host's
// own build — and the npm package the frontend applications build with. The
// entries come back sorted by name, so the drift check compares content,
// never coincidence.
func thirdPartyLicences(repo string) ([]licenceEntry, error) {
	linked, err := theLinkedModules(repo)
	if err != nil {
		return nil, err
	}

	entries := make([]licenceEntry, 0, len(linked)+2)

	for _, m := range linked {
		entry, err := licenceEntryFor(m)
		if err != nil {
			return nil, err
		}

		entries = append(entries, entry)
	}

	esbuild, err := theEsbuildEntry(repo)
	if err != nil {
		return nil, err
	}

	entries = append(entries, esbuild)
	entries = append(entries, theFfmpegEntry())

	sort.Slice(entries, func(i, j int) bool {
		return entries[i].name < entries[j].name
	})

	return entries, nil
}

// licenceEntryFor reads one module's entry: the licence file its directory
// carries, the whole of it, and the copyright notice the text names. A module
// whose licence no file carries is refused by name, never defaulted — a
// licence nobody can find is a licence the file cannot carry.
func licenceEntryFor(m linkedModule) (licenceEntry, error) {
	file, err := theLicenceFileInDirectory(m.dir)
	if err != nil {
		return licenceEntry{}, fmt.Errorf("looking for the licence of %s in %s: %w", m.path, m.dir, err)
	}

	if file == "" {
		return licenceEntry{}, fmt.Errorf("%s carries no licence file: nothing named LICENSE, LICENCE, COPYING, or license is in %s", m.path, m.dir)
	}

	body, err := os.ReadFile(file)
	if err != nil {
		return licenceEntry{}, fmt.Errorf("reading the licence of %s at %s: %w", m.path, file, err)
	}

	return licenceEntry{
		name:    m.path,
		version: m.version,
		notice:  theCopyrightNotice(string(body)),
		text:    string(body),
	}, nil
}

// theLicenceFileInDirectory is the licence file a directory carries, in the
// discovery's order: the first pattern family a match answers, and the sorted
// matches within it. A directory no file answers for carries no licence
// file, which is an empty answer and not a failure.
func theLicenceFileInDirectory(dir string) (string, error) {
	for _, pattern := range theLicencePatterns {
		matches, err := filepath.Glob(filepath.Join(dir, pattern))
		if err != nil {
			return "", err
		}

		if len(matches) > 0 {
			return matches[0], nil
		}
	}

	return "", nil
}

// theCopyrightNotice is the copyright notice a licence text carries: the
// first line that starts with Copyright, and no notice at all when no line
// does. Some licences carry no notice line, and an empty notice is a real
// answer, not a missing one.
func theCopyrightNotice(text string) string {
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "Copyright") {
			return line
		}
	}

	return ""
}

// theLinkedModuleTemplate is what one package of the dependency graph
// answers with: the module that carries it, the version the graph resolves,
// and the directory the module cache holds it in — the graph's own answer, so
// no path is guessed. The standard library carries no module and answers the
// template's empty line.
const theLinkedModuleTemplate = "{{if .Module}}{{.Module.Path}}@{{.Module.Version}}\t{{.Module.Dir}}\n{{end}}"

// theLinkedModules is the union across the release targets of the Go modules
// the server binary links. The linked set is not one set: the service
// library's platform code pulls two modules into the non-linux targets, so
// every target's graph is asked with go list -deps of the server command and
// the answers are unioned — a file covering only the host's set would ship
// archives whose binaries carry code without its notices. The project's own
// module is set aside, its code travelling under its own licence, and two
// targets resolving one module at different versions is refused, because the
// file carries one version per module.
func theLinkedModules(repo string) ([]linkedModule, error) {
	own, err := theProjectModulePath(repo)
	if err != nil {
		return nil, err
	}

	linked := map[string]linkedModule{}

	for _, target := range releaseTargets {
		cmd := exec.Command("go", "list", "-deps", "-f", theLinkedModuleTemplate, "./cmd/rdio-scanner")
		cmd.Dir = repo
		cmd.Env = append(os.Environ(), "GOOS="+target.goos, "GOARCH="+target.goarch)

		out, err := cmd.Output()
		if err != nil {
			return nil, fmt.Errorf("asking the dependency graph what the %s build links: %w", target.targetWord(), err)
		}

		for _, line := range strings.Split(string(out), "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}

			query, dir, _ := strings.Cut(line, "\t")
			path, version, _ := strings.Cut(query, "@")

			if path == own {
				continue
			}

			if seen, found := linked[path]; found && seen.version != version {
				return nil, fmt.Errorf("the release targets disagree on %s: one links %s and another links %s", path, seen.version, version)
			}

			linked[path] = linkedModule{path: path, version: version, dir: dir}
		}
	}

	modules := make([]linkedModule, 0, len(linked))

	for _, m := range linked {
		modules = append(modules, m)
	}

	sort.Slice(modules, func(i, j int) bool {
		return modules[i].path < modules[j].path
	})

	return modules, nil
}

// theProjectModulePath is the module path of the tree itself, which the
// linked set does not carry as a third party.
func theProjectModulePath(repo string) (string, error) {
	cmd := exec.Command("go", "list", "-m", "-f", "{{.Path}}")
	cmd.Dir = repo

	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("asking the tree which module it is: %w", err)
	}

	return strings.TrimSpace(string(out)), nil
}

// theEsbuildEntry is the npm package the frontend applications build with.
// The lockfile pins its version and names the package set; the text comes
// from the installed tree, the way the client builds find esbuild. The
// lockfile's other packages are esbuild's own platform binaries — one per
// platform, the same MIT text — and the one entry covers them; a package
// outside that family is refused by name, because the file carries an entry
// for no licence it cannot read.
func theEsbuildEntry(repo string) (licenceEntry, error) {
	lockBody, err := os.ReadFile(filepath.Join(repo, presentationDir, "package-lock.json"))
	if err != nil {
		return licenceEntry{}, fmt.Errorf("reading the lockfile that pins the client dependencies: %w", err)
	}

	var lock struct {
		Packages map[string]struct {
			Version string `json:"version"`
		} `json:"packages"`
	}

	if err := json.Unmarshal(lockBody, &lock); err != nil {
		return licenceEntry{}, fmt.Errorf("parsing the lockfile that pins the client dependencies: %w", err)
	}

	entry, found := lock.Packages["node_modules/esbuild"]

	if !found {
		return licenceEntry{}, fmt.Errorf("the client dependencies' lockfile carries no esbuild entry, so the licences list cannot cover the package the applications build with")
	}

	keys := make([]string, 0, len(lock.Packages))

	for key := range lock.Packages {
		keys = append(keys, key)
	}

	sort.Strings(keys)

	for _, key := range keys {
		name := strings.TrimPrefix(key, "node_modules/")

		if key == "" || name == "esbuild" || strings.HasPrefix(name, "@esbuild/") {
			continue
		}

		return licenceEntry{}, fmt.Errorf("the client dependencies carry %s, which the licences generator knows no licence text for: it covers esbuild and its platform binaries, and a package outside that family must join the generator before the file can carry it", name)
	}

	installed := filepath.Join(repo, presentationDir, "node_modules")

	if _, err := os.Stat(installed); err != nil {
		return licenceEntry{}, fmt.Errorf("the licences list needs the client dependencies' licences, and %s is not installed: go run ./cmd/build client once installs them, and then this run reads the licences they hold", filepath.Join(presentationDir, "node_modules"))
	}

	text, err := os.ReadFile(filepath.Join(installed, "esbuild", "LICENSE.md"))
	if err != nil {
		return licenceEntry{}, fmt.Errorf("reading the esbuild licence, which the client dependencies install: %w", err)
	}

	return licenceEntry{
		name:    "esbuild",
		version: entry.Version,
		notice:  theCopyrightNotice(string(text)),
		text:    string(text),
	}, nil
}

// theFfmpegCopyrightNotice is the copyright notice the ffmpeg entry carries:
// the line the FFmpeg sources themselves carry. The LGPL text is the Free
// Software Foundation's and names no author line of its own, so the entry
// takes the notice the FFmpeg project carries.
const theFfmpegCopyrightNotice = "Copyright (c) the FFmpeg developers"

// theFfmpegEntry is the licence the server binary embeds: ffmpeg, at the
// version the bundle manifest pins, under the licence text the build tool
// embeds — the pinned release's own COPYING.LGPLv2.1, byte for byte. The
// entry takes its place beside the module and package entries, sorted with
// them by name.
func theFfmpegEntry() licenceEntry {
	return licenceEntry{
		name:    "ffmpeg",
		version: bundle.ReadManifest().FFmpeg,
		notice:  theFfmpegCopyrightNotice,
		text:    string(theLicenceTextTheArchiveCarries),
	}
}

// theEntryRule separates one entry of the generated file from the next: a
// line of 78 = characters, the wrap width the file's header and the licence
// texts use, so the rule spans the document without forcing a horizontal
// scroll. It is written before every entry's name-and-version header — the
// first entry included, so the header block is separated from the entries
// too — and no rule closes the last entry.
var theEntryRule = strings.Repeat("=", 78)

// theThirdPartyLicencesText renders the file: a header naming what the file
// covers and what travels beside it, then one entry per package — the name
// and version, the copyright notice, and the full text — each preceded by the
// rule that separates it from what came before. The entries arrive sorted,
// and the rendering of a sorted set is deterministic, so the drift check
// compares content, never coincidence.
func theThirdPartyLicencesText(entries []licenceEntry) string {
	var text strings.Builder

	text.WriteString(theThirdPartyLicencesHeader(len(releaseTargets)))

	for _, entry := range entries {
		text.WriteString("\n" + theEntryRule + "\n# " + entry.name + " " + entry.version + "\n")

		if entry.notice != "" {
			text.WriteString(entry.notice + "\n")
		}

		text.WriteString("\n")
		text.WriteString(entry.text)

		if !strings.HasSuffix(entry.text, "\n") {
			text.WriteString("\n")
		}
	}

	return text.String()
}

// theThirdPartyLicencesHeader is the file's opening: the project's own
// licence, where its text travels instead of this file's, the ffmpeg entry
// this file carries and the record the release archive carries beside it, the
// note about the Go distribution, and the shape of what follows.
func theThirdPartyLicencesHeader(platforms int) string {
	var text strings.Builder

	text.WriteString("# The third-party licences this release is built with\n\n")

	text.WriteString("Rdio Scanner is free software, distributed under the GNU General Public\n" +
		"License, version 3. That licence's full text travels in the LICENSE file at the\n" +
		"root of this repository, and this file does not repeat it.\n\n")

	text.WriteString("The server binary embeds ffmpeg, copyright the FFmpeg developers, used\n" +
		"under the GNU Lesser General Public License version 2.1. The entry below carries\n" +
		"that licence's full text, byte for byte the COPYING.LGPLv2.1 the pinned release\n" +
		"itself carries. The FFMPEG.txt file every release archive carries beside this one\n" +
		"is the record of how the embedded pair was built, adopted, and proved.\n\n")

	text.WriteString("The Go distribution the server is compiled with carries a BSD-style\n" +
		"licence; its text travels with the Go distribution itself, at\n" +
		"https://go.dev/LICENSE.\n\n")

	text.WriteString(fmt.Sprintf(
		"What follows is every third-party licence the shipped artifacts are made with,\n"+
			"the ffmpeg one included, sorted by name: the ffmpeg the server binary embeds,\n"+
			"every Go module the %d platforms this project releases link into the server\n"+
			"binary — the union across them, wider than any one machine's build — and the\n"+
			"npm package the frontend applications build with, whose entry covers the\n"+
			"platform binaries it installs beside it. Each entry names the package, the\n"+
			"version the build resolves, the copyright notice its licence carries, and the\n"+
			"full text of its licence.\n\n",
		platforms,
	))

	text.WriteString(fmt.Sprintf(
		"This file is generated from the dependency graph and never edited by hand: the\n"+
			"command that writes it is `%s`, and a release whose\n"+
			"checked-in copy has drifted from the graph refuses the run naming that command.\n",
		theLicencesRunCommand,
	))

	return text.String()
}

// theLicencesDrift is the check a release run owes before it builds anything:
// the checked-in file must be what the dependency graph produces today. The
// release reads the tree as it is committed and never rewrites the file, so a
// copy that has drifted — or is missing — refuses the run, naming the file and
// the one command that writes it.
func theLicencesDrift(repo string) error {
	onDisk, err := os.ReadFile(filepath.Join(repo, thirdPartyLicencesFile))
	if err != nil {
		return fmt.Errorf("%s is not in the tree: %s writes it, and the release reads the tree as it is committed", thirdPartyLicencesFile, theLicencesRunCommand)
	}

	entries, err := thirdPartyLicences(repo)
	if err != nil {
		return err
	}

	return theLicencesDriftError(onDisk, theThirdPartyLicencesText(entries))
}

// theLicencesDriftError is the refusal a checked-in file that is not the
// generated one owes: it names the file, says it has drifted, and names the one
// command that writes it, because that is what the operator needs to fix it.
// The generated file itself owes no refusal.
func theLicencesDriftError(checkedIn []byte, generated string) error {
	if string(checkedIn) == generated {
		return nil
	}

	return fmt.Errorf("%s has drifted from the dependency graph: %s regenerates it, and the release reads the tree as it is committed", thirdPartyLicencesFile, theLicencesRunCommand)
}

// runLicences writes the third-party licences file the repository carries:
// generated from the dependency graph, never edited by hand, and the run says
// what it wrote.
func (t tool) runLicences(stdout io.Writer) int {
	entries, err := thirdPartyLicences(t.repo)
	if err != nil {
		return fail(t.errout, fmt.Errorf("%s: %w", subLicences, err))
	}

	path := filepath.Join(t.repo, thirdPartyLicencesFile)

	if err := os.WriteFile(path, []byte(theThirdPartyLicencesText(entries)), 0o644); err != nil {
		return fail(t.errout, fmt.Errorf("%s: %w", subLicences, err))
	}

	fmt.Fprintf(stdout, "%-7s %s\n", subLicences, thirdPartyLicencesFile)

	return 0
}
