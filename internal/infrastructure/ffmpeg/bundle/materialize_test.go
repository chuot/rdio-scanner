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

package bundle

import (
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

// These are integration tests of the seam between the embedded bundle and the data directory the
// server writes into: they run against a real directory, because writing a file a process then has
// to execute is the whole point of the seam.

// aBundle is a bundle for one target, with the two programs it carries held in memory. The archives carry
// the names the build stores them under, the same two for every target: a target's own suffix belongs to
// the program files Materialize writes out, and not to what the binary embeds.
func aBundle(t *testing.T, dir string, ffmpeg string, ffprobe string) Bundle {
	t.Helper()

	files := fstest.MapFS{
		dir + "/ffmpeg.gz":  {Data: gzipped(t, ffmpeg)},
		dir + "/ffprobe.gz": {Data: gzipped(t, ffprobe)},
	}

	bundle, ok := lookup(files, dir)
	if !ok {
		t.Fatalf("%s carries the pair as the build stores it and the bundle lookup says it does not", dir)
	}

	return bundle
}

func gzipped(t *testing.T, text string) []byte {
	t.Helper()

	out := bytes.NewBuffer([]byte(nil))

	writer := gzip.NewWriter(out)
	if _, err := writer.Write([]byte(text)); err != nil {
		t.Fatalf("the test cannot gzip its program: %v", err)
	}

	if err := writer.Close(); err != nil {
		t.Fatalf("the test cannot finish gzipping its program: %v", err)
	}

	return out.Bytes()
}

// notGzipped is a bundle directory holding the pair with one of its two archives not a program at all. The
// name says which archive, and it is one of the two names the build stores the pair under.
func notGzipped(t *testing.T, dir string, broken string) fstest.MapFS {
	t.Helper()

	whole := "ffprobe.gz"

	if broken == "ffprobe.gz" {
		whole = "ffmpeg.gz"
	}

	return fstest.MapFS{
		dir + "/" + broken: {Data: []byte("this is not a gzipped program")},
		dir + "/" + whole:  {Data: gzipped(t, "a program")},
	}
}

func TestMaterializingABundleWritesBothProgramsAsExecutables(t *testing.T) {
	bundle := aBundle(t, "linux-arm64", "the ffmpeg", "the ffprobe")

	dir := t.TempDir()

	ffmpegPath, ffprobePath, err := bundle.Materialize(dir)
	if err != nil {
		t.Fatalf("materialising the bundle failed: %v", err)
	}

	for _, path := range []string{ffmpegPath, ffprobePath} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("%s was not written: %v", path, err)
		}

		if info.Mode().Perm() != 0755 {
			t.Errorf("%s has mode %v, want 0755 so the server can run it", path, info.Mode().Perm())
		}
	}

	if body, err := os.ReadFile(ffmpegPath); err != nil || string(body) != "the ffmpeg" {
		t.Errorf("the ffmpeg written into %s is %q", ffmpegPath, string(body))
	}

	if body, err := os.ReadFile(ffprobePath); err != nil || string(body) != "the ffprobe" {
		t.Errorf("the ffprobe written into %s is %q", ffprobePath, string(body))
	}
}

// The version is in the name so that upgrading ffmpeg writes a new file instead of replacing one
// another process may be running.
func TestMaterializingABundleNamesItsProgramsAfterTheFfmpegItCarries(t *testing.T) {
	bundle := aBundle(t, "linux-arm64", "the ffmpeg", "the ffprobe")

	version := ReadManifest().FFmpeg

	ffmpegPath, ffprobePath, err := bundle.Materialize(t.TempDir())
	if err != nil {
		t.Fatalf("materialising the bundle failed: %v", err)
	}

	if filepath.Base(ffmpegPath) != "ffmpeg-"+version {
		t.Errorf("the ffmpeg is named %s, want ffmpeg-%s", filepath.Base(ffmpegPath), version)
	}

	if filepath.Base(ffprobePath) != "ffprobe-"+version {
		t.Errorf("the ffprobe is named %s, want ffprobe-%s", filepath.Base(ffprobePath), version)
	}
}

