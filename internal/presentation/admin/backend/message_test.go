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
	"fmt"
	"net/http"
	"testing"
	"time"
)

// The message endpoint: session-gated, answered by the send command, and naming the identifier
// the send was assigned. The endpoint decides nothing of its own — it reads the credential,
// hands what was submitted to the use case that owns the rules, and reports what that use case
// decided.
func TestASendWithoutASessionIsRefused(t *testing.T) {
	fixture := newAdminFixture()

	recorder := fixture.serve(adminRequest{
		body:   `{"text":"Maintenance tonight"}`,
		method: http.MethodPost,
		path:   "/api/admin/message",
	})

	if recorder.Code != http.StatusUnauthorized {
		t.Errorf("a send without a session was answered with %d, want %d", recorder.Code, http.StatusUnauthorized)
	}

	if len(fixture.hub.DeliveredMessages["listener-1"]) != 0 {
		t.Error("a send without a session reached a listener, want it refused at the door")
	}
}

// An accepted send names the identifier it was assigned and reaches the connected listeners at
// once, before any of them pulls.
func TestASendIsAnsweredWithTheAssignedIdentifierAndPushedToListeners(t *testing.T) {
	fixture := newAdminFixture()

	fixture.hub.Open("listener-1", "127.0.0.1:5001")

	recorder := fixture.serve(adminRequest{
		body:   `{"text":"Maintenance tonight"}`,
		method: http.MethodPost,
		path:   "/api/admin/message",
		token:  captureToken,
	})

	if recorder.Code != http.StatusOK {
		t.Fatalf("the send was answered with %d, want %d", recorder.Code, http.StatusOK)
	}

	var reply struct {
		ID int64 `json:"id"`
	}

	if err := json.Unmarshal(recorder.Body.Bytes(), &reply); err != nil {
		t.Fatalf("the reply does not parse: %v", err)
	}

	if reply.ID == 0 {
		t.Error("the send was answered with no identifier")
	}

	delivered := fixture.hub.DeliveredMessages["listener-1"]

	if len(delivered) != 1 {
		t.Fatalf("the listener received %d messages, want the send pushed at once", len(delivered))
	}

	if delivered[0].ID != reply.ID || delivered[0].Text != "Maintenance tonight" {
		t.Errorf("the listener received %+v, want the message the send was answered with", delivered[0])
	}
}

// The window the operator typed rides the send: an instant the server cannot read is not a bound,
// and the send goes at once rather than failing on a field the form may not have filled.
func TestASendCarryingAnInstantTheServerCannotReadIsSentAtOnce(t *testing.T) {
	fixture := newAdminFixture()

	fixture.hub.Open("listener-1", "127.0.0.1:5001")

	recorder := fixture.serve(adminRequest{
		body:   `{"text":"Maintenance tonight","notBefore":"yesterday","notAfter":""}`,
		method: http.MethodPost,
		path:   "/api/admin/message",
		token:  captureToken,
	})

	if recorder.Code != http.StatusOK {
		t.Fatalf("the send was answered with %d, want %d", recorder.Code, http.StatusOK)
	}

	if len(fixture.hub.DeliveredMessages["listener-1"]) != 1 {
		t.Error("the send carrying unreadable instants was held, want it sent at once with no bound on either side")
	}
}

// The store's refusals — empty text, a window already closed, an inverted window — come back from
// the endpoint as a bad request, and reach no listener.
func TestARefusedSendIsAnsweredWithBadRequest(t *testing.T) {
	for _, body := range []string{
		`{}`,
		`{"text":"   "}`,
		`{"text":"Maintenance","notAfter":"2026-05-11T08:59:59Z"}`,
		`{"text":"Maintenance","notBefore":"2026-05-11T10:00:00Z","notAfter":"2026-05-11T09:30:00Z"}`,
		`not json at all`,
	} {
		fixture := newAdminFixture()

		fixture.hub.Open("listener-1", "127.0.0.1:5001")

		recorder := fixture.serve(adminRequest{
			body:   body,
			method: http.MethodPost,
			path:   "/api/admin/message",
			token:  captureToken,
		})

		if recorder.Code != http.StatusBadRequest {
			t.Errorf("the send %s was answered with %d, want %d", body, recorder.Code, http.StatusBadRequest)
		}

		if len(fixture.hub.DeliveredMessages["listener-1"]) != 0 {
			t.Errorf("the refused send %s reached a listener", body)
		}
	}
}

