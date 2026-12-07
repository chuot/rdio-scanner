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
	"net/http"
	"testing"

	"rdio-scanner/internal/domain"
)

// The MCP Server section's endpoint: the settings the section is populated from,
// and the save that stores them and applies them. The endpoint decides nothing
// of its own — it reads the credential, hands what was submitted to the use
// case that owns the decision, and turns the outcome into the status code.

// The section is populated from a read that answers the stored settings as they
// stand: the switch and the key, both.
func TestTheMcpEndpointAnswersTheStoredSettings(t *testing.T) {
	fixture := newAdminFixture()

	fixture.mcpSettings.Stored = domain.McpSettings{Enabled: false, AdminKey: "the stored key"}

	rec := fixture.authorized(http.MethodGet, "/api/admin/mcp", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	if want := `{"enabled":false,"adminKey":"the stored key"}`; rec.Body.String() != want {
		t.Errorf("body = %s, want %s", rec.Body.String(), want)
	}
}

// The settings are the administrator's own: a read without a credential the
// server accepts is refused before the store is ever read.
func TestTheMcpEndpointRequiresACredentialTheServerAccepts(t *testing.T) {
	fixture := newAdminFixture()

	rec := fixture.serve(adminRequest{method: http.MethodGet, path: "/api/admin/mcp"})

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401: %s", rec.Code, rec.Body.String())
	}

	if rec.Body.Len() != 0 {
		t.Errorf("an unauthorized read answers %q, want nothing", rec.Body.String())
	}
}

// A save stores what was submitted and answers with the settings as they now
// stand, so the section shows the server rather than what the page believed it
// sent.
func TestTheMcpEndpointSavesWhatWasSubmittedAndAnswersWithTheStoredSettings(t *testing.T) {
	fixture := newAdminFixture()

	fixture.mcpSettings.Stored = domain.McpSettings{Enabled: true, AdminKey: "the old key"}

	rec := fixture.authorized(http.MethodPut, "/api/admin/mcp", `{"enabled":false,"adminKey":"the new key"}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	if want := `{"enabled":false,"adminKey":"the new key"}`; rec.Body.String() != want {
		t.Errorf("body = %s, want %s", rec.Body.String(), want)
	}

	if fixture.mcpSettings.Stored.Enabled {
		t.Error("the store holds the switch on after a save that turned it off")
	}

	if fixture.mcpSessions.Closed != 1 {
		t.Errorf("the save closed %d session sets, want 1", fixture.mcpSessions.Closed)
	}
}

// A save with no key is refused by the use case, and the endpoint answers the
// refusal as a 422: the store would hold a keyless setting an empty header
// could satisfy.
func TestTheMcpEndpointRefusesAKeylessSave(t *testing.T) {
	fixture := newAdminFixture()

	rec := fixture.authorized(http.MethodPut, "/api/admin/mcp", `{"enabled":true,"adminKey":""}`)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422: %s", rec.Code, rec.Body.String())
	}

	if fixture.mcpSessions.Closed != 0 {
		t.Error("a save that was refused closed the surface's sessions anyway")
	}
}

// A body that cannot be read is answered with 400 and filed in the log view, as
// every other save on this surface is.
func TestTheMcpEndpointRefusesABodyItCannotRead(t *testing.T) {
	fixture := newAdminFixture()

	rec := fixture.serve(adminRequest{method: http.MethodPut, path: "/api/admin/mcp", token: captureToken, body: `not json`})

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
	}

	if !fixture.loggedContaining("could not be read") {
		t.Error("the unreadable body was not filed in the log view")
	}
}

// A method this endpoint does not answer is refused after the credential: the
// session is asked before the method, as the log view asks it, so a request
// without one is refused 401 and one with one is told 405. An upgrade request
// is refused before the credential is looked at — this path holds no socket to
// hand a connection to.
func TestTheMcpEndpointRefusesAMethodItDoesNotAnswer(t *testing.T) {
	fixture := newAdminFixture()

	rec := fixture.serve(adminRequest{method: http.MethodPost, path: "/api/admin/mcp"})

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401: the session is asked before the method", rec.Code)
	}

	rec = fixture.authorized(http.MethodPost, "/api/admin/mcp", "")

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405: %s", rec.Code, rec.Body.String())
	}

	rec = fixture.serve(adminRequest{method: http.MethodGet, path: "/api/admin/mcp", Upgrade: true})

	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("status = %d, want 405: the path holds no socket to hand an upgrade to", rec.Code)
	}
}
