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
	"sort"
	"strings"
	"sync"
	"time"

	"rdio-scanner/internal/application/ports"
	"rdio-scanner/internal/domain"
)

// ErrMessageRefused refuses a send whose text or window cannot carry a message: text that is
// empty once it is made safe, a window that inverts, or a window that has already closed.
var ErrMessageRefused = errors.New("message refused")

// SendMessageCommand is the operator's send: the text to show, and the optional window the
// message may be delivered in.
type SendMessageCommand struct {
	Text      string
	NotBefore time.Time
	NotAfter  time.Time
}

// SendMessageResult is what a send that was not refused carries back: the identifier the
// message was assigned, and the text and window the store settled on. The handler files the
// send's trace from these — the entry is the record of what the listeners saw, so it names
// what the store stored, not what the command typed.
type SendMessageResult struct {
	ID        int64
	Text      string
	NotBefore time.Time
	NotAfter  time.Time
}

// SendMessageHandler is the send command's entry point. The store holds the rules — what text
// can be carried, what window can be named, and when a message reaches the listeners — so the
// handler is the command's door and the store is its brain. The door also files the send's
// trace: one entry in the server log for every send the store accepted, naming the stored text
// and the window when the send named one.
type SendMessageHandler struct {
	store *MessageStore
	logs  ports.LogRepository
	clock ports.Clock
}

// NewSendMessageHandler returns the send handler over the given store, filing its trace
// through the given log repository at the given clock's time.
func NewSendMessageHandler(store *MessageStore, logs ports.LogRepository, clock ports.Clock) *SendMessageHandler {
	return &SendMessageHandler{store: store, logs: logs, clock: clock}
}

// Handle carries the send to the store, which assigns the identifier, writes the message to the
// table, and pushes it or schedules its delivery according to its window. A send the store
// accepted files one entry in the server log; a refused one files nothing.
func (handler *SendMessageHandler) Handle(ctx context.Context, command SendMessageCommand) (SendMessageResult, error) {
	result, err := handler.store.Send(ctx, command)
	if err != nil {
		return result, err
	}

	handler.writeLog(ctx, sendLogMessage(result))

	return result, nil
}

// sendLogMessage is the entry a settled send files: the stored text in quotes, and the window
// in the words the send form itself uses when the send named one.
func sendLogMessage(result SendMessageResult) string {
	message := `a message was sent to listening screens: "` + result.Text + `"`

	switch {
	case !result.NotBefore.IsZero() && !result.NotAfter.IsZero():
		message += " (show from " + formatWindowInstant(result.NotBefore) + " until " + formatWindowInstant(result.NotAfter) + ")"
	case !result.NotBefore.IsZero():
		message += " (show from " + formatWindowInstant(result.NotBefore) + ")"
	case !result.NotAfter.IsZero():
		message += " (show until " + formatWindowInstant(result.NotAfter) + ")"
	}

	return message
}

// formatWindowInstant is a window instant in the words an operator reads off the log view's
// timestamps: year, month, day, and the time of day.
func formatWindowInstant(at time.Time) string {
	return at.Format("2006-01-02 15:04:05")
}

// writeLog files the send's trace at info level under the admin source.
func (handler *SendMessageHandler) writeLog(ctx context.Context, message string) {
	appendServerLog(ctx, handler.logs, handler.clock, domain.LogLevelInfo, domain.LogSourceAdmin, message)
}

// GetCurrentMessageQuery is a listener's pull: the last identifier it acknowledged. The store
// answers with the first message in delivery order that is deliverable for the cursor — its
// identifier above it, or the cursor's own message having opened its window strictly earlier.
type GetCurrentMessageQuery struct {
	Cursor int64
}

// GetCurrentMessageHandler is the pull query's entry point, answered from the table: the first
// message in delivery order that is deliverable for the cursor and whose window is open now.
type GetCurrentMessageHandler struct {
	store *MessageStore
}

// NewGetCurrentMessageHandler returns the pull handler over the given store.
func NewGetCurrentMessageHandler(store *MessageStore) *GetCurrentMessageHandler {
	return &GetCurrentMessageHandler{store: store}
}

// Handle returns the first deliverable message when there is one — no message held, the window
// not open yet or already closed, and a cursor above everything in delivery order all answer
// with nothing — and reports false otherwise.
func (handler *GetCurrentMessageHandler) Handle(ctx context.Context, query GetCurrentMessageQuery) (domain.Message, bool) {
	return handler.store.Current(ctx, query)
}

// MessageStore holds the server's messages: the identifier the next send must stay above, and
// the scheduled delivery each future-window message rides on. Every send is a row in the
// repository — the history keeps every send, and a restart loses none of them — and every
// delivery reads the table fresh, so a deleted message is never pushed and never pulled again.
type MessageStore struct {
	hub       ports.Hub
	scheduler ports.Scheduler
	clock     ports.Clock
	repo      ports.MessageRepository

	mutex  sync.Mutex
	lastID int64
	timers map[int64]ports.Timer
}

// NewMessageStore returns a store that delivers through the hub, schedules through the
// scheduler, reads the time from the clock, and keeps its messages in the repository.
func NewMessageStore(hub ports.Hub, scheduler ports.Scheduler, clock ports.Clock, repo ports.MessageRepository) *MessageStore {
	return &MessageStore{
		hub:       hub,
		scheduler: scheduler,
		clock:     clock,
		repo:      repo,
		timers:    map[int64]ports.Timer{},
	}
}

