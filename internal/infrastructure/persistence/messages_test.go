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

import (
	"context"
	"database/sql"
	"path/filepath"
	"reflect"
	"regexp"
	"testing"
	"time"

	"rdio-scanner/internal/domain"
)

// messagesTablePresent asks the database's own catalog whether the messages table is there,
// the same question tableExists asks but from a plain connection a test holds.
func messagesTablePresent(t *testing.T, db *sql.DB) bool {
	t.Helper()

	var count int

	query := `SELECT COUNT(*) FROM "sqlite_master" WHERE "type" = 'table' AND "name" = 'messages'`

	if err := db.QueryRow(query).Scan(&count); err != nil {
		t.Fatalf("asking the catalog for the messages table: %v", err)
	}

	return count > 0
}

// The messages table is this server's own, and it arrives in the startup pass rather than in
// the dialect schemas: a fresh database leaves the pass with the table standing.
func TestMigrateCreatesTheMessagesTableOnAFreshDatabase(t *testing.T) {
	db := openEmptyDatabase(t)

	if messagesTablePresent(t, db) {
		t.Fatal("the empty fixture already holds a messages table: it is no longer empty")
	}

	if err := Migrate(context.Background(), db, DialectSqlite, fixedClock{migrationInstant}, nil); err != nil {
		t.Fatalf("Migrate over a fresh database: %v", err)
	}

	if !messagesTablePresent(t, db) {
		t.Fatal("the messages table is not there after the migration pass")
	}

	rows, err := db.Query(`SELECT "name" FROM pragma_table_info("messages") ORDER BY "cid"`)
	if err != nil {
		t.Fatalf("reading the columns of the messages table: %v", err)
	}

	defer rows.Close()

	columns := []string{}

	for rows.Next() {
		var name string

		if err := rows.Scan(&name); err != nil {
			t.Fatalf("scanning a column name: %v", err)
		}

		columns = append(columns, name)
	}

	want := []string{"messageId", "sentAt", "text", "notBefore", "notAfter"}

	if !reflect.DeepEqual(columns, want) {
		t.Errorf("the messages table holds columns %v, want %v", columns, want)
	}
}

// A database the legacy server wrote is left exactly as it found it apart from the table this
// server adds: the pass creates the messages table over it and carries nothing else across.
func TestMigrateCreatesTheMessagesTableOverALegacyWrittenDatabase(t *testing.T) {
	db := openLegacyDatabase(t)

	before := countRows(t, db, "calls")

	if err := Migrate(context.Background(), db, DialectSqlite, fixedClock{migrationInstant}, nil); err != nil {
		t.Fatalf("Migrate over a database written by the legacy server: %v", err)
	}

	if !messagesTablePresent(t, db) {
		t.Fatal("the messages table is not there after the migration pass")
	}

	if moved := countRows(t, db, "calls"); moved != before {
		t.Errorf("the calls table had %d rows before the migration and has %d after it", before, moved)
	}
}

// The startup pass runs on every start: the second start must not rebuild the table or touch
// the rows it holds.
func TestMigrateCreatingTheMessagesTableTwiceIsTheSameAsOnce(t *testing.T) {
	db := openEmptyDatabase(t)

	if err := Migrate(context.Background(), db, DialectSqlite, fixedClock{migrationInstant}, nil); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	messages := NewMessages(db, DialectSqlite)

	kept := domain.Message{
		ID:     100,
		SentAt: time.UnixMilli(90),
		Text:   "the table stands",
	}

	if err := messages.SaveMessage(context.Background(), kept); err != nil {
		t.Fatalf("Add: %v", err)
	}

	once := readSchemaObjects(t, db)

	if err := Migrate(context.Background(), db, DialectSqlite, fixedClock{migrationInstant}, nil); err != nil {
		t.Fatalf("Migrate a second time: %v", err)
	}

	twice := readSchemaObjects(t, db)

	if !reflect.DeepEqual(once, twice) {
		t.Errorf("the second start changed the schema: %v then %v", once, twice)
	}

	listed, err := messages.AllMessages(context.Background())
	if err != nil {
		t.Fatalf("List: %v", err)
	}

	if !reflect.DeepEqual(listed, []domain.Message{kept}) {
		t.Errorf("the second start changed the rows: %v, want the one row the first start was left holding", listed)
	}
}

// The dialect schemas are the legacy server's, and the messages table is not part of them:
// a database that has only had the schema applied has no messages table, and the pass is
// what puts it there.
func TestApplySchemaLeavesTheMessagesTableAlone(t *testing.T) {
	db := openSchemaDatabase(t)

	if messagesTablePresent(t, db) {
		t.Fatal("the schema step created a messages table: the dialect schemas are the legacy server's")
	}
}

