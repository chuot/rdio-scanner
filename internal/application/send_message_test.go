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
		logs:      &fakes.Logs{},
		messages:  fakes.NewMessages(),
		scheduler: fakes.NewScheduler(),
		clock:     fakes.NewClock(time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)),
	}

	fixture.store = NewMessageStore(fixture.hub, fixture.scheduler, fixture.clock, fixture.messages)
	fixture.send = NewSendMessageHandler(fixture.store, fixture.logs, fixture.clock)
	fixture.current = NewGetCurrentMessageHandler(fixture.store)
	fixture.delete = NewDeleteMessageHandler(fixture.store)
	fixture.list = NewListMessagesHandler(fixture.store)

	return fixture
}

type messageFixture struct {
	hub       *fakes.Hub
	logs      *fakes.Logs
	messages  *fakes.Messages
	scheduler *fakes.Scheduler
	clock     *fakes.Clock

	store   *MessageStore
	send    *SendMessageHandler
	current *GetCurrentMessageHandler
	delete  *DeleteMessageHandler
	list    *ListMessagesHandler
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

// A send does not displace a held message: the history keeps every send, each scheduled message
// rides its own timer, and both reach the listener — the held one when its window opens.
func TestASendDoesNotDisplaceAHeldMessage(t *testing.T) {
	fixture := newMessageFixture()
	fixture.hub.Open("listener", "10.0.0.1")

	heldOpening := fixture.clock.Now().Add(90 * time.Minute)
	otherOpening := fixture.clock.Now().Add(time.Hour)

	held, err := fixture.send.Handle(context.Background(), SendMessageCommand{Text: "held", NotBefore: heldOpening})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}

	immediate, err := fixture.sendText("sent now")
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}

	if fixture.scheduler.PendingCount() != 1 {
		t.Errorf("the scheduler holds %d pending deliveries, want the held message's own timer left standing", fixture.scheduler.PendingCount())
	}

	fixture.clock.At = otherOpening
	fixture.scheduler.RunDue(time.Hour)

	delivered := fixture.deliveries("listener")
	if len(delivered) != 1 || delivered[0].ID != immediate.ID {
		t.Errorf("after the earlier opening the listener received %v, want only the immediate send pushed", delivered)
	}

	fixture.clock.At = heldOpening
	fixture.scheduler.RunDue(90 * time.Minute)

	delivered = fixture.deliveries("listener")
	if len(delivered) != 2 || delivered[1].ID != held.ID {
		t.Errorf("after the held window opened the listener received %v, want both sends delivered", delivered)
	}

	listed, err := fixture.list.Handle(context.Background(), ListMessagesQuery{})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}

	if len(listed) != 2 {
		t.Errorf("the history keeps %d messages, want every send kept", len(listed))
	}
}

// The case ordered delivery exists for: a message sent first but opening second is still
// deliverable after the listener acknowledges a message that opened earlier — the cursor's own
// message opened strictly before this one's window does, so the identifier rule alone must not
// drop it.
func TestAMessageThatOpensAfterTheCursorMessageIsStillDelivered(t *testing.T) {
	fixture := newMessageFixture()

	secondOpening := fixture.clock.Now().Add(time.Hour)
	firstOpening := fixture.clock.Now().Add(2 * time.Hour)

	opensLater, err := fixture.send.Handle(context.Background(), SendMessageCommand{Text: "sent first, opens second", NotBefore: firstOpening})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}

	opensEarlier, err := fixture.send.Handle(context.Background(), SendMessageCommand{Text: "sent second, opens first", NotBefore: secondOpening})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}

	if opensLater.ID >= opensEarlier.ID {
		t.Fatalf("the identifiers = %d and %d, want the first send below the second", opensLater.ID, opensEarlier.ID)
	}

	// The first window opens: the message sent second is the one delivered.
	fixture.clock.At = secondOpening
	fixture.scheduler.RunDue(time.Hour)

	message, found := fixture.current.Handle(context.Background(), GetCurrentMessageQuery{Cursor: 0})
	if !found || message.ID != opensEarlier.ID {
		t.Errorf("the pull answered %v (found %t), want the message that opened first", message, found)
	}

	// The listener acknowledges it; the other message's window then opens. The pull must still
	// answer it, even though its identifier sits below the cursor.
	fixture.clock.At = firstOpening
	fixture.scheduler.RunDue(2 * time.Hour)

	message, found = fixture.current.Handle(context.Background(), GetCurrentMessageQuery{Cursor: opensEarlier.ID})
	if !found || message.ID != opensLater.ID {
		t.Errorf("the pull answered %v (found %t), want the message that opens after the cursor's message", message, found)
	}
}

