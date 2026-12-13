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
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"rdio-scanner/internal/app"
)

// The switch in the admin webapp's MCP Server section takes effect the moment
// its save lands: with it off, /mcp answers as any unmatched path does and no
// open session survives; with it back on, the surface answers again without a
// restart; and the state the administrator left the switch in survives the
// server's restart, because it lives in the store and not in the process.
func TestTheOffSwitchStopsTheAssistantEndpointFromAnswering(t *testing.T) {
	srv := startedJourneyServer(t)

	token := srv.loginAnswered(t)
	key := theAdminAPIKey(t, srv)

	endpoint := httptest.NewServer(srv.server)
	t.Cleanup(endpoint.Close)

	// The surface answers while the switch is on: the stored key opens the
	// administrator tier.
	theKeyHolderReachesTheAdministratorsTier(t, endpoint.URL, key)

	turnTheSwitch(t, srv, token, key, false)

	// With the switch off, /mcp answers as any unmatched path does: the same
	// code and the same body, not the surface's 401.
	theEndpointAnswersAsAnUnmatchedPath(t, endpoint.URL)
}

// The switch turns back on without a restart: the very server that refused
// /mcp a moment ago answers it again, and the administrator tier still opens
// with the stored key.
func TestTheOnSwitchServesTheAssistantEndpointAgainWithoutARestart(t *testing.T) {
	srv := startedJourneyServer(t)

	token := srv.loginAnswered(t)
	key := theAdminAPIKey(t, srv)

	endpoint := httptest.NewServer(srv.server)
	t.Cleanup(endpoint.Close)

	turnTheSwitch(t, srv, token, key, false)

	theEndpointAnswersAsAnUnmatchedPath(t, endpoint.URL)

	turnTheSwitch(t, srv, token, key, true)

	theKeyHolderReachesTheAdministratorsTier(t, endpoint.URL, key)
}

// Saving with the switch off closes the sessions the surface holds: a connected
// assistant's next request finds its session gone, the way the stopping server
// leaves no connection standing.
func TestTheOffSwitchClosesAnOpenAssistantSession(t *testing.T) {
	srv := startedJourneyServer(t)

	token := srv.loginAnswered(t)
	key := theAdminAPIKey(t, srv)

	endpoint := httptest.NewServer(srv.server)

	// this cleanup is registered before the session's own: cleanups run in
	// reverse, so the caller's session is gone before the endpoint waits on
	// connections.
	t.Cleanup(endpoint.Close)

	session := theAssistantConnected(t, endpoint.URL, key)

	callTheAssistant(t, session, "list_systems")

	turnTheSwitch(t, srv, token, key, false)

	// The session was closed under the assistant: the next request finds no
	// session to carry on.
	ctx, cancel := context.WithTimeout(context.Background(), app.RequestDeadline)
	defer cancel()

	if _, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "list_systems", Arguments: map[string]any{}}); err == nil {
		t.Fatal("the assistant's call was answered after the save that closed its session: the save " +
			"left a session the switch was meant to take down standing")
	}
}

// The state the administrator left the switch in survives the server's restart:
// the store holds it, and the freshly started server reads it at every request.
func TestTheOffStateSurvivesTheServersRestart(t *testing.T) {
	base := t.TempDir()

	srv := startedJourneyServerIn(t, base)

	token := srv.loginAnswered(t)
	key := theAdminAPIKey(t, srv)

	first := httptest.NewServer(srv.server)

	turnTheSwitch(t, srv, token, key, false)

	srv.stop(t)

	first.Close()

	// The restarted server holds the same store, and the switch reads off it.
	restarted := startedJourneyServerIn(t, base)

	endpoint := httptest.NewServer(restarted.server)
	t.Cleanup(endpoint.Close)

	theEndpointAnswersAsAnUnmatchedPath(t, endpoint.URL)
}

// turnTheSwitch saves the MCP settings through the administrator's endpoint:
// the switch and the stored key, both, because the section saves whole.
func turnTheSwitch(t *testing.T, srv *journeyServer, token, key string, enabled bool) {
	t.Helper()

	on := "false"
	if enabled {
		on = "true"
	}

	saved := srv.put("/api/admin/mcp", token, `{"enabled": `+on+`, "adminKey": "`+key+`"}`)
	if saved.Code != http.StatusOK {
		t.Fatalf("saving the switch to %s was answered %d: %s", on, saved.Code, saved.Body.String())
	}
}

// theEndpointAnswersAsAnUnmatchedPath knocks on /mcp and on a path that is not
// an endpoint at all, and insists both are answered the same way: the surface
// off answers as any unmatched path does.
func theEndpointAnswersAsAnUnmatchedPath(t *testing.T, endpoint string) {
	t.Helper()

	surfaceCode, surfaceBody := knockThePath(t, endpoint+"/mcp")
	otherCode, otherBody := knockThePath(t, endpoint+"/a/path/that/is/not/an/endpoint")

	if surfaceCode != otherCode {
		t.Fatalf("with the switch off, /mcp was answered %d and an unmatched path %d: the surface "+
			"must answer as any unmatched path does", surfaceCode, otherCode)
	}

	if surfaceBody != otherBody {
		t.Fatalf("with the switch off, /mcp was answered with body %q and an unmatched path with %q: "+
			"the surface must answer as any unmatched path does", surfaceBody, otherBody)
	}
}

// knockThePath sends a plain GET and returns the code and the body the server
// answered with.
func knockThePath(t *testing.T, url string) (int, string) {
	t.Helper()

	resp, err := http.Get(url)
	if err != nil {
		t.Fatalf("knocking on %s: %v", url, err)
	}

	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("reading the answer from %s: %v", url, err)
	}

	return resp.StatusCode, string(body)
}
