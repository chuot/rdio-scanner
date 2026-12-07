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

package backend

import (
	"encoding/json"
	"net/http"
	"testing"

	"rdio-scanner/internal/presentation/common/dto"
	mcpbackend "rdio-scanner/internal/presentation/mcp/backend"
)

// The command list endpoint: the surface's own capability catalog, served
// grouped by kind. The exact-match test compares the served entries against
// the inventory, so an endpoint that drifts from the catalog it answers from
// fails here rather than reaching the page.

// The list is the inventory: every entry served once, under the group of its
// kind, carrying the name, description, reach, and effect the inventory
// carries, and the groups in the order the kinds are declared.
func TestTheCapabilitiesEndpointAnswersTheInventoryGroupedByKind(t *testing.T) {
	fixture := newAdminFixture()

	rec := fixture.authorized(http.MethodGet, "/api/admin/mcp/capabilities", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	var reply dto.AdminMcpCapabilitiesReply
	if err := json.Unmarshal(rec.Body.Bytes(), &reply); err != nil {
		t.Fatalf("the answer is not the command list: %v", err)
	}

	kinds := []mcpbackend.Kind{
		mcpbackend.KindTool,
		mcpbackend.KindResource,
		mcpbackend.KindTemplate,
		mcpbackend.KindPrompt,
	}

	if len(reply.Groups) != len(kinds) {
		t.Fatalf("the answer carries %d groups, the catalog carries %d kinds: %+v",
			len(reply.Groups), len(kinds), reply.Groups)
	}

	for i, kind := range kinds {
		group := reply.Groups[i]

		if group.Kind != string(kind) {
			t.Fatalf("group %d is %q, want %q", i, group.Kind, kind)
		}

		var wanted []mcpbackend.Capability

		for _, capability := range mcpbackend.Capabilities() {
			if capability.Kind == kind {
				wanted = append(wanted, capability)
			}
		}

		if len(group.Capabilities) != len(wanted) {
			t.Fatalf("the %s group carries %d entries, the inventory carries %d",
				kind, len(group.Capabilities), len(wanted))
		}

		for j, capability := range wanted {
			entry := group.Capabilities[j]

			if entry.Name != capability.Name {
				t.Fatalf("%s entry %d is %q, the inventory carries %q",
					kind, j, entry.Name, capability.Name)
			}

			if entry.Description != capability.Description {
				t.Fatalf("%s entry %q is described %q, the inventory carries %q",
					kind, entry.Name, entry.Description, capability.Description)
			}

			if entry.Reach != capability.Reach.String() {
				t.Fatalf("%s entry %q reaches %q, the inventory carries %q",
					kind, entry.Name, entry.Reach, capability.Reach.String())
			}

			if entry.Effect != string(capability.Effect) {
				t.Fatalf("%s entry %q has effect %q, the inventory carries %q",
					kind, entry.Name, entry.Effect, capability.Effect)
			}
		}
	}
}

// The list is the administrator's own: a read without a credential the server
// accepts is refused before the catalog is ever read.
func TestTheCapabilitiesEndpointRequiresACredentialTheServerAccepts(t *testing.T) {
	fixture := newAdminFixture()

	rec := fixture.serve(adminRequest{method: http.MethodGet, path: "/api/admin/mcp/capabilities"})

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401: %s", rec.Code, rec.Body.String())
	}

	if rec.Body.Len() != 0 {
		t.Errorf("an unauthorized read answers %q, want nothing", rec.Body.String())
	}
}

// A method this endpoint does not answer is refused after the credential, as
// the settings endpoint refuses it; an upgrade request is refused before the
// credential is looked at — this path holds no socket to hand a connection to.
func TestTheCapabilitiesEndpointRefusesAMethodItDoesNotAnswer(t *testing.T) {
	fixture := newAdminFixture()

	rec := fixture.serve(adminRequest{method: http.MethodPost, path: "/api/admin/mcp/capabilities"})

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401: the session is asked before the method", rec.Code)
	}

	rec = fixture.authorized(http.MethodPost, "/api/admin/mcp/capabilities", "")

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405: %s", rec.Code, rec.Body.String())
	}

	rec = fixture.serve(adminRequest{method: http.MethodGet, path: "/api/admin/mcp/capabilities", Upgrade: true})

	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("status = %d, want 405: the path holds no socket to hand an upgrade to", rec.Code)
	}
}

// The list is not behind the section's switch: the switch decides whether the
// surface answers, not what the administrator may read about it, so the
// catalog is served with the switch off exactly as with it on.
func TestTheCapabilitiesEndpointAnswersWithTheSwitchOff(t *testing.T) {
	fixture := newAdminFixture()

	fixture.mcpSettings.Stored.Enabled = false

	rec := fixture.authorized(http.MethodGet, "/api/admin/mcp/capabilities", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 with the switch off: %s", rec.Code, rec.Body.String())
	}

	var reply dto.AdminMcpCapabilitiesReply
	if err := json.Unmarshal(rec.Body.Bytes(), &reply); err != nil {
		t.Fatalf("the answer is not the command list: %v", err)
	}

	if len(reply.Groups) == 0 {
		t.Fatal("the command list is empty with the switch off")
	}
}