// A windows build runs a program named with.exe, and that is decided by the target the bundle was
// compiled for rather than by the machine doing the materialising.
func TestMaterializingAWindowsBundleNamesItsProgramsAsWindowsPrograms(t *testing.T) {
	bundle := aBundle(t, "windows-amd64", "the ffmpeg", "the ffprobe")

	version := ReadManifest().FFmpeg

	dir := t.TempDir()

	ffmpegPath, ffprobePath, err := bundle.Materialize(dir)
	if err != nil {
		t.Fatalf("materialising the bundle failed: %v", err)
	}

	if filepath.Base(ffmpegPath) != "ffmpeg-"+version+".exe" {
		t.Errorf("the ffmpeg is named %s, want ffmpeg-%s.exe", filepath.Base(ffmpegPath), version)
	}

	if filepath.Base(ffprobePath) != "ffprobe-"+version+".exe" {
		t.Errorf("the ffprobe is named %s, want ffprobe-%s.exe", filepath.Base(ffprobePath), version)
	}
}

// A server that starts again must not rewrite a program another server may be running out from under
// it, so a program that is already the right one is left exactly as it is. The right one is decided
// by content: the second materialising verifies the sha256, finds the program it wrote,
// and touches nothing — the file on disk stays the very file, same modification time and all.
func TestMaterializingABundleAgainLeavesTheProgramsItAlreadyWrote(t *testing.T) {
	bundle := aBundle(t, "linux-amd64", "the ffmpeg", "the ffprobe")

	dir := t.TempDir()

	ffmpegPath, _, err := bundle.Materialize(dir)
	if err != nil {
		t.Fatalf("materialising the bundle failed: %v", err)
	}

	before, err := os.Stat(ffmpegPath)
	if err != nil {
		t.Fatalf("the program the server wrote is gone: %v", err)
	}

	if _, _, err := bundle.Materialize(dir); err != nil {
		t.Fatalf("materialising the bundle a second time failed: %v", err)
	}

	after, err := os.Stat(ffmpegPath)
	if err != nil {
		t.Fatalf("the program the server already wrote is gone: %v", err)
	}

	if !before.ModTime().Equal(after.ModTime()) {
		t.Errorf("the second materialising rewrote a program that was already the right one: mtime %v then %v", before.ModTime(), after.ModTime())
	}

	body, err := os.ReadFile(ffmpegPath)
	if err != nil {
		t.Fatalf("the program the server already wrote is unreadable: %v", err)
	}

	if string(body) != "the ffmpeg" {
		t.Errorf("the program the server already wrote is %q, want the bundle's program untouched", string(body))
	}
}

// A program that is there but is not the one this binary carries is replaced, because a bundle that
// was built from another ffmpeg version has to win over whatever an older server left behind.
func TestMaterializingABundleReplacesAProgramThatIsNotTheOneItCarries(t *testing.T) {
	bundle := aBundle(t, "linux-amd64", "the ffmpeg", "the ffprobe")

	dir := t.TempDir()

	ffmpegPath, _, err := bundle.Materialize(dir)
	if err != nil {
		t.Fatalf("materialising the bundle failed: %v", err)
	}

	if err := os.WriteFile(ffmpegPath, []byte("left behind by an older server"), 0755); err != nil {
		t.Fatalf("the test cannot replace the program with an older one: %v", err)
	}

	if _, _, err := bundle.Materialize(dir); err != nil {
		t.Fatalf("materialising the bundle a second time failed: %v", err)
	}

	body, err := os.ReadFile(ffmpegPath)
	if err != nil {
		t.Fatalf("the program the server already wrote is gone: %v", err)
	}

	if string(body) != "the ffmpeg" {
		t.Errorf("the bundle left %q where it should have written the ffmpeg it carries", string(body))
	}
}

// A bundle whose program cannot be read back is a build that produced something broken, and the
// server must not end up with one program written and the other missing.
func TestMaterializingABundleWritesNothingWhenOneOfItsProgramsIsNotReadable(t *testing.T) {
	dir := t.TempDir()

	bundle, ok := lookup(notGzipped(t, "linux-amd64", "ffprobe.gz"), "linux-amd64")
	if !ok {
		t.Fatal("the bundle lookup should report both archives present even when one of them is broken")
	}

	if _, _, err := bundle.Materialize(dir); err == nil {
		t.Fatal("materialising a bundle with a program it cannot read back reported no failure")
	}

	// The names that must not appear are the program files this target would run, and this target runs an
	// unsuffixed program.
	for _, name := range []string{"ffmpeg", "ffprobe"} {
		path := filepath.Join(dir, name+"-"+ReadManifest().FFmpeg)

		if _, err := os.Stat(path); err == nil {
			t.Errorf("%s was written even though the bundle could not be materialised", path)
		}
	}
}

