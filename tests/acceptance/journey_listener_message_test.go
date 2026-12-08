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
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

// The listener-message journey: an administrator sends one message, and the connected
// listeners' screens are told about it. The story is walked on an open server first,
// then again on a restricted one, where the message reaches only the session that
// holds an access.

const theOperatorMessage = "Bridge closed for repairs tonight"

// On an open server every connected listener is told: the send is answered with the
// identifier the message was assigned, and the same identifier rides the frame the
// listener receives over its own socket.
func TestAListenerMessagePushedToTheConnectedListenerOnAnOpenServer(t *testing.T) {
	srv := startedJourneyServer(t)

	listener := srv.dial(t, "/")

	// The first configuration is what makes this connection a listener, so the listener
	// asks for its configuration before the send goes out.
	sendFrame(t, listener, `["CFG"]`)

	if frame := readFrame(t, listener); frame[0] != "CFG" {
		t.Fatalf("the listener is answered %v, want the configuration it asked for", frame)
	}

	rec := srv.postAuthorized("/api/admin/message", srv.loginAnswered(t), `{"text":"`+theOperatorMessage+`"}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("sending the message was answered %d, want 200: %s", rec.Code, rec.Body.String())
	}

	assertFrame(t, listener, fmt.Sprintf(`["MSG",{"id":%d,"text":"%s"}]`, sentMessageID(t, rec), theOperatorMessage))
}

// On a restricted server the message reaches the session that holds an access and skips
// the one that does not: the unlocked connection is told of the send, and the locked
// connection's own pull is answered with the access-code prompt instead of the message —
// the prompt it would answer first anyway, so a message queued behind it would surface
// as the frame before it, which is exactly what this asserts is not there.
func TestAListenerMessageReachesTheUnlockedSessionOnARestrictedServer(t *testing.T) {
	srv, token := configuredTestServer(t)

	unlocked := srv.dial(t, "/")

	sendFrame(t, unlocked, `["PIN","`+encodeAccessCode("capture-scoped")+`"]`)

	assertFrame(t, unlocked, readRestrictedGolden(t).scoped[6])

	locked := srv.dial(t, "/")

	rec := srv.postAuthorized("/api/admin/message", token, `{"text":"`+theOperatorMessage+`"}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("sending the message was answered %d, want 200: %s", rec.Code, rec.Body.String())
	}

	assertFrame(t, unlocked, fmt.Sprintf(`["MSG",{"id":%d,"text":"%s"}]`, sentMessageID(t, rec), theOperatorMessage))

	sendFrame(t, locked, `["MSG",0]`)

	assertFrame(t, locked, `["PIN"]`)
}

// sentMessageID reads the identifier an accepted send was answered with.
func sentMessageID(t *testing.T, rec *httptest.ResponseRecorder) int64 {
	t.Helper()

	var sent struct {
		ID int64 `json:"id"`
	}

	if err := json.Unmarshal(rec.Body.Bytes(), &sent); err != nil {
		t.Fatalf("the send answer is not what the endpoint writes: %v", err)
	}

	if sent.ID <= 0 {
		t.Fatalf("the send answer carries the identifier %d, want the identifier the send was assigned", sent.ID)
	}

	return sent.ID
}
