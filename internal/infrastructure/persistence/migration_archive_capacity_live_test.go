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

// The archive is where a v6 call the migration pass could not carry is kept, and it keeps that
// call's audio base64-encoded in its contents column so the recording behind the row is still
// reachable. A MariaDB or MySQL text column stops at 65,535 bytes — base64 reaches that limit at
// about 48 KiB of audio, under a minute at the rate an ingest client writes — and the connection
// runs with a sql_mode that lets the backend store a longer value cut to the limit and warn
// instead of refusing, which no driver reports. These tests carry a four-minute recording through
// the pass's own archive write, and stand a deployment whose archive column was already written
// narrow.

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
)

// largeArchivedAudioBytes is 16 times past the 65,535-byte cap of a text column: about a
// four-minute call at the rate an ingest client writes, and the audio the archive has to hold
// base64-encoded.
const largeArchivedAudioBytes = 1 << 20

// orphanCallID is the v6 call these tests add to the seeded deployment: an identifier past every
// identifier the recorded fixture holds, so the row these tests own is the row they read back.
const orphanCallID = 742

func TestMigrateLiveOnMariaDBArchivesEveryByteOfALargeRecordingItCannotCarry(t *testing.T) {
	db := liveDatabase(t, DialectMariadb)

	seedLargeUncarriableCall(t, db)

	if err := Migrate(context.Background(), db, DialectMariadb, fixedClock{migrationInstant}, nil); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	audio := largeArchivedAudio()

	contents := liveArchivedCallContents(t, db)

	stored := map[string]any{}

	if err := json.Unmarshal([]byte(contents), &stored); err != nil {
		t.Fatalf("the archived call reads back %d bytes, which is not the JSON the pass wrote into it: %v", len(contents), err)
	}

	encoded, _ := stored["audio"].(string)

	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatalf("the archived call's audio is not whole base64: the contents column holds %d bytes, and the pass archived a recording of %d KiB", len(contents), largeArchivedAudioBytes/1024)
	}

	if !bytes.Equal(raw, audio) {
		t.Errorf("the archived call reads back %d bytes of audio, want the whole %d KiB it was archived as", len(raw), largeArchivedAudioBytes/1024)
	}
}

func TestMigrateLiveOnMariaDBWidensTheArchiveColumnOfADeploymentWrittenNarrow(t *testing.T) {
	db := liveDatabase(t, DialectMariadb)

	if err := Migrate(context.Background(), db, DialectMariadb, fixedClock{migrationInstant}, nil); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	// The archive table a deployment written while the column was a text column still holds.
	mustExec(t, db, `ALTER TABLE "migrationArchive" MODIFY "contents" text NOT NULL`)

	lines := []string{}

	if err := Migrate(context.Background(), db, DialectMariadb, fixedClock{migrationInstant}, func(_, message string) {
		lines = append(lines, message)
	}); err != nil {
		t.Fatalf("Migrate over a narrow archive column: %v", err)
	}

	declared := liveArchiveContentsType(t, db)

	if declared != "longtext" {
		t.Fatalf(`the startup pass left "migrationArchive"."contents" as %s: an archived call keeps its recording in that column, and a %s column stops at 65,535 bytes, so every archived recording past a minute reads back cut in the middle and unplayable`, declared, declared)
	}

	if !saysAny(lines, "widening the migration archive column") {
		t.Errorf("the pass rebuilt the archive table without saying it was about to: a start that spends its time on a table copy says what it is doing")
	}

	again := []string{}

	if err := Migrate(context.Background(), db, DialectMariadb, fixedClock{migrationInstant}, func(_, message string) {
		again = append(again, message)
	}); err != nil {
		t.Fatalf("Migrate over a wide archive column: %v", err)
	}

	if saysAny(again, "widening the migration archive column") {
		t.Errorf("a start that found the archive column already wide rebuilt the table again: %q", strings.Join(again, "\n"))
	}
}