// Every dialect spelling of the table declares the same five columns: the clock identifier as
// the primary key, the send instant, the text, and the two window instants defaulting to the
// zero that means no bound.
func TestEveryDialectSpellsTheMessagesTable(t *testing.T) {
	for _, statement := range []string{messagesTableSqlite, messagesTableServer, messagesTablePostgres} {
		if !regexp.MustCompile(`(?i)CREATE TABLE IF NOT EXISTS "messages"`).MatchString(statement) {
			t.Errorf("a spelling of the messages table does not create it if absent:\n%s", statement)
		}

		if !regexp.MustCompile(`(?i)"messageId"\s+(integer|bigint)\s+not\s+null\s+primary\s+key`).MatchString(statement) {
			t.Errorf("a spelling of the messages table does not key it on the identifier:\n%s", statement)
		}

		if !regexp.MustCompile(`(?i)"sentAt"\s+(integer|bigint)\s+not\s+null`).MatchString(statement) {
			t.Errorf("a spelling of the messages table has no send instant column:\n%s", statement)
		}

		if !regexp.MustCompile(`(?i)"text"\s+text\s+not\s+null`).MatchString(statement) {
			t.Errorf("a spelling of the messages table holds no text column:\n%s", statement)
		}

		for _, bound := range []string{"notBefore", "notAfter"} {
			if !regexp.MustCompile(`(?i)"` + bound + `"\s+(integer|bigint)\s+not\s+null\s+default\s+0`).MatchString(statement) {
				t.Errorf("a spelling of the messages table declares %s without a zero default:\n%s", bound, statement)
			}
		}
	}
}

// A message written lands and reads back whole: the identifier, the send instant, the text,
// and a window with both bounds named.
func TestMessagesAddWritesAndListReadsBackTheMessageWhole(t *testing.T) {
	db := openEmptyDatabase(t)

	if err := Migrate(context.Background(), db, DialectSqlite, fixedClock{migrationInstant}, nil); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	messages := NewMessages(db, DialectSqlite)

	written := domain.Message{
		ID:        120,
		SentAt:    time.UnixMilli(100),
		Text:      "the tower is down for maintenance",
		NotBefore: time.UnixMilli(90),
		NotAfter:  time.UnixMilli(110),
	}

	if err := messages.SaveMessage(context.Background(), written); err != nil {
		t.Fatalf("Add: %v", err)
	}

	listed, err := messages.AllMessages(context.Background())
	if err != nil {
		t.Fatalf("List: %v", err)
	}

	if !reflect.DeepEqual(listed, []domain.Message{written}) {
		t.Errorf("the message reads back as %v, want the message written: %v", listed, written)
	}
}

// A window with neither bound named reads back as the zero instants that mean no bound, not
// as the zero time's own milliseconds.
func TestMessagesWithoutAWindowReadBackWithoutBounds(t *testing.T) {
	db := openEmptyDatabase(t)

	if err := Migrate(context.Background(), db, DialectSqlite, fixedClock{migrationInstant}, nil); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	messages := NewMessages(db, DialectSqlite)

	written := domain.Message{ID: 130, SentAt: time.UnixMilli(100), Text: "right now"}

	if err := messages.SaveMessage(context.Background(), written); err != nil {
		t.Fatalf("Add: %v", err)
	}

	listed, err := messages.AllMessages(context.Background())
	if err != nil {
		t.Fatalf("List: %v", err)
	}

	if !reflect.DeepEqual(listed, []domain.Message{written}) {
		t.Errorf("the message reads back as %v, want the message written with no bounds: %v", listed, written)
	}
}

// The list comes back newest send first, the order the operator's list reads in: the past
// group is the record of what has been sent, most recent at the top.
func TestMessagesListComesBackNewestSendFirst(t *testing.T) {
	db := openEmptyDatabase(t)

	if err := Migrate(context.Background(), db, DialectSqlite, fixedClock{migrationInstant}, nil); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	messages := NewMessages(db, DialectSqlite)

	for _, message := range []domain.Message{
		{ID: 100, SentAt: time.UnixMilli(10), Text: "first"},
		{ID: 120, SentAt: time.UnixMilli(30), Text: "third"},
		{ID: 110, SentAt: time.UnixMilli(20), Text: "second"},
	} {
		if err := messages.SaveMessage(context.Background(), message); err != nil {
			t.Fatalf("Add %d: %v", message.ID, err)
		}
	}

	listed, err := messages.AllMessages(context.Background())
	if err != nil {
		t.Fatalf("List: %v", err)
	}

	order := []int64{}

	for _, message := range listed {
		order = append(order, message.ID)
	}

	if want := []int64{120, 110, 100}; !reflect.DeepEqual(order, want) {
		t.Errorf("the list reads %v, want newest send first %v", order, want)
	}
}

