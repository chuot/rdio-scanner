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

package app

import (
	"bytes"
	"database/sql"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"
)

// TestASigtermStopsTheServerTheWayTheInterruptStopsIt is the container stop:
// an orchestrator stops a container with SIGTERM, and the server has to hear
// it the way it hears Ctrl-C. The harness runs the real binary — the signal
// path under test is the server's own — waits until the server answers, signals
// it, and reads the stop back from what the deployment leaves behind: the stop
// line in the database log, the claim file released, and the process exited on
// its own rather than killed by the signal. The stop's order puts the database
// close between the log line and the claim release, so the two observations
// bracket it.
func TestASigtermStopsTheServerTheWayTheInterruptStopsIt(t *testing.T) {
	dir := t.TempDir()

	address := aPortNoOneIsAnsweringOn(t)

	command := exec.Command(theServerBuiltFromSource(t),
		"-base_dir", dir,
		"-db_file", "server.db",
		"-listen", address,
	)

	// The banner goes to the terminal and the announcement to the error stream;
	// both streams are kept for the failure reading.
	output := &bytes.Buffer{}

	command.Stdout = output
	command.Stderr = output

	if err := command.Start(); err != nil {
		t.Fatalf("the server could not be started: %v", err)
	}

	waited := make(chan error, 1)

	go func() { waited <- command.Wait() }()

	t.Cleanup(func() { _ = command.Process.Kill() })

	// The signal watcher is registered before the first listener binds, so a
	// server answering on its port has the signal path ready.
	deadline := time.Now().Add(60 * time.Second)

	for {
		connection, err := net.DialTimeout("tcp", address, time.Second)

		if err == nil {
			connection.Close()

			break
		}

		select {
		case waitedErr := <-waited:
			t.Fatalf("the server died before it answered: %v\n%s", waitedErr, output.String())
		default:
		}

		if time.Now().After(deadline) {
			t.Fatalf("the server never answered on %s\n%s", address, output.String())
		}

		time.Sleep(100 * time.Millisecond)
	}

	if err := command.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatalf("the signal could not be sent to the server: %v", err)
	}

	// The stop bounds itself at ten seconds; the wait carries a margin over it.
	select {
	case <-waited:
	case <-time.After(30 * time.Second):
		t.Fatal("the server did not exit after the signal")
	}

	state := command.ProcessState

	if !state.Exited() {
		t.Errorf("the process died to the signal rather than exiting on its own: %s", state)
	} else if code := state.ExitCode(); code != 0 {
		t.Errorf("the server exited %d after the signal, want 0\n%s", code, output.String())
	}

	// The stop line is the last entry the server writes to its own log view,
	// written before the database closes and the claim is released after it.
	database, err := sql.Open("sqlite", filepath.Join(dir, "server.db"))
	if err != nil {
		t.Fatalf("the database the server wrote cannot be opened: %v", err)
	}

	defer database.Close()

	var stops int

	if err := database.QueryRow(`SELECT COUNT(*) FROM "logs" WHERE "message" = 'the server stopped'`).Scan(&stops); err != nil {
		t.Fatalf("the server log cannot be read: %v", err)
	}

	if stops == 0 {
		t.Error("the database log carries no stop entry, want the line the interrupt writes")
	}

	claim := filepath.Join(dir, "server.lock")

	if _, err := os.Lstat(claim); err == nil {
		t.Error("the claim file is still there after the stop, want it released")
	} else if !os.IsNotExist(err) {
		t.Errorf("the claim file cannot be read: %v", err)
	}
}

// theServerBuiltFromSource builds the server binary the harness runs: the
// signal path under test is the binary's own, so the harness runs the product
// rather than a test double of it.
func theServerBuiltFromSource(t *testing.T) string {
	t.Helper()

	goTool, err := exec.LookPath("go")
	if err != nil {
		goTool = filepath.Join(runtime.GOROOT(), "bin", "go")
	}

	// This file sits in the composition root's package folder, three levels
	// below the module root the build command runs from.
	_, source, _, _ := runtime.Caller(0)

	root := filepath.Dir(filepath.Dir(filepath.Dir(source)))

	name := "rdio-scanner"

	if runtime.GOOS == "windows" {
		name += ".exe"
	}

	binary := filepath.Join(t.TempDir(), name)

	build := exec.Command(goTool, "build", "-o", binary, "./cmd/rdio-scanner")
	build.Dir = root

	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("the server binary could not be built: %v\n%s", err, out)
	}

	return binary
}

// aPortNoOneIsAnsweringOn asks the operating system for a port nothing
// listens on and lets it go, the standard way a test picks a listening address.
func aPortNoOneIsAnsweringOn(t *testing.T) string {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("a free port could not be found: %v", err)
	}

	address := listener.Addr().String()

	listener.Close()

	return address
}