func TestMigrateLiveOnMariaDBArchivesALargeRecordingIntoAnArchiveWrittenNarrow(t *testing.T) {
	db := liveDatabase(t, DialectMariadb)

	if err := Migrate(context.Background(), db, DialectMariadb, fixedClock{migrationInstant}, nil); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	// The archive table a deployment written while the column was a text column still holds, and
	// the v6 calls table a previous start left behind because some row of it could not be read.
	mustExec(t, db, `ALTER TABLE "migrationArchive" MODIFY "contents" text NOT NULL`)

	for _, statement := range liveStatements(DialectMariadb) {
		if strings.Contains(statement, "create table `rdioScannerCalls`") {
			mustExec(t, db, statement)
		}
	}

	seedLargeUncarriableCall(t, db)

	if err := Migrate(context.Background(), db, DialectMariadb, fixedClock{migrationInstant}, nil); err != nil {
		t.Fatalf("Migrate over a narrow archive column: %v", err)
	}

	contents := liveArchivedCallContents(t, db)

	if len(contents) <= 65_535 {
		t.Errorf("the pass archived a whole megabyte of recording into %d bytes of contents: an archive column that was written narrow has to be widened before the pass writes an archived recording into it", len(contents))
	}

	if declared := liveArchiveContentsType(t, db); declared != "longtext" {
		t.Errorf(`the pass left "migrationArchive"."contents" as %s`, declared)
	}
}

// seedLargeUncarriableCall adds to the seeded v6.6.3 deployment a call whose recording is past
// what a text column holds and whose system is not in the database, which is the row the pass
// archives instead of carrying.
func seedLargeUncarriableCall(t *testing.T, db *sql.DB) {
	t.Helper()

	statement := `INSERT INTO "rdioScannerCalls" ("id", "audio", "audioName", "audioType", "dateTime", "frequencies", "frequency", "patches", "sources", "system", "talkgroup") VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

	_, err := db.Exec(statement, orphanCallID, largeArchivedAudio(), "long-call.m4a", "audio/mp4",
		migrationInstant, "[]", 0, "[]", "[]", 9999, 101)

	if err != nil {
		t.Fatalf("seeding the v6 call this pass cannot carry: %v", err)
	}
}

// largeArchivedAudio is the recording these tests archive: a whole megabyte of bytes that survive
// being base64-encoded and read back, so a column that held only part of it cannot pass.
func largeArchivedAudio() []byte {
	audio := make([]byte, largeArchivedAudioBytes)

	for i := range audio {
		audio[i] = byte('A' + i%26)
	}

	return audio
}

// liveArchivedCallContents reads the contents column of the archived row back out of the
// deployment, as an operator reads it: the row of the archive that names the call.
func liveArchivedCallContents(t *testing.T, db *sql.DB) string {
	t.Helper()

	var contents string

	err := db.QueryRow(`SELECT "contents" FROM "migrationArchive" WHERE "tableName" = 'rdioScannerCalls' AND "rowId" = ?`, orphanCallID).Scan(&contents)
	if err != nil {
		t.Fatalf("reading the archived call back: %v", err)
	}

	return contents
}

// liveArchiveContentsType asks the backend what type its own archive table now declares for the
// column that holds an archived row's contents.
func liveArchiveContentsType(t *testing.T, db *sql.DB) string {
	t.Helper()

	var declared string

	query := `SELECT "DATA_TYPE" FROM "information_schema"."COLUMNS" WHERE "TABLE_SCHEMA" = DATABASE() AND "TABLE_NAME" = 'migrationArchive' AND "COLUMN_NAME" = 'contents'`

	if err := db.QueryRow(query).Scan(&declared); err != nil {
		t.Fatalf("reading the declared type of the migration archive contents column: %v", err)
	}

	return declared
}

// saysAny reads whether any of a start's lines carries the phrase, which is how the announcements
// one of these steps makes are checked.
func saysAny(lines []string, phrase string) bool {
	for _, line := range lines {
		if strings.Contains(line, phrase) {
			return true
		}
	}

	return false
}
