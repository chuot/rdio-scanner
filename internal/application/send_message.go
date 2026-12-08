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
// message was assigned.
type SendMessageResult struct {
	ID int64
}

// SendMessageHandler is the send command's entry point. The store holds the rules — what text
// can be carried, what window can be named, and when a message reaches the listeners — so the
// handler is the command's door and the store is its brain.
type SendMessageHandler struct {
	store *MessageStore
}

// NewSendMessageHandler returns the send handler over the given store.
func NewSendMessageHandler(store *MessageStore) *SendMessageHandler {
	return &SendMessageHandler{store: store}
}

// Handle carries the send to the store, which assigns the identifier, holds the message as the
// current one, and pushes it or schedules its delivery according to its window.
func (handler *SendMessageHandler) Handle(ctx context.Context, command SendMessageCommand) (SendMessageResult, error) {
	return handler.store.Send(command)
}

// GetCurrentMessageQuery is a listener's pull: the last identifier it acknowledged. A message
// at or below the cursor has already been seen and is not handed out again.
type GetCurrentMessageQuery struct {
	Cursor int64
}

// GetCurrentMessageHandler is the pull query's entry point, answered from the store's current
// message.
type GetCurrentMessageHandler struct {
	store *MessageStore
}

// NewGetCurrentMessageHandler returns the pull handler over the given store.
func NewGetCurrentMessageHandler(store *MessageStore) *GetCurrentMessageHandler {
	return &GetCurrentMessageHandler{store: store}
}

// Handle returns the current message when there is one the listener has not seen and its window
// is open, and reports false otherwise: no message held, the window not open yet or already
// closed, or the identifier at or below the cursor.
func (handler *GetCurrentMessageHandler) Handle(ctx context.Context, query GetCurrentMessageQuery) (domain.Message, bool) {
	return handler.store.Current(query)
}

// MessageStore holds the one message the server currently has: what it is, the identifier the
// next send must stay above, and the scheduled delivery a message whose window has not opened
// yet rides on. The message lives in memory alone — a restart loses it, and that is recorded.
type MessageStore struct {
	hub       ports.Hub
	scheduler ports.Scheduler
	clock     ports.Clock

	mutex   sync.Mutex
	held    bool
	current domain.Message
	lastID  int64
	pending ports.Timer
}

// NewMessageStore returns a store that delivers through the hub, schedules through the
// scheduler, and reads the time from the clock.
func NewMessageStore(hub ports.Hub, scheduler ports.Scheduler, clock ports.Clock) *MessageStore {
	return &MessageStore{
		hub:       hub,
		scheduler: scheduler,
		clock:     clock,
	}
}

// Send holds the message as the current one and delivers it: at once when its window is open,
// through the scheduler when the window has not opened yet. A send replaces whatever was held,
// cancelling the delivery the replaced message had scheduled. The text is made safe and capped,
// and a send that cannot carry a message — empty text, an inverted window, a window that has
// already closed — is refused with ErrMessageRefused and holds or pushes nothing.
func (store *MessageStore) Send(command SendMessageCommand) (SendMessageResult, error) {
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
		Text:      text,
		NotBefore: command.NotBefore,
		NotAfter:  command.NotAfter,
	}

	store.lastID = message.ID
	store.held = true
	store.current = message

	if store.pending != nil {
		store.pending.Cancel()
		store.pending = nil
	}

	if !command.NotBefore.IsZero() && command.NotBefore.After(now) {
		scheduled := message

		store.pending = store.scheduler.Schedule(command.NotBefore.Sub(now), func() {
			store.mutex.Lock()
			stillCurrent := store.held && store.current.ID == scheduled.ID
			store.mutex.Unlock()

			if stillCurrent {
				store.hub.BroadcastMessage(scheduled)
			}
		})
	} else {
		store.hub.BroadcastMessage(message)
	}

	return SendMessageResult{ID: message.ID}, nil
}

// Current returns the message a pull at the given cursor should receive, when there is one: the
// held message, only while its window is open and its identifier is above the cursor. A message
// at or below the cursor has already been acknowledged and is not handed out again.
func (store *MessageStore) Current(query GetCurrentMessageQuery) (domain.Message, bool) {
	now := store.clock.Now()

	store.mutex.Lock()
	defer store.mutex.Unlock()

	if !store.held || !store.current.IsActive(now) || store.current.ID <= query.Cursor {
		return domain.Message{}, false
	}

	return store.current, true
}
