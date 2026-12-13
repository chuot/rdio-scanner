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
	"database/sql"
	"errors"
	"net"
	"net/http"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"rdio-scanner/internal/infrastructure/persistence"
)

// the shutdown journey is the only journey running the server as a subprocess:
// interrupt handling is the process ending itself, invisible to an in-process server.

// secondSignalWindow is how long the second interrupt may take: forcing the exit
// exists so the operator never sits through the hang again.
const secondSignalWindow = 2 * time.Second

// TestTheFirstInterruptStopsTheServerCleanly covers the half of the interrupt journey
// the server already answers: the first interrupt shuts every address down, says its
// departure, records the stop, and the process ends by running out of work.
func TestTheFirstInterruptStopsTheServerCleanly(t *testing.T) {
	base := t.TempDir()

	port := aFreeTCPPort(t)

	exe := buildServerBinary(t)

	console, cmd, ended, _ := startServerBinary(t, exe, base, port)

	if err := cmd.Process.Signal(syscall.SIGINT); err != nil {
		t.Fatalf("sending the interrupt: %v", err)
	}

	select {
	case err := <-ended:
		if err != nil {
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 0 {
				t.Fatalf("the process ended with %v, want a clean exit after the interrupt", err)
			}
		}

	case <-time.After(60 * time.Second):
		t.Fatal("the server did not stop after the interrupt")
	}

	if !strings.Contains(console.String(), "the server stopped") {
		t.Errorf("the terminal holds %q, want the stop said on it", console.String())
	}
}

// TestASecondInterruptEndsAServerThatCannotStop covers a stop that cannot finish,
// which leaves the operator with a running server and no answer: a second interrupt
// within its window ends the process and says so on the operator's terminal.
func TestASecondInterruptEndsAServerThatCannotStop(t *testing.T) {
	base := t.TempDir()

	port := aFreeTCPPort(t)

	exe := buildServerBinary(t)

	console, cmd, ended, _ := startServerBinary(t, exe, base, port)

	// the locked database forces the stop that cannot finish: the stop's last log write
	// sits on the lock.
	db := lockTheServerLog(t, base)
	defer db.Close()

	if err := cmd.Process.Signal(syscall.SIGINT); err != nil {
		t.Fatalf("sending the first interrupt: %v", err)
	}

	// the pause is the stop's own travel to the write it cannot make; the assertion below
	// measures from the second signal, not from this pause.
	time.Sleep(500 * time.Millisecond)

	if err := cmd.Process.Signal(syscall.SIGINT); err != nil {
		t.Fatalf("sending the second interrupt: %v", err)
	}

	asked := time.Now()

	select {
	case err := <-ended:
		if elapsed := time.Since(asked); elapsed > secondSignalWindow {
			t.Fatalf("the process ended %s after the second interrupt, want it ended within %s: "+
				"the second interrupt is ignored today, and the operator's next press is SIGKILL",
				elapsed.Round(time.Millisecond), secondSignalWindow)
		}

		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 1 {
			t.Errorf("the process ended with %v, want exit status 1 from the forced end", err)
		}

	case <-time.After(secondSignalWindow + 30*time.Second):
		t.Fatal("the process did not end after the second interrupt, want it ended within 2 seconds with a console line")
	}

	if !strings.Contains(console.String(), "ending the process") {
		t.Errorf("the terminal holds %q, want the second interrupt said on it", console.String())
	}
}

// TestAServerStartThatLostThePortRaceRetriesOnANewPort covers the gap between the
// test reserving a port and the subprocess binding it: a port taken in the gap ends
// the subprocess before it answers, and the start must retry on a new port rather
// than hand the journey a server that is already dead.
func TestAServerStartThatLostThePortRaceRetriesOnANewPort(t *testing.T) {
	exe := buildServerBinary(t)

	base := t.TempDir()

	// the squatter holds the reserved port: the subprocess's bind loses the race
	// and the process ends before it answers.
	squatter, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("taking the reserved port: %v", err)
	}

	defer squatter.Close()

	_, port, err := net.SplitHostPort(squatter.Addr().String())
	if err != nil {
		t.Fatalf("reading the reserved port: %v", err)
	}

	console, _, ended, addr := startServerBinary(t, exe, base, port)

	if addr == "127.0.0.1:"+port {
		t.Fatalf("the server answers on %s, the port the squatter holds: the start did not retry "+
			"the bind that lost the race:\n%s", addr, console)
	}

	select {
	case err := <-ended:
		t.Fatalf("the server ended before it answered (%v): the start did not retry the bind that "+
			"lost the race:\n%s", err, console)

	default:
	}

	resp, err := http.Get("http://" + addr)
	if err != nil {
		t.Fatalf("asking the retried server: %v", err)
	}

	resp.Body.Close()
}

// buildServerBinary builds the command exactly the way the deployment builds it.
func buildServerBinary(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()

	exe := filepath.Join(dir, "rdio-scanner")

	build := exec.Command("go", "build", "-o", exe, "rdio-scanner/cmd/rdio-scanner")

	out, err := build.CombinedOutput()
	if err != nil {
		t.Fatalf("building the server binary: %v\n%s", err, out)
	}

	return exe
}

