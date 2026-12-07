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
	"net/http/httptest"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// The MCP surface is on by default: a server started with no configuration at
// all answers /mcp, and a caller presenting no credential at all reaches a
// read-only capability there. The journey's server is the harness's — a fresh
// folder, the default configuration, no ini file — and its client sends neither
// the administrator's session credential nor an access code: what answers is
// the anonymous tier of a server that asks nobody for one.
func TestAnAnonymousCallerReachesAReadOnlyCapabilityOnAFreshServer(t *testing.T) {
	srv := startedJourneyServer(t)

	endpoint := httptest.NewServer(srv.server)

	// this cleanup is registered before the session's own: cleanups run in reverse,
	// so the caller's session is gone before the endpoint waits on connections.
	t.Cleanup(endpoint.Close)

	client := mcp.NewClient(&mcp.Implementation{Name: "acceptance-journey", Version: "1"}, nil)

	session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint: endpoint.URL + "/mcp",
	}, nil)
	if err != nil {
		t.Fatalf("connecting to the MCP endpoint of a server started with no configuration: %v: "+
			"the surface is on by default and answers from start-up", err)
	}

	t.Cleanup(func() { _ = session.Close() })

	callTheAssistant(t, session, "list_systems")
}
