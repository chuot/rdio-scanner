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

import (
	"testing"
	"time"
)

// The instant the message tests are built around.
var messageNow = time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)

// A message with no window is active at any instant; a message with a window is active only while
// the window is open: it opens at its not-before instant and closes at its not-after instant, and
// at the closing instant it is already closed.
func TestAMessageIsOnlyActiveWhileItsWindowIsOpen(t *testing.T) {
	plain := Message{ID: 1, Text: "status"}

	if !plain.IsActive(messageNow) {
		t.Errorf("a message with no window is not active, want it active at any instant")
	}

	if !plain.IsActive(messageNow.Add(-100 * time.Hour)) {
		t.Errorf("a message with no window is not active a century ago, want it active at any instant")
	}

	windowed := Message{
		ID:        2,
		Text:      "maintenance tonight",
		NotBefore: messageNow.Add(time.Hour),
		NotAfter:  messageNow.Add(2 * time.Hour),
	}

	if windowed.IsActive(messageNow) {
		t.Errorf("a message whose window opens in an hour is active now, want it held")
	}

	if !windowed.IsActive(messageNow.Add(time.Hour)) {
		t.Errorf("a message at the instant its window opens is not active, want the window open at not-before")
	}

	if !windowed.IsActive(messageNow.Add(90 * time.Minute)) {
		t.Errorf("a message halfway through its window is not active, want it active")
	}

	if windowed.IsActive(messageNow.Add(2 * time.Hour)) {
		t.Errorf("a message at the instant its window closes is still active, want the window closed at not-after")
	}

	if windowed.IsActive(messageNow.Add(3 * time.Hour)) {
		t.Errorf("a message an hour past its window is still active, want it closed for good")
	}
}

// Message identifiers never decrease and are never reused: each one is the clock's millisecond or
// the previous identifier plus one, whichever is later, so same-millisecond sends stay distinct and
// a clock that steps backwards still yields identifiers above every previously assigned one.
func TestMessageIdentifiersNeverDecrease(t *testing.T) {
	if got := NextMessageID(messageNow, 0); got != messageNow.UnixMilli() {
		t.Errorf("the first identifier after none is %d, want the clock's millisecond %d", got, messageNow.UnixMilli())
	}

	first := NextMessageID(messageNow, 0)
	second := NextMessageID(messageNow, first)

	if second != first+1 {
		t.Errorf("a second send in the same millisecond yields %d, want %d, one above the first", second, first+1)
	}

	backwards := messageNow.Add(-48 * time.Hour)

	if got := NextMessageID(backwards, second); got != second+1 {
		t.Errorf("a clock stepped 48 hours backwards yields %d, want %d, above every previous identifier", got, second+1)
	}
}
