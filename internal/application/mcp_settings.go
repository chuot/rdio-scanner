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

	"rdio-scanner/internal/application/ports"
)

// EnsureMcpAdminKeyOutcome reports what the server decided about its admin API key.
type EnsureMcpAdminKeyOutcome string

const (
	// EnsureMcpAdminKeyStored means the server had no key it could admit an administrator
	// with, drew one, and put it on record.
	EnsureMcpAdminKeyStored EnsureMcpAdminKeyOutcome = "stored"

	// EnsureMcpAdminKeyAlreadyOnRecord means the stored settings already held a key, and
	// nothing was written.
	EnsureMcpAdminKeyAlreadyOnRecord EnsureMcpAdminKeyOutcome = "already-on-record"

	// EnsureMcpAdminKeyFailed means the server could not read its settings or could not
	// put the key it drew on record.
	EnsureMcpAdminKeyFailed EnsureMcpAdminKeyOutcome = "failed"
)

// EnsureMcpAdminKeyResult is the acknowledgement this step reports: what it decided
// about the key. It carries no credential — the admin API key never leaves the
// handler, and no log line names it.
type EnsureMcpAdminKeyResult struct {
	Outcome EnsureMcpAdminKeyOutcome
}

// EnsureMcpAdminKeyCommand asks the server to make sure it has an admin API key worth
// having. It carries nothing: the key is the server's own, and nobody outside gets to
// name it.
type EnsureMcpAdminKeyCommand struct{}

// EnsureMcpAdminKeyHandler gives the server an admin API key and puts it on record:
// the key clients present to reach the administrator tier of /mcp is drawn once, at
// the first start, and lives as long as the deployment does. Drawing it again at
// every start would lock out every client presenting the stored one.
type EnsureMcpAdminKeyHandler struct {
	settings ports.McpSettingsStore
}

// NewEnsureMcpAdminKeyHandler builds the handler from the port it needs: the store it
// reads the settings from and writes a drawn key to.
func NewEnsureMcpAdminKeyHandler(settings ports.McpSettingsStore) *EnsureMcpAdminKeyHandler {
	return &EnsureMcpAdminKeyHandler{settings: settings}
}

// Handle reads the stored MCP settings and, when they hold no key, draws one and puts
// it on record. Whether a stored key is usable is the settings' own rule; this handler
// decides what to do about it and coordinates the write.
func (handler *EnsureMcpAdminKeyHandler) Handle(ctx context.Context, cmd EnsureMcpAdminKeyCommand) (EnsureMcpAdminKeyResult, error) {
	settings, err := handler.settings.ReadMcpSettings(ctx)
	if err != nil {
		return EnsureMcpAdminKeyResult{Outcome: EnsureMcpAdminKeyFailed}, err
	}

	settings, drawn := settings.WithDrawnAdminKey()

	if !drawn {
		return EnsureMcpAdminKeyResult{Outcome: EnsureMcpAdminKeyAlreadyOnRecord}, nil
	}

	if err := handler.settings.StoreMcpSettings(ctx, settings); err != nil {
		return EnsureMcpAdminKeyResult{Outcome: EnsureMcpAdminKeyFailed}, err
	}

	return EnsureMcpAdminKeyResult{Outcome: EnsureMcpAdminKeyStored}, nil
}
