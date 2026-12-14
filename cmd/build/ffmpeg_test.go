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
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"rdio-scanner/internal/infrastructure/ffmpeg/bundle"
)

// Component tests of what the ffmpeg phase decides: the build says what
// it will run, and refuses what it cannot honour, before running any of
// it. Nothing here compiles anything.

// aManifestWith is the manifest the repository carries, with the parts a test cares about changed.
func aManifestWith(ffmpeg string, recipe []string) bundle.Manifest {
	manifest := bundle.ReadManifest()

	manifest.FFmpeg = ffmpeg
	manifest.Recipe = recipe

	return manifest
}

// anUncompiledTree is a tree that has nothing cached, on a machine that has podman to compile with.
func anUncompiledTree() ffmpegState {
	return ffmpegState{program: podmanProgram}
}

// aManifestWithOtherTarget is the repository's manifest with one target's
// record replaced, which is how a test asks what would move if a record
// moved. The struct copies by value but shares its targets map.
func aManifestWithOtherTarget(target string, record bundle.Target) bundle.Manifest {
	manifest := bundle.ReadManifest()

	targets := map[string]bundle.Target{}
	for name, rec := range manifest.Targets {
		targets[name] = rec
	}

	targets[target] = record

	manifest.Targets = targets

	return manifest
}

func stepNamed(plan ffmpegPlan, label string) (step, bool) {
	for _, s := range plan.Steps {
		if s.label == label {
			return s, true
		}
	}

	return step{}, false
}

func TestTheBuildCompilesAnFfmpegForTheTargetItIsAskedFor(t *testing.T) {
	o, err := parseArgs([]string{"ffmpeg"})
	if err != nil {
		t.Fatalf("the build refused its own ffmpeg command: %v", err)
	}

	if o.sub != subFFmpeg {
		t.Errorf("the command is %q, want %s", o.sub, subFFmpeg)
	}

	if o.target != "" {
		t.Errorf("with no target named the tool recorded %q, want the target left to be decided", o.target)
	}

	o, err = parseArgs([]string{"ffmpeg", "linux-arm64"})
	if err != nil {
		t.Fatalf("the build refused a target it knows: %v", err)
	}

	if o.target != "linux-arm64" {
		t.Errorf("the build builds for %s, want linux-arm64", o.target)
	}

	// The target an operator did not name is the one this tool is running on, which is what makes a
	// developer's plain build carry an ffmpeg too.
	plan, err := planFFmpeg(options{}, "/repo", bundle.ReadManifest(), anUncompiledTree(), theReleaseHost)
	if err != nil {
		t.Fatalf("the build refused the target it is running on: %v", err)
	}

	if plan.Target != runtimeTarget() {
		t.Errorf("with no target named the build compiles for %s, want %s", plan.Target, runtimeTarget())
	}
}

func TestTheBuildRefusesACommandLineThatNamesTwoThings(t *testing.T) {
	if _, err := parseArgs([]string{"ffmpeg", "server"}); err == nil {
		t.Error("the build accepted ffmpeg and server as one command")
	}
}

func TestTheBuildRefusesATargetItCannotName(t *testing.T) {
	if _, err := parseArgs([]string{"ffmpeg", "arm64"}); err == nil {
		t.Error("the build accepted arm64, which is not a target this tool can name")
	}

	if _, err := parseArgs([]string{"ffmpeg", "--pre", "beta1", "linux-arm64"}); err == nil {
		t.Error("the build accepted a target that was not the thing it was asked to build")
	}
}

// A target the manifest has no record for is not a release target this
// project ships: asking for it says there is nothing to compile.
func TestATargetTheManifestHasNoRecordForProducesNothing(t *testing.T) {
	for _, target := range []string{"netbsd-amd64", "openbsd-amd64"} {
		plan, err := planFFmpeg(options{target: target}, t.TempDir(), bundle.ReadManifest(), anUncompiledTree(), theReleaseHost)
		if err != nil {
			t.Fatalf("%s: %v", target, err)
		}

		if len(plan.Steps) != 0 {
			t.Errorf("%s has no manifest record and the build still has %d steps for it", target, len(plan.Steps))
		}

		if plan.Says == "" {
			t.Errorf("%s carries no ffmpeg and the build says nothing about it", target)
		}
	}
}

// The container, the toolchain packages and the cross-compile arguments come from the manifest, so
// adding a target is writing a record and not writing Go.
func TestTheFfmpegBuildUsesTheContainerAndToolchainTheManifestRecords(t *testing.T) {
	manifest := bundle.ReadManifest()
	record := manifest.Targets["linux-arm64"]

	plan, err := planFFmpeg(options{target: "linux-arm64"}, "/repo", manifest, anUncompiledTree(), theReleaseHost)
	if err != nil {
		t.Fatalf("the build refused linux-arm64: %v", err)
	}

	image, ok := stepNamed(plan, "image")
	if !ok {
		t.Fatal("the build has no step that prepares the build container")
	}

	if !carries(image.args, record.Container) {
		t.Errorf("the build container is not %s", record.Container)
	}

	for _, pkg := range record.Packages {
		if !carries(image.args, pkg) {
			t.Errorf("the build container does not install %s", pkg)
		}
	}

	configure, ok := stepNamed(plan, "configure")
	if !ok {
		t.Fatal("the build has no step that configures the source")
	}

	for _, flag := range record.Cross {
		if !hasArg(configure.args, flag) {
			t.Errorf("configure does not pass %s", flag)
		}
	}

	for _, flag := range manifest.Recipe {
		if !hasArg(configure.args, flag) {
			t.Errorf("configure does not pass %s", flag)
		}
	}

	if _, ok := stepNamed(plan, "make"); !ok {
		t.Error("the build has no step that compiles the source")
	}
}

// What each container target is compiled with, and where its compiled
// programs are checked, is pinned one target at a time here, written
// out rather than read back off the manifest, containers at digests.
func TestEveryContainerTargetProvesWhatItCompiledInWhatItsRecordNames(t *testing.T) {
	manifest := bundle.ReadManifest()

	cases := []struct {
		target      string
		container   string
		from        string // the Containerfile the toolchain image is built from: empty is the shared one
		installs    []string
		sysrootFrom string // the image a sysroot is copied out of: empty names none
		compiler    string // what configure is told to compile with: empty names no compiler at all
		cross       []string
		cflags      string
		ldflags     string
		archiver    string   // what configure writes its libraries with: empty is configure's own choice
		indexer     string   // what writes the symbol table of those archives: empty is configure's own
		unstripped  bool     // the programs keep what the link wrote: false is configure's own strip step
		checked     string   // checks in this container: empty is the container that compiled them
		checkedWith []string // what that container installs
		reads       []string // what the plan reads out of the pair instead of running it: empty is a run
	}{
		{
			target:      "freebsd-amd64",
			container:   "docker.io/debian:stable@sha256:defb09e17b8c7326f9a3b63ecf0797f34674691f5c270d63987b955ff0168bd8",
			from:        "Containerfile.ffmpeg.freebsd",
			installs:    []string{"build-essential", "clang", "lld", "curl", "ca-certificates", "tar", "xz-utils", "python3"},
			sysrootFrom: "docker.io/freebsd/freebsd-toolchain:15.1@sha256:6b28def54592452cdcd4161b62e529a5964c038631efba5e2902a40614c65c45",
			compiler:    "clang --target=x86_64-unknown-freebsd --sysroot=/sysroot",
			cross:       []string{"--enable-cross-compile", "--target-os=freebsd", "--arch=x86_64"},
			cflags:      "--sysroot=/sysroot",
			ldflags:     "-static -fuse-ld=lld --sysroot=/sysroot",
			reads:       []string{"elf64", "exec", "x86_64", "osabi_freebsd", "static", "comment"},
		},
		{
			target:    "linux-386",
			container: "docker.io/debian:stable@sha256:defb09e17b8c7326f9a3b63ecf0797f34674691f5c270d63987b955ff0168bd8",
			installs:  []string{"build-essential", "gcc-multilib", "libc6-dev-i386", "qemu-user-static"},
			cflags:    "-m32",
			ldflags:   "-static -m32",
		},
		{
			target:    "linux-amd64",
			container: "docker.io/debian:stable@sha256:defb09e17b8c7326f9a3b63ecf0797f34674691f5c270d63987b955ff0168bd8",
			installs:  []string{"build-essential"},
			ldflags:   "-static",
		},
		{
			target:    "linux-arm",
			container: "docker.io/debian:stable@sha256:defb09e17b8c7326f9a3b63ecf0797f34674691f5c270d63987b955ff0168bd8",
			installs:  []string{"build-essential", "gcc-arm-linux-gnueabihf", "libc6-dev-armhf-cross", "qemu-user-static"},
			cross:     []string{"--enable-cross-compile", "--target-os=linux", "--arch=arm", "--cross-prefix=arm-linux-gnueabihf-"},
			ldflags:   "-static",
		},
		{
			target:    "linux-arm64",
			container: "docker.io/debian:stable@sha256:defb09e17b8c7326f9a3b63ecf0797f34674691f5c270d63987b955ff0168bd8",
			installs:  []string{"build-essential", "gcc-aarch64-linux-gnu", "libc6-dev-arm64-cross", "qemu-user-static"},
			cross:     []string{"--enable-cross-compile", "--target-os=linux", "--arch=aarch64", "--cross-prefix=aarch64-linux-gnu-"},
			ldflags:   "-static",
		},
		{
			target:      "windows-amd64",
			container:   "docker.io/alpine:latest@sha256:294b683cb724975bec92580e1e685676bd4b50bda910ddb8c51d4cabeaec77e6",
			installs:    []string{"build-base", "mingw-w64-gcc"},
			cross:       []string{"--enable-cross-compile", "--target-os=win64", "--arch=x86_64", "--cross-prefix=x86_64-w64-mingw32-"},
			ldflags:     "-static -static-libgcc",
			checked:     "docker.io/debian:stable@sha256:defb09e17b8c7326f9a3b63ecf0797f34674691f5c270d63987b955ff0168bd8",
			checkedWith: []string{"wine"},
		},
		{
			target:     "macos-amd64",
			container:  "docker.io/debian:stable@sha256:defb09e17b8c7326f9a3b63ecf0797f34674691f5c270d63987b955ff0168bd8",
			installs:   []string{"build-essential", "clang", "lld", "llvm", "curl", "ca-certificates", "tar", "xz-utils", "python3"},
			compiler:   "clang --target=x86_64-apple-darwin20 --sysroot=/sysroot",
			cross:      []string{"--enable-cross-compile", "--target-os=darwin", "--arch=x86_64"},
			cflags:     "-mmacosx-version-min=11.0 --sysroot=/sysroot",
			ldflags:    "-mmacosx-version-min=11.0 -fuse-ld=lld --sysroot=/sysroot",
			archiver:   "llvm-ar",
			indexer:    "llvm-ranlib",
			unstripped: true,
			reads:      []string{"mh_execute", "lc_main", "lc_load_dylinker", "lc_load_libsystem"},
		},
		{
			target:     "macos-arm64",
			container:  "docker.io/debian:stable@sha256:defb09e17b8c7326f9a3b63ecf0797f34674691f5c270d63987b955ff0168bd8",
			installs:   []string{"build-essential", "clang", "lld", "llvm", "curl", "ca-certificates", "tar", "xz-utils", "python3"},
			compiler:   "clang --target=arm64-apple-darwin20 --sysroot=/sysroot",
			cross:      []string{"--enable-cross-compile", "--target-os=darwin", "--arch=aarch64"},
			cflags:     "-mmacosx-version-min=11.0 --sysroot=/sysroot",
			ldflags:    "-mmacosx-version-min=11.0 -fuse-ld=lld --sysroot=/sysroot",
			archiver:   "llvm-ar",
			indexer:    "llvm-ranlib",
			unstripped: true,
			reads:      []string{"mh_execute", "lc_main", "lc_load_dylinker", "lc_load_libsystem", "lc_code_signature"},
		},
	}

	for _, c := range cases {
		plan, err := planFFmpeg(options{target: c.target}, "/repo", manifest, aTreeReadyFor(t, manifest, c.target), theReleaseHost)
		if err != nil {
			t.Errorf("the build refused %s: %v", c.target, err)
			continue
		}

		image, ok := stepNamed(plan, "image")
		if !ok {
			t.Errorf("%s has no step that prepares the container it compiles in", c.target)
			continue
		}

		if plan.Native {
			t.Errorf("%s says it is compiled on the machine running this build, and %s is compiled in a container",
				c.target, c.target)
		}
		if plan.Host {
			t.Errorf("%s takes the host route — its own compile, an adoption, or a cache entry this machine made — and its record names a container that compiles it",
				c.target)
		}

		wantFile := c.from
		if wantFile == "" {
			wantFile = "Containerfile.ffmpeg"
		}
		if file := theFlagValue(image.args, "-f"); file != wantFile {
			t.Errorf("%s builds its toolchain image from %q, want %s", c.target, file, wantFile)
		}

		built := containerBuildArgs(image.args)
		if built["base"] != c.container {
			t.Errorf("%s compiles in %q, want %s", c.target, built["base"], c.container)
		}
		if built["packages"] != strings.Join(c.installs, " ") {
			t.Errorf("%s installs %q, want %s", c.target, built["packages"], strings.Join(c.installs, " "))
		}

		if c.sysrootFrom == "" {
			if named, has := built["sysroot_image"]; has {
				t.Errorf("%s copies a sysroot out of %q, which its record does not name: %v",
					c.target, named, image.args)
			}
		} else if built["sysroot_image"] != c.sysrootFrom {
			t.Errorf("%s copies its sysroot out of %q, want %s: the compile is not the one its record prepares",
				c.target, built["sysroot_image"], c.sysrootFrom)
		}

		runner, hasRunner := stepNamed(plan, "runner")
		if c.checked == "" {
			if hasRunner {
				t.Errorf("%s prepares a second container, %s, which its record never asked for: %v",
					c.target, containerBuildArgs(runner.args)["base"], runner.args)
			}
			if plan.Runner != plan.Image {
				t.Errorf("%s checks the programs it compiled in %s, want the build container %s",
					c.target, plan.Runner, plan.Image)
			}
		} else if !hasRunner {
			t.Errorf("%s has no step that prepares %s, the container its programs are checked in", c.target, c.checked)
		} else {
			checked := containerBuildArgs(runner.args)
			if checked["base"] != c.checked {
				t.Errorf("%s checks its programs in %q, want %s", c.target, checked["base"], c.checked)
			}
			if checked["packages"] != strings.Join(c.checkedWith, " ") {
				t.Errorf("%s checks its programs in a container installing %q, want %s",
					c.target, checked["packages"], strings.Join(c.checkedWith, " "))
			}
			if plan.Runner == plan.Image {
				t.Errorf("%s would check its programs in the container that compiled them", c.target)
			}
		}

		// What proves the compiled pair is what the record names, and the plan carries that answer: a target
		// that is read is never also run, and its compile step says which of the two the release ships.
		if named := manifest.Targets[c.target].Conformance.Reads; !sameArgs(named, c.reads) {
			t.Errorf("%s's record names %v as what to read out of its compiled pair, want %v", c.target, named, c.reads)
		}

		if !sameArgs(plan.Reads, c.reads) {
			t.Errorf("%s plans to read %v out of the pair it compiles, want %v", c.target, plan.Reads, c.reads)
		}

		make, ok := stepNamed(plan, "make")
		if !ok {
			t.Errorf("%s has no step that compiles the pair", c.target)
			continue
		}

		notRun := strings.Contains(make.result, "compiled and not run")
		if len(c.reads) > 0 && !notRun {
			t.Errorf("%s compiles a pair nothing on this machine can start, and its compile step says %q", c.target, make.result)
		}

		if len(c.reads) == 0 && notRun {
			t.Errorf("%s says %q, and what follows in that run does start that pair", c.target, make.result)
		}

		configure, ok := stepNamed(plan, "configure")
		if !ok {
			t.Errorf("%s has no step that configures the source", c.target)
			continue
		}

		// A target's own flags come after the recipe: what makes the compile cross, then the flags it links
		// with. Cross flags where none were chosen, or a link flag that is not the one recorded, is a
		// different compile than the one this release answers for.
		want := []string{}
		want = append(want, c.cross...)
		if c.compiler != "" {
			want = append(want, "--cc="+c.compiler)
		}
		if c.cflags != "" {
			want = append(want, "--extra-cflags="+c.cflags)
		}
		if c.ldflags != "" {
			want = append(want, "--extra-ldflags="+c.ldflags)
		}
		if c.archiver != "" {
			want = append(want, "--ar="+c.archiver)
		}
		if c.indexer != "" {
			want = append(want, "--ranlib="+c.indexer)
		}
		if c.unstripped {
			want = append(want, "--disable-stripping")
		}

		got := configure.args
		if len(got) > len(want) {
			got = got[len(got)-len(want):]
		}
		if !sameArgs(got, want) {
			t.Errorf("%s ends configure with %v, want %v", c.target, got, want)
		}

		// A target whose record names no compiler gets ffmpeg's own default, and a --cc= it was not told to
		// have is a compiler nobody chose.
		if c.compiler == "" {
			for _, arg := range configure.args {
				if strings.HasPrefix(arg, "--cc=") {
					t.Errorf("%s configures with %q, which its record does not name", c.target, arg)
				}
			}
		}
	}
}

// The machine a build runs on is not part of what a container target is
// compiled with: the container carries the target's own compiler and
// headers, and a macOS sysroot is mounted inside the container.
func TestEveryContainerTargetIsCompiledInAContainerWhateverHostRunsTheBuild(t *testing.T) {
	manifest := bundle.ReadManifest()

	macHosts := []host{{goos: "darwin", goarch: "arm64"}, {goos: "darwin", goarch: "amd64"}}

	cases := []struct {
		target   string
		machines []host
	}{
		// A FreeBSD toolchain belongs to no host this build ever stands on, and this is the target whose plan
		// used to ask the host for one.
		{target: "freebsd-amd64", machines: append(append([]host{theReleaseHost}, macHosts...), host{goos: "linux", goarch: "arm64"})},

		// A Mac is the one host a macOS target's ffmpeg is compiled on with its own toolchain, and every other
		// host — including a Mac of the other architecture — compiles it in a container. Those hosts are here.
		{target: "macos-amd64", machines: []host{theReleaseHost, {goos: "linux", goarch: "arm64"}}},
		{target: "macos-arm64", machines: []host{theReleaseHost}},

		// A Mac producing a release does not compile a Linux or a Windows ffmpeg with the tools it happens to
		// have, and this is the state the host route used to be keyed on a manifest field instead of on.
		{target: "linux-amd64", machines: macHosts},
		{target: "linux-arm64", machines: macHosts},
		{target: "windows-amd64", machines: macHosts},
	}

	for _, c := range cases {
		record := manifest.Targets[c.target]

		wantFile := record.Containerfile
		if wantFile == "" {
			wantFile = "Containerfile.ffmpeg"
		}

		for _, machine := range c.machines {
			plan, err := planFFmpeg(options{target: c.target}, "/repo", manifest, aTreeReadyFor(t, manifest, c.target), machine)
			if err != nil {
				t.Errorf("the build refused %s on a %s %s host: %v", c.target, machine.goos, machine.goarch, err)
				continue
			}

			if plan.Native {
				t.Errorf("%s on a %s %s host says it is compiled with that host's own toolchain, and %s is compiled in a container",
					c.target, machine.goos, machine.goarch, c.target)
			}

			if plan.Host {
				t.Errorf("%s on a %s %s host takes the host route, and the host standing here is not the platform a %s ffmpeg is compiled on",
					c.target, machine.goos, machine.goarch, c.target)
			}

			image, ok := stepNamed(plan, "image")
			if !ok {
				t.Errorf("%s on a %s %s host has no step that prepares the container it compiles in",
					c.target, machine.goos, machine.goarch)
				continue
			}

			built := containerBuildArgs(image.args)

			if file := theFlagValue(image.args, "-f"); file != wantFile {
				t.Errorf("%s on a %s %s host builds its toolchain image from %q, want %s",
					c.target, machine.goos, machine.goarch, file, wantFile)
			}

			if built["base"] != record.Container+"@"+record.ContainerDigest {
				t.Errorf("%s on a %s %s host compiles in %q, want the container its record names at the digest it pins, %s@%s",
					c.target, machine.goos, machine.goarch, built["base"], record.Container, record.ContainerDigest)
			}

			// The image installs what its record names. A target whose pair is started by an interpreter, and
			// started in the container that compiled it because no other container is named, carries that
			// interpreter in the same image: an arm64 pair checked on a build host that is not arm64 needs the
			// translator in the place the pair is run.
			wantInstalled := append([]string{}, record.Packages...)

			if record.Conformance.Container == "" {
				wantInstalled = append(wantInstalled, record.Conformance.Packages...)
			}

			if built["packages"] != strings.Join(wantInstalled, " ") {
				t.Errorf("%s on a %s %s host installs %q, want %s",
					c.target, machine.goos, machine.goarch, built["packages"], strings.Join(wantInstalled, " "))
			}

			sysrootImage, hasSysroot := built["sysroot_image"]

			if record.SysrootImage == "" && hasSysroot {
				t.Errorf("%s on a %s %s host copies a sysroot out of %q, which its record does not name: %v",
					c.target, machine.goos, machine.goarch, sysrootImage, image.args)
			}

			if record.SysrootImage != "" && sysrootImage != record.SysrootImage+"@"+record.SysrootDigest {
				t.Errorf("%s on a %s %s host copies its sysroot out of %q, want %s at the digest its record pins, %s",
					c.target, machine.goos, machine.goarch, sysrootImage, record.SysrootImage, record.SysrootDigest)
			}

			// What proves the pair travels with the record and not with the machine: a pair no host in this list
			// can start is read out of the binaries the compile produced.
			if !sameArgs(plan.Reads, record.Conformance.Reads) {
				t.Errorf("%s on a %s %s host proves the pair by reading %v, want %v",
					c.target, machine.goos, machine.goarch, plan.Reads, record.Conformance.Reads)
			}

			make, ok := stepNamed(plan, "make")
			if !ok {
				t.Errorf("%s on a %s %s host has no step that compiles the pair", c.target, machine.goos, machine.goarch)
				continue
			}

			notRun := strings.Contains(make.result, "compiled and not run")

			if len(record.Conformance.Reads) > 0 && !notRun {
				t.Errorf("%s on a %s %s host compiles a pair nothing on that host can start, and its compile step says %q",
					c.target, machine.goos, machine.goarch, make.result)
			}

			if len(record.Conformance.Reads) == 0 && notRun {
				t.Errorf("%s on a %s %s host says %q, and what follows in that run does start that pair",
					c.target, machine.goos, machine.goarch, make.result)
			}
		}
	}
}

