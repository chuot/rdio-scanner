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
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"rdio-scanner/internal/infrastructure/ffmpeg/bundle"
)

// The third-party licences file is generated from the dependency graph the
// build resolves: every Go module every release target links into the binary,
// and the npm package the frontend builds with. These tests read the real
// graph the way this package's tests read the repository — the tree is two
// directories up from the package directory the tests run in — and pin the
// listing and the refusal of the generator that writes the file.

// theTestRepo is the repository the tests read: the tests run in the package
// directory, and the repository root is two directories up from it.
func theTestRepo() string {
	return filepath.Join("..", "..")
}

// theLicenceFileIn names the licence file a module directory carries, in the
// order the discovery reads them: LICENSE*, then LICENCE*, then COPYING*,
// then license*. A directory no file answers for carries no licence file.
func theLicenceFileIn(t *testing.T, dir string) string {
	t.Helper()

	for _, pattern := range []string{"LICENSE*", "LICENCE*", "COPYING*", "license*"} {
		matches, err := filepath.Glob(filepath.Join(dir, pattern))
		if err != nil {
			t.Fatalf("looking for %s among %s: %v", pattern, dir, err)
		}

		if len(matches) > 0 {
			return matches[0]
		}
	}

	return ""
}

// theCopyrightNoticeIn is the copyright notice a licence text carries: the
// first line that starts with Copyright, and no notice at all when no line
// does.
func theCopyrightNoticeIn(text string) string {
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "Copyright") {
			return line
		}
	}

	return ""
}

// theLinkedModulesOfEveryTarget unions the modules every release target links
// into the binary: the test asks the graph itself, per target, so the list is
// verified against the graph and not against the generator's own reading of
// it. The project's own module is not a third party, and is not among them.
func theLinkedModulesOfEveryTarget(t *testing.T, repo string) map[string]string {
	t.Helper()

	own := theMainModulePath(t, repo)

	linked := map[string]string{}

	for _, target := range releaseTargets {
		cmd := exec.Command("go", "list", "-deps", "-f", "{{if .Module}}{{.Module.Path}}@{{.Module.Version}}\n{{end}}", "./cmd/rdio-scanner")
		cmd.Dir = repo
		cmd.Env = append(os.Environ(), "GOOS="+target.goos, "GOARCH="+target.goarch)

		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("asking the graph what %s links: %v", target.targetWord(), err)
		}

		for _, line := range strings.Split(string(out), "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}

			path, version, _ := strings.Cut(line, "@")

			if path == own {
				continue
			}

			if want, seen := linked[path]; seen && want != version {
				t.Errorf("the targets disagree on %s: one links %s and another %s", path, want, version)
			}

			linked[path] = version
		}
	}

	return linked
}

// theMainModulePath is the module path of the tree itself, which the linked
// set does not carry: the project's own code travels under its own licence.
func theMainModulePath(t *testing.T, repo string) string {
	t.Helper()

	cmd := exec.Command("go", "list", "-m", "-f", "{{.Path}}")
	cmd.Dir = repo

	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("asking the tree which module it is: %v", err)
	}

	return strings.TrimSpace(string(out))
}

// theModuleCacheDirs asks the graph where each linked module is held, in one
// go list call: the module path to its directory in the module cache.
func theModuleCacheDirs(t *testing.T, repo string, linked map[string]string) map[string]string {
	t.Helper()

	queries := make([]string, 0, len(linked))

	for path, version := range linked {
		queries = append(queries, path+"@"+version)
	}

	args := append([]string{"list", "-m", "-f", "{{.Path}}@{{.Version}}\t{{.Dir}}"}, queries...)

	cmd := exec.Command("go", args...)
	cmd.Dir = repo

	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("asking where the module cache holds the linked modules: %v", err)
	}

	dirs := map[string]string{}

	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		query, dir, found := strings.Cut(line, "\t")
		if !found {
			continue
		}

		path, _, _ := strings.Cut(query, "@")

		dirs[path] = dir
	}

	return dirs
}

