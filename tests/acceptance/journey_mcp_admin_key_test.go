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

package acceptance

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// The administrator tier of /mcp answers to the admin API key alone: the raw
// key opens the write tier, the session JWT the administrator's page carries
// is refused with the surface's empty 401, and the listener access code keeps
// the read-only tier it was always answered with. The journey's server is
// made restricted first, so the gate is what decides every caller: a server
// that asks nobody for a code would answer the anonymous tier to a refused
// credential too, and prove nothing about the credential.
func TestTheAdminAPIKeyAloneOpensTheAdministratorsTierOnTheAssistantEndpoint(t *testing.T) {
	srv := startedJourneyServer(t)

	token := srv.loginAnswered(t)
	key := theAdminAPIKey(t, srv)

	// an access list makes the server restricted: a caller that proves nothing
	// is a caller the credential gate refuses.
	if saved := srv.put("/api/admin/config/access", token, `[
	  { "id": 0, "code": "the-key-journey-access-code", "ident": "Key desk", "systems": "*" }
	]`); saved.Code != http.StatusOK {
		t.Fatalf("saving the access list was answered %d: %s", saved.Code, saved.Body.String())
	}

	endpoint := httptest.NewServer(srv.server)
	t.Cleanup(endpoint.Close)

	// The session JWT the page carries is refused with the empty 401, on the
	// surface the key now opens alone.
	theSessionIsRefusedAtTheEndpoint(t, endpoint.URL, token)

	// The stored key, raw in Authorization, opens the administrator tier: a
	// capability only that tier reaches answers.
	theKeyHolderReachesTheAdministratorsTier(t, endpoint.URL, key)

	// The listener access code is unchanged: it still reaches the read-only
	// tier, and the administrator's capability is not mounted for it.
	theAccessCodeKeepsTheReadTier(t, endpoint.URL, "the-key-journey-access-code")
}

// theSessionIsRefusedAtTheEndpoint knocks on /mcp with the administrator's
// session credential and insists on the surface's empty 401.
func theSessionIsRefusedAtTheEndpoint(t *testing.T, endpoint, token string) {
	t.Helper()

	req, err := http.NewRequest(http.MethodPost, endpoint+"/mcp", strings.NewReader("{}"))
	if err != nil {
		t.Fatalf("building the knock: %v", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Authorization", token)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("knocking on the assistant's endpoint with the session credential: %v", err)
	}

	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("reading the refusal: %v", err)
	}

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("the session credential was answered %d at the assistant's endpoint, want %d: the key "+
			"opens the administrator tier alone", resp.StatusCode, http.StatusUnauthorized)
	}

	if len(body) != 0 {
		t.Fatalf("the refusal carried %q, want the surface's empty body", body)
	}
}

// theKeyHolderReachesTheAdministratorsTier connects an assistant with the
// stored admin API key and has it reach a capability only the administrator
// tier mounts.
func theKeyHolderReachesTheAdministratorsTier(t *testing.T, endpoint, key string) {
	t.Helper()

	session := theAssistantConnected(t, endpoint, key)

	askTheAssistant(t, session, "search_logs", map[string]any{"limit": float64(5)})
}

// theAccessCodeKeepsTheReadTier connects an assistant with a listener access
// code: the read-only capability answers as it always did, and the
// administrator's capability is not mounted for it.
func theAccessCodeKeepsTheReadTier(t *testing.T, endpoint, code string) {
	t.Helper()

	client := mcp.NewClient(&mcp.Implementation{Name: "acceptance-journey", Version: "1"}, nil)

	session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint:   endpoint + "/mcp",
		HTTPClient: &http.Client{Transport: carryingAccessCode(code)},
	}, nil)
	if err != nil {
		t.Fatalf("connecting the assistant with a listener access code: %v", err)
	}

	t.Cleanup(func() { _ = session.Close() })

	callTheAssistant(t, session, "list_systems")

	answered, err := session.CallTool(t.Context(), &mcp.CallToolParams{
		Name:      "search_logs",
		Arguments: map[string]any{"limit": float64(5)},
	})
	if err == nil && !answered.IsError {
		t.Fatal("a listener access code reached the administrator's capability: the access-code path " +
			"was answered with the read-only tier it was always answered with")
	}
}

// carryingAccessCode is the transport that puts a listener access code on
// every assistant request, the header the surface reads it from.
func carryingAccessCode(code string) http.RoundTripper {
	return accessCodeRoundTripper{code: code}
}

type accessCodeRoundTripper struct {
	code string
}

func (transport accessCodeRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	sent := req.Clone(req.Context())
	sent.Header.Set("X-Access-Code", transport.code)

	return http.DefaultTransport.RoundTrip(sent)
}