// A record names one proof. A record naming two is refused rather than planned: the cheaper proof is the one a
// build under pressure ends up making, and the release would carry a pair wearing a claim nobody chose.
func TestARecordNamingBothARunAndAReadIsRefused(t *testing.T) {
	manifest := bundle.ReadManifest()

	record := manifest.Targets["freebsd-amd64"]
	record.Conformance.Run = []string{"/work/ffmpeg-9.0.2/ffmpeg", "-version"}

	manifest.Targets["freebsd-amd64"] = record

	_, err := planFFmpeg(options{target: "freebsd-amd64"}, "/repo", manifest, anUncompiledTree(), theReleaseHost)
	if err == nil {
		t.Fatal("the build planned a target whose record names both a run and a read")
	}

	if !strings.Contains(err.Error(), "will not guess") {
		t.Errorf("the refusal %q does not say it refuses to guess which proof the record means", err.Error())
	}
}

// A record's packages are the container distribution's own builds, so a record that names no machine for them
// is compiled with whatever that distribution happens to carry on the container host: no gcc-multilib, no
// libc6-dev-i386, and a binutils that cannot read what the cross compiler wrote. The build finds that out at
// the end of a compile that has already spent its time, so it asks the question before planning anything.
func TestARecordNamingNoToolchainPlatformIsRefused(t *testing.T) {
	record := bundle.ReadManifest().Targets["freebsd-amd64"]
	record.CompilePlatform = ""

	manifest := aManifestWithOtherTarget("freebsd-amd64", record)

	_, err := planFFmpeg(options{target: "freebsd-amd64"}, "/repo", manifest, anUncompiledTree(), theReleaseHost)
	if err == nil {
		t.Fatal("the build planned a target whose record names no platform for its toolchain")
	}

	if !strings.Contains(err.Error(), "freebsd-amd64") || !strings.Contains(err.Error(), "compile_platform") {
		t.Errorf("the refusal %q does not name the target and the field that is missing", err.Error())
	}
}

// TestTheContainerCompileJobsAreTheContainerCores, TestTheContainerCompileWithNoCpuCountIsRefused, and
// TestAHostCompileUsesTheHostsOwnCoreCount: the compile in the tool's own container asks the container machine how
// many cores it has rather than counting the cores of the machine running the tool, a container machine that reports
// no count is refused instead of guessed for, and the host route keeps the count of the host that runs its own
// toolchain.

// withTheCompileMachineAsked is what the run read about the machine its compile runs on: the count it reported
// and which machine that count is the count of. An empty count is a machine that reported nothing.
func (s ffmpegState) withTheCompileMachineAsked(machine string, cores string) ffmpegState {
	s.compileCoreHost = machine
	s.compileCores = cores

	return s
}

// aTreeWhoseCompileMachineWasAsked is a container tree where the run has read how many cores the machine its
// compile runs on has.
func aTreeWhoseCompileMachineWasAsked(machine string, cores string) ffmpegState {
	return anUncompiledTree().withTheCompileMachineAsked(machine, cores)
}

// theJobCountOf is the count the plan's compile puts to work: the argument following the -j its make step names,
// and empty when the plan has no compile step.
func theJobCountOf(plan ffmpegPlan) string {
	for _, s := range plan.Steps {
		if s.label != "make" {
			continue
		}

		for i, arg := range s.args {
			if arg == "-j" && i+1 < len(s.args) {
				return s.args[i+1]
			}
		}
	}

	return ""
}

func TestTheContainerCompileJobsAreTheContainerCores(t *testing.T) {
	ownCores := runtime.NumCPU()
	containerCores := 3
	if containerCores == ownCores {
		t.Skipf("this machine has %d cores, the number the fake container machine reports", ownCores)
	}

	plan, err := planFFmpeg(options{target: "linux-arm64"}, "/repo", bundle.ReadManifest(),
		aTreeWhoseCompileMachineWasAsked(theContainerMachineNamedBy(podmanProgram), strconv.Itoa(containerCores)), theReleaseHost)
	if err != nil {
		t.Fatalf("planFFmpeg: %v", err)
	}

	if got := theJobCountOf(plan); got != strconv.Itoa(containerCores) {
		t.Errorf("the compile puts %q jobs to work, want %d: the container machine has %d cores and the machine running this build has %d",
			got, containerCores, containerCores, ownCores)
	}
}

func TestTheContainerCompileWithNoCpuCountIsRefused(t *testing.T) {
	machine := theContainerMachineNamedBy(podmanProgram)

	_, err := planFFmpeg(options{target: "linux-arm64"}, "/repo", bundle.ReadManifest(), aTreeWhoseCompileMachineWasAsked(machine, ""), theReleaseHost)
	if err == nil {
		t.Fatalf("a %s reporting no CPU count planned a compile anyway", machine)
	}

	if !strings.Contains(err.Error(), machine) || !strings.Contains(err.Error(), "CPU count") {
		t.Errorf("the refusal %q does not name the machine that reported no CPU count", err.Error())
	}
}

func TestAHostCompileUsesTheHostsOwnCoreCount(t *testing.T) {
	own := host{goos: "darwin", goarch: "arm64", cpus: 7}

	// The count is the host's own, so the run names the machine it came from with that answer.
	tree := aNativeTree("macos-arm64").withTheCompileMachineAsked(thisBuildsOwnMachine, own.howManyCoresCanACompileOnMeCheckOut())

	plan, err := planFFmpeg(options{target: "macos-arm64"}, t.TempDir(), bundle.ReadManifest(), tree, own)
	if err != nil {
		t.Fatalf("planFFmpeg: %v", err)
	}

	if got := theJobCountOf(plan); got != "7" {
		t.Errorf("the compile puts %q jobs to work, want 7: the host route counts the host it runs its own toolchain on", got)
	}
}

// TestTheToolAsksTheContainerEngineForItsCores and TestTheHostCompileTakesTheCountOfTheMachineRunningIt cover the
// ask itself: the count comes from the machine the compile runs on, asked through the engine that runs the container,
// and an answer that is not a count leaves nothing for the plan to use.
func TestTheToolAsksTheContainerEngineForItsCores(t *testing.T) {
	asked := []string{}
	tl := tool{
		theRun: func(argv []string, stdin []byte) ([]byte, error) {
			asked = append(asked, strings.Join(argv, " "))
			return []byte("12\n"), nil
		},
	}

	cpus, machine := tl.howManyCoresCanTheMachineCompilingHereCheckOut("freebsd-amd64", dockerProgram, theReleaseHost)
	if cpus != "12" {
		t.Errorf("the tool reported %q, want 12", cpus)
	}

	if machine != theContainerMachineNamedBy(dockerProgram) {
		t.Errorf("the count came from %q, want it attributed to the %s", machine, theContainerMachineNamedBy(dockerProgram))
	}

	if len(asked) != 1 || !strings.Contains(asked[0], "info --format {{.NCPU}}") {
		t.Errorf("the tool asked %v, want it to ask the engine for its CPU count", asked)
	}

	tl = tool{
		theRun: func(argv []string, stdin []byte) ([]byte, error) { return []byte("not a count\n"), nil },
	}

	cpus, machine = tl.howManyCoresCanTheMachineCompilingHereCheckOut("freebsd-amd64", dockerProgram, theReleaseHost)
	if cpus != "" {
		t.Errorf("an engine answering %q reported %q; the plan should be left to refuse", "not a count", cpus)
	}

	if machine != theContainerMachineNamedBy(dockerProgram) {
		t.Errorf("the empty count was attributed to %q, want the %s", machine, theContainerMachineNamedBy(dockerProgram))
	}
}

// podmanAnswersOnlyInItsOwnWords is a machine running podman that answers the core-count ask it was asked in
// podman's words with the count given, and answers an ask written in docker's words with the error podman really
// returns for it. This is the machine the owner's WSL2 workstation is: podman answers no {{.NCPU}} ask with a
// count, and every Linux target of the release stopped before its compile started.
func podmanAnswersOnlyInItsOwnWords(cores string, asked *[]string) *tool {
	tl := tool{theRun: func(argv []string, stdin []byte) ([]byte, error) {
		*asked = append(*asked, strings.Join(argv, " "))

		if strings.Contains(strings.Join(argv, " "), "{{.NCPU}}") {
			return nil, errors.New(`podman's answer: can't evaluate field NCPU in type system.infoReport`)
		}

		return []byte(cores + "\n"), nil
	}}

	tl.repo = "/repo"

	return &tl
}

// TestTheToolAsksPodmanForItsCoresInPodmansOwnWords: on a machine whose podman answers no docker-shaped ask, the
// tool's core-count ask is answered, and docker's shape never reaches the program.
func TestTheToolAsksPodmanForItsCoresInPodmansOwnWords(t *testing.T) {
	asked := []string{}

	cpus, machine := podmanAnswersOnlyInItsOwnWords("12", &asked).howManyCoresCanTheMachineCompilingHereCheckOut("linux-amd64", podmanProgram, theReleaseHost)
	if cpus != "12" {
		t.Errorf("podman reported %q, want 12: the ask was answered in podman's own words", cpus)
	}

	if machine != theContainerMachineNamedBy(podmanProgram) {
		t.Errorf("the count came from %q, want it attributed to the %s", machine, theContainerMachineNamedBy(podmanProgram))
	}

	for _, one := range asked {
		if strings.Contains(one, "{{.NCPU}}") {
			t.Errorf("the tool asked podman %q, which is docker's field and not podman's: podman answers that ask with an error "+
				"and no count, and the release run refuses every Linux target with %s", one, "reports no CPU count to compile with")
		}
	}
}

// TestAPodmanAnswerSizesTheContainerCompile is the defect the owner reported: the core-count answer of a machine
// running podman reaches the container compile's job count, so the linux-amd64 target of a release run is planned
// and not refused.
func TestAPodmanAnswerSizesTheContainerCompile(t *testing.T) {
	ownCores := runtime.NumCPU()
	if ownCores == 12 {
		t.Skipf("this machine has %d cores, the number the fake podman reports", ownCores)
	}

	asked := []string{}

	tl := podmanAnswersOnlyInItsOwnWords("12", &asked)

	cpus, machine := tl.howManyCoresCanTheMachineCompilingHereCheckOut("linux-amd64", podmanProgram, theReleaseHost)
	if cpus != "12" {
		t.Fatalf("the run read %q cores from podman, want 12. It asked: %v", cpus, asked)
	}

	plan, err := planFFmpeg(options{target: "linux-amd64"}, tl.repo, bundle.ReadManifest(), aTreeWhoseCompileMachineWasAsked(machine, cpus), theReleaseHost)
	if err != nil {
		t.Fatalf("the release run refused its linux target: %v", err)
	}

	if got := theJobCountOf(plan); got != "12" {
		t.Errorf("the compile puts %q jobs to work, want 12: podman's machine has 12 cores and the machine running this build has %d",
			got, ownCores)
	}
}

// TestTheContainerCompileWhenTheProgramAnswersAnErrorIsRefused and
// TestTheContainerCompileWhenTheProgramAnswersNotACountIsRefused: a program that answers the core-count ask with an
// error, or with words that are not a count, is still refused, and the operator is told which program was asked and
// in what form, so a build tool that asked in the wrong vocabulary is told apart from a machine that has no cores
// to lend.
func TestTheContainerCompileWhenTheProgramAnswersAnErrorIsRefused(t *testing.T) {
	asked := []string{}

	tl := tool{theRun: func(argv []string, stdin []byte) ([]byte, error) {
		joined := strings.Join(argv, " ")
		asked = append(asked, joined)

		return nil, errors.New("can't evaluate field CPUs in type system.infoReport")
	}}

	cpus, machine := tl.howManyCoresCanTheMachineCompilingHereCheckOut("linux-amd64", podmanProgram, theReleaseHost)

	_, err := planFFmpeg(options{target: "linux-amd64"}, "/repo", bundle.ReadManifest(), aTreeWhoseCompileMachineWasAsked(machine, cpus), theReleaseHost)
	if err == nil {
		t.Fatalf("a podman answering an error planned a compile anyway. It was asked: %v", asked)
	}

	message := err.Error()
	if !strings.Contains(message, podmanProgram) || !strings.Contains(message, "{{.Host.CPUs}}") {
		t.Errorf("the refusal %q does not name the program it asked and the form it asked it with", message)
	}

	if !strings.Contains(message, "no CPU count to compile with") {
		t.Errorf("the refusal %q does not keep the words that say the machine reported no count", message)
	}
}

func TestTheContainerCompileWhenTheProgramAnswersNotACountIsRefused(t *testing.T) {
	asked := []string{}

	tl := tool{theRun: func(argv []string, stdin []byte) ([]byte, error) {
		asked = append(asked, strings.Join(argv, " "))

		return []byte("not a count\n"), nil
	}}

	cpus, machine := tl.howManyCoresCanTheMachineCompilingHereCheckOut("linux-amd64", podmanProgram, theReleaseHost)

	_, err := planFFmpeg(options{target: "linux-amd64"}, "/repo", bundle.ReadManifest(), aTreeWhoseCompileMachineWasAsked(machine, cpus), theReleaseHost)
	if err == nil {
		t.Fatalf("a podman answering %q planned a compile anyway. It was asked: %v", "not a count", asked)
	}

	message := err.Error()
	if !strings.Contains(message, podmanProgram) || !strings.Contains(message, "{{.Host.CPUs}}") {
		t.Errorf("the refusal %q does not name the program it asked and the form it asked it with", message)
	}

	if !strings.Contains(message, "no CPU count to compile with") {
		t.Errorf("the refusal %q does not keep the words that say the machine reported no count", message)
	}
}

func TestTheHostCompileTakesTheCountOfTheMachineRunningIt(t *testing.T) {
	asked := []string{}
	tl := tool{
		theRun: func(argv []string, stdin []byte) ([]byte, error) {
			asked = append(asked, strings.Join(argv, " "))
			return []byte("12\n"), nil
		},
	}

	cpus, machine := tl.howManyCoresCanTheMachineCompilingHereCheckOut("macos-arm64", dockerProgram, host{goos: "darwin", goarch: "arm64", cpus: 7})
	if cpus != "7" {
		t.Errorf("the tool reported %q, want 7: the machine that compiles this pair is the Mac", cpus)
	}

	if machine != thisBuildsOwnMachine {
		t.Errorf("the count came from %q, want %s", machine, thisBuildsOwnMachine)
	}

	if len(asked) != 0 {
		t.Errorf("the tool asked %v; a compile on the host's own toolchain is counted by that host", asked)
	}
}

// A record's toolchain is the distribution's builds for one machine, so the image that carries them has to be
// built on that machine and not on whatever machine the container host's daemon happens to be. The build hands
// the record's platform to the image build; a build that does not is at the mercy of the host's default.
func TestTheToolchainImageIsBuiltOnThePlatformTheRecordNames(t *testing.T) {
	manifest := bundle.ReadManifest()

	for _, target := range theContainerCompiledTargets {
		record := manifest.Targets[target]

		plan, err := planFFmpeg(options{target: target}, "/repo", manifest, aTreeReadyFor(t, manifest, target), theReleaseHost)
		if err != nil {
			t.Fatalf("%s: the build refused its container target: %v", target, err)
		}

		image, ok := stepNamed(plan, "image")
		if !ok {
			t.Fatalf("%s: the build has no step that prepares the build container", target)
		}

		if got := containerBuildArgs(image.args)["compile_platform"]; got != record.CompilePlatform {
			t.Errorf("%s: the toolchain image is built with compile_platform %q, want the %s record's %q: %v",
				target, got, target, record.CompilePlatform, image.args)
		}

		if runner, ok := stepNamed(plan, "runner"); ok {
			if got := containerBuildArgs(runner.args)["compile_platform"]; got != record.CompilePlatform {
				t.Errorf("%s: the container that checks the compiled pair is built with compile_platform %q, want the %s record's %q: %v",
					target, got, target, record.CompilePlatform, runner.args)
			}
		}
	}
}

// the container-compiled targets of the shipped manifest: every one of them compiles in a container on the
// release host, which is the host the release runs on.
var theContainerCompiledTargets = []string{
	"freebsd-amd64",
	"linux-386",
	"linux-amd64",
	"linux-arm",
	"linux-arm64",
	"macos-amd64",
	"macos-arm64",
	"windows-amd64",
}

// Two containerfiles compile the shipped targets today. A stage that names no platform is built for the machine
// the container host is, which is a different toolchain wearing the same target's name, so each of these files
// has to take the platform from the build the same way it takes the base image and the packages.
func TestEveryFfmpegContainerfileNamesThePlatformItsCompileRunsOn(t *testing.T) {
	for _, file := range []string{"Containerfile.ffmpeg", "Containerfile.ffmpeg.freebsd"} {
		text, err := os.ReadFile(filepath.Join("..", "..", file))
		if err != nil {
			t.Fatalf("reading %s: %v", file, err)
		}

		contents := string(text)

		if !strings.Contains(contents, "ARG compile_platform=") {
			t.Errorf("%s declares no compile_platform build argument, so the build cannot tell it which machine to compile on", file)
		}

		for _, line := range strings.Split(contents, "\n") {
			stage := strings.TrimSpace(line)
			if !strings.HasPrefix(stage, "FROM ") {
				continue
			}

			if strings.Contains(stage, "${base}") && !strings.Contains(stage, "--platform=${compile_platform}") {
				t.Errorf("%s starts a stage on the base image with no platform: %q. The base is a multi-architecture "+
					"image, so that stage is built for the container host's own machine, and its distribution's packages "+
					"are that machine's builds", file, stage)
			}
		}

		// The FreeBSD sysroot stage is the one stage whose platform is not the compile's: it is the operating
		// system the compile produces, and it reaches the compile as files, never as a machine that runs.
		if file == "Containerfile.ffmpeg.freebsd" && !strings.Contains(contents, "FROM --platform=freebsd/amd64 ${sysroot_image}") {
			t.Errorf("%s no longer takes its sysroot from the operating system the compile is for", file)
		}
	}
}

// containerBuildArgs is the --build-arg of a step that prepares a container, keyed by what it sets.
func containerBuildArgs(args []string) map[string]string {
	out := map[string]string{}

	for i, arg := range args {
		if arg != "--build-arg" || i+1 >= len(args) {
			continue
		}

		if key, value, ok := strings.Cut(args[i+1], "="); ok {
			out[key] = value
		}
	}

	return out
}

// A Windows build has no ffmpeg make target: the rule is %$(PROGSSUF)$(EXESUF), and make ffmpeg
// fails with "No rule to make target". Plain make builds both programs.
func TestTheFfmpegBuildRunsPlainMakeForAWindowsTarget(t *testing.T) {
	plan, err := planFFmpeg(options{target: "windows-amd64"}, "/repo", bundle.ReadManifest(), anUncompiledTree(), theReleaseHost)
	if err != nil {
		t.Fatalf("the build refused windows-amd64: %v", err)
	}

	make, ok := stepNamed(plan, "make")
	if !ok {
		t.Fatal("the build has no step that compiles the source")
	}

	if hasArg(make.args, "ffmpeg") {
		t.Errorf("the Windows build asks make for the ffmpeg target it does not have: %v", make.args)
	}
}

// A covered target is a promise: the build does not quietly produce a server that will have to do
// without an ffmpeg.
func TestTheBuildRefusesToCompileAnFfmpegItHasNoToolchainFor(t *testing.T) {
	_, err := planFFmpeg(options{target: "linux-arm64"}, "/repo", bundle.ReadManifest(), ffmpegState{}, theReleaseHost)
	if err == nil {
		t.Fatal("the build reported no problem compiling linux-arm64 without a container engine")
	}

	if !strings.Contains(err.Error(), "podman") {
		t.Errorf("the build says %q, which does not name what is missing", err)
	}
}

// ffmpeg.org publishes no checksum, only the recorded digest can verify the source.
func TestTheBuildRefusesASourceTarballThatIsNotTheReleaseItPinned(t *testing.T) {
	dir := t.TempDir()

	path := filepath.Join(dir, "ffmpeg-9.0.2.tar.xz")

	if err := os.WriteFile(path, []byte("something else entirely"), 0644); err != nil {
		t.Fatalf("the test cannot write the source it was given: %v", err)
	}

	err := checkSource(path, bundle.ReadManifest())
	if err == nil {
		t.Fatal("the build accepted a source tarball that is not the release it pinned")
	}

	if !strings.Contains(err.Error(), "8c3850283eb25fa026482078a04051e0be17347b09ef81a0849bec15a96e002e") {
		t.Errorf("the build says %q, which does not name the digest it expected", err)
	}
}