// theLockfileEsbuildVersion is the version the lockfile pins esbuild at: the
// npm side of the list reads the lockfile, not the installed tree.
func theLockfileEsbuildVersion(t *testing.T, repo string) string {
	t.Helper()

	body, err := os.ReadFile(filepath.Join(repo, presentationDir, "package-lock.json"))
	if err != nil {
		t.Fatalf("reading the lockfile: %v", err)
	}

	var lock struct {
		Packages map[string]struct {
			Version string `json:"version"`
		} `json:"packages"`
	}

	if err := json.Unmarshal(body, &lock); err != nil {
		t.Fatalf("parsing the lockfile: %v", err)
	}

	entry, found := lock.Packages["node_modules/esbuild"]
	if !found {
		t.Fatal("the lockfile carries no esbuild entry")
	}

	return entry.Version
}

// every module every release target links into the binary is in the generated
// list — the union across the eight targets, wider than this machine's own
// build — with the version the graph resolves, the copyright notice its
// licence file carries, and the full text of its licence; the npm package the
// frontend builds with is among them; and the order is deterministic.
func TestTheLicencesListCarriesEveryLinkedModuleAndTheNpmPackageThatBuildsTheApps(t *testing.T) {
	repo := theTestRepo()

	entries, err := thirdPartyLicences(repo)
	if err != nil {
		t.Fatalf("thirdPartyLicences: %v", err)
	}

	byName := map[string]licenceEntry{}

	for _, entry := range entries {
		if _, twice := byName[entry.name]; twice {
			t.Errorf("the list carries %s twice", entry.name)
		}

		byName[entry.name] = entry

		if entry.name == "" {
			t.Error("the list carries an entry with no name")
		}

		if entry.version == "" {
			t.Errorf("the list carries %s with no version", entry.name)
		}

		if entry.text == "" {
			t.Errorf("the list carries %s with no licence text", entry.name)
		}
	}

	// the order is deterministic: the entries sorted by name.
	for i := 1; i < len(entries); i++ {
		if entries[i-1].name >= entries[i].name {
			t.Errorf("the list is not sorted by name: %s comes at or after %s", entries[i-1].name, entries[i].name)
		}
	}

	// the expected set, asked of the graph itself: the union across the eight
	// release targets, the project's own module set aside.
	linked := theLinkedModulesOfEveryTarget(t, repo)
	dirs := theModuleCacheDirs(t, repo, linked)

	paths := make([]string, 0, len(linked))

	for path := range linked {
		paths = append(paths, path)
	}

	sort.Strings(paths)

	for _, path := range paths {
		entry, found := byName[path]

		if !found {
			t.Errorf("the list does not carry %s, which a release target links into the binary", path)
			continue
		}

		if want := linked[path]; entry.version != want {
			t.Errorf("the list carries %s at %s, the graph resolves %s", path, entry.version, want)
		}

		// the full text is the one the module cache holds, and the notice the
		// one that text carries.
		dir, held := dirs[path]

		if !held {
			t.Errorf("the module cache cannot answer for %s", path)
			continue
		}

		file := theLicenceFileIn(t, dir)

		if file == "" {
			t.Errorf("no licence file answers for %s in the module cache, yet the list carries an entry for it", path)
			continue
		}

		body, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("reading %s: %v", file, err)
		}

		if entry.text != string(body) {
			t.Errorf("the list does not carry the full licence text of %s", path)
		}

		if want := theCopyrightNoticeIn(string(body)); entry.notice != want {
			t.Errorf("the list carries the notice %q for %s, the licence text carries %q", entry.notice, path, want)
		}
	}

	// the two modules the wider targets link that this machine's own build
	// does not: the list covers the union, not the host's set.
	for _, path := range []string{"github.com/mattn/go-isatty", "github.com/ncruces/go-strftime"} {
		if _, found := byName[path]; !found {
			t.Errorf("the list does not carry %s, which the windows, darwin, and freebsd targets link", path)
		}
	}

	// the npm package the applications build with: esbuild, at the version
	// the lockfile pins, with the text node_modules holds.
	entry, found := byName["esbuild"]

	if !found {
		t.Fatal("the list does not carry esbuild, the npm package the frontend builds with")
	}

	if want := theLockfileEsbuildVersion(t, repo); entry.version != want {
		t.Errorf("the list carries esbuild at %s, the lockfile pins %s", entry.version, want)
	}

	text, err := os.ReadFile(filepath.Join(repo, presentationDir, "node_modules", "esbuild", "LICENSE.md"))
	if err != nil {
		t.Fatalf("reading the esbuild licence, which the client dependencies install: %v", err)
	}

	if entry.text != string(text) {
		t.Error("the list does not carry the full esbuild licence text")
	}

	if want := theCopyrightNoticeIn(string(text)); entry.notice != want {
		t.Errorf("the list carries the notice %q for esbuild, the licence text carries %q", entry.notice, want)
	}
}

