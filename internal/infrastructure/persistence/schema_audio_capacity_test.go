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

// The MariaDB and MySQL binary column types are capped: a blob stops at
// 65,535 bytes and a mediumblob at 16 MiB. A recording past the cap is
// refused outright by a server running strict, and a non-strict server keeps
// only its first 65,535 bytes and warns instead of failing — the call lands
// with its full length beside truncated audio that plays cut off and
// downloads broken. The upload endpoints accept recordings to 32 MiB, the v6
// call table the migration carries is a longblob, and sqlite and PostgreSQL
// hold recordings at any size, so longblob is the only spelling of
// calls.audio that keeps those promises on these backends.
func TestTheMysqlSchemaHoldsCallAudioPastTheSizeOfABlobColumn(t *testing.T) {
	declared := declaredCallAudioColumn(t, mysqlSchema)

	if declared != "longblob" {
		t.Errorf(`the MariaDB and MySQL schema declares "calls"."audio" as %s: a %s column stops at 65,535 bytes, so a longer recording is refused by a strict server and stored cut off by a non-strict one, while the same call is held whole on sqlite and PostgreSQL`, declared, declared)
	}
}

// declaredCallAudioColumn reads the type the calls table declares for its
// audio column out of one dialect's schema statements.
func declaredCallAudioColumn(t *testing.T, schema []string) string {
	t.Helper()

	table := regexp.MustCompile(`(?is)CREATE TABLE IF NOT EXISTS "calls"\s*\((.*?)\n\s*\);`)
	column := regexp.MustCompile(`(?i)^"audio"\s+([a-z]+)`)

	for _, statement := range schema {
		if !strings.HasPrefix(strings.ToUpper(strings.TrimSpace(statement)), "CREATE TABLE") {
			continue
		}

		match := table.FindStringSubmatch(statement)
		if match == nil {
			continue
		}

		for _, line := range strings.Split(match[1], "\n") {
			if found := column.FindStringSubmatch(strings.TrimSpace(line)); found != nil {
				return strings.ToLower(found[1])
			}
		}
	}

	t.Fatal(`no "calls" table with an "audio" column in this dialect's schema statements`)

	return ""
}