func TestTheBuildAcceptsTheSourceTarballItPinned(t *testing.T) {
	manifest := bundle.ReadManifest()

	body := []byte("the release this project pinned")

	manifest.Source.SHA256 = sha256Of(body)

	path := filepath.Join(t.TempDir(), "ffmpeg-9.0.2.tar.xz")

	if err := os.WriteFile(path, body, 0644); err != nil {
		t.Fatalf("the test cannot write the source it pinned: %v", err)
	}

	if err := checkSource(path, manifest); err != nil {
		t.Errorf("the build refused the source it pinned: %v", err)
	}
}

// Every notice the archive carries opens with the checked-in text as the pinned release's own
// licence, so the compile that unpacks the source checks the release's COPYING.LGPLv2.1 against
// it: a release whose text is not the one the archive ships is refused before the compile spends
// a minute on it, and the refusal names both texts, so the fix — moving the checked-in file to
// the release's text in the change that moves the pin — is the obvious one.
func TestTheCompileIsRefusedWhenTheUnpackedSourceCarriesAnotherLicenceText(t *testing.T) {
	tl, out, _, repo := aNativeRun(t, "macos-arm64", "")

	manifest := bundle.ReadManifest()

	unpacked := filepath.Join(ffmpegPathsFor(repo, manifest, "macos-arm64").scratch, sourceDir(manifest), "COPYING.LGPLv2.1")

	under := tl.execute

	tl.execute = func(s step) error {
		if err := under(s); err != nil {
			return err
		}

		if s.label != "unpack" {
			return nil
		}

		// The tree the stand-in unpacked carries a licence the pinned release does not carry.
		if err := os.MkdirAll(filepath.Dir(unpacked), 0755); err != nil {
			return err
		}

		return os.WriteFile(unpacked, []byte("the licence text of a release this build does not pin"), 0644)
	}

	_, err := tl.runFFmpeg(options{target: "macos-arm64"}, out)
	if err == nil {
		t.Fatalf("the build compiled a release whose licence text is not the one the archive ships: %s", out.String())
	}

	for _, want := range []string{"macos-arm64", unpacked, "cmd/build/licences/COPYING.LGPLv2.1"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the refusal %q does not name %q", err, want)
		}
	}
}

// The same check lets the release through when the tree carries the text the archive ships: the
// compile runs to its end, and the run publishes as it always has.
func TestTheCompileProceedsWhenTheUnpackedSourceCarriesTheLicenceTextTheArchiveShips(t *testing.T) {
	tl, out, _, _ := aNativeRun(t, "macos-arm64", "")

	if _, err := tl.runFFmpeg(options{target: "macos-arm64"}, out); err != nil {
		t.Fatalf("the build refused the compile whose unpacked source carries the licence text the archive ships: %v\n%s", err, out.String())
	}
}

// A tree that carries no COPYING.LGPLv2.1 at all is refused the same way: a release the archive
// cannot verify against is not a release the archive may compile, so the run stops at the unpack
// and names both texts.
func TestTheCompileIsRefusedWhenTheUnpackedSourceCarriesNoLicenceFileAtAll(t *testing.T) {
	tl, out, _, repo := aNativeRun(t, "macos-arm64", "")

	manifest := bundle.ReadManifest()

	unpacked := filepath.Join(ffmpegPathsFor(repo, manifest, "macos-arm64").scratch, sourceDir(manifest), "COPYING.LGPLv2.1")

	under := tl.execute

	tl.execute = func(s step) error {
		if err := under(s); err != nil {
			return err
		}

		if s.label != "unpack" {
			return nil
		}

		// The tree the stand-in unpacked carries no licence file to check.
		return os.Remove(unpacked)
	}

	_, err := tl.runFFmpeg(options{target: "macos-arm64"}, out)
	if err == nil {
		t.Fatalf("the build compiled a release whose tree carries no licence file to check: %s", out.String())
	}

	for _, want := range []string{"macos-arm64", "cmd/build/licences/COPYING.LGPLv2.1"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the refusal %q does not name %q", err, want)
		}
	}
}

// A container unpacks the source as a uid the host may not be able to
// name, and the tarball's own tree arrives carrying the release's own
// modes: its top directory is packed unreadable to anyone but its owner,
// so the unpacked tree is unreadable by the host user until the unpack
// step itself opens it, the same remedy the plan's chmod step carries
// after make. The licence guard reads the unpacked release from the host
// the moment the unpack finishes, so the remedy rides the unpack step's
// own command and not a step of its own after it.
func TestTheUnpackTheContainerRunsLeavesTheTreeForTheHostToRead(t *testing.T) {
	for _, target := range []string{"windows-amd64", "linux-arm64"} {
		plan, err := planFFmpeg(options{target: target}, "/repo", bundle.ReadManifest(), anUncompiledTree(), theReleaseHost)
		if err != nil {
			t.Fatalf("the build refused %s: %v", target, err)
		}

		unpack, ok := stepNamed(plan, "unpack")
		if !ok {
			t.Errorf("%s: the build has no unpack step", target)
			continue
		}

		// The command the container runs rides the engine's own arguments
		// as a shell command: the tree must be unpacked and opened in the
		// one command the step runs, because the guard reads the tree
		// before the plan's next step starts.
		var command string

		found := false

		for i, a := range unpack.args {
			if a == "-c" && i+1 < len(unpack.args) {
				command = unpack.args[i+1]
				found = true
				break
			}
		}

		if !found {
			t.Errorf("%s: the container unpack carries no shell command, and a tree left in the tarball's own modes stays unreadable by the host user: %v", target, unpack.args)
			continue
		}

		for _, want := range []string{"tar", "-xJf", "chmod", "a+rwX", "/work"} {
			if !strings.Contains(command, want) {
				t.Errorf("%s: the container unpack's command %q carries no %q, and a tree left in the release's own modes stays unreadable by the host user", target, command, want)
			}
		}

		if opening := strings.Index(command, "chmod"); opening < strings.Index(command, "-xJf") {
			t.Errorf("%s: the container unpack opens the tree before it unpacks it: %q", target, command)
		}
	}
}

// The container's tar preserves the tarball's own modes and runs as a uid
// the host cannot name, so the unpacked tree can be unreadable by the host
// user the moment the unpack finishes. The licence guard is the first
// reader on that tree, and its refusal names the trouble the read met:
// a file the release carries no answer to, and a file the host cannot
// read, are two different troubles and two different words.
func TestTheLicenceTheUnpackedReleaseCarriesNamesItsOwnTrouble(t *testing.T) {
	manifest := bundle.ReadManifest()

	// A tree the host cannot enter: closed to every user but root, holding
	// the licence the guard came to read. The scene this stands in for is
	// the container's unpack leaving the tree owned by a uid the host
	// cannot name, in the release's own unreadable modes.
	locked := t.TempDir()

	release := filepath.Join(locked, sourceDir(manifest))

	if err := os.MkdirAll(release, 0755); err != nil {
		t.Fatalf("the test cannot lay the tree it needs: %v", err)
	}

	if err := os.WriteFile(filepath.Join(release, "COPYING.LGPLv2.1"), theLicenceTextTheArchiveCarries, 0644); err != nil {
		t.Fatalf("the test cannot write the licence the tree carries: %v", err)
	}

	if err := os.Chmod(release, 0000); err != nil {
		t.Fatalf("the test cannot close the tree to the host: %v", err)
	}

	if os.Getuid() == 0 {
		t.Skip("the test's tree stands open to root, and root reads every tree")
	}

	t.Cleanup(func() {
		_ = os.Chmod(release, 0755)
	})

	err := checkTheLicenceTheUnpackedReleaseCarries(ffmpegPaths{scratch: locked}, manifest, "windows-amd64")
	if err == nil {
		t.Fatal("the build read a licence out of a tree the host cannot enter")
	}

	if strings.Contains(err.Error(), "carries no COPYING.LGPLv2.1") {
		t.Errorf("the build blamed a missing file for a tree it cannot enter: %v", err)
	}

	if errors.Is(err, os.ErrNotExist) {
		t.Errorf("the build reports the tree's own trouble as a missing file: %v", err)
	}

	if !strings.Contains(err.Error(), "permission denied") {
		t.Errorf("the refusal does not carry the tree's own trouble: %v", err)
	}

	for _, want := range []string{"windows-amd64", "COPYING.LGPLv2.1"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the refusal does not name %q: %v", want, err)
		}
	}

	// The file genuinely absent is the other trouble, and the refusal names
	// it as such: the release carries no licence to check.
	empty := t.TempDir()

	if err := os.MkdirAll(filepath.Join(empty, sourceDir(manifest)), 0755); err != nil {
		t.Fatalf("the test cannot lay the tree it needs: %v", err)
	}

	err = checkTheLicenceTheUnpackedReleaseCarries(ffmpegPaths{scratch: empty}, manifest, "linux-arm64")
	if err == nil {
		t.Fatal("the build checked a release that carries no licence file at all")
	}

	if !strings.Contains(err.Error(), "carries no COPYING.LGPLv2.1") {
		t.Errorf("the refusal of a release with no licence file does not say the file is absent: %v", err)
	}

	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the refusal of an absent file does not carry the file's own trouble: %v", err)
	}
}

// Everything the ffmpeg compile reads is part of the name of the cache
// entry its binaries land in: the release, source, recipe, target, and
// what its record names. What proves a pair is not among them: a cache
// hit re-runs no proof, and a proof name would drop warm entries.
func TestTheFfmpegCacheKeyChangesWithEverythingThatChangesTheCompile(t *testing.T) {
	manifest := bundle.ReadManifest()

	same := cacheKey(manifest, "linux-arm64")

	if changed := cacheKey(manifest, "linux-arm64"); changed != same {
		t.Errorf("the same manifest and target gave two cache keys, %s and %s", same, changed)
	}

	byTarget := cacheKey(manifest, "linux-arm")
	if byTarget == same {
		t.Error("linux-arm and linux-arm64 share a cache key")
	}

	byVersion := cacheKey(aManifestWith("9.0.3", manifest.Recipe), "linux-arm64")
	if byVersion == same {
		t.Error("a new ffmpeg release reuses the previous release's cache")
	}

	byRecipe := cacheKey(aManifestWith(manifest.FFmpeg, append(append([]string{}, manifest.Recipe...), "--enable-filter=volume")), "linux-arm64")
	if byRecipe == same {
		t.Error("a changed configure recipe reuses the previous recipe's cache")
	}

	// The source is part of what the compiled binaries are. A cache that survives the digest being changed
	// is a cache that can be handed a tarball this project never pinned.
	withSource := manifest
	withSource.Source = bundle.Source{URL: manifest.Source.URL, SHA256: strings.Repeat("0", 64)}

	if cacheKey(withSource, "linux-arm64") == same {
		t.Error("a different pinned source digest reuses the previous source's cache")
	}

	record := manifest.Targets["linux-arm64"]
	record.Cross = []string{"--enable-cross-compile", "--arch=aarch64"}

	if cacheKey(aManifestWithOtherTarget("linux-arm64", record), "linux-arm64") == same {
		t.Error("a changed toolchain reuses the previous toolchain's cache")
	}

	// The digest a record pins is one of the things its compile reads, exactly as the image's name is: an image
	// pinned at another digest is another toolchain, and a warm entry carried over from the old one is a pair
	// built with compilers nobody named.
	record = manifest.Targets["linux-arm64"]
	record.ContainerDigest = "sha256:" + strings.Repeat("a", 64)

	if cacheKey(aManifestWithOtherTarget("linux-arm64", record), "linux-arm64") == same {
		t.Error("a record naming another digest for the container it compiles in reuses the cache the image named by the old digest built")
	}

	// A FreeBSD compile's own three fields: the file its toolchain image is built from, the image its sysroot is
	// copied out of, and the compiler invocation that reaches configure. Reusing the warm entry the old one
	// produced would ship a binary built against a sysroot or a toolchain nobody named.
	freebsd := cacheKey(manifest, "freebsd-amd64")

	record = manifest.Targets["freebsd-amd64"]
	record.Containerfile = "Containerfile.ffmpeg"

	if cacheKey(aManifestWithOtherTarget("freebsd-amd64", record), "freebsd-amd64") == freebsd {
		t.Error("a FreeBSD compile asked of the shared Containerfile reuses the cache of the one asked of the file that carries a FreeBSD sysroot")
	}

	// The machine the toolchain runs on is one of the things the compile reads, because a distribution's cross
	// compilers are packages of one machine: a record naming another machine describes compilers that install,
	// or do not install, and an entry warmed under the old one holds binaries built with toolchains nobody named.
	record = manifest.Targets["freebsd-amd64"]
	record.CompilePlatform = "linux/arm64"

	if cacheKey(aManifestWithOtherTarget("freebsd-amd64", record), "freebsd-amd64") == freebsd {
		t.Error("a record naming another machine for its toolchain reuses the cache of the pair the old machine's toolchain built")
	}

	record = manifest.Targets["freebsd-amd64"]
	record.SysrootImage = "docker.io/freebsd/freebsd-toolchain:15.0"

	if cacheKey(aManifestWithOtherTarget("freebsd-amd64", record), "freebsd-amd64") == freebsd {
		t.Error("a FreeBSD record naming another sysroot image reuses the cache of the binaries the old sysroot built")
	}

	record = manifest.Targets["freebsd-amd64"]
	record.SysrootDigest = "sha256:" + strings.Repeat("b", 64)

	if cacheKey(aManifestWithOtherTarget("freebsd-amd64", record), "freebsd-amd64") == freebsd {
		t.Error("a FreeBSD record naming another digest for the image its sysroot is copied out of reuses the cache the sysroot named by the old digest built")
	}

	// The container a record names when its pair is proved by running it travels in the key with the container,
	// the packages, and the program this build runs that proof with. For most targets that container is the one
	// that compiled the pair, and its proof tools are installed inside it; where a record names a separate one,
	// moving its digest moves the entry too, which is the conservative side of the rule: the environment a pair
	// was proved in is named by the entry that holds that pair.
	record = manifest.Targets["windows-amd64"]
	record.Conformance.Digest = "sha256:" + strings.Repeat("c", 64)

	if cacheKey(aManifestWithOtherTarget("windows-amd64", record), "windows-amd64") == cacheKey(manifest, "windows-amd64") {
		t.Error("a record naming another digest for the container its pair is proved in reuses the cache of the proof ran in the container named by the old digest")
	}

	record = manifest.Targets["freebsd-amd64"]
	record.CC = "clang"

	if cacheKey(aManifestWithOtherTarget("freebsd-amd64", record), "freebsd-amd64") == freebsd {
		t.Error("a FreeBSD compile whose compiler names no target triple reuses the cache of the one that named one")
	}

	// What proves a pair is not a compile input: a cache hit re-runs no proof, and a proof name in the key
	// would throw away the entry a compile that changed nothing produced.
	record = manifest.Targets["linux-arm64"]
	record.Conformance.Reads = []string{"elf64", "exec"}

	if cacheKey(aManifestWithOtherTarget("linux-arm64", record), "linux-arm64") != same {
		t.Error("naming what to read out of a pair moves the cache entry its unchanged compile produced")
	}

	// A macOS compile reads a sysroot somebody prepared outside both repositories, so that tree is one of the
	// inputs its entry is named by: an SDK version moved, or a tree re-prepared from another source, is a
	// different pair of binaries wearing the same target's name.
	darwin := cacheKey(manifest, "macos-arm64")

	record = manifest.Targets["macos-arm64"]
	record.Sysroot.SDK = "15.4"

	if cacheKey(aManifestWithOtherTarget("macos-arm64", record), "macos-arm64") == darwin {
		t.Error("a macOS compile asked of another SDK reuses the cache of the binaries the pinned SDK built")
	}

	record = manifest.Targets["macos-arm64"]
	record.Sysroot.SHA256 = strings.Repeat("0", 64)

	if cacheKey(aManifestWithOtherTarget("macos-arm64", record), "macos-arm64") == darwin {
		t.Error("a macOS compile asked of a re-prepared tree reuses the cache of the binaries the tree this record pins built")
	}

	record = manifest.Targets["macos-arm64"]
	record.Sysroot.Generator = "macos-cross deadbeef"

	if cacheKey(aManifestWithOtherTarget("macos-arm64", record), "macos-arm64") == darwin {
		t.Error("a macOS compile asked of a tree another revision prepared reuses the cache of the binaries the pinned preparation built")
	}

	// The host block is the compile a Mac runs with its own toolchain, and it is part of the name too: the two
	// compiles of one macOS target land in one entry, and each one's inputs move it.
	record = manifest.Targets["macos-arm64"]
	record.Host.LDFlags = append(append([]string{}, record.Host.LDFlags...), "-mmacosx-version-min=12.0")

	if cacheKey(aManifestWithOtherTarget("macos-arm64", record), "macos-arm64") == darwin {
		t.Error("a macOS host compile whose flags changed reuses the cache of the binaries the old flags built")
	}

	record = manifest.Targets["macos-arm64"]
	record.Host.Make = "another-make"

	if cacheKey(aManifestWithOtherTarget("macos-arm64", record), "macos-arm64") == darwin {
		t.Error("a macOS host compile running another make program reuses the cache of the binaries the old one built")
	}

	record = manifest.Targets["macos-arm64"]
	record.LDFlags = append(append([]string{}, record.LDFlags...), "-Wl,-z,now")

	if cacheKey(aManifestWithOtherTarget("macos-arm64", record), "macos-arm64") == darwin {
		t.Error("a macOS container compile whose link flags changed reuses the cache of the binaries the old flags linked")
	}

	// The archiver and the indexer are compile inputs the way the compiler is: a pair whose libraries were
	// archived by another tool is another pair of binaries, whatever the target's name says.
	record = manifest.Targets["macos-arm64"]
	record.AR = "ar"

	if cacheKey(aManifestWithOtherTarget("macos-arm64", record), "macos-arm64") == darwin {
		t.Error("a macOS compile asked of another archiver reuses the cache of the pair its record's archiver wrote")
	}

	record = manifest.Targets["macos-arm64"]
	record.Ranlib = "ranlib"

	if cacheKey(aManifestWithOtherTarget("macos-arm64", record), "macos-arm64") == darwin {
		t.Error("a macOS compile asked of another indexer reuses the cache of the pair whose archives its record's indexer indexed")
	}

	// Keeping the programs exactly as its link wrote them is an input the way the tools are: a pair that went
	// through a strip step is another pair of binaries than a pair that did not, whatever the target's name says.
	record = manifest.Targets["macos-arm64"]
	record.NoStripping = false

	if cacheKey(aManifestWithOtherTarget("macos-arm64", record), "macos-arm64") == darwin {
		t.Error("a macOS compile told to strip its programs reuses the cache of the pair its record says ships as its link wrote them")
	}

	// The mount path is not its own input: the record already spells it into the compiler invocation and the
	// flags, and those are in the key.
	record = manifest.Targets["macos-arm64"]
	record.Sysroot.Mount = "/opt/sysroot"

	if cacheKey(aManifestWithOtherTarget("macos-arm64", record), "macos-arm64") != darwin {
		t.Error("a record naming only another mount path for the same sysroot and the same flags moves the cache it warmed")
	}

	// The two macOS targets differ only by the architecture their records tell the compile to produce, so their
	// keys have to differ.
	if cacheKey(manifest, "macos-amd64") == cacheKey(manifest, "macos-arm64") {
		t.Error("macos-amd64 and macos-arm64 share a cache key, and one machine compiling both writes one entry")
	}

	// The eight cache keys are pinned by value: a warm cache is why a
	// release run takes minutes, and a manifest gaining fields must not
	// drop the entries an unchanged compile produced.
	want := map[string]string{
		"freebsd-amd64": "d037463aef0761b248d33ff1a006444d23d2292d532980490538b571afcfc9cd",
		"linux-386":     "02015cb9df73f976d6ee4f3242cf101d2b5b2769ac09616f3372865c54bc3ee8",
		"linux-amd64":   "4c0ad5aadfac275f4fa7089364f88990cdc30c76291d61c78cb7ddf95d2a0228",
		"linux-arm":     "83a04a840f2e2e0fc922a4c227945755d9fea31afd72f133d0917cbd123d0a20",
		"linux-arm64":   "107937f70c66676dcaffc2a5dcdd08a70da364d779f291192f3f03a531b72658",
		"macos-amd64":   "19905d373ea53f22e7ae33b19b1733b36e5c61421f63cc1a8f8efad614743fa3",
		"macos-arm64":   "2f9e22ec4c3c6bec05f56c77c9c300c9b0fb28e53ee74a2b408d3414ab3ec276",
		"windows-amd64": "976d8fae29136c55e4fdea7d3d18ef403ed6e395969aeb475cd2ca4c2a71c8b6",
	}

	for _, target := range []string{"freebsd-amd64", "linux-386", "linux-amd64", "linux-arm", "linux-arm64", "macos-amd64", "macos-arm64", "windows-amd64"} {
		if got := cacheKey(manifest, target); got != want[target] {
			t.Errorf("%s's cache key is %s, want %s: something the compile reads has moved, and the warm entries move with it — when the move is the recipe or a record, record the key it computes now", target, got, want[target])
		}
	}
}

