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

// MessagePayload is the operator's message as the listener protocol carries it, in a push and in a
// pull's answer: the identifier a listener acknowledges and stores as its cursor, and the text it
// reads. The identifier is written as a JSON number, the way the server writes every other
// identifier; a unix-millis value sits far below the range JSON numbers hold exactly.
type MessagePayload struct {
	ID   int64  `json:"id"`
	Text string `json:"text"`
}

// MessageSendReply is what an accepted send is answered with: the identifier the message was
// assigned. The identifier is written as a JSON number, the way the server writes every other
// identifier.
type MessageSendReply struct {
	ID int64 `json:"id"`
}
