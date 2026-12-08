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
	"errors"
	"strings"
	"testing"
	"time"

	"rdio-scanner/internal/application/fakes"
	"rdio-scanner/internal/domain"
)

func newMessageFixture() *messageFixture {
	fixture := &messageFixture{
		hub:       fakes.NewHub(),
		scheduler: fakes.NewScheduler(),
		clock:     fakes.NewClock(time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)),
	}

	fixture.store = NewMessageStore(fixture.hub, fixture.scheduler, fixture.clock)
	fixture.send = NewSendMessageHandler(fixture.store)
	fixture.current = NewGetCurrentMessageHandler(fixture.store)

	return fixture
}

type messageFixture struct {
	hub       *fakes.Hub
	scheduler *fakes.Scheduler
	clock     *fakes.Clock

	store   *MessageStore
	send    *SendMessageHandler
	current *GetCurrentMessageHandler
}

func (fixture *messageFixture) sendText(text string) (SendMessageResult, error) {
	return fixture.send.Handle(context.Background(), SendMessageCommand{Text: text})
}

func (fixture *messageFixture) deliveries(clientID string) []domain.Message {
	return fixture.hub.DeliveredMessages[clientID]
}

// A send with an open window is pushed to the listeners at once and held as the current message.
func TestASentMessageIsPushedToTheListenersAndHeldAsTheCurrentOne(t *testing.T) {
	fixture := newMessageFixture()
	fixture.hub.Open("listener", "10.0.0.1")

	result, err := fixture.sendText("Maintenance tonight")
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}

	if result.ID != fixture.clock.Now().UnixMilli() {
		t.Errorf("the assigned identifier = %d, want the clock's millisecond %d", result.ID, fixture.clock.Now().UnixMilli())
	}

	delivered := fixture.deliveries("listener")
	if len(delivered) != 1 || delivered[0].ID != result.ID || delivered[0].Text != "Maintenance tonight" {
		t.Errorf("the listener received %v, want the message that was sent", delivered)
	}

	message, found := fixture.current.Handle(context.Background(), GetCurrentMessageQuery{Cursor: 0})
	if !found || message.ID != result.ID {
		t.Errorf("the current message = %v (found %t), want the message that was sent", message, found)
	}
}

// Two sends in the same millisecond receive distinct increasing identifiers.
func TestSendsInTheSameMillisecondReceiveIncreasingIdentifiers(t *testing.T) {
	fixture := newMessageFixture()

	first, err := fixture.sendText("first")
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}

	second, err := fixture.sendText("second")
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}

	if second.ID != first.ID+1 {
		t.Errorf("the second identifier = %d, want %d, one above the first", second.ID, first.ID+1)
	}
}

// A clock that steps backwards still yields identifiers above every previously assigned one.
func TestAClockThatStepsBackwardsStillYieldsIncreasingIdentifiers(t *testing.T) {
	fixture := newMessageFixture()

	first, err := fixture.sendText("first")
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}

	fixture.clock.At = fixture.clock.At.Add(-48 * time.Hour)

	second, err := fixture.sendText("second")
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}

	if second.ID != first.ID+1 {
		t.Errorf("after the clock stepped back the identifier = %d, want %d, above every previous one", second.ID, first.ID+1)
	}
}

// A message whose window opens in the future is held, not pushed, and is delivered when the
// scheduled moment arrives.
func TestAMessageWithAFutureOpeningIsHeldUntilItsWindowOpens(t *testing.T) {
	fixture := newMessageFixture()
	fixture.hub.Open("listener", "10.0.0.1")

	opening := fixture.clock.Now().Add(time.Hour)

	result, err := fixture.send.Handle(context.Background(), SendMessageCommand{Text: "later", NotBefore: opening})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}

	if len(fixture.deliveries("listener")) != 0 {
		t.Errorf("a message whose window has not opened was pushed, want it held")
	}

	if fixture.scheduler.PendingCount() != 1 {
		t.Fatalf("the scheduler holds %d pending deliveries, want 1", fixture.scheduler.PendingCount())
	}

	if _, found := fixture.current.Handle(context.Background(), GetCurrentMessageQuery{Cursor: 0}); found {
		t.Errorf("a message whose window has not opened is handed to a pull, want it held")
	}

	fixture.clock.At = opening
	fixture.scheduler.RunDue(time.Hour)

	delivered := fixture.deliveries("listener")
	if len(delivered) != 1 || delivered[0].ID != result.ID {
		t.Errorf("when the window opened the listener received %v, want the held message", delivered)
	}
}