// A second build that changes nothing does not compile anything again.
func TestAFfmpegAlreadyCompiledForTheSameRecipeIsNotCompiledAgain(t *testing.T) {
	plan, err := planFFmpeg(
		options{target: "linux-arm64"},
		"/repo",
		bundle.ReadManifest(),
		ffmpegState{program: podmanProgram, bundleIsCached: true},
		theReleaseHost,
	)
	if err != nil {
		t.Fatalf("the build refused linux-arm64: %v", err)
	}

	if len(plan.Steps) != 0 {
		t.Errorf("a cached ffmpeg is compiled again: %d steps", len(plan.Steps))
	}

	if plan.Says == "" {
		t.Error("the build reuses a compiled ffmpeg and says nothing about it")
	}

	if !plan.Reuses {
		t.Error("the plan that compiles nothing from a cache entry does not say that it reuses one")
	}
}

// A cache entry is only as good as the record of how its binaries were proved. The pair and a
// licence written by a run that never looked at them are not a proof: the entry is left alone and
// the pair is compiled again.
func TestACachedPairWithNoLicenceWrittenByItsOwnRunIsNotReused(t *testing.T) {
	repo := t.TempDir()

	aCacheEntryFor(t, repo, "freebsd-amd64", "")

	compiled := false

	tl, out := aBuildCompilingInAContainer(t, repo, "freebsd-amd64", func(t *testing.T, dir string, name string) {
		compiled = true
		anELFProgramWrittenTo(t, dir, name, theMeasuredFreeBSDPair)
	})

	if _, err := tl.runFFmpeg(options{target: "freebsd-amd64"}, out); err != nil {
		t.Fatalf("the build refused the target: %v\n%s", err, out.String())
	}

	if !compiled {
		t.Error("the build reused a cache entry that names no proof of the pair it holds")
	}

	said := out.String()

	if strings.Contains(said, "reusing") {
		t.Errorf("the build reused a cache entry that names no proof of the pair it holds:\n%s", said)
	}

	if !strings.Contains(said, "no proof") {
		t.Errorf("the build did not say the cache entry names no proof of the pair it holds:\n%s", said)
	}
}

// An entry whose notice is of neither known shape — it neither opens with the licence text of
// the old format nor with the provenance record this build composes — is a record this build
// cannot vouch for: the run does not reuse it, publishes nothing from it into the bundle
// directory, and composes a notice of its own over it — the entry is rewritten with the notice
// this build composes, and the pair is compiled again. The run names the unusable entry the way
// it names an entry with no notice at all: a record it cannot read is no record.
func TestACacheEntryWhoseNoticeIsOfNeitherKnownShapeIsNotReused(t *testing.T) {
	repo := t.TempDir()

	const neitherShape = "a record in no shape this build knows"

	aCacheEntryFor(t, repo, "freebsd-amd64", neitherShape)

	paths := ffmpegPathsFor(repo, bundle.ReadManifest(), "freebsd-amd64")

	// The pair as the entry holds it, read before the run, so the test can say whether anything
	// from the entry reached the bundle directory.
	cached := map[string][]byte{}

	for _, name := range []string{"ffmpeg.gz", "ffprobe.gz"} {
		body, err := os.ReadFile(paths.cachedProgram(name))
		if err != nil {
			t.Fatalf("reading the cached %s: %v", name, err)
		}

		cached[name] = body
	}

	compiled := false

	tl, out := aBuildCompilingInAContainer(t, repo, "freebsd-amd64", func(t *testing.T, dir string, name string) {
		compiled = true
		anELFProgramWrittenTo(t, dir, name, theMeasuredFreeBSDPair)
	})

	if _, err := tl.runFFmpeg(options{target: "freebsd-amd64"}, out); err != nil {
		t.Fatalf("the build refused the target: %v\n%s", err, out.String())
	}

	said := out.String()

	if !compiled {
		t.Error("the build reused a cache entry whose notice is of no shape this build knows")
	}

	if strings.Contains(said, "reusing") {
		t.Errorf("the build reused a cache entry whose notice is of no shape this build knows:\n%s", said)
	}

	if !strings.Contains(said, "no proof") {
		t.Errorf("the build did not say the cache entry names no proof of the pair it holds:\n%s", said)
	}

	notice, err := os.ReadFile(filepath.Join(paths.bundle, "FFMPEG.txt"))
	if err != nil {
		t.Fatalf("the bundle directory holds no FFMPEG.txt: %v\n%s", err, said)
	}

	if bytes.HasPrefix(notice, theLicenceTextTheArchiveCarries) {
		t.Errorf("the published notice opens with the licence text, which travels in LICENSES.txt; it opens with %q", howItOpens(string(notice)))
	}

	if !bytes.HasPrefix(notice, []byte("# The ffmpeg this server carries")) {
		t.Errorf("the published notice does not open with the provenance record; it opens with %q", howItOpens(string(notice)))
	}

	if string(notice) == neitherShape {
		t.Errorf("the bundle directory carries the unusable notice the entry held: %q", howItOpens(string(notice)))
	}

	for _, name := range []string{"ffmpeg.gz", "ffprobe.gz"} {
		published, err := os.ReadFile(filepath.Join(paths.bundle, name))
		if err != nil {
			t.Fatalf("reading the published %s: %v\n%s", name, err, said)
		}

		if bytes.Equal(published, cached[name]) {
			t.Errorf("the published %s is the bytes the unusable entry held: the run published from an entry it should not have reused", name)
		}
	}

	settled, err := os.ReadFile(filepath.Join(paths.cached, ffmpegLicenceName))
	if err != nil {
		t.Fatalf("the entry holds no notice after the run compiled over it: %v\n%s", err, said)
	}

	if bytes.HasPrefix(settled, theLicenceTextTheArchiveCarries) {
		t.Errorf("the cache entry holds a notice opening with the licence text after the run compiled over it; it opens with %q", howItOpens(string(settled)))
	}

	if !bytes.HasPrefix(settled, []byte("# The ffmpeg this server carries")) {
		t.Errorf("the cache entry holds no notice of this build's shape after the run compiled over it; it opens with %q", howItOpens(string(settled)))
	}
}

// An entry whose notice holds neither known shape, on a macOS target on a machine that cannot
// compile macOS, meets the run's refusal for a compile it cannot start rather than a silent reuse
// of the unusable notice: the release run reports the target as one it wrote no archive for, and a
// run asked for this one target is refused outright. The refusal names the target, the SDK the
// record pins, and the tree the machine has not prepared.
func TestAStaleCacheEntryOnAMacOSTargetMeetsTheRefusalRatherThanAReuse(t *testing.T) {
	repo := t.TempDir()

	const stale = "a record of a run of neither shape this build knows"

	aCacheEntryFor(t, repo, "macos-arm64", stale)

	record := bundle.ReadManifest().Targets["macos-arm64"]

	// A home that holds no prepared sysroot: the run looks for the tree its record pins and finds
	// none prepared for it.
	t.Setenv("HOME", t.TempDir())
	t.Setenv(darwinSysrootVariable, "")

	tl := &tool{
		repo:   repo,
		errout: io.Discard,
		resolve: func(name string) (string, error) {
			return name, nil
		},
		machine: func() host { return theReleaseHost },
		theRun: func(argv []string, stdin []byte) ([]byte, error) {
			return []byte(theContainerMachineHasTheseCores + "\n"), nil
		},
		source: func(ffmpegSource, bundle.Manifest) error {
			return nil
		},
		execute: func(s step) error {
			t.Errorf("the run planned work for a target whose entry it cannot reuse and whose sysroot is not prepared: %s", s.label)
			return nil
		},
	}

	out := &bytes.Buffer{}

	wroteNone, err := tl.runFFmpeg(options{sub: subDist, target: "macos-arm64"}, out)
	if err != nil {
		t.Fatalf("the release run was refused outright, and the release it was asked for has other archives in it: %v\n%s", err, out.String())
	}

	said := out.String()

	if !wroteNone {
		t.Errorf("the release run reported work for a target it has no prepared sysroot to compile: %s", said)
	}

	if strings.Contains(said, "reusing") {
		t.Errorf("the release run reused the unusable entry instead of meeting its refusal:\n%s", said)
	}

	for _, want := range []string{"macos-arm64", record.Sysroot.SDK, "prepared sysroot"} {
		if !strings.Contains(said, want) {
			t.Errorf("what the release run says, %q, does not name %q", said, want)
		}
	}

	// A run asked for this one target's ffmpeg is refused outright, with the same words.
	_, err = tl.runFFmpeg(options{target: "macos-arm64"}, out)
	if err == nil {
		t.Fatalf("the run planned a compile with no prepared sysroot to read: %s", out.String())
	}

	for _, want := range []string{"macos-arm64", record.Sysroot.SDK, "prepared sysroot"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the refusal %q does not name %q", err.Error(), want)
		}
	}
}

// When an entry does carry a notice of this build's shape, that text is what the release
// publishes: the run that only reused the pair composes nothing of its own, and the entry it
// reused holds the same bytes afterwards.
func TestTheLicencePublishedForAReusedPairIsTheTextStoredWithThatPair(t *testing.T) {
	repo := t.TempDir()

	const proved = "proved on the machine that compiled this pair, and nobody else"

	aCacheEntryFor(t, repo, "freebsd-amd64", aCacheNoticeInThisBuildsFormat(proved))

	paths := ffmpegPathsFor(repo, bundle.ReadManifest(), "freebsd-amd64")

	tl, out := aBuildCompilingInAContainer(t, repo, "freebsd-amd64", func(t *testing.T, dir string, name string) {
		anELFProgramWrittenTo(t, dir, name, theMeasuredFreeBSDPair)
	})

	if _, err := tl.runFFmpeg(options{target: "freebsd-amd64"}, out); err != nil {
		t.Fatalf("the build refused the target: %v\n%s", err, out.String())
	}

	said := out.String()

	if !strings.Contains(said, "reusing") {
		t.Errorf("the build did not reuse the cache entry whose notice holds this build's shape:\n%s", said)
	}

	body, err := os.ReadFile(filepath.Join(paths.bundle, "FFMPEG.txt"))
	if err != nil {
		t.Fatalf("reading the notice the build published: %v\n%s", err, out.String())
	}

	if string(body) != aCacheNoticeInThisBuildsFormat(proved) {
		t.Errorf("the published notice is not the text stored beside the pair:\n%s", body)
	}

	settled, err := os.ReadFile(filepath.Join(paths.cached, ffmpegLicenceName))
	if err != nil {
		t.Fatalf("the reused entry holds no notice after the run: %v\n%s", err, out.String())
	}

	if string(settled) != aCacheNoticeInThisBuildsFormat(proved) {
		t.Errorf("the notice in the reused entry changed: a run composes nothing of its own about a pair it did not compile:\n%s", settled)
	}
}

// A cache entry warmed before the licence text left the notice holds the old format: the licence
// text at the head, and the run's own record beneath. The pair is sound and the record is this
// build's own — only the shape is old — so the run migrates the entry on reuse: it strips the
// licence head byte for byte, rewrites the entry's notice in this build's shape, publishes the
// migrated text, and reuses the pair. Nothing the compiling run said is lost.
func TestAnOldFormatCacheEntryIsMigratedOnReuse(t *testing.T) {
	repo := t.TempDir()

	const proved = "proved by the run that compiled this pair, before the licence text left the notice"

	aCacheEntryFor(t, repo, "freebsd-amd64", aCacheNoticeCarryingTheLicenceText(proved))

	paths := ffmpegPathsFor(repo, bundle.ReadManifest(), "freebsd-amd64")

	// The pair as the entry holds it, read before the run so the run cannot have written it.
	cached := map[string][]byte{}

	for _, name := range []string{"ffmpeg.gz", "ffprobe.gz"} {
		body, err := os.ReadFile(paths.cachedProgram(name))
		if err != nil {
			t.Fatalf("reading the cached %s: %v", name, err)
		}

		cached[name] = body
	}

	tl, out := aBuildCompilingInAContainer(t, repo, "freebsd-amd64", func(t *testing.T, dir string, name string) {
		t.Errorf("the run compiled a pair over an old-format entry it could have migrated: %s", name)
	})

	if _, err := tl.runFFmpeg(options{target: "freebsd-amd64"}, out); err != nil {
		t.Fatalf("the build refused the target: %v\n%s", err, out.String())
	}

	said := out.String()

	if !strings.Contains(said, "reusing") {
		t.Errorf("the build refused or recompiled an old-format entry it could have migrated:\n%s", said)
	}

	for _, name := range []string{"ffmpeg.gz", "ffprobe.gz"} {
		published, err := os.ReadFile(filepath.Join(paths.bundle, name))
		if err != nil {
			t.Fatalf("reading the published %s: %v\n%s", name, err, said)
		}

		if !bytes.Equal(published, cached[name]) {
			t.Errorf("the published %s is not the bytes the cache entry held: the pair was produced again", name)
		}
	}

	notice, err := os.ReadFile(filepath.Join(paths.bundle, "FFMPEG.txt"))
	if err != nil {
		t.Fatalf("the bundle directory holds no FFMPEG.txt: %v\n%s", err, said)
	}

	if string(notice) != proved {
		t.Errorf("the published notice is not the migrated record %q; it opens with %q", proved, howItOpens(string(notice)))
	}

	if bytes.HasPrefix(notice, theLicenceTextTheArchiveCarries) {
		t.Error("the published notice still carries the licence head")
	}

	settled, err := os.ReadFile(filepath.Join(paths.cached, ffmpegLicenceName))
	if err != nil {
		t.Fatalf("the migrated entry holds no notice after the run: %v\n%s", err, said)
	}

	if string(settled) != proved {
		t.Errorf("the cache entry holds %q after the migration, want the migrated record %q", howItOpens(string(settled)), proved)
	}
}

// A run that reaches an entry whose licence text has gone cannot compose words about a compile it
// did not see, so the entry is named and the run stops.
func TestACacheEntryWithNoLicenceStoredCannotSayHowItsPairWasProved(t *testing.T) {
	repo := t.TempDir()

	aCacheEntryFor(t, repo, "freebsd-amd64", "")

	paths := ffmpegPathsFor(repo, bundle.ReadManifest(), "freebsd-amd64")

	_, err := theLicenceInTheCache(paths, "freebsd-amd64")
	if err == nil {
		t.Fatal("a run read a cache entry that stores no proof of its pair and said nothing")
	}

	if !strings.Contains(err.Error(), paths.cached) {
		t.Errorf("the refusal %q does not name the entry it found", err.Error())
	}

	if !strings.Contains(err.Error(), "no licence") {
		t.Errorf("the refusal %q does not say the entry stores no licence text", err.Error())
	}
}

// A warm cache entry a build from before the notice had this name left behind is a pair this run
// already has: its notice is a record of the shape this build composes, kept at the name an earlier
// build wrote. It is read, reused, and published as it stands, and the entry it reused is left
// holding the notice under the name this build writes.
func TestACacheEntryHoldingTheOlderNoticeNameIsStillReused(t *testing.T) {
	repo := t.TempDir()

	const proved = "proved by the run that compiled this pair, at the name that build wrote"

	aWarmCacheEntryFromBeforeTheNoticeRename(t, repo, "freebsd-amd64", aCacheNoticeInThisBuildsFormat(proved))

	paths := ffmpegPathsFor(repo, bundle.ReadManifest(), "freebsd-amd64")

	// The pair as the entry holds it, read before the run so the run cannot have written it.
	cached := map[string][]byte{}

	for _, name := range []string{"ffmpeg.gz", "ffprobe.gz"} {
		body, err := os.ReadFile(paths.cachedProgram(name))
		if err != nil {
			t.Fatalf("reading the cached %s: %v", name, err)
		}

		cached[name] = body
	}

	tl, out := aBuildCompilingInAContainer(t, repo, "freebsd-amd64", func(t *testing.T, dir string, name string) {
		anELFProgramWrittenTo(t, dir, name, theMeasuredFreeBSDPair)
	})

	if _, err := tl.runFFmpeg(options{target: "freebsd-amd64"}, out); err != nil {
		t.Fatalf("the build refused the target: %v\n%s", err, out.String())
	}

	said := out.String()

	if !strings.Contains(said, "reusing the ffmpeg compiled for freebsd-amd64") {
		t.Errorf("the build did not reuse the cache entry that holds its pair under the older notice name:\n%s", said)
	}

	if strings.Contains(said, "no proof") {
		t.Errorf("the build refused to reuse a cache entry that does name its proof, under the name its build wrote:\n%s", said)
	}

	// Nothing compiled, so no scratch tree was made for a container to compile in, and the entry's own
	// pair is what the bundle directory now holds, byte for byte.
	if aFileIsThere(paths.scratch) {
		t.Errorf("the reused entry left a scratch tree %s behind: a plan that compiles nothing mounts nothing", paths.scratch)
	}

	for _, name := range []string{"ffmpeg.gz", "ffprobe.gz"} {
		published, err := os.ReadFile(filepath.Join(paths.bundle, name))
		if err != nil {
			t.Fatalf("reading the published %s: %v\n%s", name, err, said)
		}

		if !bytes.Equal(published, cached[name]) {
			t.Errorf("the published %s is not the bytes the cache entry held: the pair was produced again", name)
		}
	}

	notice, err := os.ReadFile(filepath.Join(paths.bundle, "FFMPEG.txt"))
	if err != nil {
		t.Fatalf("the bundle directory holds no %s: %v\n%s", "FFMPEG.txt", err, said)
	}

	if string(notice) != aCacheNoticeInThisBuildsFormat(proved) {
		t.Errorf("the published notice is not the text the reused entry stored:\n%s", notice)
	}
}

// The entry that was read is settled as it is read: an old-format notice is migrated on the way,
// and the record beneath the licence head moves to the name this build writes, because the next
// run looks in this entry and finds it there.
func TestAReusedEntrySettlesItsNoticeToTheNameThisBuildWrites(t *testing.T) {
	repo := t.TempDir()

	const proved = "proved by the run that compiled this pair, at the name that build wrote"

	aWarmCacheEntryFromBeforeTheNoticeRename(t, repo, "freebsd-amd64", aCacheNoticeCarryingTheLicenceText(proved))

	paths := ffmpegPathsFor(repo, bundle.ReadManifest(), "freebsd-amd64")

	tl, out := aBuildCompilingInAContainer(t, repo, "freebsd-amd64", func(t *testing.T, dir string, name string) {
		anELFProgramWrittenTo(t, dir, name, theMeasuredFreeBSDPair)
	})

	if _, err := tl.runFFmpeg(options{target: "freebsd-amd64"}, out); err != nil {
		t.Fatalf("the build refused the target: %v\n%s", err, out.String())
	}

	body, err := os.ReadFile(filepath.Join(paths.cached, "FFMPEG.txt"))
	if err != nil {
		t.Fatalf("the cache entry this run reused holds no %s beside its pair: %v\n%s", "FFMPEG.txt", err, out.String())
	}

	if string(body) != proved {
		t.Errorf("the settled notice is not the migrated record %q; it opens with %q", proved, howItOpens(string(body)))
	}

	if aFileIsThere(filepath.Join(paths.cached, "LICENCE.md")) {
		t.Errorf("the cache entry still holds %s next to the settled notice: the entry a later run reads holds one notice, under the name this build writes", "LICENCE.md")
	}
}

// An entry already holding the notice under this build's own name, in the shape this build
// composes, is reused as it stands: the run composes nothing of its own about a pair it did not
// compile, and the entry holds the same bytes afterwards.
func TestAReusedEntryHoldingTheNoticeUnderThisBuildsNameBeholdsTheSame(t *testing.T) {
	repo := t.TempDir()

	const proved = "proved by the run that compiled this pair, at the name this build writes"

	aCacheEntryFor(t, repo, "freebsd-amd64", aCacheNoticeInThisBuildsFormat(proved))

	paths := ffmpegPathsFor(repo, bundle.ReadManifest(), "freebsd-amd64")

	tl, out := aBuildCompilingInAContainer(t, repo, "freebsd-amd64", func(t *testing.T, dir string, name string) {
		anELFProgramWrittenTo(t, dir, name, theMeasuredFreeBSDPair)
	})

	if _, err := tl.runFFmpeg(options{target: "freebsd-amd64"}, out); err != nil {
		t.Fatalf("the build refused the target: %v\n%s", err, out.String())
	}

	said := out.String()

	if !strings.Contains(said, "reusing the ffmpeg compiled for freebsd-amd64") {
		t.Errorf("the build did not reuse the cache entry that names its proof under this build's name:\n%s", said)
	}

	if aFileIsThere(paths.scratch) {
		t.Errorf("the reused entry left a scratch tree %s behind: a plan that compiles nothing mounts nothing", paths.scratch)
	}

	body, err := os.ReadFile(filepath.Join(paths.cached, "FFMPEG.txt"))
	if err != nil {
		t.Fatalf("the cache entry this run reused holds no %s beside its pair: %v\n%s", "FFMPEG.txt", err, said)
	}

	if string(body) != aCacheNoticeInThisBuildsFormat(proved) {
		t.Errorf("the notice in the reused entry changed: this run composes nothing of its own about a pair it did not compile:\n%s", body)
	}
}

