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

package acceptance

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The mcp_server ini key is disregarded on read and unwritten on save. Only the
// binary's entry point reads an ini file, so the proof runs the built server as a
// process. The read side compares servers rather than pinning one answer, because
// the endpoint is not served yet and is served once the surface is built for every
// deployment; the key must change nothing about either state.

// TestTheMcpIniKeyChangesNothingAboutTheServedState starts three servers: a control
// whose ini file holds no mcp_server key, and one each whose file holds it on and
// off. The key changes nothing, so every variant answers the endpoint and an unknown
// path exactly the way the control does.
func TestTheMcpIniKeyChangesNothingAboutTheServedState(t *testing.T) {
	exe := buildServerBinary(t)

	control := aServerOverAnIni(t, exe, "")
	turnedOn := aServerOverAnIni(t, exe, "mcp_server = true\n")
	turnedOff := aServerOverAnIni(t, exe, "mcp_server = false\n")

	for _, variant := range []struct {
		key  string
		addr string
	}{
		{"mcp_server = true", turnedOn},
		{"mcp_server = false", turnedOff},
	} {
		for _, path := range []string{"/mcp", "/a/path/that/is/not/an/endpoint"} {
			want := theAnswerTo(t, control, path)
			got := theAnswerTo(t, variant.addr, path)

			if got.Code != want.Code || !bytes.Equal(got.body, want.body) {
				t.Fatalf("an ini holding %s answers %s with %d and %q, where an ini holding no such key "+
					"answers %d and %q: the key changes nothing about the served state",
					variant.key, path, got.Code, firstLinesOf(got.body), want.Code, firstLinesOf(want.body))
			}
		}
	}
}

// TestConfigSaveWritesNoMcpServerLine runs the built server's -config_save over a
// deployment whose ini file holds the key and reads the file the save writes. The
// save reads the file and rewrites it from the settings the server holds; the key
// is not among the settings the server reads, so it is not among the settings the
// save writes either, and it drains out of the file instead of carrying forward.
func TestConfigSaveWritesNoMcpServerLine(t *testing.T) {
	exe := buildServerBinary(t)

	base := t.TempDir()

	iniPath := filepath.Join(base, "rdio-scanner.ini")

	if err := os.WriteFile(iniPath, []byte("mcp_server = true\n"), 0o644); err != nil {
		t.Fatalf("writing the deployment's ini file: %v", err)
	}

	out, err := exec.Command(exe, "-base_dir", base, "-config_save").CombinedOutput()
	if err != nil {
		t.Fatalf("running -config_save over the deployment: %v\n%s", err, out)
	}

	saved, err := os.ReadFile(iniPath)
	if err != nil {
		t.Fatalf("reading the ini the save wrote: %v", err)
	}

	if strings.Contains(string(saved), "mcp_server") {
		t.Fatalf("the ini the save wrote =\n%q\nwant no mcp_server line: a save over a deployment that "+
			"holds the key writes no key, so the key drains out of the file", string(saved))
	}

	// The save ran and wrote the settings every save writes, so the missing key is
	// the save dropping it and not the save never running.
	if !strings.Contains(string(saved), "db_type") || !strings.Contains(string(saved), "listen") {
		t.Fatalf("the ini the save wrote =\n%q\nwant the settings every save writes: a save that never "+
			"ran would leave the key in place, and the check above would pass for the wrong reason", string(saved))
	}
}

// aServerOverAnIni starts the built server over a deployment whose ini file holds the
// given content, waits until it answers, and hands back the address it answers on. An
// empty content leaves the deployment without an ini file, the state a fresh
// deployment starts in.
func aServerOverAnIni(t *testing.T, exe, ini string) string {
	t.Helper()

	base := t.TempDir()

	if ini != "" {
		if err := os.WriteFile(filepath.Join(base, "rdio-scanner.ini"), []byte(ini), 0o644); err != nil {
			t.Fatalf("writing the deployment's ini file: %v", err)
		}
	}

	_, _, _, addr := startServerBinary(t, exe, base, aFreeTCPPort(t))

	waitForServerAnswer(t, addr)

	return "http://" + addr
}

// journeyAnswer is what the running server answered a path with.
type journeyAnswer struct {
	Code int
	body []byte
}

// theAnswerTo asks the running server for one path and keeps the whole answer.
func theAnswerTo(t *testing.T, base, path string) journeyAnswer {
	t.Helper()

	resp, err := http.Get(base + path)
	if err != nil {
		t.Fatalf("asking the running server for %s: %v", path, err)
	}

	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("reading the answer to %s: %v", path, err)
	}

	return journeyAnswer{Code: resp.StatusCode, body: body}
}

// firstLinesOf is the opening of an answer, for a failure message an operator can read.
func firstLinesOf(body []byte) string {
	lines := strings.Split(strings.TrimSpace(string(body)), "\n")

	if len(lines) > 3 {
		lines = lines[:3]
	}

	return strings.Join(lines, " | ")
}