func TestMaterializingABundleReportsTheDirectoryItCannotWriteTo(t *testing.T) {
	bundle := aBundle(t, "linux-amd64", "the ffmpeg", "the ffprobe")

	base := t.TempDir()

	// A file where the directory should be: the server cannot put its programs inside it.
	blocker := filepath.Join(base, "ffmpeg")
	if err := os.WriteFile(blocker, []byte("not a directory"), 0644); err != nil {
		t.Fatalf("the test cannot block the bundle directory: %v", err)
	}

	if _, _, err := bundle.Materialize(blocker); err == nil {
		t.Fatal("materialising into a path that is not a directory reported no failure")
	}
}

// TestAMaterializedProgramThatWasChangedOnDiskIsWrittenAgain:
// a program's identity is its content, not its length. A file planted at the
// program's path with the bundle program's length is not the bundle's program,
// and the next materialize rewrites it.
func TestAMaterializedProgramThatWasChangedOnDiskIsWrittenAgain(t *testing.T) {
	bundle := aBundle(t, "linux-arm64", "the ffmpeg", "the ffprobe")

	dir := t.TempDir()

	ffmpegPath, _, err := bundle.Materialize(dir)
	if err != nil {
		t.Fatalf("materialising the bundle failed: %v", err)
	}

	// The same length, a different program.
	planted := []byte(strings.Repeat("x", len("the ffmpeg")))

	if err := os.WriteFile(ffmpegPath, planted, 0755); err != nil {
		t.Fatalf("the test cannot plant its file: %v", err)
	}

	if _, _, err := bundle.Materialize(dir); err != nil {
		t.Fatalf("materialising again failed: %v", err)
	}

	body, err := os.ReadFile(ffmpegPath)
	if err != nil {
		t.Fatalf("reading the program back: %v", err)
	}

	if string(body) != "the ffmpeg" {
		t.Errorf("the program on disk is %q, want the bundle's program rewritten: a program's identity is its content, not its length", string(body))
	}
}

// TestAMaterializeRefusesASymlinkAtTheProgramPath: the data
// directory is a directory an operator's work can touch. A symlink at the
// program's path is not a program the server wrote, and the server does not
// write through a link it did not make — it says so, and the file the link
// points at stays as it was.
func TestAMaterializeRefusesASymlinkAtTheProgramPath(t *testing.T) {
	bundle := aBundle(t, "linux-arm64", "the ffmpeg", "the ffprobe")

	dir := t.TempDir()

	ffmpegPath, _, err := bundle.Materialize(dir)
	if err != nil {
		t.Fatalf("materialising the bundle failed: %v", err)
	}

	outside := filepath.Join(t.TempDir(), "someone-elses-file")

	if err := os.WriteFile(outside, []byte("someone else's file"), 0644); err != nil {
		t.Fatalf("the test cannot write the file outside the data directory: %v", err)
	}

	if err := os.Remove(ffmpegPath); err != nil {
		t.Fatalf("the test cannot remove the program it materialized: %v", err)
	}

	if err := os.Symlink(outside, ffmpegPath); err != nil {
		t.Fatalf("the test cannot plant its symlink: %v", err)
	}

	if _, _, err := bundle.Materialize(dir); err == nil {
		t.Fatal("materializing with a symlink at the program's path reported no failure: the server is not writing its program through a link it did not make")
	}

	body, err := os.ReadFile(outside)
	if err != nil || string(body) != "someone else's file" {
		t.Errorf("the file the symlink points at is %q, want it untouched", string(body))
	}
}

// TestAMaterializeRefusesAFolderOtherAccountsCanWriteInto: the folder the server
// writes its programs into has one name, in the system's shared temp directory, and
// the server runs the programs from that folder every time it converts a recording.
// On a host with more than one account, the first account to name that folder owns
// it, and a folder every account can write into is a folder every account can put a
// program in for this server to run.
func TestAMaterializeRefusesAFolderOtherAccountsCanWriteInto(t *testing.T) {
	bundle := aBundle(t, "linux-amd64", "the ffmpeg", "the ffprobe")

	dir := filepath.Join(t.TempDir(), "rdio-scanner.ffmpeg")

	if err := os.Mkdir(dir, 0777); err != nil {
		t.Fatalf("the test cannot make the folder it was given: %v", err)
	}

	// Whatever this account's umask is, the folder has to be one every account on
	// the host can write into.
	if err := os.Chmod(dir, 0777); err != nil {
		t.Fatalf("the test cannot open the folder to every account: %v", err)
	}

	ffmpegPath, _, err := bundle.Materialize(dir)
	if err != nil {
		// Saying no is an answer the server already knows how to take: it converts
		// with the ffmpeg its host installs, and nothing is run out of the open folder.
		return
	}

	info, err := os.Stat(dir)
	if err != nil {
		t.Fatalf("the folder the server wrote its program into cannot be read: %v", err)
	}

	if open := info.Mode().Perm() & 0o077; open != 0 {
		t.Errorf("the server runs %s out of a folder mode %o, want a folder no other account on the host can write into",
			filepath.Base(ffmpegPath), info.Mode().Perm())
	}
}