// A pair with no notice under either name is still the pair that names no proof: the gate that
// accepts the older name does not make an entry reusable on the strength of its binaries alone. The
// entry is read and judged before the run reaches it, because the compile that run plans leaves its
// own proof in that entry on the way out.
func TestAReusedEntryWithNoNoticeUnderEitherNameIsStillRefused(t *testing.T) {
	repo := t.TempDir()

	aCacheEntryFor(t, repo, "freebsd-amd64", "")

	paths := ffmpegPathsFor(repo, bundle.ReadManifest(), "freebsd-amd64")

	_, err := theLicenceInTheCache(paths, "freebsd-amd64")
	if err == nil {
		t.Fatal("a run read a cache entry that stores no proof of its pair and said nothing")
	}

	if !strings.Contains(err.Error(), "no licence") {
		t.Errorf("the refusal %q does not say the entry stores no licence text", err.Error())
	}

	tl, out := aBuildCompilingInAContainer(t, repo, "freebsd-amd64", func(t *testing.T, dir string, name string) {
		anELFProgramWrittenTo(t, dir, name, theMeasuredFreeBSDPair)
	})

	if _, err := tl.runFFmpeg(options{target: "freebsd-amd64"}, out); err != nil {
		t.Fatalf("the build refused the target: %v\n%s", err, out.String())
	}

	said := out.String()

	if !strings.Contains(said, "no proof") {
		t.Errorf("the build reused or said nothing about a cache entry holding its pair and no notice:\n%s", said)
	}

	if strings.Contains(said, "reusing") {
		t.Errorf("the build reused a cache entry that names no proof of the pair it holds:\n%s", said)
	}
}

// The host route reaches the same entry through the same read, because the cache key is the record
// and the target: the pair this machine's own run published, and the notice beside it, are looked
// for under one name by whichever route the run came back by, and an old-format notice is migrated
// on the way here as it is on the container route.
func TestAHostRunReusingItsOwnEntrySettlesThatEntryToo(t *testing.T) {
	repo := t.TempDir()

	const proved = "proved by this machine's own run, at the name an earlier build wrote"

	aWarmCacheEntryFromBeforeTheNoticeRename(t, repo, "linux-amd64", aCacheNoticeCarryingTheLicenceText(proved))

	manifest := bundle.ReadManifest()

	paths := ffmpegPathsFor(repo, manifest, "linux-amd64")

	plan := ffmpegPlan{Target: "linux-amd64", Host: true, Reuses: true, Paths: paths}

	out := &bytes.Buffer{}

	tl := &tool{
		repo:   repo,
		errout: io.Discard,
	}

	if _, err := tl.runFFmpegOnHost(plan, manifest, "linux-amd64", out); err != nil {
		t.Fatalf("the host run refused its own cached ffmpeg: %v\n%s", err, out.String())
	}

	said := out.String()

	body, err := os.ReadFile(filepath.Join(paths.cached, "FFMPEG.txt"))
	if err != nil {
		t.Fatalf("the entry this host run reused holds no %s beside its pair: %v\n%s", "FFMPEG.txt", err, said)
	}

	if string(body) != proved {
		t.Errorf("the settled notice is not the migrated record %q; it opens with %q", proved, howItOpens(string(body)))
	}

	if aFileIsThere(filepath.Join(paths.cached, "LICENCE.md")) {
		t.Errorf("the entry still holds %s next to the settled notice: the entry a later run reads holds one notice, under the name this build writes", "LICENCE.md")
	}

	published, err := os.ReadFile(filepath.Join(paths.bundle, "FFMPEG.txt"))
	if err != nil {
		t.Fatalf("the bundle directory holds no %s: %v\n%s", "FFMPEG.txt", err, said)
	}

	if string(published) != proved {
		t.Errorf("the published notice is not the migrated record %q; it opens with %q", proved, howItOpens(string(published)))
	}
}

// A run that compiles a pair is the run that saw it compiled, so it leaves its own proof in the
// cache entry it filled: the notice beside the pair it gzipped there, the same words the bundle
// directory and the archive then carry. An entry holding two programs and nothing else says to the
// next run nothing about how its binaries were proved.
func TestACompiledPairIsCachedWithTheNoticeThatReleaseCarries(t *testing.T) {
	manifest := bundle.ReadManifest()

	// Both cases are container compiles whose pair is proved by reading it, because that is the
	// proof this build can make for a pair it cannot start: the compiled programs are fixtures, and
	// a fixture fails a check that tries to run it.
	for _, c := range []struct {
		target string
		wrote  func(t *testing.T, dir string, name string)
	}{
		{
			target: "freebsd-amd64",
			wrote: func(t *testing.T, dir string, name string) {
				anELFProgramWrittenTo(t, dir, name, theMeasuredFreeBSDPair)
			},
		},
		{
			target: "macos-arm64",
			wrote: func(t *testing.T, dir string, name string) {
				aMachOProgramWrittenTo(t, dir, name, theProgramALinkerProduced(theArm64CPU))
			},
		},
	} {
		repo := t.TempDir()

		tl, out := aBuildCompilingInAContainer(t, repo, c.target, c.wrote)

		if _, err := tl.runFFmpeg(options{target: c.target}, out); err != nil {
			t.Fatalf("%s: the build refused the pair it compiled: %v\n%s", c.target, err, out.String())
		}

		said := out.String()

		if !strings.Contains(said, "read") {
			t.Fatalf("%s: the run did not reach the read that proves the pair it compiled:\n%s", c.target, said)
		}

		paths := ffmpegPathsFor(repo, manifest, c.target)

		// The cache entry the manifest's record names, as it stands after the compile that filled it.
		cached := map[string][]byte{}
		carries := []string{}

		entries, err := os.ReadDir(paths.cached)
		if err != nil {
			t.Fatalf("%s: reading the cache entry the compile filled: %v", c.target, err)
		}

		for _, entry := range entries {
			body, err := os.ReadFile(filepath.Join(paths.cached, entry.Name()))
			if err != nil {
				t.Fatalf("%s: reading %s in the cache entry: %v", c.target, entry.Name(), err)
			}

			cached[entry.Name()] = body
			carries = append(carries, entry.Name())
		}

		for _, name := range []string{"ffmpeg.gz", "ffprobe.gz", "FFMPEG.txt"} {
			if _, there := cached[name]; !there {
				t.Errorf("%s: the cache entry its compile filled holds no %s, only %v", c.target, name, carries)
			}
		}

		// The gzipped pair is the pair the container produced, and the published pair is the cached one.
		for _, name := range []string{"ffmpeg", "ffprobe"} {
			produced, err := os.ReadFile(filepath.Join(paths.scratch, sourceDir(manifest), name+programSuffix(c.target)))
			if err != nil {
				t.Fatalf("%s: reading the %s the container compiled: %v", c.target, name, err)
			}

			cgz, err := os.ReadFile(paths.cachedProgram(name + ".gz"))
			if err != nil {
				t.Fatalf("%s: reading the cached %s: %v", c.target, name, err)
			}

			unzipped, err := readGzip(paths.cachedProgram(name + ".gz"))
			if err != nil {
				t.Fatalf("%s: reading the cached %s: %v", c.target, name, err)
			}

			if !bytes.Equal(unzipped, produced) {
				t.Errorf("%s: the cached %s is not the program the container compiled", c.target, name)
			}

			bgz, err := os.ReadFile(filepath.Join(paths.bundle, name+".gz"))
			if err != nil {
				t.Fatalf("%s: the bundle directory holds no %s.gz: %v", c.target, name, err)
			}

			if !bytes.Equal(bgz, cgz) {
				t.Errorf("%s: the published %s is not the bytes the compile cached", c.target, name)
			}
		}

		// The notice the compile wrote in the entry is the notice the release then carries: whoever
		// compiled the pair is whoever says what it is.
		inEntry := cached["FFMPEG.txt"]

		inBundle, err := os.ReadFile(filepath.Join(paths.bundle, "FFMPEG.txt"))
		if err != nil {
			t.Fatalf("%s: the bundle directory holds no notice for the pair this run compiled: %v", c.target, err)
		}

		if !bytes.Equal(inEntry, inBundle) {
			t.Errorf("%s: the notice the release carries is not the notice the compile left in the cache entry it filled:\nentry: %s\nbundle: %s", c.target, inEntry, inBundle)
		}

		written := ffmpegLicence(manifest, c.target)

		if string(inEntry) != written {
			t.Errorf("%s: the notice the compile left in its own cache entry is not the words this run composed for the pair it compiled:\n%s", c.target, inEntry)
		}
	}
}

// aWarmCacheEntryFromBeforeTheNoticeRename seeds the warm cache entries this machine holds today: the
// pair, and beside it the notice under the name a build wrote before this one named it.
func aWarmCacheEntryFromBeforeTheNoticeRename(t *testing.T, repo string, target string, licence string) {
	t.Helper()

	aCacheEntryFor(t, repo, target, licence)

	paths := ffmpegPathsFor(repo, bundle.ReadManifest(), target)

	old := filepath.Join(paths.cached, "LICENCE.md")

	if err := os.Rename(filepath.Join(paths.cached, ffmpegLicenceName), old); err != nil {
		t.Fatalf("moving the fixture notice to the name an earlier build wrote: %v", err)
	}
}

// aCacheEntryFor seeds the cache entry one target's recipe keys: the gzipped pair, and the licence
// text the run that compiled them wrote beside those binaries. An empty licence leaves the entry
// holding the pair with nothing that says how those binaries were proved.
func aCacheEntryFor(t *testing.T, repo string, target string, licence string) {
	t.Helper()

	manifest := bundle.ReadManifest()

	paths := ffmpegPathsFor(repo, manifest, target)

	if err := os.MkdirAll(paths.cached, 0o755); err != nil {
		t.Fatalf("making the cache entry for %s: %v", target, err)
	}

	fixture := thePairThisBuildCompilesForLinux
	if manifest.Targets[target].Sysroot != (bundle.Sysroot{}) {
		fixture = theMeasuredFreeBSDPair
	}

	raw := theELFProgramBytes(fixture)

	for _, name := range []string{"ffmpeg", "ffprobe"} {
		gzipped := &bytes.Buffer{}

		writer := gzip.NewWriter(gzipped)
		if _, err := writer.Write(raw); err != nil {
			t.Fatalf("gzipping the cached %s: %v", name, err)
		}
		if err := writer.Close(); err != nil {
			t.Fatalf("closing the gzip of the cached %s: %v", name, err)
		}

		if err := os.WriteFile(paths.cachedProgram(name+".gz"), gzipped.Bytes(), 0o644); err != nil {
			t.Fatalf("writing the cached %s: %v", name, err)
		}
	}

	if licence != "" {
		if err := os.WriteFile(filepath.Join(paths.cached, ffmpegLicenceName), []byte(licence), 0o644); err != nil {
			t.Fatalf("writing the licence beside the cached pair: %v", err)
		}
	}
}

// aCacheNoticeCarryingTheLicenceText is the notice shape a build of an
// earlier feature left in the cache entry it filled: the licence text the
// archive carried at the head, and the run's own words beneath. A test seeds
// it where an entry must be recognized as the old format and migrated on
// reuse, and keeps the words beneath its own, so the test can say whether
// the migration stripped the head and left the record whole.
func aCacheNoticeCarryingTheLicenceText(beneath string) string {
	return string(theLicenceTextTheArchiveCarries) + beneath
}

// aCacheNoticeInThisBuildsFormat is the notice shape a run of this build
// leaves in the cache entry it fills: the provenance record from its first
// line, and the licence text nowhere — the licence text travels in
// LICENSES.txt, which the archive carries beside the notice. A test seeds it
// where an entry must be reusable as it stands.
func aCacheNoticeInThisBuildsFormat(beneath string) string {
	return "# The ffmpeg this server carries\n\n" + beneath
}

// howItOpens is a notice as a test names its shape: the notice's first
// sixty bytes, enough to say which shape the notice is of without carrying
// the whole text — licence text included — into the test's own words.
func howItOpens(text string) string {
	if len(text) > 60 {
		return text[:60]
	}

	return text
}

// The source is fetched once and kept: a release tarball already there
// does not have to be downloaded again.
func TestTheBuildFetchesTheSourceOnlyWhenItDoesNotHaveIt(t *testing.T) {
	plan, err := planFFmpeg(options{target: "linux-arm64"}, "/repo", bundle.ReadManifest(), anUncompiledTree(), theReleaseHost)
	if err != nil {
		t.Fatalf("the build refused linux-arm64: %v", err)
	}

	if plan.Source.Path == "" {
		t.Fatal("the build does not know where the ffmpeg source is kept")
	}

	if !plan.Source.Fetch {
		t.Error("a tree with no cached source does not plan to fetch one")
	}

	plan, err = planFFmpeg(
		options{target: "linux-arm64"},
		"/repo",
		bundle.ReadManifest(),
		ffmpegState{program: podmanProgram, sourceIsCached: true, bundleIsCached: true},
		theReleaseHost,
	)
	if err != nil {
		t.Fatalf("the build refused linux-arm64: %v", err)
	}

	if plan.Source.Fetch {
		t.Error("the build plans to fetch a source it already has")
	}
}

// The ffmpeg check reaches the compiled ffmpeg through the container it
// was built in, and the container has to be named before the program:
// otherwise podman reads the program as the image to run.
func TestTheFFMPEGCheckNamesTheContainerItRunsTheCompiledFfmpegIn(t *testing.T) {
	argv := containerRun(
		theContainerProgram{name: podmanProgram},
		"rdio-ffmpeg:linux-arm64-0123456789ab",
		"/repo/.build/ffmpeg/scratch/linux-arm64",
		[]string{"qemu-aarch64", "/work/ffmpeg-9.0.2/ffmpeg", "-i", "-"},
	)

	if argv[0] != "podman" || argv[1] != "run" {
		t.Fatalf("the check does not run the compiled ffmpeg in a container: %v", argv)
	}

	for i, arg := range argv {
		if arg != "qemu-aarch64" {
			continue
		}

		if argv[i-1] != "rdio-ffmpeg:linux-arm64-0123456789ab" {
			t.Errorf("the container is not named before the program it runs: %v", argv)
		}

		break
	}

	if !carries(argv, "/repo/.build/ffmpeg/scratch/linux-arm64:/work") {
		t.Error("the check does not mount the directory the compiled ffmpeg was built in")
	}
}

// A release archive has to say what ffmpeg is inside it, under what
// licence, and compiled from what, all written from the manifest itself.
func TestTheBuildSaysWhatTheFfmpegItCompiledIsAndUnderWhatLicence(t *testing.T) {
	manifest := bundle.ReadManifest()

	licence := ffmpegLicence(manifest, "linux-arm64")

	for _, want := range []string{
		"Lesser General Public License",
		manifest.FFmpeg,
		manifest.Source.URL,
		manifest.Source.SHA256,
		"--enable-filter=loudnorm",
		"go run ./cmd/build ffmpeg linux-arm64",
	} {
		if !strings.Contains(licence, want) {
			t.Errorf("the licence text does not name %s", want)
		}
	}

	// The licence posture is a promise this feature makes, and the licence text is only true while the
	// recipe keeps it.
	for _, flag := range manifest.Recipe {
		if strings.HasPrefix(flag, "--enable-gpl") || strings.HasPrefix(flag, "--enable-nonfree") {
			t.Errorf("the recipe carries %s, which is not the LGPL-only posture the licence text states", flag)
		}
	}

	if !strings.Contains(licence, "without --enable-gpl") {
		t.Error("the licence text does not say what was left out")
	}

	// The targets this build proves by reading and not by running are the ones whose archive is the only place
	// a reader learns it: the step result says the pair was compiled and not run, and the text inside the
	// archive has to say the same about the pair it carries. The claim is made of the proof the record names,
	// so a target whose proof was a run of its own binaries in a container never carries it.
	for _, one := range releaseTargets {
		target := one.targetWord()
		record, pinned := manifest.Targets[target]

		if !pinned {
			continue
		}

		text := ffmpegLicence(manifest, target)
		provenByReading := len(record.Conformance.Reads) > 0
		saysItWasNotRun := strings.Contains(text, "compiled and not run")

		if provenByReading && !saysItWasNotRun {
			t.Errorf("%s is proven by reading, and its licence text does not say its pair was compiled and not run:\n%s", target, text)
		}

		if saysItWasNotRun && !provenByReading {
			t.Errorf("%s is proven by running its own binaries in a container, and its licence text says its pair was compiled and not run:\n%s", target, text)
		}

		// The archive is the only place a reader of a release finds out what compiled the pair inside it, and
		// the record now pins that toolchain at a digest. The text names the reference the build handed the
		// container program: the name the record writes, at the digest it pins, and the file the image was
		// built from.
		if !strings.Contains(text, record.Container+"@"+record.ContainerDigest) {
			t.Errorf("%s's licence text does not name the container it was compiled in at the digest its record pins, %s@%s:\n%s",
				target, record.Container, record.ContainerDigest, text)
		}

		containerfile := record.Containerfile
		if containerfile == "" {
			containerfile = "Containerfile.ffmpeg"
		}

		if !strings.Contains(text, containerfile) {
			t.Errorf("%s's licence text does not name the %s its toolchain image was built from:\n%s", target, containerfile, text)
		}

		// A pair linked against another operating system's headers, libraries and startup files has to say which
		// tree those came from, and the record names it: the FreeBSD project's toolchain image at its digest for
		// one target, the SDK version with the digest its preparation recorded for the two macOS targets.
		if record.SysrootImage != "" && !strings.Contains(text, record.SysrootImage+"@"+record.SysrootDigest) {
			t.Errorf("%s's licence text does not name the image its sysroot was copied out of at its digest, %s@%s:\n%s",
				target, record.SysrootImage, record.SysrootDigest, text)
		}

		if record.Sysroot != (bundle.Sysroot{}) {
			for _, want := range []string{record.Sysroot.SDK, record.Sysroot.SHA256, record.Sysroot.Generator} {
				if !strings.Contains(text, want) {
					t.Errorf("%s's licence text does not name %s about the SDK tree it was cross-compiled against:\n%s", target, want, text)
				}
			}
		}

		// How the pair was proven is what its record describes, and the text says the same thing the build does:
		// started in the container that compiled it, started under the runner the record names, started under a
		// runner in the separate container the record names at its digest, or never started, with what was read
		// out of it named in the order the record names it.
		if provenByReading {
			at := 0

			for _, read := range record.Conformance.Reads {
				found := strings.Index(text[at:], read)

				if found < 0 {
					t.Errorf("%s's licence text does not name the %s it reads out of the pair in the order its record names them:\n%s",
						target, read, text)
					break
				}

				at += found + len(read)
			}

			if !strings.Contains(text, "No run recorded") {
				t.Errorf("%s's pair is never started, and its licence text does not say no run recorded what it registers:\n%s", target, text)
			}
		} else {
			if strings.Contains(text, "No run recorded") {
				t.Errorf("%s's pair is started by this build, and its licence text says no run recorded what it registers:\n%s", target, text)
			}

			if len(record.Conformance.Run) == 0 && record.Conformance.Container == "" && !strings.Contains(text, "the container that compiled them") {
				t.Errorf("%s's pair is started in the container that compiled it, and its licence text does not say so:\n%s", target, text)
			}

			for _, runner := range record.Conformance.Run {
				if !strings.Contains(text, runner) {
					t.Errorf("%s's pair is started under %s, and its licence text does not name it:\n%s", target, runner, text)
				}
			}

			if record.Conformance.Container != "" {
				pinned := record.Conformance.Container + "@" + record.Conformance.Digest

				if !strings.Contains(text, pinned) {
					t.Errorf("%s's pair is proved in %s, and its licence text does not name that container at its digest:\n%s", target, pinned, text)
				}
			}
		}

		// The codecs the notice names are the ones the recipe selects, because a reused compile starts the pair
		// nothing and so cannot report what a program registered: the recipe is the one place the codecs a
		// release promises are written down.
		for _, flag := range manifest.Recipe {
			codec := strings.TrimPrefix(flag, "--enable-decoder=")

			if codec == flag {
				codec = strings.TrimPrefix(flag, "--enable-encoder=")
			}

			if codec == flag {
				continue
			}

			if !strings.Contains(text, codec) {
				t.Errorf("%s's licence text does not name the codec %s its recipe selects:\n%s", target, codec, text)
			}
		}
	}

	// Two mutations show the new sentences are composed from the record and not typed out for the targets this
	// release happens to ship today: a runner the record changes is a runner the text follows, and a read the
	// record drops is a read the text stops promising.
	changed := bundle.ReadManifest()
	record := changed.Targets["linux-amd64"]
	record.Conformance.Run = []string{"qemu-x86_64"}
	changed.Targets["linux-amd64"] = record

	if text := ffmpegLicence(changed, "linux-amd64"); !strings.Contains(text, "qemu-x86_64") {
		t.Error("the licence text for linux-amd64 does not follow the runner its record names, so it is written for today's records and not from them")
	}

	changed = bundle.ReadManifest()
	record = changed.Targets["freebsd-amd64"]
	record.Conformance.Reads = []string{"elf64", "exec", "x86_64", "static", "comment"}
	changed.Targets["freebsd-amd64"] = record

	if text := ffmpegLicence(changed, "freebsd-amd64"); strings.Contains(text, "osabi_freebsd") {
		t.Error("the licence text names osabi_freebsd for a record that stopped naming it as something the build reads")
	}

	// And the codecs: the notice names what the recipe selects, so a recipe that stops
	// selecting a codec stops the notice promising it. The recipe names a codec in more
	// than one switch — a decoder, an encoder, a demuxer — so the mutation takes them all.
	changed.Recipe = aRecipeWithoutCodecsNamed(changed.Recipe, "aac")

	if text := ffmpegLicence(changed, "freebsd-amd64"); strings.Contains(text, "aac") {
		t.Error("the licence text promises a codec to a recipe that stopped enabling every switch for it")
	}
}