// the checked-in licences file is the generated file: the tree's own copy is
// read back, the file is generated from the graph the same way the run
// generates it, and a copy that has drifted — or that is not there at all —
// refuses by naming the command that writes it.
func TestTheCheckedInLicencesFileIsTheGeneratedFile(t *testing.T) {
	repo := theTestRepo()

	entries, err := thirdPartyLicences(repo)
	if err != nil {
		t.Fatalf("thirdPartyLicences: %v", err)
	}

	generated := theThirdPartyLicencesText(entries)

	body, err := os.ReadFile(filepath.Join(repo, thirdPartyLicencesFile))
	if err != nil {
		t.Fatalf("reading the checked-in %s: %v — %s writes it", thirdPartyLicencesFile, err, theLicencesRunCommand)
	}

	if string(body) != generated {
		t.Errorf("the checked-in %s has drifted from the dependency graph: %s regenerates it, and the run reads the tree as it is committed", thirdPartyLicencesFile, theLicencesRunCommand)
	}
}

// the refusal the release owes a checked-in file that is not what the graph
// produces names the file, says it has drifted, and names the command that
// regenerates it; the generated file itself owes no refusal.
func TestTheLicencesDriftRefusalNamesTheFileAndTheRegeneratingCommand(t *testing.T) {
	err := theLicencesDriftError([]byte("a hand-edited file\n"), "the generated file\n")

	if err == nil {
		t.Fatal("a checked-in file that is not the generated one owed no refusal")
	}

	// the file named is LICENSES.txt and not the old name: the prefix check
	// cannot be answered by THIRD-PARTY-LICENSES.txt, whose suffix matches.
	if !strings.HasPrefix(err.Error(), "LICENSES.txt ") {
		t.Errorf("the refusal %q does not open with the file it names", err)
	}

	for _, want := range []string{"drifted", theLicencesRunCommand} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the refusal %q does not name %s", err, want)
		}
	}

	if err := theLicencesDriftError([]byte("the generated file\n"), "the generated file\n"); err != nil {
		t.Errorf("the generated file owed a refusal: %v", err)
	}
}

