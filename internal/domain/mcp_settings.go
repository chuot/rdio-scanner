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

package domain

import (
	"crypto/rand"
	"fmt"
)

// McpSettings holds the server's MCP settings, stored beside the signing secret:
// the switch that says whether the /mcp surface is served, and the key the
// administrator presents to reach the administrator tier.
type McpSettings struct {
	// Enabled is the switch in the admin webapp's MCP Server section. The surface
	// is served by default.
	Enabled bool

	// AdminKey is the credential that opens the administrator tier of /mcp. The
	// server draws it at its first start and the administrator rotates it from the
	// section; it is a version-4 UUID wherever it is drawn.
	AdminKey string
}

// DefaultMcpSettings returns the MCP settings a fresh server starts with: the
// surface served, and no key until the first-start step draws one.
func DefaultMcpSettings() McpSettings {
	return McpSettings{Enabled: true}
}

// WithDrawnAdminKey gives the settings a key they can admit an administrator
// with, drawing a fresh one when they hold none. The second result says a key
// was drawn, so the caller knows to put the new one on record: a key that lives
// only in this process dies with every client that presented it at the next
// start.
func (settings McpSettings) WithDrawnAdminKey() (McpSettings, bool) {
	if settings.AdminKey != "" {
		return settings, false
	}

	settings.AdminKey = GenerateAdminKey()

	return settings, true
}

// GenerateAdminKey draws a new administrator API key: a version-4 UUID. The
// picks come from crypto/rand because a clock-seeded generator lets anyone who
// knows roughly when the server started reproduce its key. A failed entropy
// read panics, following crypto/rand.Read and GenerateSecret: a server that
// cannot make an admin key must not fall back to a weak one, and must not do so
// in silence.
func GenerateAdminKey() string {
	var raw [16]byte

	if _, err := rand.Read(raw[:]); err != nil {
		panic("domain: generating the admin API key: " + err.Error())
	}

	// The version and variant nibbles are what make the draw a version-4 UUID,
	// the shape a key keeps wherever it is drawn or stored.
	raw[6] = (raw[6] & 0x0f) | 0x40
	raw[8] = (raw[8] & 0x3f) | 0x80

	return fmt.Sprintf("%x-%x-%x-%x-%x", raw[0:4], raw[4:6], raw[6:8], raw[8:10], raw[10:16])
}
