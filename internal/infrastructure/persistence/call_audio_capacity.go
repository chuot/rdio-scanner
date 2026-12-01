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
	"strings"

	"rdio-scanner/internal/domain"
)

// The recording column of the calls table, widened in place. The column ships
// as a longblob, but the schema only creates tables it finds missing, so a
// deployment whose calls table was written while the column was a blob keeps
// that column. A blob stops at 65,535 bytes, and a longer recording reaches
// the backend whole and is stored cut off — the connection runs with
// `sql_mode=ANSI_QUOTES`, which warns about a value too long for the column
// instead of refusing it — so the call lands with its full length beside
// audio that plays cut off and downloads broken, and nothing is said in any
// log. There is nothing to backfill and nothing to recover: a recording
// already stored cut off was truncated by the backend, and its missing bytes
// were never in the database.
const callAudioCapacityColumnServer = `ALTER TABLE "calls" MODIFY "audio" longblob NOT NULL`

// ensureCallAudioCapacity gives the calls table a recording column that can
// hold a recording of any size the server accepts, on the backends that cap
// binary columns; sqlite and PostgreSQL hold recordings of any size, so the
// step changes nothing there. It asks the database for the type the column
// already declares first, so a deployment that already has a longblob does
// not rebuild its calls table at every start, and it says what it is about
// to do before the widening, because the rebuild of a large call history
// outlasts a comfortable startup.
func ensureCallAudioCapacity(ctx context.Context, s store, progress Progress) error {
	switch s.dialect {
	case DialectMariadb, DialectMysql:
	default:
		return nil
	}

	declared, err := callAudioColumnType(ctx, s)
	if err != nil {
		return operationError("migration", "ensureCallAudioCapacity", err)
	}

	// No type means no calls table, and a migration step is not the place to
	// decide that a table should exist.
	if declared == "" || strings.EqualFold(declared, "longblob") {
		return nil
	}

	progress(domain.LogLevelInfo, "widening the calls recording column to hold whole recordings...")

	if _, err := s.exec(ctx, callAudioCapacityColumnServer); err != nil {
		return statementError("migration", "ensureCallAudioCapacity", err, callAudioCapacityColumnServer)
	}

	return nil
}

// callAudioColumnType reads the type the calls table declares for its audio
// column out of the database's own description of itself, the way the
// recording-length step reads the column names of the same table. A calls
// table that is not there answers with the empty string.
func callAudioColumnType(ctx context.Context, s store) (string, error) {
	query := `SELECT "DATA_TYPE" FROM "information_schema"."COLUMNS" WHERE "TABLE_SCHEMA" = DATABASE() AND "TABLE_NAME" = 'calls' AND "COLUMN_NAME" = 'audio'`

	rows, err := s.query(ctx, query)
	if err != nil {
		return "", err
	}

	defer rows.Close()

	declared := ""

	for rows.Next() {
		if err := rows.Scan(&declared); err != nil {
			return "", err
		}
	}

	return declared, rows.Err()
}
