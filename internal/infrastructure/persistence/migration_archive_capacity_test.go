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
	"regexp"
	"strings"
	"testing"
)

// The archive is where a v6 call the pass could not carry is kept, and it keeps the call's
// audio base64-encoded in its contents column so the recording can be played again from that
// one row. A MariaDB or MySQL text column stops at 65,535 bytes, which a recording's base64
// reaches at about 48 KiB of audio — under a minute at the rate an ingest client writes — and
// the backend truncates a longer value with a warning the driver never reports. An archived
// call filed under that column reads back cut in the middle of its base64, which is not a
// recording anyone can play, and nothing in a start says why.
func TestTheMigrationArchiveHoldsAnArchivedRecordingPastTheSizeOfATextColumn(t *testing.T) {
	declared := declaredMigrationArchiveContentsColumn(t, migrationArchiveTableServer)

	if declared != "longtext" {
		t.Errorf(`the migration archive declares its contents column as %s on MariaDB and MySQL: an archived call's base64 audio passes 65,535 bytes at under a minute of recording, and the row the operator is told they can read back comes back cut and unplayable`, declared)
	}
}

// declaredMigrationArchiveContentsColumn reads the type the archive's own CREATE TABLE
// statement declares for its contents column.
func declaredMigrationArchiveContentsColumn(t *testing.T, statement string) string {
	t.Helper()

	column := regexp.MustCompile(`(?i)^"contents"\s+([a-z]+)`)

	for _, line := range strings.Split(statement, "\n") {
		if found := column.FindStringSubmatch(strings.TrimSpace(line)); found != nil {
			return strings.ToLower(found[1])
		}
	}

	t.Fatal(`no "contents" column in this migration archive statement`)

	return ""
}
