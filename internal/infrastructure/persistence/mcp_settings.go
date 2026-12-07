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
	"encoding/json"

	"rdio-scanner/internal/application/ports"
	"rdio-scanner/internal/domain"
)

// McpSettings is the server's MCP settings, held as two key–value rows of the
// `options` table beside the signing secret: the switch that says whether the
// /mcp surface is served, and the key the administrator presents to reach the
// administrator tier. They are settings of their own rather than fields of the
// options: saving a configuration section must not carry the key, and the
// options save never re-derives them.
type McpSettings struct {
	store store
}

var _ ports.McpSettingsStore = (*McpSettings)(nil)

const (
	mcpSettingsSelectQuery = `SELECT "key", "value" FROM "options" WHERE "key" = ? OR "key" = ?`

	mcpEnabledRowKey  = "mcpEnabled"
	mcpAdminKeyRowKey = "mcpAdminKey"
)

// NewMcpSettings returns the MCP settings repository for one database.
func NewMcpSettings(db *sql.DB, dialect Dialect) *McpSettings {
	return &McpSettings{store: newStore(db, dialect)}
}

// ReadMcpSettings returns the stored MCP settings: the defaults with the stored
// rows applied on top. A server that never stored the settings reads the defaults
// — the surface is served — and holds no key until the first-start step draws one.
func (settings *McpSettings) ReadMcpSettings(ctx context.Context) (domain.McpSettings, error) {
	const section, operation = "options", "readMcpSettings"

	rows, err := settings.store.query(ctx, mcpSettingsSelectQuery, mcpEnabledRowKey, mcpAdminKeyRowKey)
	if err != nil {
		return domain.McpSettings{}, statementError(section, operation, err, mcpSettingsSelectQuery)
	}

	defer rows.Close()

	next := domain.DefaultMcpSettings()

	for rows.Next() {
		var key, value sql.NullString

		if err := rows.Scan(&key, &value); err != nil {
			// A damaged row is skipped as the options read skips it, but a
			// cancelled context is not: settings re-derived over the rows that
			// happened to survive are settings nobody stored.
			if readErr := rows.Err(); readErr != nil {
				return domain.McpSettings{}, statementError(section, operation, readErr, mcpSettingsSelectQuery)
			}

			if ctxErr := ctx.Err(); ctxErr != nil {
				return domain.McpSettings{}, statementError(section, operation, ctxErr, mcpSettingsSelectQuery)
			}

			continue
		}

		if !key.Valid || !value.Valid {
			continue
		}

		var decoded any

		if err := json.Unmarshal([]byte(value.String), &decoded); err != nil {
			continue
		}

		next = applyMcpSettingRow(next, optionRow{key: key.String, value: decoded})
	}

	// A read that ended early is not a table with fewer rows: the caller would
	// take the defaults for settings the read never reached, so the read's own
	// failure is the caller's to hear.
	if err := rows.Err(); err != nil {
		return domain.McpSettings{}, statementError(section, operation, err, mcpSettingsSelectQuery)
	}

	return next, nil
}

// StoreMcpSettings puts the switch and the key on record, writing the two rows and
// nothing else: storing the MCP settings is not saving the configuration.
func (settings *McpSettings) StoreMcpSettings(ctx context.Context, next domain.McpSettings) error {
	const section, operation = "options", "storeMcpSettings"

	tx, err := settings.store.begin(ctx)
	if err != nil {
		return operationError(section, operation, err)
	}

	if err := setOptionRow(ctx, tx, operation, mcpEnabledRowKey, next.Enabled); err != nil {
		tx.rollback()
		return err
	}

	if err := setOptionRow(ctx, tx, operation, mcpAdminKeyRowKey, next.AdminKey); err != nil {
		tx.rollback()
		return err
	}

	if err := tx.commit(); err != nil {
		tx.rollback()
		return operationError(section, operation, err)
	}

	return nil
}

// applyMcpSettingRow applies one stored row to the settings, with the same type
// rule the options read follows: a row whose value is not the type the setting
// needs is ignored, and the setting keeps whatever it had before.
func applyMcpSettingRow(settings domain.McpSettings, row optionRow) domain.McpSettings {
	switch row.key {
	case mcpEnabledRowKey:
		if v, ok := row.value.(bool); ok {
			settings.Enabled = v
		}

	case mcpAdminKeyRowKey:
		if v, ok := row.value.(string); ok {
			settings.AdminKey = v
		}
	}

	return settings
}
