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
	"testing"

	"rdio-scanner/internal/domain"
)

// A database with no stored MCP settings reads the defaults: the surface served,
// and no key until the first-start step draws one.
func TestReadMcpSettingsReportsTheDefaultsOnADatabaseWithNoStoredSettings(t *testing.T) {
	db := openSchemaDatabase(t)
	settings := NewMcpSettings(db, DialectSqlite)

	got, err := settings.ReadMcpSettings(context.Background())
	if err != nil {
		t.Fatalf("ReadMcpSettings: %v", err)
	}

	if !got.Enabled {
		t.Error("Enabled = false, want the surface served by default")
	}

	if got.AdminKey != "" {
		t.Errorf("AdminKey = %q, want no key until the first-start step draws one", got.AdminKey)
	}
}

// Storing the settings writes the two rows on their own: the flag and the key the
// table holds are the ones that were stored, and no other row moves.
func TestStoreMcpSettingsPutsTheFlagAndTheKeyOnRecord(t *testing.T) {
	ctx := context.Background()

	db := openLegacyDatabaseWithout(t, "accesses", "apikeys", "logs", "options")

	options := NewOptions(db, DialectSqlite)

	err := options.WriteOptions(ctx, domain.DefaultOptions())
	if err != nil {
		t.Fatalf("WriteOptions: %v", err)
	}

	settings := NewMcpSettings(db, DialectSqlite)

	next := domain.McpSettings{Enabled: false, AdminKey: "550e8400-e29b-41d4-a716-446655440000"}

	err = settings.StoreMcpSettings(ctx, next)
	if err != nil {
		t.Fatalf("StoreMcpSettings: %v", err)
	}

	if stored := readOptionValue(t, db, "mcpEnabled"); stored != "false" {
		t.Errorf("the stored switch = %s, want the false the settings carried as the JSON the reader unmarshals", stored)
	}

	if stored := readOptionValue(t, db, "mcpAdminKey"); stored != `"550e8400-e29b-41d4-a716-446655440000"` {
		t.Errorf("the stored key = %s, want the stored key as the JSON string the reader unmarshals", stored)
	}

	if count := countRows(t, db, "options"); count != 15 {
		t.Errorf("the options table has %d rows, want the 13 the configuration wrote plus the 2 the MCP settings "+
			"wrote and nothing else", count)
	}

	if branding := readOptionValue(t, db, "branding"); branding != `""` {
		t.Errorf("the stored branding = %s, want it left alone: storing the MCP settings is not saving the "+
			"configuration", branding)
	}
}

// The read applies the stored rows over the defaults, and a fresh adapter reads
// them back out of the table: what was stored is what the server reports.
func TestReadMcpSettingsAppliesTheStoredRowsOverTheDefaults(t *testing.T) {
	ctx := context.Background()

	db := openSchemaDatabase(t)
	settings := NewMcpSettings(db, DialectSqlite)

	next := domain.McpSettings{Enabled: false, AdminKey: "6fb1e4d2-9c3a-4a5e-8f70-2b1d6e9c4a83"}

	err := settings.StoreMcpSettings(ctx, next)
	if err != nil {
		t.Fatalf("StoreMcpSettings: %v", err)
	}

	again := NewMcpSettings(db, DialectSqlite)

	got, err := again.ReadMcpSettings(ctx)
	if err != nil {
		t.Fatalf("ReadMcpSettings: %v", err)
	}

	if got != next {
		t.Errorf("the read-back = %+v, want %+v: the settings the table holds are the settings the server "+
			"reports", got, next)
	}
}
