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
	"time"

	"rdio-scanner/internal/application/ports"
	"rdio-scanner/internal/domain"
)

// The operator's messages, one row per send: the clock-derived identifier as the primary key —
// not an auto-increment column, because the identifier is assigned by the clock and must stay
// above every identifier the clock has passed, and because a rowid reused after a delete would
// let a fresh message inherit an identifier a listener's cursor has already passed. The table
// lives in the startup pass, not in the dialect schemas, which are the legacy server's: a
// database the other server wrote is left exactly as it found it apart from this table.
const (
	messagesTableSqlite = `CREATE TABLE IF NOT EXISTS "messages" (
    "messageId" integer NOT NULL PRIMARY KEY,
    "sentAt" integer NOT NULL,
    "text" text NOT NULL,
    "notBefore" integer NOT NULL DEFAULT 0,
    "notAfter" integer NOT NULL DEFAULT 0
  )`

	messagesTableServer = `CREATE TABLE IF NOT EXISTS "messages" (
    "messageId" bigint NOT NULL PRIMARY KEY,
    "sentAt" bigint NOT NULL,
    "text" text NOT NULL,
    "notBefore" bigint NOT NULL DEFAULT 0,
    "notAfter" bigint NOT NULL DEFAULT 0
  )`

	messagesTablePostgres = `CREATE TABLE IF NOT EXISTS "messages" (
    "messageId" bigint NOT NULL PRIMARY KEY,
    "sentAt" bigint NOT NULL,
    "text" text NOT NULL,
    "notBefore" bigint NOT NULL DEFAULT 0,
    "notAfter" bigint NOT NULL DEFAULT 0
  )`
)

// ensureMessagesTable gives the database the messages table, idempotent the way every other
// step of the startup pass is: the statement asks for the table only when it is not there, so
// a start that finds it standing says nothing and changes nothing. Unlike the migration
// archive, the step runs on every database — the table holds this server's own rows, not rows
// carried from the legacy server's.
func ensureMessagesTable(ctx context.Context, s store) error {
	table := messagesTableSqlite

	switch s.dialect {
	case DialectMariadb, DialectMysql:
		table = messagesTableServer

	case DialectPostgresql:
		table = messagesTablePostgres
	}

	if _, err := s.exec(ctx, table); err != nil {
		return statementError("migration", "ensureMessagesTable", err, table)
	}

	return nil
}

// Messages is the adapter for the stored messages: every send is a row, the list reads back
// newest send first, and a delete removes the row for good — a scheduled message whose window
// has not opened is cancelled before it ever shows. The rows are read fresh on every read: a
// pull must see what was just sent, so nothing is cached here the way the configuration
// collections are.
type Messages struct {
	store store
}

// NewMessages builds the adapter for one opened database.
func NewMessages(db *sql.DB, dialect Dialect) *Messages {
	return &Messages{store: newStore(db, dialect)}
}

var _ ports.MessageRepository = (*Messages)(nil)

// SaveMessage writes one message. The identifier comes from the clock and is stored as it is: the
// table never assigns identifiers, so a deleted row's identifier can never be inherited.
func (messages *Messages) SaveMessage(ctx context.Context, message domain.Message) error {
	const query = `INSERT INTO "messages" ("messageId", "sentAt", "text", "notBefore", "notAfter") VALUES (?, ?, ?, ?, ?)`

	if _, err := messages.store.exec(ctx, query, message.ID, millisOf(message.SentAt), message.Text,
		boundMillis(message.NotBefore), boundMillis(message.NotAfter)); err != nil {
		return statementError("messages", "save", err, query)
	}

	return nil
}

// AllMessages reads every message the server holds, newest send first: the operator's list is the
// record of what has been sent, most recent at the top, upcoming and past alike — the groups
// are the reader's to derive from the window instants.
func (messages *Messages) AllMessages(ctx context.Context) ([]domain.Message, error) {
	const query = `SELECT "messageId", "sentAt", "text", "notBefore", "notAfter" FROM "messages" ORDER BY "sentAt" DESC, "messageId" DESC`

	rows, err := messages.store.query(ctx, query)
	if err != nil {
		return nil, statementError("messages", "all", err, query)
	}

	defer rows.Close()

	listed := []domain.Message{}

	for rows.Next() {
		var (
			id        int64
			sentAt    int64
			text      string
			notBefore int64
			notAfter  int64
		)

		if err := rows.Scan(&id, &sentAt, &text, &notBefore, &notAfter); err != nil {
			return nil, operationError("messages", "all", err)
		}

		listed = append(listed, domain.Message{
			ID:        id,
			SentAt:    instantOf(sentAt),
			Text:      text,
			NotBefore: boundOf(notBefore),
			NotAfter:  boundOf(notAfter),
		})
	}

	if err := rows.Err(); err != nil {
		return nil, operationError("messages", "all", err)
	}

	return listed, nil
}

// Delete removes one message, for good: a scheduled message whose window has not opened is
// cancelled before it ever shows, and the row can never be answered by a read again. A
// message already on a listener's screen stays there until that listener acknowledges it —
// the delete stops future delivery, it does not yank a dialog out from under anyone reading
// it. The answer says whether a row was removed; deleting what is not there removes nothing.
func (messages *Messages) DeleteMessage(ctx context.Context, id int64) (bool, error) {
	const query = `DELETE FROM "messages" WHERE "messageId" = ?`

	result, err := messages.store.exec(ctx, query, id)
	if err != nil {
		return false, statementError("messages", "delete", err, query)
	}

	removed, err := result.RowsAffected()
	if err != nil {
		return false, operationError("messages", "delete", err)
	}

	return removed > 0, nil
}

// HighestMessageID reads the largest identifier the table holds, or zero with no rows: the message
// store seeds its identifier guard from this at startup, so the clock's guarantee holds
// across a restart the way it holds within a run.
func (messages *Messages) HighestMessageID(ctx context.Context) (int64, error) {
	const query = `SELECT COALESCE(MAX("messageId"), 0) FROM "messages"`

	var highest int64

	if err := messages.store.queryRow(ctx, query).Scan(&highest); err != nil {
		return 0, operationError("messages", "highest", err)
	}

	return highest, nil
}

// boundMillis converts a window bound to the integer the column holds: a zero instant is no
// bound, and the column's zero is exactly that. The zero time's own milliseconds are not
// stored — reading them back would have to know the difference.
func boundMillis(instant time.Time) int64 {
	if instant.IsZero() {
		return 0
	}

	return instant.UnixMilli()
}

// boundOf converts the integer a bound column stores back: zero reads as the zero instant
// that means no bound.
func boundOf(millis int64) time.Time {
	if millis == 0 {
		return time.Time{}
	}

	return instantOf(millis)
}
