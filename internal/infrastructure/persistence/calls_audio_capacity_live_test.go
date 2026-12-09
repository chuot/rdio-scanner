//go:build live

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

package persistence

// A recording past the 65,535 bytes a MariaDB or MySQL blob column stops at,
// stored and read back through the same adapters the server runs: the call a
// fresh deployment takes from its upload endpoints, and the startup of a
// deployment whose calls table was already written with the narrow column,
// which the migration pass has to widen before the deployment stores another
// recording.

import (
	"bytes"
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	"rdio-scanner/internal/domain"
)

// largeRecordingBytes is 16 times past the 65,535-byte cap of a blob column:
// about a four-minute call at the rate an ingest client writes, and far under
// the largest recording the server accepts.
const largeRecordingBytes = 1 << 20

func TestSaveCallLiveOnMariaDBKeepsEveryByteOfALargeRecording(t *testing.T) {
	db, systemID, talkgroupID := liveAudioDeployment(t, DialectMariadb)

	call := largeAudioCall(systemID, talkgroupID)

	calls := NewCalls(db, DialectMariadb)

	saved, err := calls.SaveCall(context.Background(), call)
	if err != nil {
		t.Fatalf("SaveCall of a %d KiB recording: %v", largeRecordingBytes/1024, err)
	}

	found, err := calls.GetCall(context.Background(), saved.ID)
	if err != nil {
		t.Fatalf("GetCall: %v", err)
	}

	if !bytes.Equal(found.Audio, call.Audio) {
		t.Errorf("the stored recording reads back %d bytes, want the whole %d KiB it was saved as", len(found.Audio), largeRecordingBytes/1024)
	}

	if found.AudioLength != call.AudioLength {
		t.Errorf("the stored recording reads %s long, want %s", found.AudioLength, call.AudioLength)
	}
}

func TestMigrateLiveOnMariaDBWidensTheCallAudioColumnOfAnExistingDeployment(t *testing.T) {
	db, systemID, talkgroupID := liveAudioDeployment(t, DialectMariadb)

	// Reproduce the calls table a deployment written before the column was
	// wide still holds.
	mustExec(t, db, `ALTER TABLE "calls" MODIFY "audio" blob NOT NULL`)

	if err := Migrate(context.Background(), db, DialectMariadb, fixedClock{migrationInstant}, nil); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	if declared := liveDeclaredAudioType(t, db); declared != "longblob" {
		t.Fatalf(`the startup pass left "calls"."audio" as %s; an existing deployment keeps refusing or truncating every recording past 64 KiB until the pass widens the column`, declared)
	}

	call := largeAudioCall(systemID, talkgroupID)

	calls := NewCalls(db, DialectMariadb)

	saved, err := calls.SaveCall(context.Background(), call)
	if err != nil {
		t.Fatalf("SaveCall after the startup pass: %v", err)
	}

	found, err := calls.GetCall(context.Background(), saved.ID)
	if err != nil {
		t.Fatalf("GetCall after the startup pass: %v", err)
	}

	if !bytes.Equal(found.Audio, call.Audio) {
		t.Errorf("the recording stored after the startup pass reads back %d bytes, want the whole %d KiB it was saved as", len(found.Audio), largeRecordingBytes/1024)
	}
}

func TestMigrateLiveOnMariaDBWidensTheCallAudioColumnOnlyOnce(t *testing.T) {
	db, _, _ := liveAudioDeployment(t, DialectMariadb)

	mustExec(t, db, `ALTER TABLE "calls" MODIFY "audio" blob NOT NULL`)

	lines := []string{}

	if err := Migrate(context.Background(), db, DialectMariadb, fixedClock{migrationInstant}, func(_, message string) {
		lines = append(lines, message)
	}); err != nil {
		t.Fatalf("Migrate over a narrow recording column: %v", err)
	}

	if !saysAny(lines, "widening the calls recording column") {
		t.Errorf("the pass rebuilt the calls table without saying it was about to: a start that spends its time on a table copy says what it is doing")
	}

	again := []string{}

	if err := Migrate(context.Background(), db, DialectMariadb, fixedClock{migrationInstant}, func(_, message string) {
		again = append(again, message)
	}); err != nil {
		t.Fatalf("Migrate over a wide recording column: %v", err)
	}

	if saysAny(again, "widening the calls recording column") {
		t.Errorf("a start that found the recording column already wide rebuilt the calls table again: %q", strings.Join(again, "\n"))
	}

	if declared := liveDeclaredAudioType(t, db); declared != "longblob" {
		t.Errorf(`the second start left "calls"."audio" as %s`, declared)
	}
}