// Ties in delivery order break by identifier: two messages with no window opening share the
// first position, and the lower identifier is the one a pull answers with.
func TestDeliveryOrderBreaksTiesByIdentifier(t *testing.T) {
	fixture := newMessageFixture()

	first, err := fixture.sendText("first")
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}

	second, err := fixture.sendText("second")
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}

	message, found := fixture.current.Handle(context.Background(), GetCurrentMessageQuery{Cursor: 0})
	if !found || message.ID != first.ID {
		t.Errorf("the pull answered %v (found %t), want the lower identifier first", message, found)
	}

	message, found = fixture.current.Handle(context.Background(), GetCurrentMessageQuery{Cursor: first.ID})
	if !found || message.ID != second.ID {
		t.Errorf("the pull answered %v (found %t), want the message above the cursor", message, found)
	}

	if _, found := fixture.current.Handle(context.Background(), GetCurrentMessageQuery{Cursor: second.ID}); found {
		t.Error("a cursor above everything was answered, want nothing")
	}
}

// A cursor naming a deleted message falls back to the identifier rule alone: a message whose
// identifier sits below the deleted cursor is not delivered, because there is no window opening
// left to compare it against.
func TestACursorNamingADeletedMessageFallsBackToTheIdentifierRule(t *testing.T) {
	fixture := newMessageFixture()

	opening := fixture.clock.Now().Add(time.Hour)

	windowed, err := fixture.send.Handle(context.Background(), SendMessageCommand{Text: "windowed", NotBefore: opening})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}

	newer, err := fixture.sendText("newer")
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}

	if _, err := fixture.delete.Handle(context.Background(), DeleteMessageCommand{ID: newer.ID}); err != nil {
		t.Fatalf("Handle: %v", err)
	}

	fixture.clock.At = opening
	fixture.scheduler.RunDue(time.Hour)

	if _, found := fixture.current.Handle(context.Background(), GetCurrentMessageQuery{Cursor: newer.ID}); found {
		t.Error("a message below a deleted cursor was delivered, want the identifier rule alone")
	}

	if _, found := fixture.current.Handle(context.Background(), GetCurrentMessageQuery{Cursor: windowed.ID - 1}); !found {
		t.Error("the windowed message was not delivered to a cursor below it, want it answered")
	}
}

// The scheduled fire re-reads the table before broadcasting: a message whose row is gone — the
// delete never reached the store's timer — is never pushed.
func TestTheScheduledFireReadsTheTableAgainBeforeBroadcasting(t *testing.T) {
	fixture := newMessageFixture()
	fixture.hub.Open("listener", "10.0.0.1")

	opening := fixture.clock.Now().Add(time.Hour)

	scheduled, err := fixture.send.Handle(context.Background(), SendMessageCommand{Text: "scheduled", NotBefore: opening})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}

	delete(fixture.messages.Stored, scheduled.ID)

	fixture.clock.At = opening
	fixture.scheduler.RunDue(time.Hour)

	if len(fixture.deliveries("listener")) != 0 {
		t.Errorf("the listener received %v, want the fire to read the table and push nothing", fixture.deliveries("listener"))
	}
}