// Send writes the message and delivers it: at once when its window is open, through the
// scheduler when the window has not opened yet. A send never displaces another message — the
// history keeps every send, and each scheduled message rides its own timer. The text is made
// safe and capped, and a send that cannot carry a message — empty text, an inverted window, a
// window that has already closed — is refused with ErrMessageRefused and writes or pushes
// nothing.
func (store *MessageStore) Send(ctx context.Context, command SendMessageCommand) (SendMessageResult, error) {
	now := store.clock.Now()

	text := strings.TrimSpace(domain.SanitizeText(command.Text, domain.MaxMessageLength))

	if text == "" {
		return SendMessageResult{}, ErrMessageRefused
	}

	if !command.NotAfter.IsZero() {
		if !command.NotBefore.IsZero() && !command.NotAfter.After(command.NotBefore) {
			return SendMessageResult{}, ErrMessageRefused
		}

		if !command.NotAfter.After(now) {
			return SendMessageResult{}, ErrMessageRefused
		}
	}

	store.mutex.Lock()
	defer store.mutex.Unlock()

	message := domain.Message{
		ID:        domain.NextMessageID(now, store.lastID),
		SentAt:    now,
		Text:      text,
		NotBefore: command.NotBefore,
		NotAfter:  command.NotAfter,
	}

	store.lastID = message.ID

	if err := store.repo.SaveMessage(ctx, message); err != nil {
		return SendMessageResult{}, err
	}

	if !command.NotBefore.IsZero() && command.NotBefore.After(now) {
		scheduled := message
		delay := command.NotBefore.Sub(now)

		store.timers[scheduled.ID] = store.scheduler.Schedule(delay, func() {
			store.deliverWhenOpened(context.Background(), scheduled.ID)
		})
	} else {
		store.hub.BroadcastMessage(message)
	}

	return SendMessageResult{ID: message.ID, Text: message.Text, NotBefore: message.NotBefore, NotAfter: message.NotAfter}, nil
}

// deliverWhenOpened is a scheduled window opening arriving: the table is read again before
// anything is broadcast, so a message deleted before its window opened is never pushed, and the
// row that is broadcast is the row the table holds.
func (store *MessageStore) deliverWhenOpened(ctx context.Context, id int64) {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	delete(store.timers, id)

	listed, err := store.repo.AllMessages(ctx)
	if err != nil {
		return
	}

	for _, message := range listed {
		if message.ID == id && message.IsActive(store.clock.Now()) {
			store.hub.BroadcastMessage(message)

			return
		}
	}
}

// Current returns the message a pull at the given cursor should receive, when there is one: the
// first message in delivery order that is deliverable for the cursor and whose window is open
// now. Delivery orders by window-opening instant — messages with no not-before first, ties
// broken by identifier — because an identifier orders sends, not openings. A message is
// deliverable when its identifier is above the cursor, or when the message the cursor names
// opened its window strictly earlier: a scheduled message must not be lost behind the cursor of
// one that opened after it. A cursor naming a deleted message falls back to the identifier rule
// alone, which can only under-deliver in the direction a delete intends.
func (store *MessageStore) Current(ctx context.Context, query GetCurrentMessageQuery) (domain.Message, bool) {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	listed, err := store.repo.AllMessages(ctx)
	if err != nil {
		return domain.Message{}, false
	}

	now := store.clock.Now()

	active := make([]domain.Message, 0, len(listed))

	for _, message := range listed {
		if message.IsActive(now) {
			active = append(active, message)
		}
	}

	sort.Slice(active, func(i, j int) bool {
		left, right := openingOf(active[i]), openingOf(active[j])

		if !left.Equal(right) {
			return left.Before(right)
		}

		return active[i].ID < active[j].ID
	})

	var cursorMessage *domain.Message

	for i := range listed {
		if listed[i].ID == query.Cursor {
			cursorMessage = &listed[i]
			break
		}
	}

	for _, message := range active {
		if message.ID > query.Cursor {
			return message, true
		}

		if cursorMessage != nil && openingOf(*cursorMessage).Before(openingOf(message)) {
			return message, true
		}
	}

	return domain.Message{}, false
}

// openingOf is the instant a message's window opens: its not-before, and the zero instant when
// it names none — an immediate message opens before every scheduled one, and the zero instant is
// how delivery order says so.
func openingOf(message domain.Message) time.Time {
	return message.NotBefore
}

// List reads every message the server holds, newest send first — the record of what has been
// sent, upcoming and past alike, the groups the reader derives from the window instants.
func (store *MessageStore) List(ctx context.Context) ([]domain.Message, error) {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	return store.repo.AllMessages(ctx)
}

// Delete removes a message for good: its scheduled timer is cancelled before it can fire, the
// row leaves the repository, and a pull never answers it again. A message already on a
// listener's screen stays there until that listener acknowledges it — the delete stops future
// delivery, it does not yank a dialog out from under anyone reading it.
func (store *MessageStore) Delete(ctx context.Context, command DeleteMessageCommand) (DeleteMessageResult, error) {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	if timer, ok := store.timers[command.ID]; ok {
		timer.Cancel()
		delete(store.timers, command.ID)
	}

	removed, err := store.repo.DeleteMessage(ctx, command.ID)
	if err != nil {
		return DeleteMessageResult{}, err
	}

	return DeleteMessageResult{Removed: removed}, nil
}

// Seed guards the identifier across a restart: the highest identifier the table holds becomes
// the floor the next send must stay above, so the clock's guarantee holds over the rows written
// before the restart the way it holds within a run.
func (store *MessageStore) Seed(ctx context.Context) error {
	highest, err := store.repo.HighestMessageID(ctx)
	if err != nil {
		return err
	}

	store.mutex.Lock()
	defer store.mutex.Unlock()

	if highest > store.lastID {
		store.lastID = highest
	}

	return nil
}
