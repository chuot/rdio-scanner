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

package domain

import "time"

// MaxMessageLength is the longest message the server will carry: a message is a notice, not a
// document, and the cap keeps one send from filling a listener's screen.
const MaxMessageLength = 1000

// Message is the operator's notice to the listeners: a status or a change, shown on the listening
// screens until a listener acknowledges it. The window is optional on both sides — a zero instant
// is no bound — and the message lives in the server's database: every send is a row, and a
// restart loses none of them.
type Message struct {
	// ID is the message's identity, assigned so that identifiers never decrease and are never
	// reused; a listener's cursor holds the last identifier it acknowledged.
	ID int64
	// SentAt is the instant the message was sent, the instant the operator's list orders by.
	SentAt time.Time
	// Text is what the listener reads, already made safe: control characters become spaces and
	// the length is capped.
	Text string
	// NotBefore is the instant the message may first be delivered; zero means immediately.
	NotBefore time.Time
	// NotAfter is the instant the message stops being delivered; zero means it never expires.
	NotAfter time.Time
}

// IsActive reports whether this message may be delivered at the given instant: the window opens at
// not-before, if named, and closes at not-after, if named. At the closing instant the message is
// already closed — a window is a half-open interval — so a message never comes back once its
// not-after has passed.
func (message Message) IsActive(at time.Time) bool {
	if !message.NotBefore.IsZero() && at.Before(message.NotBefore) {
		return false
	}

	if !message.NotAfter.IsZero() && !at.Before(message.NotAfter) {
		return false
	}

	return true
}

// NextMessageID is the identifier for a message sent at the given instant, given the last
// identifier assigned: the clock's millisecond, or the previous identifier plus one, whichever is
// later. Identifiers therefore strictly increase across sends, stay above every previously assigned
// identifier when the clock steps backwards or two sends share a millisecond, and are never reused
// — a listener's cursor can never outrun a fresh message.
func NextMessageID(now time.Time, last int64) int64 {
	if id := now.UnixMilli(); id > last {
		return id
	}

	return last + 1
}
