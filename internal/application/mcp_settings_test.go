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

// The settings the administrator's section reads and saves: the query reports what
// the store holds, and the command stores what was submitted and closes the
// surface's sessions, so the switch takes effect the moment the save lands.

// A server with stored settings reports them as they stand, switch and key alike.
func TestGetMcpSettingsReportsWhatTheStoreHolds(t *testing.T) {
	settings := &fakes.McpSettings{Stored: domain.McpSettings{Enabled: false, AdminKey: "the stored key"}}
	handler := NewGetMcpSettingsHandler(settings)

	reported, err := handler.Handle(context.Background(), GetMcpSettingsQuery{})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}

	if reported.Enabled {
		t.Error("the query reports the switch on while the store holds it off")
	}

	if reported.AdminKey != "the stored key" {
		t.Errorf("AdminKey = %q, want the stored key", reported.AdminKey)
	}
}

// A store that cannot be read fails the query: a page answered with empty settings
// would render a server with no key and the switch off.
func TestGetMcpSettingsReportsAStoreFailure(t *testing.T) {
	handler := NewGetMcpSettingsHandler(&fakes.McpSettings{Err: errors.New("the options table is unreadable")})

	if _, err := handler.Handle(context.Background(), GetMcpSettingsQuery{}); err == nil {
		t.Fatal("Handle reported no failure, want the read's failure returned")
	}
}

// A save stores what was submitted and closes the surface's sessions: a switch
// turned off leaves no session standing, and a key that changes leaves no
// session the old key opened alive.
func TestUpdateMcpSettingsStoresWhatWasSubmittedAndClosesTheSessions(t *testing.T) {
	settings := &fakes.McpSettings{Stored: domain.McpSettings{Enabled: true, AdminKey: "the old key"}}
	sessions := &fakes.McpSessions{}
	handler := NewUpdateMcpSettingsHandler(settings, sessions)

	err := handler.Handle(context.Background(), UpdateMcpSettingsCommand{
		AdminKey: "the new key",
		Enabled:  false,
	})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}

	if settings.Stored.Enabled {
		t.Error("the store holds the switch on after a save that turned it off")
	}

	if settings.Stored.AdminKey != "the new key" {
		t.Errorf("the store holds the key %q, want the submitted one", settings.Stored.AdminKey)
	}

	if sessions.Closed != 1 {
		t.Errorf("the save closed %d session sets, want 1", sessions.Closed)
	}
}

// A save with no key is refused and writes nothing: the store holds a key an
// administrator can present, and an empty one admits an empty header.
func TestUpdateMcpSettingsRejectsASaveWithNoKey(t *testing.T) {
	settings := &fakes.McpSettings{Stored: domain.McpSettings{Enabled: true, AdminKey: "the key"}}
	sessions := &fakes.McpSessions{}
	handler := NewUpdateMcpSettingsHandler(settings, sessions)

	if err := handler.Handle(context.Background(), UpdateMcpSettingsCommand{Enabled: true}); err == nil {
		t.Fatal("Handle reported no failure, want the keyless save refused")
	}

	if settings.Writes != 0 {
		t.Errorf("writes = %d, want none: a refused save writes nothing", settings.Writes)
	}

	if sessions.Closed != 0 {
		t.Errorf("the refused save closed %d session sets, want none", sessions.Closed)
	}
}

// A store that cannot be written fails the save, and the sessions are left
// standing: the switch never landed, so there is nothing to apply it to.
func TestUpdateMcpSettingsReportsAStoreFailure(t *testing.T) {
	sessions := &fakes.McpSessions{}
	handler := NewUpdateMcpSettingsHandler(&fakes.McpSettings{SaveErr: errors.New("the options table is unwritable")}, sessions)

	err := handler.Handle(context.Background(), UpdateMcpSettingsCommand{
		AdminKey: "the key",
		Enabled:  true,
	})
	if err == nil {
		t.Fatal("Handle reported no failure, want the store's failure returned")
	}

	if sessions.Closed != 0 {
		t.Errorf("a save that never landed closed %d session sets, want none", sessions.Closed)
	}
}

// The shared key check: the one rule both surfaces consult to decide whether a
// presented credential is the admin API key on record.

