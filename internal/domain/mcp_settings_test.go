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
	"regexp"
	"testing"
)

// A fresh server serves the surface and holds no key yet: the defaults are the
// state the first-start step draws a key into.
func TestTheDefaultMcpSettingsServeTheSurfaceWithNoKeyYet(t *testing.T) {
	settings := DefaultMcpSettings()

	if !settings.Enabled {
		t.Error("Enabled = false, want the surface served by default")
	}

	if settings.AdminKey != "" {
		t.Errorf("AdminKey = %q, want no key until the first-start step draws one", settings.AdminKey)
	}
}

// Settings that hold no key get one drawn, and the caller is told so it can put
// the new key on record.
func TestDrawnMcpSettingsMakeAKeyWhenTheyHoldNone(t *testing.T) {
	settings, drawn := DefaultMcpSettings().WithDrawnAdminKey()

	if !drawn {
		t.Fatal("WithDrawnAdminKey reported no key drawn, want the key the settings had to make")
	}

	if settings.AdminKey == "" {
		t.Fatal("AdminKey is empty after the draw, want a key on record")
	}

	if !settings.Enabled {
		t.Error("Enabled = false, want the switch left where the settings had it")
	}
}

// Settings that already hold a key keep it: a key drawn over a stored one would
// lock out every client presenting the stored one.
func TestDrawnMcpSettingsKeepTheKeyTheyAlreadyHold(t *testing.T) {
	kept := McpSettings{Enabled: false, AdminKey: "a key already on record"}

	settings, drawn := kept.WithDrawnAdminKey()

	if drawn {
		t.Error("WithDrawnAdminKey reported a draw, want the stored key left where it is")
	}

	if settings.AdminKey != kept.AdminKey {
		t.Errorf("AdminKey = %q, want %q kept exactly", settings.AdminKey, kept.AdminKey)
	}
}

// The drawn key is a version-4 UUID in the canonical form, the same shape the
// browser's generator writes: a key that left the shape here would be refused
// by every client that checks the form, and would not be the form the admin
// webapp's own draws are held to.
func TestGenerateAdminKeyDrawsAVersion4UUID(t *testing.T) {
	const form = `^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`

	pattern := regexp.MustCompile(form)

	seen := make(map[string]bool)

	for draw := 0; draw < 1000; draw++ {
		key := GenerateAdminKey()

		if len(key) != 36 {
			t.Fatalf("a drawn key is %d characters, want 36: %q", len(key), key)
		}

		if !pattern.MatchString(key) {
			t.Fatalf("a drawn key is not the version-4 UUID form: %q", key)
		}

		seen[key] = true
	}

	if len(seen) != 1000 {
		t.Errorf("1000 draws produced %d distinct keys, want 1000: a repeated draw is a source of entropy that "+
			"is not one", len(seen))
	}
}