// The seed guards the identifier across a restart: a send after seeding stays above the highest
// identifier the table holds, the way the clock's guarantee holds within a run.
func TestSeedKeepsTheIdentifierGuardAboveTheTable(t *testing.T) {
	fixture := newMessageFixture()

	highest := fixture.clock.Now().UnixMilli() + 5000

	fixture.messages.Stored[highest] = domain.Message{ID: highest, SentAt: fixture.clock.Now(), Text: "before the restart"}

	fresh := NewMessageStore(fixture.hub, fixture.scheduler, fixture.clock, fixture.messages)

	if err := fresh.Seed(context.Background()); err != nil {
		t.Fatalf("Seed: %v", err)
	}

	result, err := NewSendMessageHandler(fresh, fixture.logs, fixture.clock).Handle(context.Background(), SendMessageCommand{Text: "after the restart"})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}

	if result.ID <= highest {
		t.Errorf("the identifier = %d, want it above the table's highest %d", result.ID, highest)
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

		if len(fixture.logs.Recorded()) != 0 {
			t.Errorf("%s: the refused send filed a log entry although nothing was sent", testCase.name)
		}
	}
}

// A send the server accepted files one entry in the server log, naming what the server
// stored rather than what was typed: the trace is the record of what reached the
// listening screens, so it carries the stored words.
func TestASentMessageFilesOneLogEntryNamingWhatWasStored(t *testing.T) {
	fixture := newMessageFixture()

	_, err := fixture.send.Handle(context.Background(), SendMessageCommand{Text: "  hello\u0000world  "})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}

	entries := fixture.logs.Recorded()
	if len(entries) != 1 {
		t.Fatalf("the send filed %d log entries, want exactly one", len(entries))
	}

	entry := entries[0]

	if entry.Level != domain.LogLevelInfo {
		t.Errorf("the entry was filed at level %q, want info", entry.Level)
	}

	if entry.Source != domain.LogSourceAdmin {
		t.Errorf("the entry was filed under source %q, want admin", entry.Source)
	}

	if !entry.DateTime.Equal(fixture.clock.Now()) {
		t.Errorf("the entry was filed at %v, want the clock's now", entry.DateTime)
	}

	if entry.Message != `a message was sent to listening screens: "hello world"` {
		t.Errorf("the entry says %q, want the stored text named", entry.Message)
	}
}

// A send whose window was named files the window in its entry too, in the words the
// form itself uses.
func TestASendNamesItsWindowInTheLogEntry(t *testing.T) {
	cases := []struct {
		name string
		cmd  SendMessageCommand
		want string
	}{
		{
			"both instants",
			SendMessageCommand{
				Text:      "storm warning",
				NotBefore: time.Date(2026, 12, 8, 13, 0, 0, 0, time.UTC),
				NotAfter:  time.Date(2026, 12, 8, 15, 0, 0, 0, time.UTC),
			},
			`a message was sent to listening screens: "storm warning" (show from 2026-12-08 13:00:00 until 2026-12-08 15:00:00)`,
		},
		{
			"a show from alone",
			SendMessageCommand{
				Text:      "storm warning",
				NotBefore: time.Date(2026, 12, 8, 13, 0, 0, 0, time.UTC),
			},
			`a message was sent to listening screens: "storm warning" (show from 2026-12-08 13:00:00)`,
		},
		{
			"a show until alone",
			SendMessageCommand{
				Text:     "storm warning",
				NotAfter: time.Date(2026, 12, 8, 15, 0, 0, 0, time.UTC),
			},
			`a message was sent to listening screens: "storm warning" (show until 2026-12-08 15:00:00)`,
		},
	}

	for _, testCase := range cases {
		fixture := newMessageFixture()

		_, err := fixture.send.Handle(context.Background(), testCase.cmd)
		if err != nil {
			t.Fatalf("%s: Handle: %v", testCase.name, err)
		}

		entries := fixture.logs.Recorded()
		if len(entries) != 1 {
			t.Fatalf("%s: the send filed %d log entries, want exactly one", testCase.name, len(entries))
		}

		if entries[0].Message != testCase.want {
			t.Errorf("%s: the entry says %q, want %q", testCase.name, entries[0].Message, testCase.want)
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