// The notice every release carries is the record of how its pair was built,
// and nothing more: the licence text it once opened with travels in
// LICENSES.txt, which the same archive carries beside it. The notice opens
// with the provenance record, says where the licence text travels, and cites
// the GNU page as the canonical text.
func TestTheNoticeEveryReleaseCarriesOpensWithTheProvenanceRecord(t *testing.T) {
	// The notice opens the same way in both generators, whatever the pair's
	// provenance is: the provenance record comes first, and the licence text
	// no longer opens it — the licence text travels in LICENSES.txt, which
	// the same archive carries beside the notice.
	const theNoticeOpens = "# The ffmpeg this server carries"

	manifest := bundle.ReadManifest()

	// The supplied generator writes two shapes of notice — one for a run it
	// saw, one for a pair reused from a cache — and both carry the licence
	// the same way, so every target is checked under both.
	for target := range manifest.Targets {
		for _, text := range []string{
			ffmpegLicence(manifest, target),
			suppliedFFMpegLicence(manifest, target, aRunOfTheBinaries()),
			suppliedFFMpegLicence(manifest, target, theRunOfTheBinaries{}),
		} {
			if strings.HasPrefix(text, string(theLicenceTextTheArchiveCarries)) {
				t.Errorf("a notice for %s still opens with the licence text; the licence text travels in LICENSES.txt", target)

				continue
			}

			if !strings.HasPrefix(text, theNoticeOpens) {
				t.Errorf("the notice for %s does not open with the provenance record; it opens with %q", target, howItOpens(text))
			}

			// The posture paragraph says where the licence text travels: the
			// licences file the same archive carries, with the GNU page kept
			// as the canonical citation.
			if !strings.Contains(text, "The licence text travels in LICENSES.txt in the release archive") {
				t.Errorf("the notice for %s does not say where the licence text travels:\n%s", target, text)
			}

			if !strings.Contains(text, "https://www.gnu.org/licenses/old-licenses/lgpl-2.1.html") {
				t.Errorf("the notice for %s does not cite the GNU licence page:\n%s", target, text)
			}
		}
	}
}

// The licence text says the program is compiled for audio, and the
// switches that make that true are the recipe's. The text is composed
// from the recipe, so a recipe that drops a switch drops it from the
// notice too: the archive never promises a build it no longer produces.
func TestTheLicenceSaysTheFfmpegIsCompiledForAudioOnly(t *testing.T) {
	manifest := bundle.ReadManifest()

	licence := ffmpegLicence(manifest, "linux-arm64")

	for _, want := range []string{
		"compiled for audio",
		"no video codec, video decoder, or video encoder is compiled in",
		"no network protocol is compiled in",
	} {
		if !strings.Contains(licence, want) {
			t.Errorf("the licence text does not say %q:\n%s", want, licence)
		}
	}

	dropped := bundle.ReadManifest()
	dropped.Recipe = aRecipeWithout(dropped.Recipe, "--disable-network")

	if strings.Contains(ffmpegLicence(dropped, "linux-arm64"), "no network protocol is compiled in") {
		t.Error("the licence text promises a build with no network protocol to a recipe that dropped --disable-network")
	}

	dropped = bundle.ReadManifest()
	dropped.Recipe = aRecipeWithout(dropped.Recipe, "--disable-everything")

	if strings.Contains(ffmpegLicence(dropped, "linux-arm64"), "no video codec") {
		t.Error("the licence text promises a build with no video codec to a recipe that dropped --disable-everything")
	}
}

// aRecipeWithout is the recipe with one switch taken out, which shows a
// licence text promising a build its own recipe does not produce.
func aRecipeWithout(recipe []string, flag string) []string {
	kept := []string{}

	for _, one := range recipe {
		if one == flag {
			continue
		}

		kept = append(kept, one)
	}

	return kept
}

// aRecipeWithoutCodecsNamed is the recipe with every switch that names the codec taken
// out. One codec is selected by more than a decoder — a decoder, an encoder, and a
// demuxer all name it — and a notice that keeps any of them still promises the codec.
func aRecipeWithoutCodecsNamed(recipe []string, codec string) []string {
	kept := []string{}

	for _, one := range recipe {
		if name := one[strings.LastIndex(one, "=")+1:]; strings.HasPrefix(name, codec) {
			continue
		}

		kept = append(kept, one)
	}

	return kept
}

// A reused compile leaves the same tree a fresh one does, licence text
// included: what a release archive carries cannot depend on a warm cache.
func TestAReusedFfmpegIsPublishedTheWayAFreshOneIs(t *testing.T) {
	repo := t.TempDir()
	manifest := bundle.ReadManifest()

	paths := ffmpegPathsFor(repo, manifest, "linux-arm64")

	if err := os.MkdirAll(paths.cached, 0755); err != nil {
		t.Fatalf("the test cannot prepare the cache: %v", err)
	}

	for _, name := range []string{"ffmpeg.gz", "ffprobe.gz"} {
		if err := os.WriteFile(filepath.Join(paths.cached, name), []byte("compiled"), 0644); err != nil {
			t.Fatalf("the test cannot fill the cache: %v", err)
		}
	}

	if err := publishFFmpeg(paths, manifest, "linux-arm64", ffmpegLicence(manifest, "linux-arm64")); err != nil {
		t.Fatalf("the build refused to publish a compiled ffmpeg: %v", err)
	}

	for _, name := range []string{"ffmpeg.gz", "ffprobe.gz", "FFMPEG.txt"} {
		if !aFileIsThere(filepath.Join(paths.bundle, name)) {
			t.Errorf("%s is not in the bundle directory the server embeds", name)
		}
	}
}

// A republish of bytes that did not change leaves the entry standing, time
// and all: the currency check counts the bundle's contents, so a republish
// that rewrites identical bytes would make every server stale on every run.
// An entry whose bytes changed, or that is not there, is written.
func TestARepublishOfTheSameBytesLeavesTheEntryStanding(t *testing.T) {
	repo := t.TempDir()
	manifest := bundle.ReadManifest()

	paths := ffmpegPathsFor(repo, manifest, "linux-arm64")

	if err := os.MkdirAll(paths.cached, 0o755); err != nil {
		t.Fatalf("the test cannot prepare the cache: %v", err)
	}

	for _, name := range []string{"ffmpeg.gz", "ffprobe.gz"} {
		if err := os.WriteFile(filepath.Join(paths.cached, name), []byte("compiled"), 0o644); err != nil {
			t.Fatalf("the test cannot fill the cache: %v", err)
		}
	}

	const published = "the notice this run composes"

	if err := publishFFmpeg(paths, manifest, "linux-arm64", published); err != nil {
		t.Fatalf("the build refused to publish a compiled ffmpeg: %v", err)
	}

	// The times pinned to the past, so a rewrite is visible: an identical
	// republish has to leave every entry standing exactly as it is.
	stood := time.Now().Add(-time.Hour)

	for _, name := range []string{"ffmpeg.gz", "ffprobe.gz", "FFMPEG.txt"} {
		if err := os.Chtimes(filepath.Join(paths.bundle, name), stood, stood); err != nil {
			t.Fatalf("the test cannot set the time of %s: %v", name, err)
		}
	}

	if err := publishFFmpeg(paths, manifest, "linux-arm64", published); err != nil {
		t.Fatalf("the build refused to republish the same ffmpeg: %v", err)
	}

	for _, name := range []string{"ffmpeg.gz", "ffprobe.gz", "FFMPEG.txt"} {
		info, err := os.Stat(filepath.Join(paths.bundle, name))
		if err != nil {
			t.Fatalf("the republish took %s out of the bundle directory: %v", name, err)
		}

		if !info.ModTime().Equal(stood) {
			t.Errorf("%s moved on a republish of the same bytes: a run that changes no byte of the ffmpeg would make every server stale", name)
		}
	}

	// An entry whose bytes changed is written the way a fresh one is.
	if err := os.WriteFile(filepath.Join(paths.cached, "ffmpeg.gz"), []byte("recompiled"), 0o644); err != nil {
		t.Fatalf("the test cannot change the cache: %v", err)
	}

	if err := publishFFmpeg(paths, manifest, "linux-arm64", published); err != nil {
		t.Fatalf("the build refused to publish the changed ffmpeg: %v", err)
	}

	body, err := os.ReadFile(filepath.Join(paths.bundle, "ffmpeg.gz"))
	if err != nil {
		t.Fatalf("reading the entry the changed publish wrote: %v", err)
	}

	if string(body) != "recompiled" {
		t.Errorf("the bundle holds %q after a publish of changed bytes, want %q", body, "recompiled")
	}
}

// A bundle directory left standing by an earlier release holds the notice
// under the name that notice used to have. A publish replaces the notice
// and removes the file the replaced name left behind: the package that
// embeds this directory takes every file in it, and no phase of the build
// prunes it, so a leftover would ride inside every server built after it.
func TestAPublishLeavesTheBundleDirectoryHoldingOnlyWhatItWrites(t *testing.T) {
	repo := t.TempDir()
	manifest := bundle.ReadManifest()

	paths := ffmpegPathsFor(repo, manifest, "linux-arm64")

	if err := os.MkdirAll(paths.cached, 0o755); err != nil {
		t.Fatalf("making the cache entry for linux-arm64: %v", err)
	}

	for _, name := range []string{"ffmpeg.gz", "ffprobe.gz"} {
		if err := os.WriteFile(filepath.Join(paths.cached, name), []byte("compiled"), 0o644); err != nil {
			t.Fatalf("filling the cache entry with %s: %v", name, err)
		}
	}

	// The directory a clone carries, with the notice an earlier release wrote.
	if err := os.MkdirAll(paths.bundle, 0o755); err != nil {
		t.Fatalf("making the bundle directory for linux-arm64: %v", err)
	}

	if err := os.WriteFile(filepath.Join(paths.bundle, ".gitkeep"), nil, 0o644); err != nil {
		t.Fatalf("writing the placeholder that keeps a plain go build compiling: %v", err)
	}

	const left = "the notice an earlier release wrote, at the name it used then"

	if err := os.WriteFile(filepath.Join(paths.bundle, "LICENCE.md"), []byte(left), 0o644); err != nil {
		t.Fatalf("writing the notice the earlier release left: %v", err)
	}

	const published = "the notice this run composes"

	if err := publishFFmpeg(paths, manifest, "linux-arm64", published); err != nil {
		t.Fatalf("the build refused to publish a compiled ffmpeg: %v", err)
	}

	// The directory as it stands, read from disk rather than from what the
	// publish reports having written. A directory listing comes sorted by name.
	names := []string{}

	entries, err := os.ReadDir(paths.bundle)
	if err != nil {
		t.Fatalf("reading the bundle directory: %v", err)
	}

	for _, entry := range entries {
		names = append(names, entry.Name())
	}

	want := []string{".gitkeep", "FFMPEG.txt", "ffmpeg.gz", "ffprobe.gz"}

	if strings.Join(names, " ") != strings.Join(want, " ") {
		t.Errorf("the bundle directory holds %v after a publish, want %v: a notice left at the name an older release used is embedded in every server built afterwards", names, want)
	}

	body, err := os.ReadFile(filepath.Join(paths.bundle, "FFMPEG.txt"))
	if err != nil {
		t.Fatalf("reading the notice the publish wrote: %v", err)
	}

	if string(body) != published {
		t.Errorf("the notice the publish wrote is not the text it was given:\n%s", body)
	}
}

func hasArg(args []string, want string) bool {
	for _, arg := range args {
		if arg == want {
			return true
		}
	}

	return false
}

// carries reports whether a command line names something anywhere in it,
// how a build argument is checked: the container rides inside --build-arg.
func carries(args []string, want string) bool {
	for _, arg := range args {
		if strings.Contains(arg, want) {
			return true
		}
	}

	return false
}

// aDropOfSuppliedBinaries drops the binaries a maintainer builds for one
// target and returns the repository's manifest. Nothing is recorded about
// them: the run that adopts them is the run that proves them.
func aDropOfSuppliedBinaries(t *testing.T, repo string, target string) bundle.Manifest {
	t.Helper()

	body := aSuppliedProgramBytes(target)

	return aDropOfSuppliedBinariesWith(t, repo, target, body, append(append([]byte{}, body...), byte(len(target))))
}

// aDropOfSuppliedBinariesWith drops binaries whose programs are the bytes a test asks for. The plan reads which
// machine code they hold, so a test that wants the plan to reach the run hands it the target's own shape.
func aDropOfSuppliedBinariesWith(t *testing.T, repo string, target string, ffmpegBytes []byte, ffprobeBytes []byte) bundle.Manifest {
	t.Helper()

	dir := filepath.Join(repo, "internal", "infrastructure", "ffmpeg", "bundle", target)

	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatalf("making the bundle directory: %v", err)
	}

	// The directory a clone carries: the placeholder that makes the embed compile, and nothing else.
	if err := os.WriteFile(filepath.Join(dir, ".gitkeep"), nil, 0644); err != nil {
		t.Fatalf("writing the placeholder: %v", err)
	}

	for name, body := range map[string][]byte{"ffmpeg": ffmpegBytes, "ffprobe": ffprobeBytes} {
		if err := os.WriteFile(filepath.Join(dir, name+programSuffix(target)), body, 0755); err != nil {
			t.Fatalf("dropping the supplied %s: %v", name, err)
		}
	}

	return bundle.ReadManifest()
}

// A drop is read by the same rule that reads a compiled pair, and an Apple
// Silicon Mac runs arm64 and x86-64 alike, so only the header says the
// Intel archive carries Intel code. The refusal names the architecture.
func TestTheBuildRefusesSuppliedBinariesOfTheOtherArchitecture(t *testing.T) {
	repo := t.TempDir()

	intel := machOBytes(aSystemProgram(theX8664CPU))

	manifest := aDropOfSuppliedBinariesWith(t, repo, "macos-arm64", intel, intel)

	_, err := planFFmpeg(options{target: "macos-arm64"}, repo, manifest, aNativeTree("macos-arm64"), aMachineForTarget("macos-arm64"))
	if err == nil {
		t.Fatal("the build adopted x86-64 binaries for macos-arm64, which runs arm64")
	}

	if !strings.Contains(err.Error(), "arm64") || !strings.Contains(err.Error(), "x86-64") {
		t.Errorf("the failure %q does not name both architectures", err.Error())
	}
}

// A pair dropped into a target's bundle directory is adopted by the
// targets this build adopts on: the two macOS targets on a Mac. On the
// release host a macOS target compiles in a container, its drop is not
// read, and every server built there embeds it beside the gzipped pair.
func TestADroppedPairIsAdoptedOnlyForAMacOSTargetOnAMacHost(t *testing.T) {
	for _, target := range []string{"macos-amd64", "macos-arm64"} {
		repo := t.TempDir()

		manifest := aDropOfSuppliedBinaries(t, repo, target)

		onTheBuildHost, err := planFFmpeg(options{target: target}, repo, manifest, aTreeReadyFor(t, manifest, target), theReleaseHost)
		if err != nil {
			t.Fatalf("%s: the build refused the macOS target its record says it compiles: %v", target, err)
		}

		if onTheBuildHost.Adopts {
			t.Errorf("%s: the machine that produces the releases adopted binaries it did not compile, when its own record names the container that compiles them", target)
		}

		if _, ok := stepNamed(onTheBuildHost, "make"); !ok {
			t.Errorf("%s: the build compiled no pair on the machine that compiles it: %d steps", target, len(onTheBuildHost.Steps))
		}

		onItsOwnHost, err := planFFmpeg(options{target: target}, repo, manifest, aNativeTree(target), aMachineForTarget(target))
		if err != nil {
			t.Fatalf("%s: the build refused the binaries dropped for it on the host that is the target: %v", target, err)
		}

		if !onItsOwnHost.Adopts {
			t.Errorf("%s: the host standing on the target adopted nothing, and the binaries are sitting in the directory it embeds", target)
		}
	}
}

// Binaries already in the cache are not adopted again: the cache is keyed
// by the manifest's record and the target, so a warm entry is what this
// machine's own run produced.
func TestSuppliedBinariesAlreadyInCacheAreNotAdoptedAgain(t *testing.T) {
	repo := t.TempDir()

	manifest := aDropOfSuppliedBinaries(t, repo, "macos-arm64")

	paths := ffmpegPathsFor(repo, manifest, "macos-arm64")

	if err := adoptSuppliedFFmpeg(paths, "macos-arm64", suppliedFFMpegLicence(manifest, "macos-arm64", aRunOfTheBinaries())); err != nil {
		t.Fatalf("adopting the binaries: %v", err)
	}

	state := aNativeTree("macos-arm64")
	state.bundleIsCached = true

	plan, err := planFFmpeg(options{target: "macos-arm64"}, repo, manifest, state, aMachineForTarget("macos-arm64"))
	if err != nil {
		t.Fatalf("the build refused cached supplied binaries: %v", err)
	}

	if len(plan.Steps) != 0 {
		t.Errorf("cached supplied binaries are adopted again: %d steps", len(plan.Steps))
	}

	if plan.Native {
		t.Error("the build compiles binaries its own cache already holds")
	}

	if plan.Adopts {
		t.Error("the plan adopts binaries the cache already holds, so the run looks for a drop it does not need")
	}

	if plan.Says == "" {
		t.Error("the build says nothing about reusing supplied binaries")
	}
}

// The drop is consumed: the binaries move out of the directory a server
// embeds, leaving the gzipped ones and their licence. Raw binaries left
// there are embedded as well, ten megabytes per built server.
func TestSuppliedBinariesAreAdoptedIntoTheDirectoryTheServerEmbeds(t *testing.T) {
	repo := t.TempDir()

	manifest := aDropOfSuppliedBinaries(t, repo, "macos-arm64")

	paths := ffmpegPathsFor(repo, manifest, "macos-arm64")

	licence := suppliedFFMpegLicence(manifest, "macos-arm64", aRunOfTheBinaries())

	digests := map[string]string{}

	for _, name := range []string{"ffmpeg", "ffprobe"} {
		body, err := os.ReadFile(suppliedDropFor(paths, "macos-arm64")[name])
		if err != nil {
			t.Fatalf("reading the dropped %s: %v", name, err)
		}

		digests[name] = sha256Of(body)
	}

	if err := adoptSuppliedFFmpeg(paths, "macos-arm64", licence); err != nil {
		t.Fatalf("adopting the binaries: %v", err)
	}

	if err := publishFFmpeg(paths, manifest, "macos-arm64", licence); err != nil {
		t.Fatalf("publishing the binaries: %v", err)
	}

	names := []string{}

	entries, err := os.ReadDir(paths.bundle)
	if err != nil {
		t.Fatalf("reading the bundle directory: %v", err)
	}

	for _, entry := range entries {
		names = append(names, entry.Name())

		if entry.Name() == "ffmpeg" || entry.Name() == "ffprobe" {
			t.Errorf("%s is left in the directory the server embeds: //go:embed all: embeds every file in it", entry.Name())
		}
	}

	for _, want := range []string{".gitkeep", "ffmpeg.gz", "ffprobe.gz", "FFMPEG.txt"} {
		if !theNamesCarry(names, want) {
			t.Errorf("the bundle directory does not carry %s: %v", want, names)
		}
	}

	// The licence text travels with the cache entry: a run reusing the entry publishes the words the run
	// that compiled the binaries wrote, and not words it composes about a compile it did not take part in.
	if !aFileIsThere(filepath.Join(paths.cached, "FFMPEG.txt")) {
		t.Errorf("the cache entry %s carries no licence text, so a reusing run has nothing to put in the archive", paths.cached)
	}

	// The binaries the server writes out of its own binary are the binaries
	// that were dropped: gzip is lossless, and the ad-hoc code signature is a
	// hash over those exact bytes.
	for _, program := range []struct {
		name   string
		digest string
	}{
		{"ffmpeg", digests["ffmpeg"]},
		{"ffprobe", digests["ffprobe"]},
	} {
		for _, dir := range []string{paths.cached, paths.bundle} {
			body, err := readGzip(filepath.Join(dir, program.name+".gz"))
			if err != nil {
				t.Fatalf("reading %s in %s: %v", program.name+".gz", dir, err)
			}

			if sha256Of(body) != program.digest {
				t.Errorf("%s in %s is %s, and the binaries dropped were %s", program.name, dir, sha256Of(body), program.digest)
			}
		}
	}
}

// aRunOfTheBinaries is the run of a working build: the target host, the
// codecs the audio-only recipe registers, and the server's own recordings.
func aRunOfTheBinaries() theRunOfTheBinaries {
	return theRunOfTheBinaries{
		Host:        "darwin-arm64",
		Version:     "ffmpeg version 9.0.2 Copyright (c) 2000-2025 the FFmpeg developers",
		Codecs:      codecRegistry{Audio: theAudioCodecNames},
		Conversions: 6,
		Productions: []production{
			{Input: "wav", Mode: "plain", Bytes: 7675, Duration: "2.128000"},
			{Input: "wav", Mode: "norm", Bytes: 12251, Duration: "3.010667"},
			{Input: "wav", Mode: "loudnorm", Bytes: 12131, Duration: "3.010667"},
			{Input: "mp3", Mode: "plain", Bytes: 7756, Duration: "2.128000"},
			{Input: "mp3", Mode: "norm", Bytes: 12251, Duration: "3.010667"},
			{Input: "mp3", Mode: "loudnorm", Bytes: 12131, Duration: "3.010667"},
		},
	}
}

