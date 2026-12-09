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
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

// A call re-posted to another server carries the radios it was heard on, and the server that
// receives it files what that hop said about them. These journeys put one call through a hop
// between two servers of this build and read back what the receiving server stored, and what it
// would answer a listening screen with: a call whose radios arrive unnamed is a call a listener
// sees as radio 0, whatever the capture that recorded it called them.

const (
	hopSenderKey   = "the-credential-the-recording-server-reposts-with"
	hopReceiverKey = "the-credential-the-receiving-server-accepts"
	hopListener    = "listening-on-the-receiving-side"
)

// hopUnit is a radio the receiving server already has on its system.
type hopUnit struct {
	label string
	ref   int
}

// namedUnitHop is the pair of servers one forwarded call travels between, with the address the
// recording server re-posts to.
type namedUnitHop struct {
	sender   *journeyServer
	receiver *journeyServer
	address  string
}

// startNamedUnitHop starts both servers and files what each needs to hold a hop: the recording
// server has the system and talkgroup the call was heard on and a credential its configuration may
// re-post with; the receiving server has the same system and talkgroup, the radios named in
// receiverUnits, the auto-populate switch the journey asks for, and a credential that lets the
// sender's post in. The receiving server answers on a listener of its own, so the re-post travels a
// real socket to a server that answers it rather than to a port nobody is holding.
func startNamedUnitHop(t *testing.T, autoPopulate bool, receiverUnits ...hopUnit) namedUnitHop {
	t.Helper()

	sender := journeyServerIn(t, t.TempDir())
	receiver := journeyServerIn(t, t.TempDir())

	seedUploadTarget(t, sender.db, 0, hopSenderKey)
	seedUploadTarget(t, receiver.db, 0, hopReceiverKey)

	// The receiving server's system is the one a forwarded call lands on, and the auto-populate
	// switch is the only configuration these journeys vary: it is written on both the server-wide
	// option and the system's own flag, so that the journey decides it rather than inheriting the
	// default.
	seed(t, receiver.db, seedStatement{
		query: `INSERT INTO "options" ("key", "value") VALUES ('autoPopulate', ?)`,
		args:  []any{strconv.FormatBool(autoPopulate)},
	})

	for _, unit := range receiverUnits {
		seed(t, receiver.db, seedStatement{
			query: `INSERT INTO "units" ("label", "order", "systemId", "unitRef") VALUES (?, 0, 1, ?)`,
			args:  []any{unit.label, unit.ref},
		})
	}

	// A listener credential on the receiving server, so a journey can ask the question a listening
	// screen asks: which radios does this call name.
	seed(t, receiver.db, seedStatement{
		query: `INSERT INTO "accesses" ("code", "ident", "order", "systems") VALUES (?, 'Receiving side listener', 0, '"*"')`,
		args:  []any{hopListener},
	})

	// The receiving server answers on a listener of its own before either server starts, because a
	// server reads its downstreams once and holds them: the address the call is re-posted to has to
	// be a row of the recording server's configuration by the time it starts.
	endpoint := httptest.NewServer(receiver.server)
	t.Cleanup(endpoint.Close)

	seed(t, sender.db, seedStatement{
		query: `INSERT INTO "downstreams" ("apikey", "disabled", "order", "systems", "url") VALUES (?, 0, 0, '"*"', ?)`,
		args:  []any{hopReceiverKey, endpoint.URL},
	})

	if err := sender.server.Start(context.Background()); err != nil {
		t.Fatalf("starting the recording server: %v", err)
	}

	if err := receiver.server.Start(context.Background()); err != nil {
		t.Fatalf("starting the receiving server: %v", err)
	}

	return namedUnitHop{sender: sender, receiver: receiver, address: endpoint.URL}
}