// A send whose window has not opened yet is accepted and held: no listener is answered with it,
// and its delivery is scheduled for the delay until the window opens.
func TestASendWithAFutureOpeningIsHeldUntilItsWindowOpens(t *testing.T) {
	fixture := newAdminFixture()

	fixture.hub.Open("listener-1", "127.0.0.1:5001")

	recorder := fixture.serve(adminRequest{
		body:   `{"text":"Maintenance tonight","notBefore":"2026-05-11T10:00:00Z"}`,
		method: http.MethodPost,
		path:   "/api/admin/message",
		token:  captureToken,
	})

	if recorder.Code != http.StatusOK {
		t.Fatalf("the held send was answered with %d, want %d", recorder.Code, http.StatusOK)
	}

	if len(fixture.hub.DeliveredMessages["listener-1"]) != 0 {
		t.Error("the held send was pushed before its window opened")
	}

	if pending := fixture.scheduler.PendingCount(); pending != 1 {
		t.Errorf("the held send left %d scheduled deliveries, want its opening scheduled", pending)
	}

	// The timer fires when the wall clock reaches the opening, and the delivery reads the table
	// against that same clock — the test moves both to the moment the fire stands at.
	fixture.clock.At = time.Date(2026, 5, 11, 10, 0, 0, 0, time.UTC)
	fixture.scheduler.RunDue(time.Hour)

	if delivered := fixture.hub.DeliveredMessages["listener-1"]; len(delivered) != 1 {
		t.Errorf("the window opening delivered %d messages, want the held one", len(delivered))
	}
}

// The list the section's rows are built from: session-gated like the send, answered with every
// message the server holds — identifier, text, window, send instant — newest send first, and the
// bounds a message does not name are absent rather than zeroed.
func TestTheListAnswersEveryMessageTheServerHolds(t *testing.T) {
	fixture := newAdminFixture()

	immediate := fixture.serve(adminRequest{
		body:   `{"text":"Maintenance tonight"}`,
		method: http.MethodPost,
		path:   "/api/admin/message",
		token:  captureToken,
	})

	if immediate.Code != http.StatusOK {
		t.Fatalf("the immediate send was answered with %d, want %d", immediate.Code, http.StatusOK)
	}

	scheduled := fixture.serve(adminRequest{
		body:   `{"text":"Nightly test","notBefore":"2026-05-11T10:00:00Z","notAfter":"2026-05-11T12:00:00Z"}`,
		method: http.MethodPost,
		path:   "/api/admin/message",
		token:  captureToken,
	})

	if scheduled.Code != http.StatusOK {
		t.Fatalf("the scheduled send was answered with %d, want %d", scheduled.Code, http.StatusOK)
	}

	var sent struct {
		ID int64 `json:"id"`
	}

	if err := json.Unmarshal(immediate.Body.Bytes(), &sent); err != nil {
		t.Fatalf("the immediate send's reply does not parse: %v", err)
	}

	immediateID := sent.ID

	if err := json.Unmarshal(scheduled.Body.Bytes(), &sent); err != nil {
		t.Fatalf("the scheduled send's reply does not parse: %v", err)
	}

	scheduledID := sent.ID

	recorder := fixture.serve(adminRequest{
		method: http.MethodGet,
		path:   "/api/admin/message",
		token:  captureToken,
	})

	if recorder.Code != http.StatusOK {
		t.Fatalf("the list was answered with %d, want %d", recorder.Code, http.StatusOK)
	}

	var reply struct {
		Messages []struct {
			ID        int64      `json:"id"`
			Text      string     `json:"text"`
			SentAt    time.Time  `json:"sentAt"`
			NotBefore *time.Time `json:"notBefore"`
			NotAfter  *time.Time `json:"notAfter"`
		} `json:"messages"`
	}

	if err := json.Unmarshal(recorder.Body.Bytes(), &reply); err != nil {
		t.Fatalf("the list does not parse: %v", err)
	}

	if len(reply.Messages) != 2 {
		t.Fatalf("the list answered with %d messages, want the two sends", len(reply.Messages))
	}

	// Newest send first: the scheduled send went second and carries the higher identifier.
	first := reply.Messages[0]

	if first.ID != scheduledID || first.Text != "Nightly test" {
		t.Errorf("the list's first row is %+v, want the scheduled send", first)
	}

	if !first.SentAt.Equal(captureTime) {
		t.Errorf("the scheduled row's send instant is %v, want %v", first.SentAt, captureTime)
	}

	if first.NotBefore == nil || !first.NotBefore.Equal(time.Date(2026, 5, 11, 10, 0, 0, 0, time.UTC)) {
		t.Errorf("the scheduled row's opening is %v, want the window's opening", first.NotBefore)
	}

	if first.NotAfter == nil || !first.NotAfter.Equal(time.Date(2026, 5, 11, 12, 0, 0, 0, time.UTC)) {
		t.Errorf("the scheduled row's closing is %v, want the window's closing", first.NotAfter)
	}

	// An immediate message names no bound: the row carries neither field rather than a zeroed
	// instant the reader would have to tell apart from a real one.
	second := reply.Messages[1]

	if second.ID != immediateID || second.Text != "Maintenance tonight" {
		t.Errorf("the list's second row is %+v, want the immediate send", second)
	}

	if second.NotBefore != nil || second.NotAfter != nil {
		t.Errorf("the immediate row carries a window it never named: %+v", second)
	}
}

