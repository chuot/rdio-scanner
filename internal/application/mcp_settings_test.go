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
	"testing"

	"rdio-scanner/internal/application/fakes"
	"rdio-scanner/internal/domain"
)

// mcpKeyFixture is the admin-key step together with the settings store it draws
// into.
type mcpKeyFixture struct {
	settings *fakes.McpSettings

	handler *EnsureMcpAdminKeyHandler
}

func newMcpKeyFixture(stored domain.McpSettings) *mcpKeyFixture {
	settings := &fakes.McpSettings{Stored: stored}

	return &mcpKeyFixture{
		settings: settings,
		handler:  NewEnsureMcpAdminKeyHandler(settings),
	}
}

// A server with no stored key makes one and stores it, the switch round-tripping
// with it.
func TestEnsureMcpAdminKeyStoresAKeyWhenTheServerHasNone(t *testing.T) {
	fixture := newMcpKeyFixture(domain.DefaultMcpSettings())

	result, err := fixture.handler.Handle(context.Background(), EnsureMcpAdminKeyCommand{})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}

	if result.Outcome != EnsureMcpAdminKeyStored {
		t.Errorf("outcome = %q, want the key made and stored", result.Outcome)
	}

	if fixture.settings.Writes != 1 {
		t.Errorf("writes = %d, want the one write that put the drawn key on record", fixture.settings.Writes)
	}

	if fixture.settings.Stored.AdminKey == "" {
		t.Error("the stored key is empty, want the key the server had to make")
	}

	if !fixture.settings.Stored.Enabled {
		t.Error("the stored settings hold the switch off, want it left as the server runs it")
	}
}

// The key is drawn once: a start over settings that already hold one decides
// nothing and writes nothing.
func TestEnsureMcpAdminKeyDrawsAKeyOnce(t *testing.T) {
	fixture := newMcpKeyFixture(domain.DefaultMcpSettings())

	first, err := fixture.handler.Handle(context.Background(), EnsureMcpAdminKeyCommand{})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}

	if first.Outcome != EnsureMcpAdminKeyStored {
		t.Fatalf("outcome = %q, want the key made and stored", first.Outcome)
	}

	drawn := fixture.settings.Stored.AdminKey

	second, err := fixture.handler.Handle(context.Background(), EnsureMcpAdminKeyCommand{})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}

	if second.Outcome != EnsureMcpAdminKeyAlreadyOnRecord {
		t.Errorf("outcome = %q, want the stored key left where it is", second.Outcome)
	}

	if fixture.settings.Writes != 1 {
		t.Errorf("writes = %d, want the key that is already on record left where it is", fixture.settings.Writes)
	}

	if fixture.settings.Stored.AdminKey != drawn {
		t.Errorf("the key on record is %q, want %q kept exactly: a new key locks out every client the old one "+
			"admitted", fixture.settings.Stored.AdminKey, drawn)
	}
}

// A stored key is used as it stands, and nothing is written: the switch and the
// key both survive the step untouched.
func TestEnsureMcpAdminKeyLeavesAStoredKeyAlone(t *testing.T) {
	kept := domain.McpSettings{Enabled: false, AdminKey: "a key already on record"}

	fixture := newMcpKeyFixture(kept)

	result, err := fixture.handler.Handle(context.Background(), EnsureMcpAdminKeyCommand{})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}

	if result.Outcome != EnsureMcpAdminKeyAlreadyOnRecord {
		t.Errorf("outcome = %q, want the stored key left where it is", result.Outcome)
	}

	if fixture.settings.Writes != 0 {
		t.Errorf("writes = %d, want nothing written over a key that already works", fixture.settings.Writes)
	}

	if fixture.settings.Stored != kept {
		t.Errorf("the stored settings = %+v, want %+v kept exactly", fixture.settings.Stored, kept)
	}
}

// A key that was made but not stored is reported as a failure.
func TestEnsureMcpAdminKeyReportsAKeyItCouldNotPutOnRecord(t *testing.T) {
	fixture := newMcpKeyFixture(domain.DefaultMcpSettings())
	fixture.settings.SaveErr = errors.New("the options table is read-only")

	result, err := fixture.handler.Handle(context.Background(), EnsureMcpAdminKeyCommand{})

	if err == nil {
		t.Fatal("Handle reported no failure, want the store's failure returned")
	}

	if result.Outcome != EnsureMcpAdminKeyFailed {
		t.Errorf("outcome = %q, want the failure reported", result.Outcome)
	}

	if fixture.settings.Writes != 0 {
		t.Errorf("writes = %d, want nothing recorded by a store that refused", fixture.settings.Writes)
	}
}

// Settings that cannot be read fail the step before it decides anything.
func TestEnsureMcpAdminKeyReportsSettingsItCouldNotRead(t *testing.T) {
	fixture := newMcpKeyFixture(domain.DefaultMcpSettings())
	fixture.settings.Err = errors.New("the options table is not there")

	result, err := fixture.handler.Handle(context.Background(), EnsureMcpAdminKeyCommand{})

	if err == nil {
		t.Fatal("Handle reported no failure, want the read's failure returned")
	}

	if result.Outcome != EnsureMcpAdminKeyFailed {
		t.Errorf("outcome = %q, want the failure reported", result.Outcome)
	}
}

// The acknowledgement carries no credential: the admin API key reaches the store
// and nowhere else.
func TestEnsureMcpAdminKeyCarriesNoCredential(t *testing.T) {
	fixture := newMcpKeyFixture(domain.DefaultMcpSettings())

	result, err := fixture.handler.Handle(context.Background(), EnsureMcpAdminKeyCommand{})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}

	if result.Outcome != EnsureMcpAdminKeyStored {
		t.Fatalf("outcome = %q, want the key stored", result.Outcome)
	}

	if strings.Contains(string(result.Outcome), fixture.settings.Stored.AdminKey) {
		t.Error("the outcome names the key, want a status and not the credential")
	}

	if fixture.settings.Writes != 1 {
		t.Errorf("writes = %d, want the key handed to the store and nowhere else", fixture.settings.Writes)
	}
}