// uploadRecordingNamingRadios posts a recording naming the radios it was heard on and the channels
// it was measured on, the way a capture client posts one: the references, the instants, and the
// names the capture gave them.
func uploadRecordingNamingRadios(t *testing.T, hop namedUnitHop, filename string, units string, frequencies string) {
	t.Helper()

	answered := hop.sender.uploadRecording(t, uploadedRecording{
		key:         hopSenderKey,
		systemRef:   10001,
		talkgroup:   1514000,
		filename:    filename,
		audio:       recording(2048),
		at:          time.Now().Add(-time.Minute),
		units:       units,
		frequencies: frequencies,
	})

	if answered.Code != http.StatusOK {
		t.Fatalf("the recording was answered %d: %s", answered.Code, answered.Body.String())
	}
}

// filedRadios reads the radios one server filed on the calls it holds, as "reference@position"
// text in a fixed order: what the call history carries, and what a listening screen is handed.
func filedRadios(t *testing.T, db *sql.DB) string {
	t.Helper()

	rows, err := db.Query(`SELECT "unitRef", "offset" FROM "callUnits" ORDER BY "callId", "unitRef"`)
	if err != nil {
		t.Fatalf("reading the filed radios: %v", err)
	}

	defer rows.Close()

	filed := []string{}

	for rows.Next() {
		var ref int64
		var offset float64

		if err := rows.Scan(&ref, &offset); err != nil {
			t.Fatalf("reading a filed radio: %v", err)
		}

		filed = append(filed, fmt.Sprintf("%d@%.1f", ref, offset))
	}

	if err := rows.Err(); err != nil {
		t.Fatalf("reading the filed radios: %v", err)
	}

	return strings.Join(filed, ",")
}

// knownRadios reads the radios one server's system catalog holds, as "reference=name" text in a
// fixed order: what a listening screen resolves a radio number to.
func knownRadios(t *testing.T, db *sql.DB) string {
	t.Helper()

	rows, err := db.Query(`SELECT "unitRef", "label" FROM "units" ORDER BY "unitRef"`)
	if err != nil {
		t.Fatalf("reading the known radios: %v", err)
	}

	defer rows.Close()

	known := []string{}

	for rows.Next() {
		var ref int64
		var label string

		if err := rows.Scan(&ref, &label); err != nil {
			t.Fatalf("reading a known radio: %v", err)
		}

		known = append(known, fmt.Sprintf("%d=%s", ref, label))
	}

	if err := rows.Err(); err != nil {
		t.Fatalf("reading the known radios: %v", err)
	}

	return strings.Join(known, ",")
}

// measuredChannels reads what one server stored about the channels a call was heard on, as
// "channel@position=level,errors,spikes" text in a fixed order.
func measuredChannels(t *testing.T, db *sql.DB) string {
	t.Helper()

	rows, err := db.Query(`SELECT "frequency", "offset", "dbm", "errors", "spikes" FROM "callFrequencies" ORDER BY "callId", "frequency", "offset"`)
	if err != nil {
		t.Fatalf("reading the measured channels: %v", err)
	}

	defer rows.Close()

	measured := []string{}

	for rows.Next() {
		var frequency int64
		var offset float64
		var dbm float64
		var errors int64
		var spikes int64

		if err := rows.Scan(&frequency, &offset, &dbm, &errors, &spikes); err != nil {
			t.Fatalf("reading a measured channel: %v", err)
		}

		measured = append(measured, fmt.Sprintf("%d@%.1f=%d,%d,%d", frequency, offset, int(dbm), errors, spikes))
	}

	if err := rows.Err(); err != nil {
		t.Fatalf("reading the measured channels: %v", err)
	}

	return strings.Join(measured, ",")
}

// waitForFiledRadios waits for the receiving server to have filed the radios of a call it was sent:
// a re-post is fire-and-forget, so what completes the hop is the row the receiving server writes
// rather than the answer to the upload.
func waitForFiledRadios(t *testing.T, srv *journeyServer, want string) {
	t.Helper()

	deadline := time.Now().Add(10 * time.Second)

	for {
		got := filedRadios(t, srv.db)

		if got == want {
			return
		}

		if time.Now().After(deadline) {
			t.Fatalf("the receiving server filed %q, want %q", got, want)
		}

		time.Sleep(50 * time.Millisecond)
	}
}

