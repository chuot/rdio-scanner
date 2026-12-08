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

package dto

import (
	"time"

	"rdio-scanner/internal/domain"
)

// MessagePayload is the operator's message as the listener protocol carries it, in a push and in a
// pull's answer: the identifier a listener acknowledges and stores as its cursor, the text it
// reads, and the instant the message's window opens when it names one. The identifier is written
// as a JSON number, the way the server writes every other identifier; a unix-millis value sits
// far below the range JSON numbers hold exactly. The window opening follows the same rule: absent
// for a message that opens at once, so an immediate message's frame is byte-for-byte the frame the
// protocol carried before the window existed.
type MessagePayload struct {
	ID        int64  `json:"id"`
	Text      string `json:"text"`
	NotBefore *int64 `json:"notBefore,omitempty"`
}

// NewMessagePayload converts a stored message into the frame's payload, naming the window
// opening only when the message's window has one.
func NewMessagePayload(message domain.Message) MessagePayload {
	payload := MessagePayload{ID: message.ID, Text: message.Text}

	if !message.NotBefore.IsZero() {
		opening := message.NotBefore.UnixMilli()
		payload.NotBefore = &opening
	}

	return payload
}

// MessageSendReply is what an accepted send is answered with: the identifier the message was
// assigned. The identifier is written as a JSON number, the way the server writes every other
// identifier.
type MessageSendReply struct {
	ID int64 `json:"id"`
}

// MessageListEntry is one row of the operator's list: everything a row is drawn from — the
// identifier a delete names and a clone carries, the text, the instant the message was sent, and
// the window's bounds where it names them. A bound the message does not name is absent rather than
// a zeroed instant, the way the frame's window opening is absent for an immediate message.
type MessageListEntry struct {
	ID        int64      `json:"id"`
	Text      string     `json:"text"`
	SentAt    time.Time  `json:"sentAt"`
	NotBefore *time.Time `json:"notBefore,omitempty"`
	NotAfter  *time.Time `json:"notAfter,omitempty"`
}

// NewMessageListEntry converts a stored message into its row of the operator's list, naming the
// window's bounds only where the message's window has them.
func NewMessageListEntry(message domain.Message) MessageListEntry {
	entry := MessageListEntry{ID: message.ID, Text: message.Text, SentAt: message.SentAt}

	if !message.NotBefore.IsZero() {
		opening := message.NotBefore
		entry.NotBefore = &opening
	}

	if !message.NotAfter.IsZero() {
		closing := message.NotAfter
		entry.NotAfter = &closing
	}

	return entry
}

// MessageListReply is what the list is answered with: every message the server holds, newest send
// first, upcoming and past alike — the groups the reader derives from the rows' window instants.
type MessageListReply struct {
	Messages []MessageListEntry `json:"messages"`
}
