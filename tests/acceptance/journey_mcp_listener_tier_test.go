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

// The listener tier at /mcp is the tier it always was, after the gate was
// re-pointed to the admin API key: on a restricted server a code the server
// does not hold is refused with the empty 401, a caller that proves nothing
// is refused the same way, and the stored code still reaches the read-only
// tier with the administrator's capability unmounted for it. The refusal
// legs knock raw so the reading is the status and the body the surface
// gives; the stored-code leg connects an assistant the way a listener's
// client does.
func TestTheListenersTierAtTheAssistantEndpointIsTheTierItAlwaysWas(t *testing.T) {
	srv := startedJourneyServer(t)

	token := srv.loginAnswered(t)

	// an access list makes the server restricted: the credential gate, and
	// not the anonymous fall-through, decides every caller
	if saved := srv.put("/api/admin/config/access", token, `[
	  { "id": 0, "code": "the-tier-journey-access-code", "ident": "Tier desk", "systems": "*" }
	]`); saved.Code != http.StatusOK {
		t.Fatalf("saving the access list was answered %d: %s", saved.Code, saved.Body.String())
	}

	endpoint := httptest.NewServer(srv.server)
	t.Cleanup(endpoint.Close)

	// a code the server does not hold is refused
	theRefusalIsTheSurfacesEmptyFourOhOne(t, endpoint.URL, "not-a-stored-code")

	// a caller that proves nothing is refused the same way
	theRefusalIsTheSurfacesEmptyFourOhOne(t, endpoint.URL, "")

	// the stored code keeps the tier it was always answered with
	theAccessCodeKeepsTheReadTier(t, endpoint.URL, "the-tier-journey-access-code")
}

// theRefusalIsTheSurfacesEmptyFourOhOne knocks on /mcp carrying the given
// access code — no header at all when it is empty — and insists on the
// surface's empty 401.
func theRefusalIsTheSurfacesEmptyFourOhOne(t *testing.T, endpoint, code string) {
	t.Helper()

	req, err := http.NewRequest(http.MethodPost, endpoint+"/mcp", strings.NewReader("{}"))
	if err != nil {
		t.Fatalf("building the knock: %v", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")

	if code != "" {
		req.Header.Set("X-Access-Code", code)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("knocking on the assistant's endpoint: %v", err)
	}

	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("reading the refusal: %v", err)
	}

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("the access-code knock was answered %d at the assistant's endpoint, want %d: the "+
			"listener tier refuses what it always refused", resp.StatusCode, http.StatusUnauthorized)
	}

	if len(body) != 0 {
		t.Fatalf("the refusal carried %q, want the surface's empty body", body)
	}
}