// the list carries the ffmpeg the server binary embeds: named ffmpeg, at the
// version the bundle manifest pins, with the licence text the build tool
// embeds byte for byte — the pinned release's own COPYING.LGPLv2.1 — and the
// copyright notice the FFmpeg sources carry.
func TestTheLicencesListCarriesTheFfmpegEntry(t *testing.T) {
	entries, err := thirdPartyLicences(theTestRepo())
	if err != nil {
		t.Fatalf("thirdPartyLicences: %v", err)
	}

	var ffmpeg *licenceEntry

	for i := range entries {
		if entries[i].name == "ffmpeg" {
			ffmpeg = &entries[i]
		}
	}

	if ffmpeg == nil {
		t.Fatal("the list does not carry ffmpeg, the licence the server binary embeds")
	}

	if want := bundle.ReadManifest().FFmpeg; ffmpeg.version != want {
		t.Errorf("the list carries ffmpeg at %s, the manifest pins %s", ffmpeg.version, want)
	}

	if want := string(theLicenceTextTheArchiveCarries); ffmpeg.text != want {
		t.Error("the list does not carry the embedded licence text byte for byte")
	}

	if want := "Copyright (c) the FFmpeg developers"; ffmpeg.notice != want {
		t.Errorf("the list carries the notice %q for ffmpeg, want %q", ffmpeg.notice, want)
	}
}

// the file's header says it carries every licence the release depends on,
// the ffmpeg one included, and points at FFMPEG.txt as the record of how the
// embedded pair was built. It no longer says the ffmpeg licence travels in
// FFMPEG.txt, nor that this file declines to repeat it.
func TestTheHeaderSaysTheFileCarriesEveryLicenceIncludingFfmpeg(t *testing.T) {
	header := theThirdPartyLicencesText(nil)

	if !strings.Contains(header, "ffmpeg") {
		t.Errorf("the header does not mention ffmpeg: %q", header)
	}

	if !strings.Contains(header, "FFMPEG.txt") {
		t.Errorf("the header does not point at FFMPEG.txt as the build record: %q", header)
	}

	for _, gone := range []string{"travels in the FFMPEG.txt", "does not repeat it either"} {
		if strings.Contains(header, gone) {
			t.Errorf("the header still says %q, which the one-file layout reverses", gone)
		}
	}
}

// the file opens with the licences this release is built with, and not with a
// title narrowed to third parties: the file's own name is LICENSES.txt, and its
// opening frames the whole release's licensing — the project's own licence and
// where its text travels, the ffmpeg entry this file carries, the Go
// distribution — before the third-party entries themselves.
func TestTheFileOpensWithTheLicencesTitle(t *testing.T) {
	rendered := theThirdPartyLicencesText(nil)

	const title = "# The licences this release is built with\n"

	if !strings.HasPrefix(rendered, title) {
		t.Errorf("the file does not open with %q, it opens with %q", title, rendered[:min(len(rendered), 80)])
	}
}

// the rendered file separates one entry from the next with a rule of 78 =
// characters written before every entry's name-and-version header — the first
// entry included, so the header block is separated from the entries too — and
// no rule closes the last entry.
func TestTheRenderedFileSeparatesEveryEntryWithARule(t *testing.T) {
	entries := []licenceEntry{
		{name: "example.org/alpha", version: "v1.0.0", notice: "Copyright (c) Alpha", text: "the alpha licence text\n"},
		{name: "example.org/beta", version: "v2.0.0", text: "the beta licence text"},
	}

	rendered := theThirdPartyLicencesText(entries)

	rule := strings.Repeat("=", 78)

	for _, entry := range entries {
		header := "\n" + rule + "\n# " + entry.name + " " + entry.version + "\n"

		if !strings.Contains(rendered, header) {
			t.Errorf("the rendered file carries no %s rule before the %s entry's header", rule, entry.name)
		}
	}

	if got := strings.Count(rendered, rule+"\n"); got != len(entries) {
		t.Errorf("the rendered file carries %d rule lines, want %d — one before every entry and none closing the file", got, len(entries))
	}

	if !strings.HasSuffix(rendered, "the beta licence text\n") {
		t.Errorf("the rendered file does not end with the last entry's text: %q", rendered[max(0, len(rendered)-40):])
	}
}