// waitForStoredCall waits for the receiving server to have stored a call it was sent, which is what
// a journey that expects nothing beside the call waits for before it says there is nothing beside
// it.
func waitForStoredCall(t *testing.T, srv *journeyServer) {
	t.Helper()

	deadline := time.Now().Add(10 * time.Second)

	for {
		if countRows(t, srv.db, `SELECT COUNT(*) FROM "calls"`) >= 1 {
			return
		}

		if time.Now().After(deadline) {
			t.Fatal("the receiving server stored no call")
		}

		time.Sleep(50 * time.Millisecond)
	}
}

// reportedRadios asks the receiving server what a listener is told about the radios one of its
// calls names: the sources of the call clip, which is what the listening screen resolves a radio
// number and name from.
func reportedRadios(t *testing.T, srv *journeyServer, callID uint64) any {
	t.Helper()

	answer := srv.codeRequest(http.MethodGet, historyCallPath(callID), hopListener, "")
	if answer.Code != http.StatusOK {
		t.Fatalf("the call clip was answered %d: %s", answer.Code, answer.Body.String())
	}

	var clip map[string]any

	if err := json.Unmarshal(answer.Body.Bytes(), &clip); err != nil {
		t.Fatalf("reading the call clip: %v", err)
	}

	return clip["sources"]
}

// A call re-posted to a server that has never heard of its radios: the references, the positions,
// and the names the capture gave them all travel, and the receiving server files them.
func TestAForwardedCallNamesTheRadiosItHeardOnTheServerThatReceivesIt(t *testing.T) {
	hop := startNamedUnitHop(t, true)

	uploadRecordingNamingRadios(t, hop, "hop-named-radios.wav",
		`[{"unitRef":101,"pos":1.5,"label":"Dispatch 101"},{"src":102,"tag":"Dispatch 102","pos":2.5}]`,
		`[{"freq":1514000,"pos":1.5,"dbm":72,"errorCount":1,"spikeCount":2}]`,
	)

	// The recording server filed the radios it was told about, at the positions it was told they
	// spoke: an upload naming its own radios stores those references rather than 0.
	if got, want := filedRadios(t, hop.sender.db), "101@1.5,102@2.5"; got != want {
		t.Errorf("the recording server filed %q, want %q", got, want)
	}

	waitForFiledRadios(t, hop.receiver, "101@1.5,102@2.5")

	// The names travelled with the references. The receiving server had never heard of either radio,
	// and the hop carried the names the capture gave them, which auto-populate files on the system
	// the call landed on.
	if got, want := knownRadios(t, hop.receiver.db), "101=Dispatch 101,102=Dispatch 102"; got != want {
		t.Errorf("the receiving server knows %q after a forwarded call, want %q", got, want)
	}

	// A listener is told the reference and position of each radio the call was heard on, and never a
	// radio numbered 0.
	compareCanonical(t, "the radios the receiving server names for the forwarded call",
		json.RawMessage(`[{"pos":1.5,"src":101},{"pos":2.5,"src":102}]`),
		reportedRadios(t, hop.receiver, 1),
	)

	// The measurement of the channel travelled with the call: the channel, the position, the level
	// it was heard at, and the errors and spikes counted on it.
	if got, want := measuredChannels(t, hop.sender.db), "1514000@1.5=72,1,2"; got != want {
		t.Errorf("the recording server stored %q, want %q", got, want)
	}

	if got, want := measuredChannels(t, hop.receiver.db), "1514000@1.5=72,1,2"; got != want {
		t.Errorf("the receiving server stored %q, want %q", got, want)
	}

	hop.sender.stop(t)
	hop.receiver.stop(t)

	assertEveryServerLogEntry(t, hop.receiver.db)
}

