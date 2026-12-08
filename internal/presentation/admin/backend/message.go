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
	"net/http"
	"time"

	"rdio-scanner/internal/application"
	"rdio-scanner/internal/presentation/common/dto"
	"rdio-scanner/internal/presentation/common/upgrade"
)

// Message carries the operator's message to the listeners' screens. The endpoint holds no rule
// of its own — an upgrade request is refused the way any method it does not answer is, before
// the credential is looked at; the session is asked before the method, as the MCP settings ask
// it; and what was submitted is handed to the send command that owns the text and the window.
func (admin *Admin) Message(w http.ResponseWriter, r *http.Request) {
	if upgrade.Wanted(r) {
		w.WriteHeader(http.StatusMethodNotAllowed)

		return
	}

	if !admin.sessionIsOpen(r) {
		w.WriteHeader(http.StatusUnauthorized)

		return
	}

	switch r.Method {
	case http.MethodPost:
		admin.sendMessage(r, w)

	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

// sendMessage answers an accepted send with the identifier it was assigned, and a refused one —
// empty text, an inverted or already-closed window — with a bad request. A window instant the
// server cannot read is not a bound: the send goes with no bound on that side, the way the search
// payload reads a date it cannot parse, because a field the form may not have filled is not a
// reason to lose the message.
func (admin *Admin) sendMessage(r *http.Request, w http.ResponseWriter) {
	submitted, err := decodeObject(r)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)

		return
	}

	text, _ := submitted["text"].(string)

	result, err := admin.message.Handle(r.Context(), application.SendMessageCommand{
		Text:      text,
		NotBefore: windowInstant(submitted["notBefore"]),
		NotAfter:  windowInstant(submitted["notAfter"]),
	})
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)

		return
	}

	writeJSON(w, dto.MessageSendReply{ID: result.ID})
}

// windowInstant reads one optional window bound: an instant the administrator's page converted
// from its datetime field, or absent. A value the server cannot read is no bound at all.
func windowInstant(value any) time.Time {
	text, ok := value.(string)
	if !ok {
		return time.Time{}
	}

	at, err := time.Parse(time.RFC3339, text)
	if err != nil {
		return time.Time{}
	}

	return at
}