// The stored key presented while the switch is on is admitted.
func TestCheckMcpAdminKeyAdmitsTheStoredKeyWhileTheSwitchIsOn(t *testing.T) {
	settings := &fakes.McpSettings{Stored: domain.McpSettings{Enabled: true, AdminKey: "the key on record"}}
	handler := NewCheckMcpAdminKeyHandler(settings)

	result, err := handler.Handle(context.Background(), CheckMcpAdminKeyQuery{Presented: "the key on record"})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}

	if !result.Admitted {
		t.Error("the stored key was refused while the switch is on, want it admitted")
	}
}

// With the switch off the key is worth nothing: the shared rule refuses it, so
// every surface that consults the rule refuses it too.
func TestCheckMcpAdminKeyRefusesTheKeyWhileTheSwitchIsOff(t *testing.T) {
	settings := &fakes.McpSettings{Stored: domain.McpSettings{Enabled: false, AdminKey: "the key on record"}}
	handler := NewCheckMcpAdminKeyHandler(settings)

	result, err := handler.Handle(context.Background(), CheckMcpAdminKeyQuery{Presented: "the key on record"})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}

	if result.Admitted {
		t.Error("the stored key was admitted while the switch is off, want it refused everywhere")
	}
}

// A credential that cannot match is refused: an empty header answers "not the
// key" without the store being read at all, and a store holding no key admits
// nothing whatever the caller presents.
func TestCheckMcpAdminKeyRefusesACredentialThatCannotMatch(t *testing.T) {
	settings := &fakes.McpSettings{Stored: domain.McpSettings{Enabled: true, AdminKey: "the key on record"}}
	handler := NewCheckMcpAdminKeyHandler(settings)

	nothing, err := handler.Handle(context.Background(), CheckMcpAdminKeyQuery{})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}

	if nothing.Admitted {
		t.Error("an empty credential was admitted, want it refused")
	}

	if settings.Reads != 0 {
		t.Errorf("the store was read %d time(s) for an empty credential, want it not read at all", settings.Reads)
	}

	keyless := &fakes.McpSettings{Stored: domain.McpSettings{Enabled: true}}

	noKey, err := NewCheckMcpAdminKeyHandler(keyless).Handle(context.Background(), CheckMcpAdminKeyQuery{Presented: "whatever the caller holds"})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}

	if noKey.Admitted {
		t.Error("a credential was admitted against a store holding no key, want it refused")
	}
}

// A key that is not the key on record is refused.
func TestCheckMcpAdminKeyRefusesAKeyThatIsNotOnRecord(t *testing.T) {
	handler := NewCheckMcpAdminKeyHandler(&fakes.McpSettings{Stored: domain.McpSettings{Enabled: true, AdminKey: "the key on record"}})

	result, err := handler.Handle(context.Background(), CheckMcpAdminKeyQuery{Presented: "a key that drifted"})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}

	if result.Admitted {
		t.Error("a key that is not on record was admitted, want it refused")
	}
}

// A store that cannot be read fails the check: the caller refuses the request
// rather than admit a credential the server could not verify.
func TestCheckMcpAdminKeyReportsAStoreItCannotRead(t *testing.T) {
	handler := NewCheckMcpAdminKeyHandler(&fakes.McpSettings{Err: errors.New("the options table is unreadable")})

	result, err := handler.Handle(context.Background(), CheckMcpAdminKeyQuery{Presented: "the key on record"})

	if err == nil {
		t.Fatal("Handle reported no failure, want the read's failure returned")
	}

	if result.Admitted {
		t.Error("a credential was admitted over an unreadable store, want the failure reported")
	}
}

// A close that fails fails the save: the administrator is told the save did not
// fully take effect rather than shown a success that left sessions standing.
func TestUpdateMcpSettingsReportsACloseFailure(t *testing.T) {
	settings := &fakes.McpSettings{Stored: domain.McpSettings{Enabled: true, AdminKey: "the key"}}
	handler := NewUpdateMcpSettingsHandler(settings, &fakes.McpSessions{Err: errors.New("the sessions could not be closed")})

	if err := handler.Handle(context.Background(), UpdateMcpSettingsCommand{
		AdminKey: "the key",
		Enabled:  false,
	}); err == nil {
		t.Fatal("Handle reported no failure, want the close's failure returned")
	}
}