// The licence a supplied archive carries names the host that compiled the
// binaries, the source and recipe, the command that built them, and the
// codecs the run recorded. It names no program digest: the build checks
// nothing beyond that they run and which machine code they hold.
func TestTheBuildSaysWhatSuppliedBinariesAreAndUnderWhatLicence(t *testing.T) {
	manifest := bundle.ReadManifest()

	run := aRunOfTheBinaries()

	text := suppliedFFMpegLicence(manifest, "macos-arm64", run)

	for _, want := range []string{
		"Lesser General Public License",
		manifest.FFmpeg,
		manifest.Source.URL,
		manifest.Source.SHA256,
		manifest.Recipe[0],
		"compiled for audio",
		"go run ./cmd/build ffmpeg macos-arm64",
		"compiled on",
		"macos-arm64",
		run.Host,
		theAudioCodecNames[0],
		"no video codec",
		"6 recordings",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the licence text for supplied binaries names no %q:\n%s", want, text)
		}
	}

	// The notice is the build's own words end to end — the licence text it
	// once opened with travels in LICENSES.txt — so the claims the notice
	// must not make are read from the whole notice: it opens with the
	// provenance record, and it says nothing of a program digest and no
	// wording of the compiled pair's notice.
	if strings.HasPrefix(text, string(theLicenceTextTheArchiveCarries)) {
		t.Fatalf("the licence text for supplied binaries still opens with the licence text, which travels in LICENSES.txt; it opens with %q", howItOpens(text))
	}

	for _, not := range []string{
		"programs",
		"ffmpeg  sha256",
		"compiled from source for macos-arm64. It converts",
	} {
		if strings.Contains(text, not) {
			t.Errorf("the notice for supplied binaries says %q, which is not true of binaries this build did not compile in a container:\n%s", not, text)
		}
	}
}

// A pair reused from a cache says only what the manifest says, and names
// this machine's cache as the source: the notice composes nothing of a run
// it did not see.
func TestTheLicenceOfBinariesReusedFromCacheNamesNoRunItDidNotSee(t *testing.T) {
	manifest := bundle.ReadManifest()

	text := suppliedFFMpegLicence(manifest, "macos-arm64", theRunOfTheBinaries{})

	for _, want := range []string{
		"the machine that compiled them",
		manifest.Source.SHA256,
		"macos-arm64",
		"reuses what that run published in its own cache",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the licence text for cached binaries names no %q:\n%s", want, text)
		}
	}

	for _, not := range []string{
		"darwin-arm64",
		"recordings",
		"The run that adopted them asked",
	} {
		if strings.Contains(text, not) {
			t.Errorf("the licence text says %q, which is a run this build did not witness:\n%s", not, text)
		}
	}
}

func theNamesCarry(names []string, want string) bool {
	for _, name := range names {
		if name == want {
			return true
		}
	}

	return false
}

func readGzip(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	reader, err := gzip.NewReader(file)
	if err != nil {
		return nil, err
	}
	defer reader.Close()

	return io.ReadAll(reader)
}

// The target an operator who named none is building for is the release
// target this machine belongs to, named the way the release names it:
// macos-arm64 on a Mac, the target the manifest records, not the
// darwin-arm64 name go builds for.
func TestTheFFmpegTargetOfARunThatNamedNoTargetIsTheMachinesReleaseTarget(t *testing.T) {
	want := releaseTargetWordFor(runtime.GOOS, runtime.GOARCH)

	if got := ffmpegTarget(options{}); got != want {
		t.Errorf("with no target named the ffmpeg phase builds for %q, want the release target %q of this %s-%s machine", got, want, runtime.GOOS, runtime.GOARCH)
	}
}

// The host macOS targets compile with the host toolchain: the manifest names
// source, digest, recipe, host flags, make program, and the codesign step,
// and the flags passed are the record's host flags only: a Mac has no
// /sysroot and links with the linker Apple ships.
func TestTheMacOSTargetOnItsOwnHostCompilesItsOwnBinaries(t *testing.T) {
	for _, target := range []string{"macos-amd64", "macos-arm64"} {
		manifest := bundle.ReadManifest()

		plan, err := planFFmpeg(options{target: target}, t.TempDir(), manifest, aNativeTree(target), aMachineForTarget(target))
		if err != nil {
			t.Errorf("%s: the build refused to compile the binaries on the host that is the target: %v", target, err)
			continue
		}

		if !plan.Native {
			t.Errorf("%s: the plan does not compile the binaries on the host that is the target", target)
			continue
		}

		if !plan.Host {
			t.Errorf("%s: the plan does not say this machine runs the compile, and the run that carries a plan out is chosen by that", target)
		}

		// Stripping rewrites the binary, so the signature goes on after it: a signature over the bytes
		// strip removed is a signature macOS refuses to run.
		want := []string{"unpack", "configure", "make", "strip", "sign"}

		if got := stepLabels(plan.Steps); !sameWords(got, want) {
			t.Errorf("%s: the compile runs %v, want %v", target, got, want)
		}

		for _, s := range plan.Steps {
			if s.name == "podman" {
				t.Errorf("%s: the compile of binaries built on this host runs a container: %v", target, s.args)
			}
		}

		// The container route names the image it compiles in and the runner it proves under, and this plan is
		// not that route: a host plan naming either is a plan a run could carry into a container it has no
		// reason to be in, and the host route's whole point is that it is not a container compile.
		if plan.Image != "" || plan.Runner != "" {
			t.Errorf("%s: the host compile names image %q and runner %q, and the host route has no container in it", target, plan.Image, plan.Runner)
		}

		if !plan.Source.Fetch {
			t.Errorf("%s: the compile plans no source to fetch", target)
		}

		if plan.Source.URL != manifest.Source.URL {
			t.Errorf("%s: the compile fetches %s, want the source the manifest pins, %s", target, plan.Source.URL, manifest.Source.URL)
		}

		configure := stepFor(plan.Steps, "configure")

		if configure.name == "" {
			t.Fatalf("%s: the compile plans no configure", target)
		}

		for _, flag := range manifest.Recipe {
			if !carries(configure.args, flag) {
				t.Errorf("%s: the configure does not carry the manifest's %s", target, flag)
			}
		}

		record := manifest.Targets[target]

		if len(record.Host.CFlags) > 0 && !carries(configure.args, "--extra-cflags="+strings.Join(record.Host.CFlags, " ")) {
			t.Errorf("%s: the configure does not add the record's host cflags %v to the source: %v", target, record.Host.CFlags, configure.args)
		}

		if len(record.Host.LDFlags) > 0 && !carries(configure.args, "--extra-ldflags="+strings.Join(record.Host.LDFlags, " ")) {
			t.Errorf("%s: the configure does not add the record's host ldflags %v to the source: %v", target, record.Host.LDFlags, configure.args)
		}

		// What the container compile is told is not what this one is told. A Mac has no /sysroot, and its
		// linker is the one Apple ships: passing either to a host compile is asking it for a path and a program
		// that are not there.
		for _, prefix := range []string{"--extra-cflags=", "--extra-ldflags="} {
			if flags := theFlagNamed(configure.args, prefix); strings.Contains(flags, "sysroot") || strings.Contains(flags, "-fuse-ld") {
				t.Errorf("%s: the host compile passes %q, and a Mac reads the SDK its Command Line Tools installed and links with its own ld", target, flags)
			}
		}

		if carries(configure.args, "--cc=") {
			t.Errorf("%s: the host compile is told which compiler to run, when the compiler its own machine has is the answer: %v", target, configure.args)
		}

		if carries(configure.args, "--enable-cross-compile") {
			t.Errorf("%s: the compile cross-compiles on the machine the binaries run on", target)
		}

		make := stepFor(plan.Steps, "make")

		if want := aMakeProgramFor(target); make.name != want {
			t.Errorf("%s: the compile runs %s, want %s: the record names the make program its host needs", target, make.name, want)
		}

		strip := stepFor(plan.Steps, "strip")

		if !carries(strip.args, "ffmpeg") || !carries(strip.args, "ffprobe") {
			t.Errorf("%s: the compile strips %v", target, strip.args)
		}

		// The identity is the ad-hoc one: no developer identity, and no keychain, because the binaries have to
		// start on a machine nobody prepared, and both of them are signed by the one command the host has.
		sign := stepFor(plan.Steps, "sign")

		if sign.name != "codesign" {
			t.Errorf("%s: the host compile signs with %s %v, want the host's own codesign", target, sign.name, sign.args)
		}

		if !sameWords(sign.args, []string{"-s", "-", "ffmpeg", "ffprobe"}) {
			t.Errorf("%s: codesign is given %v, want -s - ffmpeg ffprobe: the ad-hoc identity signs both programs, and an identity the host does not hold fails the compile instead of producing binaries that start", target, sign.args)
		}

		if stepIndex(plan.Steps, "strip") > stepIndex(plan.Steps, "sign") {
			t.Errorf("%s: the binaries are signed before they are stripped, and the signature is over bytes strip rewrote", target)
		}
	}
}

// The compile's steps run inside the unpacked ffmpeg tree, and the tar
// command alone runs from the repository: configure writes its build
// files into the directory it is run from.
func TestTheNativeCompileRunsItsStepsInTheTreeItUnpacked(t *testing.T) {
	for _, target := range []string{"macos-amd64", "macos-arm64"} {
		manifest := bundle.ReadManifest()

		plan, err := planFFmpeg(options{target: target}, t.TempDir(), manifest, aNativeTree(target), aMachineForTarget(target))
		if err != nil {
			t.Errorf("%s: the build refused to compile the binaries on the host that is the target: %v", target, err)
			continue
		}

		work := filepath.Join(plan.Paths.scratch, sourceDir(manifest))

		unpack := stepFor(plan.Steps, "unpack")

		if got := argAfter(unpack.args, "-C"); got != plan.Paths.scratch {
			t.Errorf("%s: the unpack extracts into %s, want %s: the tree the rest of the compile reads is the one the unpack writes", target, got, plan.Paths.scratch)
		}

		for _, label := range []string{"configure", "make", "strip", "sign"} {
			s := stepFor(plan.Steps, label)

			if s.name == "" {
				continue
			}

			if s.dir != work {
				t.Errorf("%s: the %s step runs in %s, want the tree the unpack wrote (%s)", target, label, s.dir, work)
			}
		}

		if name := stepFor(plan.Steps, "configure").name; name != filepath.Join(work, "configure") {
			t.Errorf("%s: the configure is %s, want the configure of the tree the unpack wrote (%s)", target, name, work)
		}
	}
}

// The two macOS architectures ship one toolchain: the Command Line Tools'
// clang produces either architecture on either Mac, the SDK carries the
// libraries of both, and codesign signs either on either.
func TestAMacOSHostCompilesTheOtherArchitecturesBinaries(t *testing.T) {
	for _, tc := range []struct {
		target  string
		machine host
	}{
		{target: "macos-amd64", machine: host{goos: "darwin", goarch: "arm64"}},
		{target: "macos-arm64", machine: host{goos: "darwin", goarch: "amd64"}},
	} {
		plan, err := planFFmpeg(options{target: tc.target}, t.TempDir(), bundle.ReadManifest(), aNativeTree(tc.target), tc.machine)
		if err != nil {
			t.Errorf("%s on a %s host: the build refused to compile the binaries: %v", tc.target, tc.machine.goarch, err)
			continue
		}

		if !plan.Native {
			t.Errorf("%s on a %s host: the build compiled nothing, and one macOS toolchain produces both architectures", tc.target, tc.machine.goarch)
		}
	}
}

// The cache entry a macOS target's binaries are looked for in is named by
// the record and the target, not by the machine computing it: the Mac
// that compiled them and a Mac reusing them look for the same entry, and
// each machine's cache is its own tree, holding what that machine compiled.
func TestTheCacheEntryOfAMacOSTargetIsTheSameEntryOnEveryMac(t *testing.T) {
	manifest := bundle.ReadManifest()

	repo := t.TempDir()

	warm := ffmpegState{bundleIsCached: true}

	onIntel, err := planFFmpeg(options{target: "macos-amd64"}, repo, manifest, warm, aMachineForTarget("macos-amd64"))
	if err != nil {
		t.Fatalf("the Intel host refused to reuse the cached binaries: %v", err)
	}

	onAppleSilicon, err := planFFmpeg(options{target: "macos-amd64"}, repo, manifest, warm, host{goos: "darwin", goarch: "arm64"})
	if err != nil {
		t.Fatalf("the Apple Silicon host refused to reuse the cached binaries: %v", err)
	}

	if onIntel.Paths.cached != onAppleSilicon.Paths.cached {
		t.Errorf("the two hosts look for the binaries in different entries: %s and %s", onIntel.Paths.cached, onAppleSilicon.Paths.cached)
	}
}

// A cross macOS compile names its architecture: ffmpeg's architecture
// switch, the switch keeping configure from running foreign test
// programs, and clang's -arch in compiler and linker flags. A native
// macOS compile names none of them: the compiler's default is correct.
func TestACompileAcrossTheTwoArchitecturesNamesTheTargetArchitecture(t *testing.T) {
	for _, tc := range []struct {
		target     string
		machine    host
		ffmpegArch string
		clangArch  string
	}{
		{target: "macos-amd64", machine: host{goos: "darwin", goarch: "arm64"}, ffmpegArch: "x86_64", clangArch: "x86_64"},
		{target: "macos-arm64", machine: host{goos: "darwin", goarch: "amd64"}, ffmpegArch: "aarch64", clangArch: "arm64"},
	} {
		plan, err := planFFmpeg(options{target: tc.target}, t.TempDir(), bundle.ReadManifest(), aNativeTree(tc.target), tc.machine)
		if err != nil {
			t.Errorf("%s on a %s host: %v", tc.target, tc.machine.goarch, err)
			continue
		}

		configure := stepFor(plan.Steps, "configure")

		for _, want := range []string{"--arch=" + tc.ffmpegArch, "--enable-cross-compile"} {
			if !carries(configure.args, want) {
				t.Errorf("%s compiled on a %s host: configure does not name %s", tc.target, tc.machine.goarch, want)
			}
		}

		for _, prefix := range []string{"--extra-cflags=", "--extra-ldflags="} {
			flags := theFlagNamed(configure.args, prefix)

			if !strings.Contains(flags, "-arch "+tc.clangArch) {
				t.Errorf("%s compiled on a %s host: %s does not name -arch %s: the compiler's default is the host's architecture", tc.target, tc.machine.goarch, prefix, tc.clangArch)
			}

			if !strings.Contains(flags, "-mmacosx-version-min=11.0") {
				t.Errorf("%s compiled on a %s host: %s drops the flag the manifest record names: %q", tc.target, tc.machine.goarch, prefix, flags)
			}
		}
	}

	plan, err := planFFmpeg(options{target: "macos-arm64"}, t.TempDir(), bundle.ReadManifest(), aNativeTree("macos-arm64"), aMachineForTarget("macos-arm64"))
	if err != nil {
		t.Fatalf("the build refused to compile the ffmpeg binaries of the machine it is standing on: %v", err)
	}

	own := stepFor(plan.Steps, "configure")

	if carries(own.args, "--enable-cross-compile") || carries(own.args, "--arch=") {
		t.Errorf("a compile on the target's own host names a cross-compile: %v", own.args)
	}

	if carries(own.args, "-arch ") {
		t.Errorf("a compile on the target's own host names -arch, asking the compiler for the architecture it is standing on: %v", own.args)
	}
}

// A record pinning an SDK names a tree this machine must have, and the
// run is refused before any container or fetch. The refusal names target,
// SDK version, the directory looked in, and the variable naming another,
// so one line says whether the tree is unprepared or prepared elsewhere.
func TestTheBuildRefusesAMacOSTargetWhosePreparedSysrootIsAbsent(t *testing.T) {
	manifest := bundle.ReadManifest()

	for _, target := range []string{"macos-amd64", "macos-arm64"} {
		record := manifest.Targets[target]

		home := t.TempDir()

		tree, lookedIn := thePreparedSysrootFor(record, noEnvironment, home)

		if tree != "" {
			t.Fatalf("%s: the build found a prepared sysroot in a home directory that holds none: %s", target, tree)
		}

		state := ffmpegState{program: podmanProgram, sysrootLookedIn: lookedIn}

		plan, err := planFFmpeg(options{target: target}, "/repo", manifest, state, theReleaseHost)
		if err == nil {
			t.Errorf("%s: the build planned a compile with no sysroot for it to read: %d steps", target, len(plan.Steps))
			continue
		}

		if len(plan.Steps) > 0 {
			t.Errorf("%s: the refused plan still carries %d steps", target, len(plan.Steps))
		}

		for _, want := range []string{target, record.Sysroot.SDK, lookedIn, "RDIO_FFMPEG_DARWIN_SDK"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%s: the refusal %q does not name %q", target, err.Error(), want)
			}
		}

		plan, err = planFFmpeg(options{sub: subDist, target: target}, "/repo", manifest, state, theReleaseHost)
		if err != nil {
			t.Errorf("%s: a release run was refused outright, and the release it was asked for has other archives in it: %v", target, err)
			continue
		}

		if !plan.WritesNone {
			t.Errorf("%s: the release run reports this target as writing an archive it cannot compile", target)
			continue
		}

		if len(plan.Steps) > 0 {
			t.Errorf("%s: the release run still has %d steps for a compile it cannot start", target, len(plan.Steps))
		}

		for _, want := range []string{target, record.Sysroot.SDK, lookedIn, "RDIO_FFMPEG_DARWIN_SDK"} {
			if !strings.Contains(plan.Says, want) {
				t.Errorf("%s: what the release run says about this target, %q, does not name %q", target, plan.Says, want)
			}
		}
	}
}

// A directory standing where the build looks is not a sysroot: the tree a
// compile reads carries the library a Darwin link reads, and an empty,
// half prepared, or one-level-too-high directory is refused like absent.
func TestTheBuildRefusesADirectoryThatCarriesNoSysroot(t *testing.T) {
	manifest := bundle.ReadManifest()

	record := manifest.Targets["macos-amd64"]

	home := t.TempDir()

	keptAt := filepath.Join(home, ".cache", "rdio-scanner", "ffmpeg-darwin-sdk", record.Sysroot.SDK, "MacOSX"+record.Sysroot.SDK+".sdk")

	if err := os.MkdirAll(keptAt, 0755); err != nil {
		t.Fatalf("the test cannot write the directory it was given: %v", err)
	}

	tree, lookedIn := thePreparedSysrootFor(record, noEnvironment, home)

	if tree != "" {
		t.Errorf("the build took an empty directory for the macOS %s SDK its record pins: %s", record.Sysroot.SDK, tree)
	}

	if lookedIn != keptAt {
		t.Errorf("the build looked in %s, and the harness that prepares the tree writes it at %s", lookedIn, keptAt)
	}

	plan, err := planFFmpeg(options{target: "macos-amd64"}, "/repo", manifest,
		ffmpegState{program: podmanProgram, sysrootLookedIn: lookedIn}, theReleaseHost)
	if err == nil {
		t.Fatalf("the build planned a compile against a directory that carries no libraries: %d steps", len(plan.Steps))
	}

	if !strings.Contains(err.Error(), lookedIn) {
		t.Errorf("the refusal %q does not name the directory it found nothing prepared in", err.Error())
	}
}

// The tree a record pins is looked for where the record says this machine
// keeps it: the directory under the operator's home the preparing harness
// writes, or the directory named with RDIO_FFMPEG_DARWIN_SDK. The variable
// names the tree itself, because the tree is what the container mounts.
func TestTheBuildLooksForItsSysrootWhereItsRecordSaysTheMachineKeepsIt(t *testing.T) {
	manifest := bundle.ReadManifest()

	record := manifest.Targets["macos-amd64"]

	home := t.TempDir()

	inTheCacheOfItsOwn := filepath.Join(home, ".cache", "rdio-scanner", "ffmpeg-darwin-sdk", record.Sysroot.SDK, "MacOSX"+record.Sysroot.SDK+".sdk")

	if err := writeASysrootTree(inTheCacheOfItsOwn); err != nil {
		t.Fatalf("the test cannot write the sysroot it was given: %v", err)
	}

	tree, lookedIn := thePreparedSysrootFor(record, noEnvironment, home)

	if lookedIn != inTheCacheOfItsOwn || tree != inTheCacheOfItsOwn {
		t.Errorf("the build resolved %s and %s for a tree written at %s", tree, lookedIn, inTheCacheOfItsOwn)
	}

	elsewhere := t.TempDir()

	if err := writeASysrootTree(elsewhere); err != nil {
		t.Fatalf("the test cannot write the sysroot the operator named: %v", err)
	}

	tree, lookedIn = thePreparedSysrootFor(record, anEnvironment(map[string]string{
		"RDIO_FFMPEG_DARWIN_SDK": elsewhere,
	}), home)

	if lookedIn != elsewhere || tree != elsewhere {
		t.Errorf("the operator named %s and the build resolved %s and %s", elsewhere, tree, lookedIn)
	}
}