// TestAMaterializeRefusesASymlinkAtTheFolder: the folder has one name in the
// system's shared temp directory, so any account on the host can name it
// first — including as a link to a folder of its own. A folder behind a
// link the server did not make is not a folder the server can own: under
// the account the documented install runs (root), a chmod follows the
// link and the folder the link points at stays under its own owner's
// control whatever the mode reads. The server says so, and writes nothing
// through the link.
func TestAMaterializeRefusesASymlinkAtTheFolder(t *testing.T) {
	bundle := aBundle(t, "linux-amd64", "the ffmpeg", "the ffprobe")

	base := t.TempDir()

	target := filepath.Join(base, "somewhere-else")

	if err := os.Mkdir(target, 0700); err != nil {
		t.Fatalf("the test cannot make the folder the link points at: %v", err)
	}

	link := filepath.Join(base, "rdio-scanner.ffmpeg")

	if err := os.Symlink(target, link); err != nil {
		t.Fatalf("the test cannot plant its symlink: %v", err)
	}

	if _, _, err := bundle.Materialize(link); err == nil {
		t.Fatal("materializing into a folder that is a symlink reported no failure: the server is not running its programs from a folder behind a link it did not make")
	}

	entries, err := os.ReadDir(target)
	if err != nil {
		t.Fatalf("the test cannot read the folder the link points at: %v", err)
	}

	if len(entries) != 0 {
		t.Errorf("the server wrote %d files through the link it did not make; the folder the link points at is to be left untouched", len(entries))
	}
}

// TestAMaterializeClosesAFolderItOwnsToEveryOtherAccount: a folder this
// account made but left open to every account is one the server can close.
// The server narrows a folder it owns to its own before it writes its
// programs into it, so no other account on the host can plant a program
// for this server to run — write permission on the folder is enough to
// replace a program inside it, and the program file's own mode and owner
// protect nothing once the folder is open.
func TestAMaterializeClosesAFolderItOwnsToEveryOtherAccount(t *testing.T) {
	bundle := aBundle(t, "linux-amd64", "the ffmpeg", "the ffprobe")

	dir := filepath.Join(t.TempDir(), "rdio-scanner.ffmpeg")

	if err := os.Mkdir(dir, 0777); err != nil {
		t.Fatalf("the test cannot make the folder: %v", err)
	}

	// Whatever this account's umask is, the folder has to start open to
	// every account: the narrowing is the server's answer, not the umask's.
	if err := os.Chmod(dir, 0777); err != nil {
		t.Fatalf("the test cannot open the folder to every account: %v", err)
	}

	if _, _, err := bundle.Materialize(dir); err != nil {
		t.Fatalf("materializing into a folder this account owns should succeed: %v", err)
	}

	info, err := os.Stat(dir)
	if err != nil {
		t.Fatalf("the folder the server wrote its programs into cannot be read: %v", err)
	}

	if info.Mode().Perm() != 0700 {
		t.Errorf("the folder is mode %o, want 0700: a folder the server runs its programs from is closed to every other account on the host",
			info.Mode().Perm())
	}
}

// TestAMaterializeMakesItsFolderOneNoOtherAccountCanWriteInto: the folder
// the server makes for itself is closed to every other account from the
// moment it exists, whatever the umask of the account that starts the
// server happened to be.
func TestAMaterializeMakesItsFolderOneNoOtherAccountCanWriteInto(t *testing.T) {
	bundle := aBundle(t, "linux-amd64", "the ffmpeg", "the ffprobe")

	dir := filepath.Join(t.TempDir(), "rdio-scanner.ffmpeg")

	if _, _, err := bundle.Materialize(dir); err != nil {
		t.Fatalf("materializing into a folder that does not exist yet should succeed: %v", err)
	}

	info, err := os.Stat(dir)
	if err != nil {
		t.Fatalf("the folder the server made cannot be read: %v", err)
	}

	if info.Mode().Perm() != 0700 {
		t.Errorf("the folder the server made is mode %o, want 0700: the server does not leave a folder another account can write into behind it",
			info.Mode().Perm())
	}
}