// The list asks the session before it reads anything: a list without a session is refused at the
// door, the way the send is.
func TestAListWithoutASessionIsRefused(t *testing.T) {
	fixture := newAdminFixture()

	recorder := fixture.serve(adminRequest{
		method: http.MethodGet,
		path:   "/api/admin/message",
	})

	if recorder.Code != http.StatusUnauthorized {
		t.Errorf("a list without a session was answered with %d, want %d", recorder.Code, http.StatusUnauthorized)
	}
}

// A delete removes the message for good and is answered with success; the list afterwards no
// longer carries it.
func TestADeleteRemovesTheMessageAndAnswersOK(t *testing.T) {
	fixture := newAdminFixture()

	sent := fixture.serve(adminRequest{
		body:   `{"text":"Maintenance tonight"}`,
		method: http.MethodPost,
		path:   "/api/admin/message",
		token:  captureToken,
	})

	if sent.Code != http.StatusOK {
		t.Fatalf("the send was answered with %d, want %d", sent.Code, http.StatusOK)
	}

	var reply struct {
		ID int64 `json:"id"`
	}

	if err := json.Unmarshal(sent.Body.Bytes(), &reply); err != nil {
		t.Fatalf("the send's reply does not parse: %v", err)
	}

	recorder := fixture.serve(adminRequest{
		method: http.MethodDelete,
		path:   fmt.Sprintf("/api/admin/message/%d", reply.ID),
		token:  captureToken,
	})

	if recorder.Code != http.StatusOK {
		t.Fatalf("the delete was answered with %d, want %d", recorder.Code, http.StatusOK)
	}

	list := fixture.serve(adminRequest{
		method: http.MethodGet,
		path:   "/api/admin/message",
		token:  captureToken,
	})

	if list.Code != http.StatusOK {
		t.Fatalf("the list was answered with %d, want %d", list.Code, http.StatusOK)
	}

	var listed struct {
		Messages []struct {
			ID int64 `json:"id"`
		} `json:"messages"`
	}

	if err := json.Unmarshal(list.Body.Bytes(), &listed); err != nil {
		t.Fatalf("the list does not parse: %v", err)
	}

	if len(listed.Messages) != 0 {
		t.Errorf("the list still carries %d messages after the delete, want none", len(listed.Messages))
	}
}

// A delete asks the session before it removes anything: without one it is refused at the door and
// the message stays.
func TestADeleteWithoutASessionIsRefused(t *testing.T) {
	fixture := newAdminFixture()

	sent := fixture.serve(adminRequest{
		body:   `{"text":"Maintenance tonight"}`,
		method: http.MethodPost,
		path:   "/api/admin/message",
		token:  captureToken,
	})

	if sent.Code != http.StatusOK {
		t.Fatalf("the send was answered with %d, want %d", sent.Code, http.StatusOK)
	}

	var reply struct {
		ID int64 `json:"id"`
	}

	if err := json.Unmarshal(sent.Body.Bytes(), &reply); err != nil {
		t.Fatalf("the send's reply does not parse: %v", err)
	}

	recorder := fixture.serve(adminRequest{
		method: http.MethodDelete,
		path:   fmt.Sprintf("/api/admin/message/%d", reply.ID),
	})

	if recorder.Code != http.StatusUnauthorized {
		t.Errorf("a delete without a session was answered with %d, want %d", recorder.Code, http.StatusUnauthorized)
	}

	list := fixture.serve(adminRequest{
		method: http.MethodGet,
		path:   "/api/admin/message",
		token:  captureToken,
	})

	if list.Code != http.StatusOK {
		t.Fatalf("the list was answered with %d, want %d", list.Code, http.StatusOK)
	}

	var listed struct {
		Messages []struct {
			ID int64 `json:"id"`
		} `json:"messages"`
	}

	if err := json.Unmarshal(list.Body.Bytes(), &listed); err != nil {
		t.Fatalf("the list does not parse: %v", err)
	}

	if len(listed.Messages) != 1 {
		t.Errorf("the refused delete removed %d messages from the list, want the message still held", len(listed.Messages))
	}
}

// A delete naming a message the server does not hold — an identifier long gone, or one the path
// does not even carry as a number — is answered with not-found rather than pretending a removal.
func TestADeleteOfAMessageTheServerDoesNotHoldIsAnsweredWithNotFound(t *testing.T) {
	for _, path := range []string{
		"/api/admin/message/99999999999999",
		"/api/admin/message/not-a-number",
		"/api/admin/message/0",
		"/api/admin/message/-1",
	} {
		fixture := newAdminFixture()

		recorder := fixture.serve(adminRequest{
			method: http.MethodDelete,
			path:   path,
			token:  captureToken,
		})

		if recorder.Code != http.StatusNotFound {
			t.Errorf("the delete of %s was answered with %d, want %d", path, recorder.Code, http.StatusNotFound)
		}
	}
}