func TestMigrateLiveOnMariaDBCarriesALargeRecordingIntoADeploymentWhoseColumnWasNarrow(t *testing.T) {
	db := liveDatabase(t, DialectMariadb)

	// The calls table beta.1 wrote: the schema this server applies, with the recording
	// column left at the type that deployment declared for it.
	if err := ApplySchema(context.Background(), db, DialectMariadb); err != nil {
		t.Fatalf("ApplySchema: %v", err)
	}

	mustExec(t, db, `ALTER TABLE "calls" MODIFY "audio" blob NOT NULL`)

	// A v6 call this pass can carry: system 10001 and talkgroup 1514000 are the pair the
	// recorded fixture holds, and the recording is three times what a blob column stops at.
	const carriedRecordingBytes = 300_000

	audio := make([]byte, carriedRecordingBytes)
	for i := range audio {
		audio[i] = byte('A' + i%26)
	}

	_, err := db.Exec(`INSERT INTO "rdioScannerCalls" ("id", "audio", "audioName", "audioType", "dateTime", "frequencies", "frequency", "patches", "sources", "system", "talkgroup") VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		743, audio, "carried-call.m4a", "audio/mp4", migrationInstant, "[]", 0, "[]", "[]", 10001, 1514000)

	if err != nil {
		t.Fatalf("seeding the v6 call this pass carries: %v", err)
	}

	if err := Migrate(context.Background(), db, DialectMariadb, fixedClock{migrationInstant}, nil); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	var stored int

	if err := db.QueryRow(`SELECT LENGTH("audio") FROM "calls" WHERE "callId" = 743`).Scan(&stored); err != nil {
		t.Fatalf("reading the carried call back: %v", err)
	}

	if stored != carriedRecordingBytes {
		t.Errorf("the call carried out of the v6 tables reads back %d bytes of recording, want the whole %d KiB it was stored as in the v6 tables: the recording column has to be widened before the pass moves a recording into it", stored, carriedRecordingBytes/1024)
	}
}

// liveAudioDeployment opens the backend the harness names, resets it, applies
// the schema the server applies at startup, and stores the system, tag and
// talkgroup rows a call's foreign keys resolve through.
func liveAudioDeployment(t *testing.T, dialect Dialect) (*sql.DB, uint64, uint64) {
	t.Helper()

	settings := liveSettings(t, dialect)

	db, err := Open(settings)
	if err != nil {
		t.Fatalf("Open(%s): %v", dialect, err)
	}

	t.Cleanup(func() { db.Close() })

	livePing(t, db, settings)

	resetLive(t, db, dialect)

	if err := ApplySchema(context.Background(), db, dialect); err != nil {
		t.Fatalf("ApplySchema(%s): %v", dialect, err)
	}

	res, err := db.Exec(`INSERT INTO "tags" ("label") VALUES (?)`, domain.DefaultTagLabel)
	if err != nil {
		t.Fatalf("storing the tag: %v", err)
	}

	tagID, err := res.LastInsertId()
	if err != nil {
		t.Fatalf("reading the tag identifier: %v", err)
	}

	res, err = db.Exec(`INSERT INTO "systems" ("label", "systemRef") VALUES (?, ?)`, "Large audio", 9001)
	if err != nil {
		t.Fatalf("storing the system: %v", err)
	}

	systemID, err := res.LastInsertId()
	if err != nil {
		t.Fatalf("reading the system identifier: %v", err)
	}

	res, err = db.Exec(`INSERT INTO "talkgroups" ("label", "name", "systemId", "tagId", "talkgroupRef") VALUES (?, ?, ?, ?, ?)`,
		"9101", "Large audio talkgroup", systemID, tagID, 9101)
	if err != nil {
		t.Fatalf("storing the talkgroup: %v", err)
	}

	talkgroupID, err := res.LastInsertId()
	if err != nil {
		t.Fatalf("reading the talkgroup identifier: %v", err)
	}

	return db, uint64(systemID), uint64(talkgroupID)
}

// largeAudioCall builds the call both tests store: a whole megabyte of audio
// with a length an actual long call would carry.
func largeAudioCall(systemID, talkgroupID uint64) domain.Call {
	audio := make([]byte, largeRecordingBytes)
	for i := range audio {
		audio[i] = byte('A' + i%26)
	}

	call := domain.NewCall()

	call.Audio = audio
	call.AudioFilename = "large-call.m4a"
	call.AudioMime = "audio/mp4"
	call.AudioLength = 4 * time.Minute
	call.Timestamp = migrationInstant
	call.System = domain.System{ID: systemID, SystemRef: 9001}
	call.Talkgroup = domain.Talkgroup{ID: talkgroupID, TalkgroupRef: 9101}

	return call
}

// liveDeclaredAudioType asks the backend what type its own calls table now
// declares for the audio column.
func liveDeclaredAudioType(t *testing.T, db *sql.DB) string {
	t.Helper()

	var declared string

	err := db.QueryRow(`SELECT "DATA_TYPE" FROM "information_schema"."COLUMNS" WHERE "TABLE_SCHEMA" = DATABASE() AND "TABLE_NAME" = 'calls' AND "COLUMN_NAME" = 'audio'`).Scan(&declared)
	if err != nil {
		t.Fatalf("reading the declared type of calls.audio: %v", err)
	}

	return declared
}
