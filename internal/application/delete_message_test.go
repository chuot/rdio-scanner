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

package application

import (
	"context"
	"testing"
	"time"
)

// A delete cancels a scheduled message before its window opens: the timer is abandoned, the row
// leaves the table, nothing is pushed when the moment passes, and a pull never answers it.
func TestADeleteCancelsAScheduledMessageBeforeItsWindowOpens(t *testing.T) {
	fixture := newMessageFixture()
	fixture.hub.Open("listener", "10.0.0.1")

	opening := fixture.clock.Now().Add(time.Hour)

	scheduled, err := fixture.send.Handle(context.Background(), SendMessageCommand{Text: "scheduled", NotBefore: opening})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}

	if fixture.scheduler.PendingCount() != 1 {
		t.Fatalf("the scheduler holds %d pending deliveries, want 1", fixture.scheduler.PendingCount())
	}

	result, err := fixture.delete.Handle(context.Background(), DeleteMessageCommand{ID: scheduled.ID})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}

	if !result.Removed {
		t.Error("the delete reported nothing removed, want the row gone")
	}

	if fixture.scheduler.PendingCount() != 0 {
		t.Errorf("the scheduler still holds %d pending deliveries, want the cancelled message's timer gone", fixture.scheduler.PendingCount())
	}

	fixture.clock.At = opening
	fixture.scheduler.RunDue(time.Hour)

	if len(fixture.deliveries("listener")) != 0 {
		t.Errorf("the listener received %v, want the cancelled message never pushed", fixture.deliveries("listener"))
	}

	if _, found := fixture.current.Handle(context.Background(), GetCurrentMessageQuery{Cursor: 0}); found {
		t.Error("a deleted message is handed to a pull, want it gone for good")
	}
}

// A delete removes a past message from the list for good: the row leaves the table and the pull
// never answers it again.
func TestADeleteRemovesAPastMessageFromTheList(t *testing.T) {
	fixture := newMessageFixture()

	sent, err := fixture.sendText("past")
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}

	listed, err := fixture.list.Handle(context.Background(), ListMessagesQuery{})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}

	if len(listed) != 1 {
		t.Fatalf("the list holds %d messages, want the one send", len(listed))
	}

	result, err := fixture.delete.Handle(context.Background(), DeleteMessageCommand{ID: sent.ID})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}

	if !result.Removed {
		t.Error("the delete reported nothing removed, want the row gone")
	}

	listed, err = fixture.list.Handle(context.Background(), ListMessagesQuery{})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}

	if len(listed) != 0 {
		t.Errorf("the list holds %d messages after the delete, want none", len(listed))
	}

	if _, found := fixture.current.Handle(context.Background(), GetCurrentMessageQuery{Cursor: 0}); found {
		t.Error("a deleted message is handed to a pull, want it gone for good")
	}
}

// Deleting what is not there removes nothing: the answer says so, and the caller answers it
// with its own not-found.
func TestADeleteOfWhatIsNotThereRemovesNothing(t *testing.T) {
	fixture := newMessageFixture()

	result, err := fixture.delete.Handle(context.Background(), DeleteMessageCommand{ID: 12345})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}

	if result.Removed {
		t.Error("the delete reported a row removed, want nothing removed")
	}
}