// no file named THIRD-PARTY-LICENSES.txt remains anywhere in the tree: the
// one licences file is LICENSES.txt, and the old name is gone.
func TestTheTreeCarriesNoFileUnderTheOldName(t *testing.T) {
	var found []string

	err := filepath.WalkDir(theTestRepo(), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.IsDir() && d.Name() == ".git" {
			return filepath.SkipDir
		}

		if d.Name() == "THIRD-PARTY-LICENSES.txt" {
			found = append(found, path)
		}

		return nil
	})
	if err != nil {
		t.Fatalf("walking the tree: %v", err)
	}

	if len(found) > 0 {
		t.Errorf("the tree still carries %s under the old name: %s", "THIRD-PARTY-LICENSES.txt", strings.Join(found, ", "))
	}
}

// a tree with no checked-in licences file at all refuses the release the way
// a drifted one does: by naming the command that writes it.
func TestTheLicencesDriftRefusesATreeWithoutTheCheckedInFile(t *testing.T) {
	err := theLicencesDrift(t.TempDir())

	if err == nil {
		t.Fatal("a tree with no checked-in licences file owed no refusal")
	}

	for _, want := range []string{thirdPartyLicencesFile, theLicencesRunCommand} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the refusal %q does not name %s", err, want)
		}
	}
}

// the release's own check passes on the tree the repository checks in: the
// checked-in file is what the dependency graph produces today, so the release
// run meets no drift in the tree it releases.
func TestTheLicencesDriftCheckPassesOnTheCheckedInTree(t *testing.T) {
	if err := theLicencesDrift(theTestRepo()); err != nil {
		t.Fatalf("the release's licences check refused the tree it guards: %v", err)
	}
}

// a module whose licence no file carries refuses the run by name, never
// defaults: the fixture tree stands in for the module cache with one module
// whose licence file is there, one whose directory carries no licence file,
// and one the cache cannot answer for at all.
func TestAModuleWhoseLicenceNoFileCarriesRefusesTheRunByName(t *testing.T) {
	root := t.TempDir()

	carriedDir := filepath.Join(root, "carried")
	carriedText := "Copyright (c) 2026 The Carried Authors\n\nThe licence text the module carries.\n"

	writeTreeFile(t, root, filepath.Join("carried", "LICENSE"), carriedText)

	emptyDir := filepath.Join(root, "empty")

	if err := os.MkdirAll(emptyDir, 0o755); err != nil {
		t.Fatalf("making the empty module directory: %v", err)
	}

	// the module whose licence file is there yields its identity, notice,
	// and full text
	entry, err := licenceEntryFor(linkedModule{path: "example.org/carried", version: "v1.0.0", dir: carriedDir})
	if err != nil {
		t.Fatalf("licenceEntryFor of a module whose licence is there: %v", err)
	}

	if entry.name != "example.org/carried" || entry.version != "v1.0.0" {
		t.Errorf("the entry is %s@%s, want example.org/carried@v1.0.0", entry.name, entry.version)
	}

	if want := "Copyright (c) 2026 The Carried Authors"; entry.notice != want {
		t.Errorf("the entry carries the notice %q, want %q", entry.notice, want)
	}

	if entry.text != carriedText {
		t.Errorf("the entry carries the text %q, want the whole licence file", entry.text)
	}

	// the module whose directory carries no licence file refuses, by name
	_, err = licenceEntryFor(linkedModule{path: "example.org/empty", version: "v1.0.0", dir: emptyDir})

	if err == nil {
		t.Error("a module whose licence no file carries was accepted")
	} else if !strings.Contains(err.Error(), "example.org/empty") {
		t.Errorf("the refusal does not name the module it found no licence for: %v", err)
	}

	// a module the cache cannot answer for refuses the same way, by name
	_, err = licenceEntryFor(linkedModule{path: "example.org/missing", version: "v1.0.0", dir: filepath.Join(root, "not-there")})

	if err == nil {
		t.Error("a module the module cache cannot answer for was accepted")
	} else if !strings.Contains(err.Error(), "example.org/missing") {
		t.Errorf("the refusal does not name the module the cache cannot answer for: %v", err)
	}
}