// A candidate sysroot ties to its record only through the sha256 digest
// file its preparation left beside it: the recorded digest must be the
// digest the record names. A swapped or hand-assembled tree records
// nothing, and the build compiles against neither.
func TestTheBuildRefusesASysrootWhoseRecordedDigestIsNotTheOneItsRecordPins(t *testing.T) {
	manifest := bundle.ReadManifest()

	record := manifest.Targets["macos-amd64"]

	home := t.TempDir()

	tree := filepath.Join(home, ".cache", "rdio-scanner", "ffmpeg-darwin-sdk", record.Sysroot.SDK, "MacOSX"+record.Sysroot.SDK+".sdk")

	if err := writeASysrootTree(tree); err != nil {
		t.Fatalf("the test cannot write the sysroot it was given: %v", err)
	}

	const anotherTree = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

	cases := []struct {
		// recorded is the digest written beside the tree, and "" is nothing written there at all.
		recorded string
		want     []string
	}{
		{recorded: anotherTree, want: []string{"macos-amd64", record.Sysroot.SDK, tree, anotherTree, record.Sysroot.SHA256, darwinSysrootVariable}},
		{recorded: "", want: []string{"macos-amd64", record.Sysroot.SDK, tree, record.Sysroot.SHA256, darwinSysrootVariable}},
	}

	for _, c := range cases {
		label := filepath.Join(filepath.Dir(tree), "sha256")

		if c.recorded == "" {
			if err := os.Remove(label); err != nil && !os.IsNotExist(err) {
				t.Fatalf("the test cannot remove the digest it wrote beside the tree: %v", err)
			}
		} else if err := os.WriteFile(label, []byte(c.recorded+"\n"), 0644); err != nil {
			t.Fatalf("the test cannot write the digest beside the tree: %v", err)
		}

		if found := theSysrootDigestRecordedBeside(tree); found != c.recorded {
			t.Fatalf("the digest recorded beside %s reads %q, and the preparation records it at %s", tree, found, label)
		}

		state := anUncompiledTree()

		state.sysrootTree, state.sysrootLookedIn = thePreparedSysrootFor(record, noEnvironment, home)
		state.sysrootDigest = theSysrootDigestRecordedBeside(tree)

		if state.sysrootTree != tree {
			t.Fatalf("the build found no prepared sysroot at %s", tree)
		}

		plan, err := planFFmpeg(options{target: "macos-amd64"}, "/repo", manifest, state, theReleaseHost)
		if err == nil {
			t.Errorf("a tree recording %q was planned a compile with %d steps, and the record pins %s",
				c.recorded, len(plan.Steps), record.Sysroot.SHA256)
			continue
		}

		for _, want := range c.want {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("the refusal of a tree recording %q does not name %q: %q", c.recorded, want, err.Error())
			}
		}

		if strings.Contains(err.Error(), "no prepared sysroot") {
			t.Errorf("a tree that is there is refused as a tree that is not: %q", err.Error())
		}

		// The same refusal answers a release run as the target it wrote no archive for, whichever of the two
		// sysroot refusals it is.
		plan, err = planFFmpeg(options{sub: subDist, target: "macos-amd64"}, "/repo", manifest, state, theReleaseHost)
		if err != nil {
			t.Errorf("a release run was refused outright over a tree recording %q, and the release it was asked for has other archives in it: %v", c.recorded, err)
			continue
		}

		if !plan.WritesNone {
			t.Errorf("a release run reports a target compiled against a tree recording %q as one it wrote an archive for", c.recorded)
			continue
		}

		for _, want := range c.want {
			if !strings.Contains(plan.Says, want) {
				t.Errorf("what a release run says about a tree recording %q does not name %q: %q", c.recorded, want, plan.Says)
			}
		}
	}
}

// The prepared sysroot reaches the compile as a read-only mount and not a
// layer: the compile image is built with nothing of Apple's in it, and
// the tree goes where the record says the compiler looks for it.
func TestTheMacOSCompileMountsItsPreparedSysrootReadOnly(t *testing.T) {
	manifest := bundle.ReadManifest()

	for _, target := range []string{"macos-amd64", "macos-arm64"} {
		record := manifest.Targets[target]

		state, tree := aTreeWithTheSysrootPreparedFor(t, record)

		plan, err := planFFmpeg(options{target: target}, "/repo", manifest, state, theReleaseHost)
		if err != nil {
			t.Errorf("%s: the build refused a compile whose sysroot is prepared: %v", target, err)
			continue
		}

		want := tree + ":" + record.Sysroot.Mount + ":ro"

		for _, label := range []string{"configure", "make"} {
			s, ok := stepNamed(plan, label)
			if !ok {
				t.Errorf("%s: the build has no %s step", target, label)
				continue
			}

			if !carries(s.args, want) {
				t.Errorf("%s: the %s step does not mount the prepared sysroot read-only as %s: %v", target, label, want, s.args)
			}
		}

		image, ok := stepNamed(plan, "image")
		if !ok {
			t.Errorf("%s: the build has no step that prepares the container it compiles in", target)
			continue
		}

		if carries(image.args, tree) {
			t.Errorf("%s: the image step carries the sysroot tree %s, and the image is built with nothing of Apple's in it: %v", target, tree, image.args)
		}

		if _, pinned := containerBuildArgs(image.args)["sysroot_image"]; pinned {
			t.Errorf("%s: the image step copies a sysroot out of an image into the image, and this sysroot arrives at run time: %v", target, image.args)
		}

		for _, label := range []string{"clean", "unpack", "chmod"} {
			s, ok := stepNamed(plan, label)
			if !ok {
				continue
			}

			if carries(s.args, tree) {
				t.Errorf("%s: the %s step mounts the sysroot, and it reads no headers, libraries or startup files: %v", target, label, s.args)
			}
		}
	}
}

// The mount names the path the record says the compile reads, the same
// path the record spells into its own compiler and linker flags.
func TestTheSysrootIsMountedWhereItsRecordSaysTheCompileReadsIt(t *testing.T) {
	manifest := bundle.ReadManifest()

	record := manifest.Targets["macos-arm64"]
	record.Sysroot.Mount = "/SDKroot"

	manifest = aManifestWithOtherTarget("macos-arm64", record)

	state, tree := aTreeWithTheSysrootPreparedFor(t, record)

	plan, err := planFFmpeg(options{target: "macos-arm64"}, "/repo", manifest, state, theReleaseHost)
	if err != nil {
		t.Fatalf("the build refused a compile whose sysroot is prepared: %v", err)
	}

	for _, label := range []string{"configure", "make"} {
		s, ok := stepNamed(plan, label)
		if !ok {
			t.Errorf("the build has no %s step", label)
			continue
		}

		if !carries(s.args, tree+":/SDKroot:ro") {
			t.Errorf("the %s step mounts the sysroot somewhere other than where its record says the compile reads it: %v", label, s.args)
		}
	}
}

// A Mac compiling its own ffmpeg needs no prepared tree: the SDK that
// compile reads is the one its own toolchain carries, so the host route
// refuses nothing and mounts nothing.
func TestTheMacOSCompileOnItsOwnHostNeedsNoPreparedSysroot(t *testing.T) {
	manifest := bundle.ReadManifest()

	for _, tc := range []struct {
		target  string
		machine host
	}{
		{target: "macos-amd64", machine: host{goos: "darwin", goarch: "arm64"}},
		{target: "macos-arm64", machine: host{goos: "darwin", goarch: "amd64"}},
	} {
		plan, err := planFFmpeg(options{target: tc.target}, t.TempDir(), manifest, aNativeTree(tc.target), tc.machine)
		if err != nil {
			t.Errorf("%s on a %s Mac: the build refused a compile that needs no prepared sysroot: %v", tc.target, tc.machine.goarch, err)
			continue
		}

		for _, s := range plan.Steps {
			if carries(s.args, ":/sysroot") || carries(s.args, "--sysroot") {
				t.Errorf("%s on a %s Mac: the %s step names a sysroot that host does not prepare: %v", tc.target, tc.machine.goarch, s.label, s.args)
			}
		}
	}
}

// A record's container toolchain names reach the compile through
// configure's own options, which write them into the generated Makefile:
// archiver, indexer, and the choice not to strip. Naming none leaves
// configure's defaults, and naming one unmeasured moves its cache entry.
func TestTheCompileIsToldTheToolchainItsRecordNames(t *testing.T) {
	manifest := bundle.ReadManifest()

	for _, target := range []string{"macos-amd64", "macos-arm64"} {
		record := manifest.Targets[target]

		plan, err := planFFmpeg(options{target: target}, "/repo", manifest, aTreeReadyFor(t, manifest, target), theReleaseHost)
		if err != nil {
			t.Errorf("%s: the build refused a compile whose sysroot is prepared: %v", target, err)
			continue
		}

		configure := stepFor(plan.Steps, "configure")

		for _, asked := range []struct{ arg, why string }{
			{arg: "--ar=" + record.AR, why: "the archives written with the archiver the container ships are refused by the link that reads them"},
			{arg: "--ranlib=" + record.Ranlib, why: "the archives it writes carry no symbol table for that link to look a library up in"},
			{arg: "--disable-stripping", why: "the container rewrites a program its own link signed, and nothing it has can write that signature again"},
		} {
			if !hasArg(configure.args, asked.arg) {
				t.Errorf("%s: configure was not told %s, and %s: %v", target, asked.arg, asked.why, configure.args)
			}
		}
	}

	for _, target := range []string{"linux-386", "linux-amd64", "linux-arm", "linux-arm64", "windows-amd64", "freebsd-amd64"} {
		plan, err := planFFmpeg(options{target: target}, "/repo", manifest, aTreeReadyFor(t, manifest, target), theReleaseHost)
		if err != nil {
			t.Errorf("%s: the build refused a target whose record names no prepared sysroot: %v", target, err)
			continue
		}

		if configure := stepFor(plan.Steps, "configure"); carries(configure.args, "--ar=") || carries(configure.args, "--ranlib=") || carries(configure.args, "--disable-stripping") {
			t.Errorf("%s: configure was told which archiver writes its libraries, or told to keep its programs as its link wrote them, and nothing measured about that compile names a tool it cannot read out of its own container or a signature it has to keep: %v", target, configure.args)
		}
	}

	for _, tc := range []struct {
		target  string
		machine host
	}{
		{target: "macos-amd64", machine: host{goos: "darwin", goarch: "arm64"}},
		{target: "macos-arm64", machine: host{goos: "darwin", goarch: "amd64"}},
	} {
		plan, err := planFFmpeg(options{target: tc.target}, t.TempDir(), manifest, aNativeTree(tc.target), tc.machine)
		if err != nil {
			t.Errorf("%s on a %s Mac: the build refused a compile that asks nothing of the machine: %v", tc.target, tc.machine.goarch, err)
			continue
		}

		for _, s := range plan.Steps {
			if carries(s.args, "--ar=") || carries(s.args, "--ranlib=") || carries(s.args, "--disable-stripping") {
				t.Errorf("%s on a %s Mac: the %s step names a choice made for a container that compile does not run in: %v", tc.target, tc.machine.goarch, s.label, s.args)
			}
		}
	}
}

// aTreeReadyFor is the state of a machine a plan is asked on: the
// container program it has and, when the record pins an SDK tree its
// compile reads, that tree prepared in the machine's own cache directory.
func aTreeReadyFor(t *testing.T, manifest bundle.Manifest, target string) ffmpegState {
	t.Helper()

	record, covered := manifest.Targets[target]
	if !covered || record.Sysroot == (bundle.Sysroot{}) {
		return anUncompiledTree()
	}

	state, _ := aTreeWithTheSysrootPreparedFor(t, record)

	return state
}

// aTreeWithTheSysrootPreparedFor is a machine holding the SDK tree a
// record pins: the tree and its preparation's recorded digest, in a home
// of the test's own in the harness's layout, plus the tree's directory so
// a test can name the mount a container should get.
func aTreeWithTheSysrootPreparedFor(t *testing.T, record bundle.Target) (ffmpegState, string) {
	t.Helper()

	home := t.TempDir()

	tree := filepath.Join(home, ".cache", "rdio-scanner", "ffmpeg-darwin-sdk", record.Sysroot.SDK, "MacOSX"+record.Sysroot.SDK+".sdk")

	if err := writeASysrootTree(tree); err != nil {
		t.Fatalf("the test cannot write the sysroot it was given: %v", err)
	}

	if err := writeTheSysrootDigestRecordedFor(record, tree); err != nil {
		t.Fatalf("the test cannot write the digest the preparation records beside its tree: %v", err)
	}

	state := anUncompiledTree()

	state.sysrootTree, state.sysrootLookedIn = thePreparedSysrootFor(record, noEnvironment, home)
	state.sysrootDigest = theSysrootDigestRecordedBeside(tree)

	if state.sysrootTree != tree {
		t.Fatalf("the build resolved %s beside the tree it was shown at %s", state.sysrootTree, tree)
	}

	if state.sysrootDigest != record.Sysroot.SHA256 {
		t.Fatalf("the digest recorded beside the tree it was shown reads %q, and the record pins %s", state.sysrootDigest, record.Sysroot.SHA256)
	}

	return state, tree
}

// writeASysrootTree writes the one file a macOS link reads, which is what
// a directory has to carry before this build takes it for a pinned SDK.
func writeASysrootTree(dir string) error {
	if err := os.MkdirAll(filepath.Join(dir, "usr", "lib"), 0755); err != nil {
		return err
	}

	return os.WriteFile(filepath.Join(dir, "usr", "lib", "libSystem.tbd"), []byte("text-based stub library\n"), 0644)
}

// writeTheSysrootDigestRecordedFor writes the record a prepared sysroot
// leaves beside its tree: the tree's sha256, in a file named after the
// digest it holds, because carrying the library a link reads makes a
// directory a sysroot and the digest beside it makes it the pinned one.
func writeTheSysrootDigestRecordedFor(record bundle.Target, tree string) error {
	return os.WriteFile(filepath.Join(filepath.Dir(tree), theSysrootDigestFile), []byte(record.Sysroot.SHA256+"\n"), 0644)
}

// aHomeWithTheSysrootPreparedInIt is the home a whole run finds a prepared
// SDK tree in: the tree and its recorded digest where this build looks,
// and the run moves into it for the test. The record's tree variable is
// emptied, so the test cannot answer to the operator's own environment.
func aHomeWithTheSysrootPreparedInIt(t *testing.T, record bundle.Target) string {
	t.Helper()

	home := t.TempDir()

	tree := filepath.Join(home, ".cache", "rdio-scanner", "ffmpeg-darwin-sdk", record.Sysroot.SDK, "MacOSX"+record.Sysroot.SDK+".sdk")

	t.Setenv("HOME", home)
	t.Setenv(darwinSysrootVariable, "")

	if err := writeASysrootTree(tree); err != nil {
		t.Fatalf("the test cannot write the sysroot it was given: %v", err)
	}

	if err := writeTheSysrootDigestRecordedFor(record, tree); err != nil {
		t.Fatalf("the test cannot write the digest the preparation records beside its tree: %v", err)
	}

	if got, lookedIn := thePreparedSysrootFor(record, os.LookupEnv, home); got != tree || lookedIn != tree {
		t.Fatalf("the test prepared the sysroot at %s and the run looks for it at %s", tree, lookedIn)
	}

	return home
}

// theFlagNamed is the value of one flag-bearing argument, which is how a test reads what a step was told
// to pass.
func theFlagNamed(args []string, prefix string) string {
	for _, arg := range args {
		if strings.HasPrefix(arg, prefix) {
			return arg
		}
	}

	return ""
}

// A run asked for the machine it stands on, in the words go names that
// machine by, compiles the ffmpeg binaries of the release target that
// machine is: the alias is a spelling, and the phase sees the target.
func TestTheFFmpegPhaseAskedForTheWordGoNamesTheMachineByPlansTheReleaseTarget(t *testing.T) {
	o, err := parseArgs([]string{"ffmpeg", "darwin-arm64"})
	if err != nil {
		t.Fatalf("parseArgs: %v", err)
	}

	plan, err := planFFmpeg(o, t.TempDir(), bundle.ReadManifest(), aNativeTree("macos-arm64"), aMachineForTarget("macos-arm64"))
	if err != nil {
		t.Fatalf("the build refused to compile the ffmpeg binaries of the machine it is standing on: %v", err)
	}

	if plan.Target != "macos-arm64" {
		t.Errorf("the plan is for %s, want macos-arm64", plan.Target)
	}

	if !plan.Native {
		t.Errorf("the plan for %s compiles nothing on the machine that is that target", plan.Target)
	}
}

// argAfter is the argument a command names after a flag, which is how a test reads where a step is
// pointed at.
func argAfter(args []string, flag string) string {
	for i, arg := range args {
		if arg == flag && i+1 < len(args) {
			return args[i+1]
		}
	}

	return ""
}

// Binaries the maintainer dropped are adopted on their own host exactly
// as anywhere else: the compile is what the build does when there is
// nothing to adopt, not a replacement for the drop. Both macOS targets
// are pinned: a route adopting only the native target strands the other.
func TestSuppliedBinariesDroppedOnTheirOwnHostAreAdoptedAndNotCompiled(t *testing.T) {
	for _, target := range []string{"macos-amd64", "macos-arm64"} {
		repo := t.TempDir()

		manifest := aDropOfSuppliedBinaries(t, repo, target)

		plan, err := planFFmpeg(options{target: target}, repo, manifest, aNativeTree(target), aMachineForTarget(target))
		if err != nil {
			t.Fatalf("%s: the build refused the binaries dropped for it: %v", target, err)
		}

		if plan.Native {
			t.Errorf("%s: the build compiled binaries when binaries are sitting in the directory it embeds", target)
		}

		if !plan.Adopts {
			t.Errorf("%s: the plan adopts nothing: the host standing on the target is the host that can run them", target)
		}

		if !plan.Host {
			t.Errorf("%s: the plan does not say the binaries come from this machine, and the run that carries a plan out is chosen by that", target)
		}

		if !strings.Contains(plan.Says, "supplied") {
			t.Errorf("%s: the message %q does not say the ffmpeg is supplied", target, plan.Says)
		}
	}
}

// The host's own build tools are what a native compile runs, and the
// operator is told which program is missing and what installs it before a
// minute of work is spent finding out.
func TestTheNativeCompileRefusesAHostWithNoToolchain(t *testing.T) {
	for _, missing := range []string{"tar", "cc", "strip", "make", "codesign"} {
		repo := t.TempDir()

		state := aNativeTree("macos-arm64")
		delete(state.nativeTools, missing)

		_, err := planFFmpeg(options{target: "macos-arm64"}, repo, bundle.ReadManifest(), state, aMachineForTarget("macos-arm64"))
		if err == nil {
			t.Errorf("the build planned a compile on a host with no %s", missing)
			continue
		}

		if !strings.Contains(err.Error(), missing) {
			t.Errorf("the refusal %q does not name the %s that is missing", err.Error(), missing)
		}
	}
}

func aMachineForTarget(target string) host {
	tr, ok := targetFor(target)
	if !ok {
		panic("no release target " + target)
	}

	return host{goos: tr.goos, goarch: tr.goarch}
}

// theReleaseHost is the machine that produces the releases: a Linux host,
// not a host either macOS target is compiled on with its own toolchain.
var theReleaseHost = host{goos: "linux", goarch: "amd64"}

// aNativeTree is a tree with nothing compiled in it, and the host's own build tools in front of it.
func aNativeTree(target string) ffmpegState {
	state := anUncompiledTree()
	state.nativeTools = aToolchainFor(target)

	return state
}

func aToolchainFor(target string) map[string]string {
	programs := []string{"tar", "cc", "strip", aMakeProgramFor(target)}

	if strings.HasPrefix(target, "macos-") {
		programs = append(programs, "codesign")
	}

	tools := map[string]string{}

	for _, name := range programs {
		tools[name] = "/usr/bin/" + name
	}

	return tools
}

// aMakeProgramFor is the make program the host compile of a target runs,
// which is what a test that asks what a host compile runs needs.
func aMakeProgramFor(target string) string {
	record, ok := bundle.ReadManifest().Targets[target]
	if !ok || record.Host.Make == "" {
		return "make"
	}

	return record.Host.Make
}

func stepFor(steps []step, label string) step {
	for _, s := range steps {
		if s.label == label {
			return s
		}
	}

	return step{}
}

func stepIndex(steps []step, label string) int {
	for i, s := range steps {
		if s.label == label {
			return i
		}
	}

	return -1
}

func stepLabels(steps []step) []string {
	labels := []string{}

	for _, s := range steps {
		labels = append(labels, s.label)
	}

	return labels
}

func sameWords(got []string, want []string) bool {
	if len(got) != len(want) {
		return false
	}

	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}

	return true
}

// Every step that speaks to a container names the program the run
// resolved: a step naming a program the machine does not have fails on a
// machine that can build the image, and a plan whose steps disagree about
// who they are talking to is a plan that should not exist.
func TestEveryContainerStepOfTheFfmpegPlanNamesTheProgramTheRunResolved(t *testing.T) {
	manifest := bundle.ReadManifest()

	for _, program := range []string{podmanProgram, dockerProgram} {
		plan, err := planFFmpeg(options{target: "linux-arm64"}, "/repo", manifest, ffmpegState{program: program}, theReleaseHost)
		if err != nil {
			t.Fatalf("planFFmpeg for %s: %v", program, err)
		}

		if len(plan.Steps) == 0 {
			t.Fatalf("the plan for %s composed no steps", program)
		}

		for _, s := range plan.Steps {
			if s.name != program {
				t.Errorf("the %s step speaks to %q, want the program the run resolved: %q", s.label, s.name, program)
			}
		}

		// The steps that enter a container say it in the vocabulary that program
		// understands, and every image build names the file it builds from:
		// docker looks for Dockerfile and does not find Containerfile.
		for _, s := range plan.Steps {
			if len(s.args) == 0 {
				t.Fatalf("the %s step carries no arguments", s.label)
			}

			switch s.args[0] {
			case "run":
				begins := theContainerProgram{name: program}.run()

				if len(s.args) < len(begins) {
					t.Errorf("the %s step runs %v, which is shorter than the arguments %s needs", s.label, s.args, program)

					continue
				}

				if !sameArgs(s.args[:len(begins)], begins) {
					t.Errorf("the %s step runs %v, want the arguments %s understands: %v", s.label, s.args, program, begins)
				}
			case "build":
				if file := theFlagValue(s.args, "-f"); file == "" {
					t.Errorf("the %s image build does not name the file it builds from: docker looks for Dockerfile and does not find Containerfile",
						s.label)
				}
			}
		}
	}
}
