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
	mcpbackend "rdio-scanner/internal/presentation/mcp/backend"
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

// McpCapabilities answers the command list of the MCP Server section: the
// surface's own capability catalog, grouped by kind. This path holds no socket
// either — an upgrade request is refused before the credential is looked at,
// as any method it does not answer is. The session is asked before the method,
// as the settings endpoint asks it: the list is the administrator's own view of
// the surface. The section's switch decides whether the surface answers, not
// what may be read about it, so the list is served with the switch off exactly
// as with it on.
func (admin *Admin) McpCapabilities(w http.ResponseWriter, r *http.Request) {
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
		writeJSON(w, mcpCapabilitiesReply())

	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

// mcpCapabilitiesReply is the inventory grouped by kind, in the order the kinds
// are declared: tools, then resources, then templates, then prompts. A kind
// with no entries carries no group, so the section renders no empty box.
func mcpCapabilitiesReply() dto.AdminMcpCapabilitiesReply {
	kinds := []mcpbackend.Kind{
		mcpbackend.KindTool,
		mcpbackend.KindResource,
		mcpbackend.KindTemplate,
		mcpbackend.KindPrompt,
	}

	capabilities := mcpbackend.Capabilities()

	var reply dto.AdminMcpCapabilitiesReply

	for _, kind := range kinds {
		group := dto.AdminMcpCapabilityGroup{Kind: string(kind)}

		for _, capability := range capabilities {
			if capability.Kind != kind {
				continue
			}

			group.Capabilities = append(group.Capabilities, dto.AdminMcpCapability{
				Name:        capability.Name,
				Description: capability.Description,
				Reach:       capability.Reach.String(),
				Effect:      string(capability.Effect),
			})
		}

		if len(group.Capabilities) > 0 {
			reply.Groups = append(reply.Groups, group)
		}
	}

	return reply
}
