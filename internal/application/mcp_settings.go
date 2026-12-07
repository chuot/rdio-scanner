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
	"crypto/subtle"
	"errors"

	"rdio-scanner/internal/application/ports"
	"rdio-scanner/internal/domain"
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

// GetMcpSettingsQuery reads the server's MCP settings: the switch and the admin
// API key as the store holds them, which is what the administrator's section is
// populated from.
type GetMcpSettingsQuery struct{}

// GetMcpSettingsHandler reads the MCP settings for the administrator's page.
type GetMcpSettingsHandler struct {
	settings ports.McpSettingsStore
}

// NewGetMcpSettingsHandler builds the handler from the port it needs: the store
// the settings live in.
func NewGetMcpSettingsHandler(settings ports.McpSettingsStore) *GetMcpSettingsHandler {
	return &GetMcpSettingsHandler{settings: settings}
}

// Handle reads the stored settings and reports them as they stand.
func (handler *GetMcpSettingsHandler) Handle(ctx context.Context, query GetMcpSettingsQuery) (domain.McpSettings, error) {
	return handler.settings.ReadMcpSettings(ctx)
}

// CheckMcpAdminKeyQuery asks whether a presented credential is the admin API key
// on record: the one rule both surfaces consult — the protocol surface's gate and
// the call-history endpoints' — so the two answer alike and a regenerated key is
// admitted the moment its save lands, everywhere.
type CheckMcpAdminKeyQuery struct {
	// Presented is the raw credential the caller put in Authorization, with no
	// scheme in front of it.
	Presented string
}

// CheckMcpAdminKeyResult is the verdict: admitted, or not. It carries nothing
// else — the key never leaves the handler, and no verdict names it.
type CheckMcpAdminKeyResult struct {
	Admitted bool
}

// CheckMcpAdminKeyHandler decides whether a presented credential reaches the
// administrator tier: the raw key read per request from the stored settings and
// compared against the key on record, in constant time. The settings are read on
// every call, so neither surface caches a key or a switch value.
type CheckMcpAdminKeyHandler struct {
	settings ports.McpSettingsStore
}

// NewCheckMcpAdminKeyHandler builds the handler from the port it needs: the store
// the settings live in.
func NewCheckMcpAdminKeyHandler(settings ports.McpSettingsStore) *CheckMcpAdminKeyHandler {
	return &CheckMcpAdminKeyHandler{settings: settings}
}

// Handle compares the presented credential against the stored key. A credential
// that cannot match — nothing presented, nothing stored — is refused without
// reaching the comparison; a store that cannot be read fails the check, and the
// caller refuses its request.
func (handler *CheckMcpAdminKeyHandler) Handle(ctx context.Context, query CheckMcpAdminKeyQuery) (CheckMcpAdminKeyResult, error) {
	if query.Presented == "" {
		return CheckMcpAdminKeyResult{}, nil
	}

	settings, err := handler.settings.ReadMcpSettings(ctx)
	if err != nil {
		return CheckMcpAdminKeyResult{}, err
	}

	if settings.AdminKey == "" || !settings.Enabled {
		return CheckMcpAdminKeyResult{}, nil
	}

	return CheckMcpAdminKeyResult{
		Admitted: subtle.ConstantTimeCompare([]byte(query.Presented), []byte(settings.AdminKey)) == 1,
	}, nil
}

// ErrNoMcpAdminKey refuses a save with no key: the store holds a key an
// administrator can present, and an empty one would admit an empty header.
var ErrNoMcpAdminKey = errors.New("no admin API key submitted")

// UpdateMcpSettingsCommand saves the MCP settings an administrator submitted:
// the switch and the key, both, because the section is saved whole.
type UpdateMcpSettingsCommand struct {
	// Enabled is the switch as the section holds it after the save.
	Enabled bool

	// AdminKey is the key the section carries: the stored one when it was not
	// regenerated, the drawn one when it was.
	AdminKey string
}

// UpdateMcpSettingsHandler saves the MCP settings and applies them: the store
// takes what was submitted, and the surface's open sessions end, so a switch
// turned off leaves no session standing and a key that changes leaves no
// session the old key opened alive.
type UpdateMcpSettingsHandler struct {
	settings ports.McpSettingsStore
	sessions ports.McpSessions
}

// NewUpdateMcpSettingsHandler builds the handler from the two ports it needs:
// the store the settings live in and the sessions a save closes.
func NewUpdateMcpSettingsHandler(settings ports.McpSettingsStore, sessions ports.McpSessions) *UpdateMcpSettingsHandler {
	return &UpdateMcpSettingsHandler{settings: settings, sessions: sessions}
}

// Handle stores what was submitted and closes the surface's sessions. A save
// with no key is refused before anything is written; a store failure leaves the
// sessions standing, because the switch never landed; a close failure is
// reported, so the administrator is told the save did not fully take effect.
func (handler *UpdateMcpSettingsHandler) Handle(ctx context.Context, cmd UpdateMcpSettingsCommand) error {
	if cmd.AdminKey == "" {
		return ErrNoMcpAdminKey
	}

	if err := handler.settings.StoreMcpSettings(ctx, domain.McpSettings{
		Enabled:  cmd.Enabled,
		AdminKey: cmd.AdminKey,
	}); err != nil {
		return err
	}

	return handler.sessions.CloseSessions(ctx)
}