// A call re-posted to a server that adds no radios to its systems: the references still travel, and
// the receiving server still files them, while its catalog stays as its administrator left it.
func TestAForwardedCallNamesItsRadiosWhenTheReceivingServerAddsNoRadios(t *testing.T) {
	hop := startNamedUnitHop(t, false)

	uploadRecordingNamingRadios(t, hop, "hop-named-radios-no-autopopulate.wav",
		`[{"unitRef":101,"pos":1.5,"label":"Dispatch 101"},{"unitRef":102,"pos":2.5,"label":"Dispatch 102"}]`,
		``,
	)

	waitForFiledRadios(t, hop.receiver, "101@1.5,102@2.5")

	if got, want := knownRadios(t, hop.receiver.db), ""; got != want {
		t.Errorf("the receiving server knows %q after a forwarded call, want no radio added to a system whose auto-populate is switched off", got)
	}

	compareCanonical(t, "the radios the receiving server names for the forwarded call",
		json.RawMessage(`[{"pos":1.5,"src":101},{"pos":2.5,"src":102}]`),
		reportedRadios(t, hop.receiver, 1),
	)

	hop.sender.stop(t)
	hop.receiver.stop(t)
}

// A call re-posted to a server that already names one of its radios: the name the hop carried is
// not written over the name the administrator filed.
func TestAForwardedRadioNameDoesNotRenameTheRadioTheReceivingServerAlreadyNames(t *testing.T) {
	hop := startNamedUnitHop(t, true, hopUnit{label: "Site radio 101", ref: 101})

	uploadRecordingNamingRadios(t, hop, "hop-renaming-radio.wav",
		`[{"unitRef":101,"pos":1.5,"label":"Dispatch 101"}]`,
		``,
	)

	waitForFiledRadios(t, hop.receiver, "101@1.5")

	if got, want := knownRadios(t, hop.receiver.db), "101=Site radio 101"; got != want {
		t.Errorf("the receiving server knows %q after a forwarded call naming the same radio Dispatch 101, want %q", got, want)
	}

	hop.sender.stop(t)
	hop.receiver.stop(t)
}

// A call whose unit entries name no reference names no radio: neither server files a radio numbered
// 0 for it, and a listener is told no radios at all rather than a radio 0.
func TestAForwardedCallNamingNoRadioFilesNoRadio(t *testing.T) {
	hop := startNamedUnitHop(t, true)

	uploadRecordingNamingRadios(t, hop, "hop-nameless-radios.wav",
		`[{"pos":1.5},{"label":"Dispatch 101"},{"unitRef":0,"offset":2.5},{"src":-1}]`,
		``,
	)

	waitForStoredCall(t, hop.receiver)
	time.Sleep(200 * time.Millisecond)

	if got := filedRadios(t, hop.sender.db); got != "" {
		t.Errorf("the recording server filed %q, want no radio for entries naming no reference", got)
	}

	if got := filedRadios(t, hop.receiver.db); got != "" {
		t.Errorf("the receiving server filed %q, want no radio for entries naming no reference", got)
	}

	if got := reportedRadios(t, hop.receiver, 1); got != nil {
		t.Errorf("a listener is told %v about a call that names no radio, want nothing", got)
	}

	hop.sender.stop(t)
	hop.receiver.stop(t)
}

// A call re-posted with a channel that was never measured: the receiving server stores it as a
// channel with no level, the same reading it stored on the server that recorded it.
func TestAForwardedChannelThatWasNeverMeasuredArrivesWithNoLevel(t *testing.T) {
	hop := startNamedUnitHop(t, false)

	uploadRecordingNamingRadios(t, hop, "hop-unmeasured-channel.wav",
		``,
		`[{"freq":1514000,"pos":1.5}]`,
	)

	if got, want := measuredChannels(t, hop.sender.db), "1514000@1.5=0,0,0"; got != want {
		t.Errorf("the recording server stored %q, want %q", got, want)
	}

	waitForStoredCall(t, hop.receiver)
	time.Sleep(200 * time.Millisecond)

	if got, want := measuredChannels(t, hop.receiver.db), "1514000@1.5=0,0,0"; got != want {
		t.Errorf("the receiving server stored %q, want %q", got, want)
	}

	hop.sender.stop(t)
	hop.receiver.stop(t)
}