// A delete removes the row and answers that it removed one; deleting what is not there
// answers that nothing was removed.
func TestMessagesDeleteRemovesTheRowAndReportsWhatItRemoved(t *testing.T) {
	db := openEmptyDatabase(t)

	if err := Migrate(context.Background(), db, DialectSqlite, fixedClock{migrationInstant}, nil); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	messages := NewMessages(db, DialectSqlite)

	for _, message := range []domain.Message{
		{ID: 100, SentAt: time.UnixMilli(10), Text: "stays"},
		{ID: 110, SentAt: time.UnixMilli(20), Text: "goes"},
	} {
		if err := messages.SaveMessage(context.Background(), message); err != nil {
			t.Fatalf("Add %d: %v", message.ID, err)
		}
	}

	removed, err := messages.DeleteMessage(context.Background(), 110)
	if err != nil {
		t.Fatalf("Delete: %v", err)
	}

	if !removed {
		t.Error("Delete reported removing nothing, want the row removed")
	}

	again, err := messages.DeleteMessage(context.Background(), 110)
	if err != nil {
		t.Fatalf("Delete a second time: %v", err)
	}

	if again {
		t.Error("Delete reported removing a row the table no longer holds")
	}

	listed, err := messages.AllMessages(context.Background())
	if err != nil {
		t.Fatalf("List: %v", err)
	}

	if len(listed) != 1 || listed[0].ID != 100 {
		t.Errorf("the list holds %v after the delete, want only the message that stays", listed)
	}
}

// The identifier guard seeds from the table's highest row: with rows the guard reads the
// largest identifier, and with no rows it reads zero.
func TestMessagesHighestMessageIDReadsTheTopOfTheTable(t *testing.T) {
	db := openEmptyDatabase(t)

	if err := Migrate(context.Background(), db, DialectSqlite, fixedClock{migrationInstant}, nil); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	messages := NewMessages(db, DialectSqlite)

	empty, err := messages.HighestMessageID(context.Background())
	if err != nil {
		t.Fatalf("HighestMessageID over an empty table: %v", err)
	}

	if empty != 0 {
		t.Errorf("HighestMessageID over an empty table reads %d, want 0", empty)
	}

	for _, id := range []int64{100, 120, 110} {
		if err := messages.SaveMessage(context.Background(), domain.Message{ID: id, SentAt: time.UnixMilli(id), Text: "row"}); err != nil {
			t.Fatalf("Add %d: %v", id, err)
		}
	}

	highest, err := messages.HighestMessageID(context.Background())
	if err != nil {
		t.Fatalf("HighestMessageID: %v", err)
	}

	if highest != 120 {
		t.Errorf("HighestMessageID reads %d, want 120", highest)
	}
}

// Deleting the topmost row leaves the guard at the next row below it: the identifier comes
// from the clock and stays above every identifier the clock has passed, so a fresh send can
// never inherit a deleted row's identifier.
func TestMessagesHighestMessageIDFallsBackWhenTheTopRowIsDeleted(t *testing.T) {
	db := openEmptyDatabase(t)

	if err := Migrate(context.Background(), db, DialectSqlite, fixedClock{migrationInstant}, nil); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	messages := NewMessages(db, DialectSqlite)

	for _, id := range []int64{100, 120, 110} {
		if err := messages.SaveMessage(context.Background(), domain.Message{ID: id, SentAt: time.UnixMilli(id), Text: "row"}); err != nil {
			t.Fatalf("Add %d: %v", id, err)
		}
	}

	if _, err := messages.DeleteMessage(context.Background(), 120); err != nil {
		t.Fatalf("Delete: %v", err)
	}

	highest, err := messages.HighestMessageID(context.Background())
	if err != nil {
		t.Fatalf("HighestMessageID: %v", err)
	}

	if highest != 110 {
		t.Errorf("HighestMessageID reads %d with the top row deleted, want 110", highest)
	}
}

// The database the pass migrates lives in a file a test chooses, so the store reads and
// writes the same file the operator's database would.
func TestMessagesStoreRunsOverTheOpenedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rdio-scanner.db")

	db, err := Open(Settings{Dialect: DialectSqlite, FilePath: path})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	t.Cleanup(func() { db.Close() })

	if err := Migrate(context.Background(), db, DialectSqlite, fixedClock{migrationInstant}, nil); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	reopened, err := Open(Settings{Dialect: DialectSqlite, FilePath: path})
	if err != nil {
		t.Fatalf("Open a second time: %v", err)
	}

	t.Cleanup(func() { reopened.Close() })

	messages := NewMessages(reopened, DialectSqlite)

	if err := messages.SaveMessage(context.Background(), domain.Message{ID: 140, SentAt: time.UnixMilli(40), Text: "a restart keeps me"}); err != nil {
		t.Fatalf("Add: %v", err)
	}

	listed, err := messages.AllMessages(context.Background())
	if err != nil {
		t.Fatalf("List: %v", err)
	}

	if len(listed) != 1 || listed[0].Text != "a restart keeps me" {
		t.Errorf("the reopened database holds %v, want the message written through the first connection", listed)
	}
}