// startServerBinary starts the built server on a folder the test owns, reads its
// terminal into a multi-goroutine buffer, and hands back the channel the process's
// ending arrives on. The server answers before the function returns: the port the
// test reserved is a moment, not a hold, and a port taken between the reservation
// and the subprocess's bind ends the subprocess before it answers — a start that
// lost the race retries on a new port, so a lost race costs a restart and not a
// failed journey.
func startServerBinary(t *testing.T, exe, base, port string) (*lockedBuffer, *exec.Cmd, chan error, string) {
	t.Helper()

	// a reserved port can be taken in the gap before the subprocess binds it;
	// two more tries cover the gap without turning a start that fails for its
	// own reasons into a long one.
	const attempts = 3

	for attempt := 1; ; attempt++ {
		addr := "127.0.0.1:" + port

		console := &lockedBuffer{}

		cmd := exec.Command(exe, "-base_dir", base, "-listen", addr)

		cmd.Stdout = console
		cmd.Stderr = console

		if err := cmd.Start(); err != nil {
			t.Fatalf("starting the server binary: %v", err)
		}

		ended := make(chan error, 1)

		// done closes when Wait returns: the readiness watch and the cleanup net
		// below see the ending without consuming the error the journeys read from
		// ended.
		done := make(chan struct{})

		go func() {
			ended <- cmd.Wait()

			close(done)
		}()

		t.Cleanup(func() {
			// the journeys end the process themselves; this net covers an early failure,
			// so no built server outlives the test that started it.
			if cmd.Process != nil {
				_ = cmd.Process.Kill()
			}

			select {
			case <-done:

			case <-time.After(30 * time.Second):
			}
		})

		if theServerAnswers(t, done, addr) {
			return console, cmd, ended, addr
		}

		if attempt >= attempts {
			t.Fatalf("the server did not answer on %s after %d starts: %s", addr, attempts, console)
		}

		// the process ended before it answered: the port was taken in the gap
		// between the reservation and the bind. The next start reserves a new
		// port.
		port = aFreeTCPPort(t)
	}
}

// theServerAnswers waits for the server to take connections on addr and reports
// whether it did: the journey's first fact, a server that never answered cannot be
// interrupted. The check is an HTTP request and not a bare dial, because a bare
// dial is answered by whatever holds the port — the very squatter that ends the
// subprocess — while a request the server cannot answer fails, and the watch on
// the process's ending sees the bind that lost the race. A process that ends
// before it answered has lost the race for its port and the start retries; a
// process alive but silent past the wait is a failure the retry cannot fix, and
// the journey fails where it stands.
func theServerAnswers(t *testing.T, done chan struct{}, addr string) bool {
	t.Helper()

	// the squatter holds the connection open without answering it, so a probe
	// that gets no answer gives up quickly and lets the watch see the end.
	client := &http.Client{Timeout: 2 * time.Second}

	deadline := time.Now().Add(60 * time.Second)

	for {
		select {
		case <-done:
			return false

		default:
		}

		resp, err := client.Get("http://" + addr)
		if err == nil {
			resp.Body.Close()

			return true
		}

		if time.Now().After(deadline) {
			t.Fatalf("the server never answered on %s", addr)
		}

		time.Sleep(50 * time.Millisecond)
	}
}

// lockTheServerLog takes and holds the exclusive lock on the database the server
// writes its log into, so every stop log write sits on it: the stop that cannot finish.
func lockTheServerLog(t *testing.T, base string) *sql.DB {
	t.Helper()

	db, err := persistence.Open(persistence.Settings{
		Dialect:  persistence.DialectSqlite,
		FilePath: filepath.Join(base, "rdio-scanner.db"),
	})
	if err != nil {
		t.Fatalf("opening the server's database: %v", err)
	}

	if _, err := db.Exec("BEGIN EXCLUSIVE"); err != nil {
		db.Close()

		t.Fatalf("locking the server's database: %v", err)
	}

	return db
}

// aFreeTCPPort gives back an OS-assigned free port for the built server to bind.
// The reservation is a moment, not a hold: the port can be taken before the
// subprocess binds it, and a start that lost the race retries on a new port.
func aFreeTCPPort(t *testing.T) string {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("finding a free port: %v", err)
	}

	defer listener.Close()

	_, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatalf("reading the free port: %v", err)
	}

	return port
}

// lockedBuffer is a console a test can read from more than one goroutine at a time.
type lockedBuffer struct {
	mutex sync.Mutex
	buf   bytes.Buffer
}

func (buffer *lockedBuffer) Write(b []byte) (int, error) {
	buffer.mutex.Lock()
	defer buffer.mutex.Unlock()

	return buffer.buf.Write(b)
}

func (buffer *lockedBuffer) String() string {
	buffer.mutex.Lock()
	defer buffer.mutex.Unlock()

	return buffer.buf.String()
}
