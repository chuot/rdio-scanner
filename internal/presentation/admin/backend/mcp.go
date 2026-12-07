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

	"rdio-scanner/internal/application"
	"rdio-scanner/internal/presentation/common/dto"
	"rdio-scanner/internal/presentation/common/upgrade"
)

// Mcp answers the MCP Server section: a read of the settings the section is
// populated from, and the save that stores them and applies them. The endpoint
// holds no socket — an upgrade request is refused the way any method it does
// not answer is, before the credential is looked at. The session is asked
// before the method, as the log view asks it: these are the administrator's own
// settings, down to the key that opens the surface's administrator tier.
func (admin *Admin) Mcp(w http.ResponseWriter, r *http.Request) {
	if upgrade.Wanted(r) {
		w.WriteHeader(http.StatusMethodNotAllowed)

		return
	}

	if !admin.sessionIsOpen(r) {
		w.WriteHeader(http.StatusUnauthorized)

		return
	}

	switch r.Method {
	case http.MethodGet:
		admin.sendMcpSettings(r, w)

	case http.MethodPut:
		admin.saveMcpSettings(r, w)

	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

// sendMcpSettings answers with the settings as the store holds them. A store
// that cannot be read is answered as a failure the page can act on, not with
// empty settings that would render a server with no key and the switch off.
func (admin *Admin) sendMcpSettings(r *http.Request, w http.ResponseWriter) {
	settings, err := admin.mcpSettings.Handle(r.Context(), application.GetMcpSettingsQuery{})
	if err != nil {
		w.WriteHeader(http.StatusExpectationFailed)

		return
	}

	writeJSON(w, dto.AdminMcpReply{
		Enabled:  settings.Enabled,
		AdminKey: settings.AdminKey,
	})
}

// saveMcpSettings stores what was submitted and answers with the settings as
// the store now holds them. A body that cannot be read is answered with 400 and
// filed in the log view; a save the use case refuses — the keyless one — is
// answered with 422, the same code a section save that the server could not
// apply is answered with.
func (admin *Admin) saveMcpSettings(r *http.Request, w http.ResponseWriter) {
	submitted, err := decodeObject(r)
	if err != nil {
		admin.reportUnreadableRequest(r, err)

		w.WriteHeader(http.StatusBadRequest)

		return
	}

	enabled, _ := submitted["enabled"].(bool)
	adminKey, _ := submitted["adminKey"].(string)

	if err := admin.updateMcpSettings.Handle(r.Context(), application.UpdateMcpSettingsCommand{
		AdminKey: adminKey,
		Enabled:  enabled,
	}); err != nil {
		w.WriteHeader(http.StatusUnprocessableEntity)

		return
	}

	admin.sendMcpSettings(r, w)
}
