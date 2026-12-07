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
// along with this program.  If not, see <http://www.gnu.org/licenses/>.

package acceptance

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The regenerated key replaces the stored one: the section's Save stores the new
// key, and from that moment the old key is refused at /mcp with the surface's
// empty 401 while the new one reaches the administrator tier. The server is made
// restricted first, as the key-tier journey makes it, so a refused credential is
// a caller the gate turns away rather than one the anonymous tier answers.
func TestTheRegeneratedAdminKeyReplacesTheStoredOne(t *testing.T) {
	srv := startedJourneyServer(t)

	token := srv.loginAnswered(t)
	stored := theAdminAPIKey(t, srv)

	// an access list makes the server restricted: a refused key is a credential
	// the gate turns away, not a code-less caller the anonymous tier answers.
	if saved := srv.put("/api/admin/config/access", token, `[
	  { "id": 0, "code": "the-regeneration-journey-access-code", "ident": "Key desk", "systems": "*" }
	]`); saved.Code != http.StatusOK {
		t.Fatalf("saving the access list was answered %d: %s", saved.Code, saved.Body.String())
	}

	endpoint := httptest.NewServer(srv.server)
	t.Cleanup(endpoint.Close)

	// the stored key reaches the administrator tier before the regeneration.
	theKeyHolderReachesTheAdministratorsTier(t, endpoint.URL, stored)

	// the regeneration the section performs: the browser draws a new key — a
	// version-4 UUID, the form both draw paths take — and the save stores it
	// through the section's endpoint.
	regenerated := "9b2f6c1a-4d8e-4f3b-a7c5-0e1d2b3f4a56"

	turnTheSwitch(t, srv, token, regenerated, true)

	// the old key is refused from the moment the save lands.
	theKeyIsRefusedAtTheEndpoint(t, endpoint.URL, stored)

	// the new one reaches the administrator tier.
	theKeyHolderReachesTheAdministratorsTier(t, endpoint.URL, regenerated)
}

// theKeyIsRefusedAtTheEndpoint knocks on /mcp with a key the server does not
// hold and insists on the surface's empty 401: the refusal a regenerated key
// leaves behind is the refusal the surface gives any credential it turns away.
func theKeyIsRefusedAtTheEndpoint(t *testing.T, endpoint, key string) {
	t.Helper()

	req, err := http.NewRequest(http.MethodPost, endpoint+"/mcp", strings.NewReader("{}"))
	if err != nil {
		t.Fatalf("building the knock: %v", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Authorization", key)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("knocking on the assistant's endpoint with the old key: %v", err)
	}

	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("reading the refusal: %v", err)
	}

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("the old key was answered %d at the assistant's endpoint, want %d: the regeneration "+
			"left the old key behind", resp.StatusCode, http.StatusUnauthorized)
	}

	if len(body) != 0 {
		t.Fatalf("the refusal carried %q, want the surface's empty body", body)
	}
}
