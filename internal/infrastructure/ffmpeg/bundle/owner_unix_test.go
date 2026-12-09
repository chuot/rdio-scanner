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

//go:build unix

package bundle

import (
	"fmt"
	"os"
	"syscall"
	"testing"
	"time"
)

// folderInfo stands in for the os.Lstat result of a folder whose owner is
// named here, so the ownership answer can be shown for a folder another
// account owns without another account on this machine.
type folderInfo struct {
	mode os.FileMode
	sys  any
}

func (i folderInfo) Name() string       { return "rdio-scanner.ffmpeg" }
func (i folderInfo) Size() int64        { return 0 }
func (i folderInfo) Mode() os.FileMode  { return i.mode }
func (i folderInfo) ModTime() time.Time { return time.Time{} }
func (i folderInfo) IsDir() bool        { return true }
func (i folderInfo) Sys() any           { return i.sys }

// The refusal exists for the folder another account owns: its owner's write
// bit survives any chmod, whatever the mode reads, so the folder stays a
// folder that account can put a program in for this server to run. The
// refusal names both numbers — the folder's owner and the server's own uid —
// because between them they say whose folder the folder is.
func TestAFolderOwnedByAnotherAccountIsRefused(t *testing.T) {
	owner := os.Getuid() + 1

	err := refuseFolderOwnedByAnotherAccount(folderInfo{mode: 0777, sys: &syscall.Stat_t{Uid: uint32(owner)}})
	if err == nil {
		t.Fatal("a folder another account owns was not refused: its owner's write bit survives any chmod, whatever the mode reads")
	}

	want := fmt.Sprintf("the folder is owned by uid %d and the server runs as uid %d", owner, os.Getuid())

	if err.Error() != want {
		t.Errorf("refusal = %q, want %q: the folder's owner and the server's own uid are the two numbers the operator needs", err.Error(), want)
	}
}

// A folder this account owns is the folder the server may run its programs
// from: the mode half of the check narrows it, and the ownership check has
// nothing to refuse.
func TestAFolderThisAccountOwnsIsNotRefused(t *testing.T) {
	if err := refuseFolderOwnedByAnotherAccount(folderInfo{mode: 0777, sys: &syscall.Stat_t{Uid: uint32(os.Getuid())}}); err != nil {
		t.Errorf("a folder this account owns was refused: %v: the server runs as this account and may narrow the folder it owns", err)
	}
}

// A system that reports no owner has no answer to give: the ownership check
// passes everything, and the mode half of the check — the narrowing to 0700 —
// carries the rest. The refusal is never invented from a number nobody
// reported.
func TestAFolderWhoseOwnerTheSystemDoesNotNameIsNotRefusedByOwner(t *testing.T) {
	if err := refuseFolderOwnedByAnotherAccount(folderInfo{mode: 0777}); err != nil {
		t.Errorf("a folder whose owner the system does not name was refused by ownership: %v: a system that reports no uid has no owner to compare", err)
	}
}