// Replacing a held message cancels the delivery its window had scheduled: the replaced message is
// never delivered, and only the replacement is.
func TestReplacingAHeldMessageCancelsItsScheduledDelivery(t *testing.T) {
	fixture := newMessageFixture()
	fixture.hub.Open("listener", "10.0.0.1")

	opening := fixture.clock.Now().Add(time.Hour)

	replaced, err := fixture.send.Handle(context.Background(), SendMessageCommand{Text: "replaced", NotBefore: opening})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}

	replacement, err := fixture.sendText("replacement")
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}

	if fixture.scheduler.PendingCount() != 0 {
		t.Errorf("the scheduler still holds %d pending deliveries after the replacement, want none", fixture.scheduler.PendingCount())
	}

	fixture.clock.At = opening
	fixture.scheduler.RunDue(time.Hour)

	for _, message := range fixture.deliveries("listener") {
		if message.ID == replaced.ID {
			t.Errorf("the replaced message was delivered although its delivery was cancelled")
		}
	}

	message, found := fixture.current.Handle(context.Background(), GetCurrentMessageQuery{Cursor: 0})
	if !found || message.ID != replacement.ID {
		t.Errorf("the current message = %v (found %t), want the replacement", message, found)
	}
}

// A send with no text, a window that closes before it opens, or a window that has already closed
// is refused, and nothing is held or pushed.
func TestARefusedSendHoldsAndPushesNothing(t *testing.T) {
	cases := []struct {
		name string
		cmd  SendMessageCommand
	}{
		{"no text", SendMessageCommand{}},
		{"only whitespace", SendMessageCommand{Text: "   "}},
		{"only control characters", SendMessageCommand{Text: "\n\t"}},
		{"an inverted window", SendMessageCommand{Text: "text", NotBefore: time.Date(2026, 12, 8, 13, 0, 0, 0, time.UTC), NotAfter: time.Date(2026, 12, 8, 12, 30, 0, 0, time.UTC)}},
		{"a window that has already closed", SendMessageCommand{Text: "text", NotAfter: time.Date(2026, 12, 8, 11, 0, 0, 0, time.UTC)}},
	}

	for _, testCase := range cases {
		fixture := newMessageFixture()
		fixture.hub.Open("listener", "10.0.0.1")

		_, err := fixture.send.Handle(context.Background(), testCase.cmd)
		if !errors.Is(err, ErrMessageRefused) {
			t.Errorf("%s: Handle returned %v, want the refusal", testCase.name, err)
			continue
		}

		if len(fixture.deliveries("listener")) != 0 {
			t.Errorf("%s: the listener was sent a message although the send was refused", testCase.name)
		}

		if _, found := fixture.current.Handle(context.Background(), GetCurrentMessageQuery{Cursor: 0}); found {
			t.Errorf("%s: a refused send left a message held", testCase.name)
		}
	}
}

// A message longer than the cap is truncated to it, the way every other outside text is.
func TestAnOverlongMessageIsTruncatedToTheCap(t *testing.T) {
	fixture := newMessageFixture()

	_, err := fixture.sendText(strings.Repeat("x", domain.MaxMessageLength+200))
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}

	message, found := fixture.current.Handle(context.Background(), GetCurrentMessageQuery{Cursor: 0})
	if !found {
		t.Fatalf("the truncated message is not held")
	}

	if len([]rune(message.Text)) != domain.MaxMessageLength {
		t.Errorf("the held message carries %d characters, want the cap of %d", len([]rune(message.Text)), domain.MaxMessageLength)
	}
}

// A message whose window has closed is never handed to a pull again, however the clock moves.
func TestAMessageWhoseWindowHasClosedIsNeverHandedOut(t *testing.T) {
	fixture := newMessageFixture()

	closing := fixture.clock.Now().Add(time.Hour)

	_, err := fixture.send.Handle(context.Background(), SendMessageCommand{Text: "text", NotAfter: closing})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}

	fixture.clock.At = closing

	if _, found := fixture.current.Handle(context.Background(), GetCurrentMessageQuery{Cursor: 0}); found {
		t.Errorf("a message at the instant its window closes is handed to a pull, want it gone for good")
	}
}
