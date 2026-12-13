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
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"

	"rdio-scanner/internal/application/fakes"
	"rdio-scanner/internal/application/ports"
	"rdio-scanner/internal/domain"
)

var ingestTime = time.Date(2026, 3, 14, 9, 30, 0, 0, time.UTC)

type ingestFixture struct {
	calls     *fakes.Calls
	systems   *fakes.Systems
	groups    *fakes.Groups
	tags      *fakes.Tags
	options   *fakes.Options
	logs      *fakes.Logs
	converter *fakes.Converter
	prober    *fakes.Prober
	hub       *fakes.Hub
	delayer   *fakes.Delayer
	clock     *fakes.Clock

	downstreams *fakes.Downstreams
	forwarder   *fakes.Forwarder

	handler *IngestCallHandler
}

func newIngestFixture() *ingestFixture {
	fixture := &ingestFixture{
		calls:   fakes.NewCalls(),
		systems: &fakes.Systems{},
		groups: &fakes.Groups{Stored: domain.Groups{
			{ID: 1, Label: "Fire"},
			{ID: 2, Label: "EMS"},
		}},
		tags: &fakes.Tags{Stored: domain.Tags{
			{ID: 10, Label: "Untagged"},
		}},
		options:     &fakes.Options{Stored: domain.DefaultOptions()},
		logs:        &fakes.Logs{},
		converter:   fakes.NewConverter(),
		prober:      fakes.NewProber(),
		hub:         fakes.NewHub(),
		delayer:     &fakes.Delayer{Now: ingestTime},
		clock:       fakes.NewClock(ingestTime),
		downstreams: &fakes.Downstreams{},
		forwarder:   &fakes.Forwarder{},
	}

	fixture.handler = NewIngestCallHandler(
		fixture.calls,
		fixture.systems,
		fixture.groups,
		fixture.tags,
		fixture.options,
		fixture.logs,
		fixture.converter,
		fixture.prober,
		fixture.hub,
		fixture.delayer,
		fixture.downstreams,
		fixture.forwarder,
		fixture.clock,
	)

	return fixture
}

// seedKnownSystem installs a system the server already stores, with one talkgroup on it.
func (fixture *ingestFixture) seedKnownSystem() domain.System {
	system := domain.System{
		ID:        1,
		SystemRef: 1,
		Label:     "Test System",
	}

	system.Talkgroups = domain.Talkgroups{
		{ID: 10, TalkgroupRef: 123, Label: "Test Talkgroup", Name: "Test Talkgroup", TagID: 10},
	}

	fixture.systems.Stored = append(fixture.systems.Stored, system)

	return system
}

func validIngestCall() domain.Call {
	call := domain.NewCall()

	call.Audio = make([]byte, 45)
	call.AudioFilename = "test.wav"
	call.AudioMime = "audio/wav"
	call.Timestamp = ingestTime

	return call
}

// listen opens a listener that has asked for the fixture's system and talkgroup, which is what a
// delivered call has to reach.
func (fixture *ingestFixture) listen() {
	fixture.hub.Open("listener", "10.0.0.1")
	fixture.hub.SetLivefeed("listener", domain.ParseLivefeed(map[string]any{
		"1": map[string]any{"123": true},
	}))
}

func (fixture *ingestFixture) ingest(call domain.Call) (IngestCallResult, error) {
	fixture.listen()

	return fixture.handler.Handle(context.Background(), IngestCallCommand{Call: call})
}

func (fixture *ingestFixture) logMessages() []string {
	out := []string{}

	for _, entry := range fixture.logs.Recorded() {
		out = append(out, entry.Message)
	}

	return out
}

// configEntries returns what the ingest wrote about the administrator's configuration: the things
// this recording created that were not there before.
func (fixture *ingestFixture) configEntries() []string {
	out := []string{}

	for _, entry := range fixture.logs.Recorded() {
		if entry.Source == domain.LogSourceConfig {
			out = append(out, entry.Message)
		}
	}

	return out
}

// reposted returns what the downstream fan-out re-posted. The fan-out runs on its own goroutine,
// so the ingest returning does not mean it has finished; counting settles once it stops growing.
func (fixture *ingestFixture) reposted() []fakes.ForwardedCall {
	deadline := time.Now().Add(2 * time.Second)

	current := fixture.forwarder.Reposts()
	stable := 0

	for time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)

		next := fixture.forwarder.Reposts()

		if len(next) != len(current) {
			current, stable = next, 0

			continue
		}

		stable++

		if stable >= 5 {
			return next
		}
	}

	return current
}

// loggedAs reports whether the ingest wrote an entry naming that part of the server and saying
// the fragment; the ingest path writes under four different sources, so the source is pinned.
func (fixture *ingestFixture) loggedAs(source domain.LogSource, fragment string) bool {
	for _, entry := range fixture.logs.Recorded() {
		if entry.Source == source && strings.Contains(entry.Message, fragment) {
			return true
		}
	}

	return false
}

// loggedAsEventually is loggedAs for the downstream fan-out, which writes on its own goroutine.
func (fixture *ingestFixture) loggedAsEventually(source domain.LogSource, fragment string) bool {
	deadline := time.Now().Add(2 * time.Second)

	for {
		for _, entry := range fixture.logs.Recorded() {
			if entry.Source == source && strings.Contains(entry.Message, fragment) {
				return true
			}
		}

		if time.Now().After(deadline) {
			return false
		}

		time.Sleep(10 * time.Millisecond)
	}
}

func storedSystemByRef(systems domain.Systems, ref uint) (domain.System, bool) {
	for _, system := range systems {
		if system.SystemRef == ref {
			return system, true
		}
	}

	return domain.System{}, false
}

func storedUnitByRef(system domain.System, ref uint) (domain.Unit, bool) {
	for _, unit := range system.Units {
		if unit.UnitRef == ref {
			return unit, true
		}
	}

	return domain.Unit{}, false
}

// The five cases ported from the legacy ingest tests (`server/controller_test.go`), ported to
// the in-memory repositories so the rules they pin are testable without a database.

func TestIngestCallAddsOneLabeledUnit(t *testing.T) {
	fixture := newIngestFixture()
	fixture.options.Stored.AutoPopulate = false

	system := fixture.seedKnownSystem()
	system.AutoPopulate = true
	fixture.systems.Stored[0] = system

	call := validIngestCall()
	call.System = system
	call.Talkgroup = system.Talkgroups[0]
	call.Meta.UnitRefs = []uint{710618}
	call.Meta.UnitLabels = []string{"Gastonia PD Dispatch"}

	if _, err := fixture.ingest(call); err != nil {
		t.Fatalf("ingest: %v", err)
	}

	stored, ok := storedSystemByRef(fixture.systems.Stored, 1)
	if !ok {
		t.Fatal("the ingested system was not reloaded")
	}

	unit, ok := storedUnitByRef(stored, 710618)
	if !ok {
		t.Fatalf("unit 710618 was not added: %+v", stored.Units)
	}

	if unit.Label != "Gastonia PD Dispatch" {
		t.Errorf("unit label = %q, want the label the ingest source claimed", unit.Label)
	}

	got := fixture.configEntries()

	want := []string{
		`the recording test.wav added the unit "Gastonia PD Dispatch" (unit 710618) to the system "Test System"`,
	}

	if len(got) != len(want) || got[0] != want[0] {
		t.Errorf("the configuration entries are %v, want %v", got, want)
	}
}

func TestIngestCallAddsTwoLabeledUnits(t *testing.T) {
	fixture := newIngestFixture()
	fixture.options.Stored.AutoPopulate = false

	system := fixture.seedKnownSystem()
	system.AutoPopulate = true
	fixture.systems.Stored[0] = system

	call := validIngestCall()
	call.System = system
	call.Talkgroup = system.Talkgroups[0]
	call.Meta.UnitRefs = []uint{100, 200}
	call.Meta.UnitLabels = []string{"Engine 1", "Engine 2"}

	if _, err := fixture.ingest(call); err != nil {
		t.Fatalf("ingest: %v", err)
	}

	stored, _ := storedSystemByRef(fixture.systems.Stored, 1)

	want := map[uint]string{100: "Engine 1", 200: "Engine 2"}

	for ref, label := range want {
		unit, ok := storedUnitByRef(stored, ref)
		if !ok {
			t.Fatalf("unit %d was not added: %+v", ref, stored.Units)
		}

		if unit.Label != label {
			t.Errorf("unit %d label = %q, want %q", ref, unit.Label, label)
		}
	}

	entries := fixture.configEntries()

	expected := []string{
		`the recording test.wav added the unit "Engine 1" (unit 100) to the system "Test System"`,
		`the recording test.wav added the unit "Engine 2" (unit 200) to the system "Test System"`,
	}

	if len(entries) != len(expected) {
		t.Fatalf("the configuration entries are %v, want %v", entries, expected)
	}

	for i, message := range expected {
		if entries[i] != message {
			t.Errorf("configuration entry %d is %q, want %q", i+1, entries[i], message)
		}
	}
}

func TestIngestCallMissingLabelDoesNotCreateBogusUnit(t *testing.T) {
	fixture := newIngestFixture()
	fixture.options.Stored.AutoPopulate = false

	system := fixture.seedKnownSystem()
	system.AutoPopulate = true
	fixture.systems.Stored[0] = system

	call := validIngestCall()
	call.System = system
	call.Talkgroup = system.Talkgroups[0]
	call.Meta.UnitRefs = []uint{100, 200}
	call.Meta.UnitLabels = []string{"Engine 1"}

	if _, err := fixture.ingest(call); err != nil {
		t.Fatalf("ingest: %v", err)
	}

	stored, _ := storedSystemByRef(fixture.systems.Stored, 1)

	unit, ok := storedUnitByRef(stored, 100)
	if !ok || unit.Label != "Engine 1" {
		t.Fatalf("the labeled unit is missing or wrong: %+v", stored.Units)
	}

	if _, ok := storedUnitByRef(stored, 200); ok {
		t.Errorf("a reference with no label created a unit: %+v", stored.Units)
	}
}

func TestIngestCallPreservesExistingUnit(t *testing.T) {
	fixture := newIngestFixture()
	fixture.options.Stored.AutoPopulate = false

	system := fixture.seedKnownSystem()
	system.AutoPopulate = true
	system.Units = domain.Units{{ID: 50, SystemID: 1, UnitRef: 100, Label: "Existing Engine"}}
	fixture.systems.Stored[0] = system

	call := validIngestCall()
	call.System = system
	call.Talkgroup = system.Talkgroups[0]
	call.Meta.UnitRefs = []uint{100}
	call.Meta.UnitLabels = []string{"Existing Engine"}

	if _, err := fixture.ingest(call); err != nil {
		t.Fatalf("ingest: %v", err)
	}

	stored, _ := storedSystemByRef(fixture.systems.Stored, 1)

	if len(stored.Units) != 1 {
		t.Fatalf("the existing unit was duplicated: %+v", stored.Units)
	}

	if stored.Units[0].UnitRef != 100 || stored.Units[0].Label != "Existing Engine" {
		t.Errorf("the existing unit changed: %+v", stored.Units[0])
	}
}

func TestIngestCallRepairsGeneratedTalkgroupLabel(t *testing.T) {
	fixture := newIngestFixture()
	fixture.options.Stored.AutoPopulate = false

	system := domain.System{
		ID:           1,
		SystemRef:    4,
		Label:        "Gaston County Conventional",
		AutoPopulate: true,
	}

	system.Talkgroups = domain.Talkgroups{
		{ID: 10, TalkgroupRef: 1514000, Label: "1514000", Name: "Talkgroup 1514000"},
	}

	fixture.systems.Stored = append(fixture.systems.Stored, system)

	call := validIngestCall()
	call.AudioFilename = "conventional.wav"
	call.System = system
	call.Talkgroup = system.Talkgroups[0]
	call.Meta.TalkgroupLabel = "GASTON-FIRE"

	if _, err := fixture.handler.Handle(context.Background(), IngestCallCommand{Call: call}); err != nil {
		t.Fatalf("ingest: %v", err)
	}

	stored, ok := storedSystemByRef(fixture.systems.Stored, 4)
	if !ok {
		t.Fatal("the ingested system was not reloaded")
	}

	talkgroup, ok := stored.Talkgroups.ByRef(1514000)
	if !ok {
		t.Fatalf("the talkgroup is gone: %+v", stored.Talkgroups)
	}

	if talkgroup.Label != "GASTON-FIRE" {
		t.Errorf("talkgroup label = %q, want the claimed label to repair the generated placeholder", talkgroup.Label)
	}

	got := fixture.configEntries()

	want := []string{
		`the recording conventional.wav replaced the placeholder talkgroup 1514000 with "GASTON-FIRE" on the ` +
			`system "Gaston County Conventional"`,
	}

	if len(got) != len(want) || got[0] != want[0] {
		t.Errorf("the configuration entries are %v, want %v", got, want)
	}
}

// TestIngestCallRenamesAConfiguredLabelInsideTheAutoPopulateGate is the label a mask reads out
// of a recording's name reaching a talkgroup the administrator configured: the rename happens on
// the auto-populate gate alone — the server-wide option or the owning system's own flag — and
// nothing is renamed when neither is on. The gate is the one an operator already has.
func TestIngestCallRenamesAConfiguredLabelInsideTheAutoPopulateGate(t *testing.T) {
	cases := []struct {
		name           string
		optionAutoPop  bool
		systemAutoPop  bool
		wantLabel      string
		wantEntry      string
		wantBroadcasts int
	}{
		{
			name:          "the owning system's own flag",
			systemAutoPop: true,
			wantLabel:     "Something Else",
			wantEntry: `the recording labeled.wav renamed the talkgroup 1514000 from "Dispatch 1" to ` +
				`"Something Else" on the system "Gaston County Conventional"`,
			wantBroadcasts: 1,
		},
		{
			name:          "the server-wide option",
			optionAutoPop: true,
			wantLabel:     "Something Else",
			wantEntry: `the recording labeled.wav renamed the talkgroup 1514000 from "Dispatch 1" to ` +
				`"Something Else" on the system "Gaston County Conventional"`,
			wantBroadcasts: 1,
		},
		{
			name:      "neither switch",
			wantLabel: "Dispatch 1",
		},
	}

	for _, testCase := range cases {
		fixture := newIngestFixture()
		fixture.options.Stored.AutoPopulate = testCase.optionAutoPop

		system := domain.System{ID: 1, SystemRef: 4, Label: "Gaston County Conventional", AutoPopulate: testCase.systemAutoPop}
		system.Talkgroups = domain.Talkgroups{{ID: 10, TalkgroupRef: 1514000, Label: "Dispatch 1", Name: "Dispatch 1"}}
		fixture.systems.Stored = append(fixture.systems.Stored, system)

		call := validIngestCall()
		call.AudioFilename = "labeled.wav"
		call.System = system
		call.Talkgroup = system.Talkgroups[0]
		call.Meta.TalkgroupLabel = "Something Else"

		if _, err := fixture.ingest(call); err != nil {
			t.Fatalf("%s: ingest: %v", testCase.name, err)
		}

		stored, _ := storedSystemByRef(fixture.systems.Stored, 4)

		talkgroup, ok := stored.Talkgroups.ByRef(1514000)
		if !ok {
			t.Fatalf("%s: the talkgroup is gone: %+v", testCase.name, stored)
		}

		if talkgroup.Label != testCase.wantLabel {
			t.Errorf("%s: talkgroup label = %q, want %q", testCase.name, talkgroup.Label, testCase.wantLabel)
		}

		if talkgroup.Name != "Dispatch 1" {
			t.Errorf("%s: talkgroup name = %q, want the name the administrator configured left alone", testCase.name, talkgroup.Name)
		}

		got := fixture.configEntries()

		if testCase.wantEntry == "" {
			if len(got) != 0 {
				t.Errorf("%s: the configuration entries are %v, want nothing: a label the server was not allowed to "+
					"change is not a change", testCase.name, got)
			}
		} else if len(got) != 1 || got[0] != testCase.wantEntry {
			t.Errorf("%s: the configuration entries are %v, want %v: a rename of a configured label says the "+
				"recording renamed it, and does not call what was a configured name a placeholder", testCase.name, got, testCase.wantEntry)
		}

		if len(fixture.hub.BroadcastConfigs) != testCase.wantBroadcasts {
			t.Errorf("%s: configuration broadcasts = %d, want %d: the listeners are told about the configuration "+
				"only when this recording changed it", testCase.name, len(fixture.hub.BroadcastConfigs), testCase.wantBroadcasts)
		}
	}
}

// TestIngestCallFilesNothingWhenALabelClaimIsWhatTheTalkgroupAlreadyHas is the comparison the
// gate writes the change behind: a labeled recording on an auto-populated system names the same
// talkgroup on every recording of it, and a claim equal to what is stored renames nothing, so it
// saves no configuration, files no log entry, and broadcasts no configuration frame.
func TestIngestCallFilesNothingWhenALabelClaimIsWhatTheTalkgroupAlreadyHas(t *testing.T) {
	fixture := newIngestFixture()
	fixture.options.Stored.AutoPopulate = false

	system := domain.System{ID: 1, SystemRef: 4, AutoPopulate: true}
	system.Talkgroups = domain.Talkgroups{{ID: 10, TalkgroupRef: 1514000, Label: "Dispatch", Name: "Dispatch"}}
	fixture.systems.Stored = append(fixture.systems.Stored, system)

	call := validIngestCall()
	call.AudioFilename = "labeled.wav"
	call.System = system
	call.Talkgroup = system.Talkgroups[0]
	call.Meta.TalkgroupLabel = "Dispatch"

	if _, err := fixture.ingest(call); err != nil {
		t.Fatalf("ingest: %v", err)
	}

	stored, _ := storedSystemByRef(fixture.systems.Stored, 4)

	talkgroup, ok := stored.Talkgroups.ByRef(1514000)
	if !ok {
		t.Fatalf("the talkgroup is gone: %+v", stored)
	}

	if talkgroup.Label != "Dispatch" || talkgroup.Name != "Dispatch" {
		t.Errorf("the talkgroup is %q named %q, want it left exactly as stored", talkgroup.Label, talkgroup.Name)
	}

	if got := fixture.configEntries(); len(got) != 0 {
		t.Errorf("the configuration entries are %v, want nothing: a recording that repeated what was already "+
			"stored changed nothing", got)
	}

	if len(fixture.hub.BroadcastConfigs) != 0 {
		t.Errorf("configuration broadcasts = %d, want none: a change that did not happen is not a reason to re-save "+
			"the systems and tell every listener about them", len(fixture.hub.BroadcastConfigs))
	}
}

// TestIngestCallFilesNoEntryWhenOnlyThePlaceholderNameChanged is the recording that names its
// talkgroup by number and label and nothing else, the shape a dsd+ recording carries: the label is
// what the talkgroup already has, and only the name auto-populate itself wrote is filled from it.
// 6.6.3 filled that name and said nothing about it, so the recording changes the configuration
// without reporting a rename of a label that never moved.
func TestIngestCallFilesNoEntryWhenOnlyThePlaceholderNameChanged(t *testing.T) {
	fixture := newIngestFixture()
	fixture.options.Stored.AutoPopulate = false

	system := domain.System{ID: 1, SystemRef: 4660, Label: "System 4660", AutoPopulate: true}
	system.Talkgroups = domain.Talkgroups{{ID: 10, TalkgroupRef: 1514000, Label: "Dispatch", Name: "Talkgroup 1514000"}}
	fixture.systems.Stored = append(fixture.systems.Stored, system)

	call := validIngestCall()
	call.AudioFilename = "120000_1514000_P25_0001.1234-5_1514000[Dispatch]_6789[Car 4].mp3"
	call.System = system
	call.Talkgroup = system.Talkgroups[0]
	call.Meta.TalkgroupLabel = "Dispatch"

	if _, err := fixture.ingest(call); err != nil {
		t.Fatalf("ingest: %v", err)
	}

	stored, _ := storedSystemByRef(fixture.systems.Stored, 4660)

	talkgroup, ok := stored.Talkgroups.ByRef(1514000)
	if !ok {
		t.Fatalf("the talkgroup is gone: %+v", stored)
	}

	if talkgroup.Label != "Dispatch" {
		t.Errorf("talkgroup label = %q, want the label the call repeated left as it was", talkgroup.Label)
	}

	if talkgroup.Name != "Dispatch" {
		t.Errorf("talkgroup name = %q, want the placeholder name filled from the label the call named", talkgroup.Name)
	}

	if got := fixture.configEntries(); len(got) != 0 {
		t.Errorf("the configuration entries are %v, want nothing: the label did not move, so there is no rename to "+
			"report about it", got)
	}

	if len(fixture.hub.BroadcastConfigs) != 1 {
		t.Errorf("configuration broadcasts = %d, want 1: the talkgroup did change, so the listeners are told about "+
			"the configuration", len(fixture.hub.BroadcastConfigs))
	}
}

// A call that creates nothing says nothing about the configuration: an entry for an ordinary
// call would teach an operator to ignore the entries that mean something.
func TestACallThatCreatesNothingSaysNothingAboutTheConfiguration(t *testing.T) {
	fixture := newIngestFixture()
	fixture.options.Stored.AutoPopulate = false

	system := fixture.seedKnownSystem()
	system.Units = domain.Units{{ID: 50, SystemID: 1, UnitRef: 100, Label: "Engine 1"}}
	fixture.systems.Stored[0] = system

	call := validIngestCall()
	call.System = system
	call.Talkgroup = system.Talkgroups[0]
	call.Meta.UnitRefs = []uint{100}
	call.Meta.UnitLabels = []string{"Engine 1"}

	result, err := fixture.ingest(call)
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}

	if result.Outcome != IngestCallAccepted {
		t.Fatalf("outcome = %q, want %q", result.Outcome, IngestCallAccepted)
	}

	if got := fixture.configEntries(); len(got) != 0 {
		t.Errorf("the configuration entries are %v, want nothing: the call named a system, a talkgroup and "+
			"a unit the server already had", got)
	}

	if !fixture.loggedAs(domain.LogSourceIngest, "success") {
		t.Errorf("the call's own entry is missing from %v", fixture.logMessages())
	}
}

func TestIngestCallRejectsAnIncompleteCallBeforeDoingAnything(t *testing.T) {
	fixture := newIngestFixture()

	call := validIngestCall()
	call.Audio = make([]byte, 44)
	call.System = domain.System{ID: 1}
	call.Talkgroup = domain.Talkgroup{ID: 123}

	result, err := fixture.ingest(call)

	if result.Outcome != IngestCallIncomplete {
		t.Errorf("outcome = %q, want %q", result.Outcome, IngestCallIncomplete)
	}

	if err == nil {
		t.Error("an incomplete call must report why it is incomplete, which is what the upload endpoint answers with")
	}

	if len(fixture.calls.Saved) != 0 {
		t.Error("an incomplete call must not be stored")
	}

	// The refusal is reported: the recording's name and the reason it was refused. The
	// watch hands its recordings over on the understanding that the ingest path reports
	// what became of them, so a refusal that wrote nothing would leave a watched
	// recording deleted with no trace at all.
	entries := fixture.logs.Recorded()

	if len(entries) != 1 {
		t.Fatalf("the ingest path wrote %d log entries, want the one line reporting the refusal", len(entries))
	}

	if entries[0].Source != domain.LogSourceIngest {
		t.Errorf("the refusal was filed under %q, want the ingest path", entries[0].Source)
	}

	if !strings.Contains(entries[0].Message, "test.wav") {
		t.Errorf("the refusal %q does not name the recording it refused", entries[0].Message)
	}

	if !strings.Contains(entries[0].Message, "no audio") {
		t.Errorf("the refusal %q does not say why the recording was refused", entries[0].Message)
	}
}

func TestIngestCallRefusesABlacklistedTalkgroup(t *testing.T) {
	fixture := newIngestFixture()

	system := fixture.seedKnownSystem()
	system.Blacklists = "123"
	fixture.systems.Stored[0] = system

	call := validIngestCall()
	call.System = system
	call.Talkgroup = system.Talkgroups[0]

	result, err := fixture.ingest(call)
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}

	if result.Outcome != IngestCallBlacklisted {
		t.Errorf("outcome = %q, want %q", result.Outcome, IngestCallBlacklisted)
	}

	if len(fixture.calls.Saved) != 0 {
		t.Error("a blacklisted call must not be stored")
	}

	if !fixture.loggedAs(domain.LogSourceIngest, "call from system 1 talkgroup 123 blacklisted, test.wav") {
		t.Errorf("logs = %v, want the blacklisted decision recorded, naming the call it is about", fixture.logMessages())
	}
}

// The blacklist gate is on every call whose talkgroup resolves, not only on the calls auto
// populate would create: a blacklisted talkgroup is refused even when nothing would be created.
func TestIngestCallRefusesABlacklistedTalkgroupWithAutoPopulateOff(t *testing.T) {
	fixture := newIngestFixture()
	fixture.options.Stored.AutoPopulate = false

	system := fixture.seedKnownSystem()
	system.AutoPopulate = false
	system.Blacklists = "123"
	fixture.systems.Stored[0] = system

	call := validIngestCall()
	call.System = system
	call.Talkgroup = system.Talkgroups[0]

	result, err := fixture.ingest(call)
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}

	if result.Outcome != IngestCallBlacklisted {
		t.Errorf("outcome = %q, want %q", result.Outcome, IngestCallBlacklisted)
	}

	if len(fixture.calls.Saved) != 0 {
		t.Error("a blacklisted call is stored, and neither the system nor the server auto-populates: the gate is not only for auto-populated talkgroups")
	}
}

func TestIngestCallReportsUnknownAggregatesWhenAutoPopulateIsOff(t *testing.T) {
	fixture := newIngestFixture()
	fixture.options.Stored.AutoPopulate = false

	call := validIngestCall()
	call.Meta.SystemLabel = "A System Nobody Configured"
	call.Meta.TalkgroupRef = 1514000

	result, err := fixture.ingest(call)
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}

	if result.Outcome != IngestCallUnknown {
		t.Errorf("outcome = %q, want %q", result.Outcome, IngestCallUnknown)
	}

	if len(fixture.calls.Saved) != 0 {
		t.Error("a call the server cannot place must not be stored")
	}

	if !fixture.loggedAs(domain.LogSourceIngest, "the recording test.wav does not match any system or talkgroup the server knows") {
		t.Errorf("logs = %v, want the call the server could not place, named by the recording it came from", fixture.logMessages())
	}

	if len(fixture.systems.Stored) != 0 {
		t.Error("auto-populate being off must not invent a system")
	}
}

// The system auto-populate saved is deleted under the save, and the read-back that
// follows the save does not carry it: the call resolves to nothing, and the outcome
// is Unknown. The operator is told — the silent return would leave a recording the
// server refused with no trace of why.
func TestIngestCallLogsTheRecordingWhenTheReadBackLosesTheSystem(t *testing.T) {
	fixture := newIngestFixture()

	call := validIngestCall()
	call.Meta.SystemRef = 42
	call.Meta.TalkgroupRef = 1514000

	fixture.systems.DeletesRefOnReload = 42

	result, err := fixture.ingest(call)
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}

	if result.Outcome != IngestCallUnknown {
		t.Errorf("outcome = %q, want %q", result.Outcome, IngestCallUnknown)
	}

	if len(fixture.calls.Saved) != 0 {
		t.Error("a call the server cannot place must not be stored")
	}

	if !fixture.loggedAs(domain.LogSourceIngest, "the recording test.wav does not match any system or talkgroup the server knows") {
		t.Errorf("logs = %v, want the call the server could not place, named by the recording it came from", fixture.logMessages())
	}
}

// The talkgroup auto-populate saved is deleted under the save, and the read-back that
// follows the save does not carry it: the system is there, the talkgroup is not, and
// the call resolves to nothing. The operator is told, as in the system case.
func TestIngestCallLogsTheRecordingWhenTheReadBackLosesTheTalkgroup(t *testing.T) {
	fixture := newIngestFixture()
	fixture.seedKnownSystem()

	call := validIngestCall()
	call.Meta.SystemRef = 1
	call.Meta.TalkgroupRef = 1514000

	fixture.systems.DeletesRefOnReload = 1514000

	result, err := fixture.ingest(call)
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}

	if result.Outcome != IngestCallUnknown {
		t.Errorf("outcome = %q, want %q", result.Outcome, IngestCallUnknown)
	}

	if len(fixture.calls.Saved) != 0 {
		t.Error("a call the server cannot place must not be stored")
	}

	if !fixture.loggedAs(domain.LogSourceIngest, "the recording test.wav does not match any system or talkgroup the server knows") {
		t.Errorf("logs = %v, want the call the server could not place, named by the recording it came from", fixture.logMessages())
	}
}

func TestIngestCallRejectsADuplicateWithinTheWindow(t *testing.T) {
	fixture := newIngestFixture()

	system := fixture.seedKnownSystem()

	call := validIngestCall()
	call.System = system
	call.Talkgroup = system.Talkgroups[0]

	earlier := validIngestCall()
	earlier.ID = 900
	earlier.System = system
	earlier.Talkgroup = system.Talkgroups[0]
	earlier.Timestamp = ingestTime.Add(-300 * time.Millisecond)

	fixture.calls.Stored[900] = earlier

	result, err := fixture.ingest(call)
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}

	if result.Outcome != IngestCallDuplicate {
		t.Errorf("outcome = %q, want %q", result.Outcome, IngestCallDuplicate)
	}

	if len(fixture.calls.Saved) != 0 {
		t.Error("a duplicate call must not be stored")
	}

	if !fixture.loggedAs(domain.LogSourceIngest, "call from system 1 talkgroup 123 duplicate call rejected, test.wav") {
		t.Errorf("logs = %v, want the duplicate decision recorded, naming the call it is about", fixture.logMessages())
	}

	if len(fixture.converter.Modes) != 0 {
		t.Error("a duplicate is rejected before its audio is converted")
	}
}

// The same talkgroup heard on two sites is two real calls, so the second one is stored.
func TestIngestCallStoresTheSameCallOnADifferentSite(t *testing.T) {
	fixture := newIngestFixture()

	system := fixture.seedKnownSystem()

	call := validIngestCall()
	call.System = system
	call.Talkgroup = system.Talkgroups[0]
	call.SiteRef = 2

	earlier := validIngestCall()
	earlier.ID = 900
	earlier.System = system
	earlier.Talkgroup = system.Talkgroups[0]
	earlier.SiteRef = 1
	earlier.Timestamp = ingestTime.Add(-300 * time.Millisecond)

	fixture.calls.Stored[900] = earlier

	result, err := fixture.ingest(call)
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}

	if result.Outcome != IngestCallAccepted {
		t.Errorf("outcome = %q, want %q: the same talkgroup on another site is a real call", result.Outcome, IngestCallAccepted)
	}

	if len(fixture.calls.Saved) != 1 {
		t.Error("the call on the other site must be stored")
	}
}

func TestIngestCallStoresASecondCallWhenDuplicateDetectionIsDisabled(t *testing.T) {
	fixture := newIngestFixture()
	fixture.options.Stored.DisableDuplicateDetection = true

	system := fixture.seedKnownSystem()

	call := validIngestCall()
	call.System = system
	call.Talkgroup = system.Talkgroups[0]

	earlier := validIngestCall()
	earlier.ID = 900
	earlier.System = system
	earlier.Talkgroup = system.Talkgroups[0]
	earlier.Timestamp = ingestTime

	fixture.calls.Stored[900] = earlier

	result, err := fixture.ingest(call)
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}

	if result.Outcome != IngestCallAccepted {
		t.Errorf("outcome = %q, want %q", result.Outcome, IngestCallAccepted)
	}

	if len(fixture.calls.Saved) != 1 {
		t.Errorf("stored %d calls, want the identical call stored as well", len(fixture.calls.Saved))
	}
}

func TestIngestCallStoresAndDeliversAKnownCall(t *testing.T) {
	fixture := newIngestFixture()

	system := fixture.seedKnownSystem()

	call := validIngestCall()
	call.System = system
	call.Talkgroup = system.Talkgroups[0]

	result, err := fixture.ingest(call)
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}

	if result.Outcome != IngestCallAccepted {
		t.Errorf("outcome = %q, want %q", result.Outcome, IngestCallAccepted)
	}

	if result.CallID == 0 {
		t.Error("an accepted call must report the identifier it was stored under")
	}

	stored := fixture.calls.Saved[0]

	if stored.System.ID != 1 || stored.Talkgroup.ID != 10 {
		t.Errorf("stored call is attached to system %d talkgroup %d, want the stored aggregates", stored.System.ID, stored.Talkgroup.ID)
	}

	if stored.AudioFilename != "test.m4a" || stored.AudioMime != "audio/mp4" {
		t.Errorf("stored audio = %q %q, want the converted name and media type", stored.AudioFilename, stored.AudioMime)
	}

	if !fixture.loggedAs(domain.LogSourceIngest, "call from system 1 talkgroup 123 success, test.m4a") {
		t.Errorf("logs = %v, want the accepted call recorded, naming the call and the audio it was stored with", fixture.logMessages())
	}

	if len(fixture.hub.DeliveredCalls["listener"]) != 1 {
		t.Error("an accepted call must be delivered to a listener that asked for it")
	}
}

// A call the repository refused to store is reported with the failure's own text: the statement
// that failed is the part an operator needs.
func TestIngestCallReportsACallItCouldNotStore(t *testing.T) {
	fixture := newIngestFixture()

	fixture.seedKnownSystem()

	fixture.calls.Err = errors.New(`calls.save: no such table: calls in INSERT INTO "calls" ("systemId", "talkgroupId") VALUES (1, 10)`)

	call := validIngestCall()
	call.System = fixture.systems.Stored[0]
	call.Talkgroup = fixture.systems.Stored[0].Talkgroups[0]

	result, err := fixture.ingest(call)
	if err == nil {
		t.Fatalf("ingest returned %v, want the failure the repository reported", result)
	}

	if result.Outcome != IngestCallFailed {
		t.Errorf("outcome = %q, want %q", result.Outcome, IngestCallFailed)
	}

	if !fixture.loggedAs(domain.LogSourceIngest, `the call could not be ingested: calls.save: no such table: calls in INSERT INTO "calls" ("systemId", "talkgroupId") VALUES (1, 10)`) {
		t.Errorf("logs = %v, want what the server tried to do and the failure's own text after it", fixture.logMessages())
	}
}

func TestIngestCallKeepsTheOriginalAudioWhenConversionFails(t *testing.T) {
	fixture := newIngestFixture()
	fixture.converter.Err = errors.New("ffmpeg is not available, no audio conversion will be performed")

	system := fixture.seedKnownSystem()

	call := validIngestCall()
	call.System = system
	call.Talkgroup = system.Talkgroups[0]

	result, err := fixture.ingest(call)
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}

	if result.Outcome != IngestCallAccepted {
		t.Errorf("outcome = %q, want %q: a conversion failure must not lose the call", result.Outcome, IngestCallAccepted)
	}

	stored := fixture.calls.Saved[0]

	if stored.AudioFilename != "test.wav" {
		t.Errorf("stored audio filename = %q, want the original audio kept", stored.AudioFilename)
	}

	if !fixture.loggedAs(domain.LogSourceFFmpeg, "the recording could not be converted: ffmpeg is not available, no audio conversion will be performed") {
		t.Errorf("logs = %v, want the conversion failure recorded under the converter", fixture.logMessages())
	}
}

func TestIngestCallLeavesAudioAloneWhenConversionIsDisabled(t *testing.T) {
	fixture := newIngestFixture()
	fixture.options.Stored.AudioConversion = domain.AudioConversionDisabled

	system := fixture.seedKnownSystem()

	call := validIngestCall()
	call.System = system
	call.Talkgroup = system.Talkgroups[0]

	if _, err := fixture.ingest(call); err != nil {
		t.Fatalf("ingest: %v", err)
	}

	if len(fixture.converter.Modes) != 0 {
		t.Error("with conversion disabled the converter must not be invoked at all")
	}

	if fixture.calls.Saved[0].AudioFilename != "test.wav" {
		t.Errorf("stored audio filename = %q, want the recorded audio kept", fixture.calls.Saved[0].AudioFilename)
	}
}

// A recorder that counted its recording's seconds is believed: the length rule measures
// nothing, and the conversion the administrator configured still converts.
func TestIngestCallKeepsTheLengthTheUploaderCounted(t *testing.T) {
	fixture := newIngestFixture()
	fixture.converter.Duration = 3010 * time.Millisecond
	fixture.prober.Length = 9990 * time.Millisecond

	system := fixture.seedKnownSystem()

	call := validIngestCall()
	call.System = system
	call.Talkgroup = system.Talkgroups[0]
	call.AudioLength = 2500 * time.Millisecond

	if _, err := fixture.ingest(call); err != nil {
		t.Fatalf("ingest: %v", err)
	}

	if stored := fixture.calls.Saved[0]; stored.AudioLength != 2500*time.Millisecond {
		t.Errorf("stored length = %v, want the 2.5 seconds the uploader counted, not a measured value", stored.AudioLength)
	}

	if len(fixture.converter.Modes) != 1 {
		t.Errorf("conversions = %d, want the configured conversion to have run", len(fixture.converter.Modes))
	}

	if len(fixture.prober.Probed) != 0 {
		t.Errorf("probes = %d, want no probe for a call whose length is already known", len(fixture.prober.Probed))
	}
}

// The conversion states the running time of the file it wrote, and that is the length of
// the recording the server stores — no probe runs for a call the conversion already
// measured.
func TestIngestCallStoresTheLengthTheConversionReported(t *testing.T) {
	fixture := newIngestFixture()
	fixture.converter.Duration = 3010 * time.Millisecond

	system := fixture.seedKnownSystem()

	call := validIngestCall()
	call.System = system
	call.Talkgroup = system.Talkgroups[0]

	if _, err := fixture.ingest(call); err != nil {
		t.Fatalf("ingest: %v", err)
	}

	if stored := fixture.calls.Saved[0]; stored.AudioLength != 3010*time.Millisecond {
		t.Errorf("stored length = %v, want the 3.01 seconds the conversion stated", stored.AudioLength)
	}

	if len(fixture.prober.Probed) != 0 {
		t.Errorf("probes = %d, want no probe for a call the conversion measured", len(fixture.prober.Probed))
	}
}

// Conversion switched off is ffmpeg not running: the audio the server stores is the audio
// it probed, and the probe is what names its length.
func TestIngestCallProbesTheAudioWhenConversionIsOff(t *testing.T) {
	fixture := newIngestFixture()
	fixture.options.Stored.AudioConversion = domain.AudioConversionDisabled

	system := fixture.seedKnownSystem()

	call := validIngestCall()
	call.System = system
	call.Talkgroup = system.Talkgroups[0]

	if _, err := fixture.ingest(call); err != nil {
		t.Fatalf("ingest: %v", err)
	}

	if len(fixture.converter.Modes) != 0 {
		t.Error("with conversion disabled the converter must not be invoked at all")
	}

	if len(fixture.prober.Probed) != 1 {
		t.Fatalf("probes = %d, want the stored audio probed once", len(fixture.prober.Probed))
	}

	if name := fixture.prober.Probed[0].Filename; name != "test.wav" {
		t.Errorf("the probed audio is named %q, want the recording the server stores", name)
	}

	if stored := fixture.calls.Saved[0]; stored.AudioLength != 2500*time.Millisecond {
		t.Errorf("stored length = %v, want the probed length", stored.AudioLength)
	}
}

// A conversion that failed keeps the original recording — the rule that never loses a call
// over its audio — and the probe measures that same kept audio, so the stored call's length
// describes the stored call's audio.
func TestIngestCallProbesTheKeptAudioWhenConversionFails(t *testing.T) {
	fixture := newIngestFixture()
	fixture.converter.Err = errors.New("ffmpeg is not available, no audio conversion will be performed")

	system := fixture.seedKnownSystem()

	call := validIngestCall()
	call.System = system
	call.Talkgroup = system.Talkgroups[0]

	if _, err := fixture.ingest(call); err != nil {
		t.Fatalf("ingest: %v", err)
	}

	stored := fixture.calls.Saved[0]

	if stored.AudioFilename != "test.wav" {
		t.Errorf("stored audio filename = %q, want the original audio kept", stored.AudioFilename)
	}

	if len(fixture.prober.Probed) != 1 {
		t.Fatalf("probes = %d, want the kept audio probed once", len(fixture.prober.Probed))
	}

	if stored.AudioLength != 2500*time.Millisecond {
		t.Errorf("stored length = %v, want the probed length of the kept audio", stored.AudioLength)
	}
}

// A conversion that states no running time — a quiet run, a build that prints no stats —
// has produced the file the server stores without naming its length: the probe measures
// the converted recording, not the one that went in.
func TestIngestCallProbesTheConvertedAudioWhenTheConversionNamesNoLength(t *testing.T) {
	fixture := newIngestFixture()
	fixture.converter.Duration = 0

	system := fixture.seedKnownSystem()

	call := validIngestCall()
	call.System = system
	call.Talkgroup = system.Talkgroups[0]

	if _, err := fixture.ingest(call); err != nil {
		t.Fatalf("ingest: %v", err)
	}

	if len(fixture.prober.Probed) != 1 {
		t.Fatalf("probes = %d, want the converted audio probed once", len(fixture.prober.Probed))
	}

	if name := fixture.prober.Probed[0].Filename; name != "test.m4a" {
		t.Errorf("the probed audio is named %q, want the converted recording the server stores", name)
	}

	if stored := fixture.calls.Saved[0]; stored.AudioLength != 2500*time.Millisecond {
		t.Errorf("stored length = %v, want the probed length", stored.AudioLength)
	}
}

// A probe that cannot answer — no ffprobe installed, a recording it refuses — leaves the call
// with no known length, and the call is stored all the same; the reason is said once, under the
// part of the server the conversion reports under.
func TestIngestCallStoresTheCallWithNoLengthWhenTheProbeFails(t *testing.T) {
	fixture := newIngestFixture()
	fixture.options.Stored.AudioConversion = domain.AudioConversionDisabled
	fixture.prober.Err = errors.New("ffprobe is not available, no audio length will be measured")

	system := fixture.seedKnownSystem()

	call := validIngestCall()
	call.System = system
	call.Talkgroup = system.Talkgroups[0]

	result, err := fixture.ingest(call)
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}

	if result.Outcome != IngestCallAccepted {
		t.Errorf("outcome = %q, want %q: a probe failure must not lose the call", result.Outcome, IngestCallAccepted)
	}

	if stored := fixture.calls.Saved[0]; stored.AudioLength != 0 {
		t.Errorf("stored length = %v, want no length from a probe that could not answer", stored.AudioLength)
	}

	if !fixture.loggedAs(domain.LogSourceFFmpeg, "the recording length could not be measured: ffprobe is not available, no audio length will be measured") {
		t.Errorf("logs = %v, want the probe failure recorded under the converter", fixture.logMessages())
	}
}

func TestIngestCallAutoPopulatesSystemTalkgroupGroupAndTag(t *testing.T) {
	fixture := newIngestFixture()

	call := validIngestCall()
	call.Meta.SystemLabel = "Gaston County Conventional"
	call.Meta.TalkgroupRef = 1514000
	call.Meta.TalkgroupLabel = "GASTON-FIRE"
	call.Meta.TalkgroupGroup = []string{"Unknown"}
	call.Meta.TalkgroupTag = "Fire"

	result, err := fixture.ingest(call)
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}

	if result.Outcome != IngestCallAccepted {
		t.Fatalf("outcome = %q, want %q", result.Outcome, IngestCallAccepted)
	}

	if len(fixture.systems.Stored) != 1 {
		t.Fatalf("stored %d systems, want the claimed system invented", len(fixture.systems.Stored))
	}

	system := fixture.systems.Stored[0]

	if system.SystemRef != 1 {
		t.Errorf("system reference = %d, want the next free reference", system.SystemRef)
	}

	if system.Label != "Gaston County Conventional" {
		t.Errorf("system label = %q, want the claimed label", system.Label)
	}

	talkgroup, ok := system.Talkgroups.ByRef(1514000)
	if !ok {
		t.Fatalf("talkgroup was not created: %+v", system.Talkgroups)
	}

	if talkgroup.Label != "GASTON-FIRE" {
		t.Errorf("talkgroup label = %q, want the claimed label", talkgroup.Label)
	}

	if talkgroup.Name != "Talkgroup 1514000" {
		t.Errorf("talkgroup name = %q, want the generated name", talkgroup.Name)
	}

	if talkgroup.TagID != 11 {
		t.Errorf("talkgroup tag = %d, want the tag auto-populate created for it", talkgroup.TagID)
	}

	if len(talkgroup.GroupIDs) != 1 || talkgroup.GroupIDs[0] != 3 {
		t.Errorf("talkgroup groups = %v, want the group auto-populate created for it", talkgroup.GroupIDs)
	}

	if len(fixture.groups.Stored) != 3 || fixture.groups.Stored[2].Label != "Unknown" {
		t.Errorf("groups = %+v, want the claimed group added to the configured ones", fixture.groups.Stored)
	}

	if len(fixture.tags.Stored) != 2 || fixture.tags.Stored[1].Label != "Fire" {
		t.Errorf("tags = %+v, want the claimed tag added to the configured ones", fixture.tags.Stored)
	}

	if len(fixture.hub.BroadcastConfigs) != 1 {
		t.Error("auto-populate must broadcast the new configuration before the call is delivered")
	}

	// Auto-populate changed four things in the configuration, and each one is an entry naming
	// the recording that caused it.
	want := []string{
		`the recording test.wav created the system "Gaston County Conventional" (system 1)`,
		`the recording test.wav created the group "Unknown"`,
		`the recording test.wav created the tag "Fire"`,
		`the recording test.wav created the talkgroup "GASTON-FIRE" (talkgroup 1514000) on the system ` +
			`"Gaston County Conventional"`,
	}

	got := fixture.configEntries()

	if len(got) != len(want) {
		t.Fatalf("the configuration entries are %v, want %v", got, want)
	}

	for i, message := range want {
		if got[i] != message {
			t.Errorf("configuration entry %d is %q, want %q", i+1, got[i], message)
		}
	}
}

// The label a recording names is the label the recording's source wrote, not the one the
// administrator configured, so a system label differing from a stored system's only in case
// files to that system: no second system is invented, and the call lands on the stored one.
func TestIngestCallFilesACaseDifferingSystemLabelToTheStoredSystem(t *testing.T) {
	fixture := newIngestFixture()

	fixture.seedKnownSystem()

	call := validIngestCall()
	call.Meta.SystemLabel = "test system"
	call.Meta.TalkgroupRef = 123

	result, err := fixture.ingest(call)
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}

	if result.Outcome != IngestCallAccepted {
		t.Fatalf("outcome = %q, want %q", result.Outcome, IngestCallAccepted)
	}

	if len(fixture.systems.Stored) != 1 {
		t.Fatalf("stored %d systems, want the case-differing label filed to the stored one: %+v",
			len(fixture.systems.Stored), fixture.systems.Stored)
	}

	system := fixture.systems.Stored[0]

	if system.SystemRef != 1 || system.Label != "Test System" {
		t.Errorf("the stored system is %+v, want the one the seed installed", system)
	}

	if len(fixture.calls.Saved) != 1 || fixture.calls.Saved[0].System.SystemRef != 1 {
		t.Errorf("the call is filed under %+v, want the stored system the label differs from only in case",
			fixture.calls.Saved)
	}

	if got := fixture.configEntries(); len(got) != 0 {
		t.Errorf("the configuration entries are %v, want nothing: a label the server already stores under a "+
			"different case is not a new system", got)
	}
}

func TestIngestCallUsesTheClaimedSystemReferenceRatherThanTheNextFreeOne(t *testing.T) {
	fixture := newIngestFixture()

	call := validIngestCall()
	call.Meta.SystemRef = 42
	call.Meta.TalkgroupRef = 1514000

	result, err := fixture.handler.Handle(context.Background(), IngestCallCommand{Call: call})
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}

	if result.Outcome != IngestCallAccepted {
		t.Fatalf("outcome = %q, want %q", result.Outcome, IngestCallAccepted)
	}

	system := fixture.systems.Stored[0]

	if system.SystemRef != 42 {
		t.Errorf("system reference = %d, want the reference the ingest source claimed", system.SystemRef)
	}

	if system.Label != "System 42" {
		t.Errorf("system label = %q, want the generated placeholder", system.Label)
	}

	talkgroup, _ := system.Talkgroups.ByRef(1514000)

	if talkgroup.Label != "1514000" {
		t.Errorf("talkgroup label = %q, want the numeric placeholder the legacy server generates", talkgroup.Label)
	}
}

func TestIngestCallResolvesByStoredIdentifiersBeforeLabels(t *testing.T) {
	fixture := newIngestFixture()

	fixture.seedKnownSystem()

	other := domain.System{ID: 2, SystemRef: 9, Label: "Test System"}
	other.Talkgroups = domain.Talkgroups{{ID: 20, TalkgroupRef: 123}}
	fixture.systems.Stored = append(fixture.systems.Stored, other)

	call := validIngestCall()
	call.Meta.SystemID = 1
	call.Meta.TalkgroupID = 10
	call.Meta.SystemLabel = "Test System"

	result, err := fixture.ingest(call)
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}

	if result.Outcome != IngestCallAccepted {
		t.Fatalf("outcome = %q, want %q", result.Outcome, IngestCallAccepted)
	}

	stored := fixture.calls.Saved[0]

	if stored.System.ID != 1 {
		t.Errorf("call was recorded against system %d, want the identifier the source claimed rather than the ambiguous label", stored.System.ID)
	}

	if stored.Talkgroup.ID != 10 {
		t.Errorf("call was recorded against talkgroup %d, want the identifier the source claimed", stored.Talkgroup.ID)
	}
}

// TestIngestCallFilesTheSiteTheCallClaimsUnderTheSystemItLandsOn: a site is settled where the
// system and the talkgroup are settled, and under the system the call landed on. The reference a
// recording claimed becomes the reference the stored call names; a claim naming nothing that
// system has leaves the call with no site, and the call is still stored.
func TestIngestCallFilesTheSiteTheCallClaimsUnderTheSystemItLandsOn(t *testing.T) {
	cases := []struct {
		name  string
		claim domain.IngestMeta
		want  uint
	}{
		{name: "a site reference", claim: domain.IngestMeta{SiteRef: 7}, want: 7},
		{name: "a site name", claim: domain.IngestMeta{SiteLabel: "North"}, want: 7},
		{name: "a stored site identifier", claim: domain.IngestMeta{SiteID: 5}, want: 7},
		{name: "a reference another system's site carries", claim: domain.IngestMeta{SiteRef: 11}, want: 0},
		{name: "a name another system's site carries", claim: domain.IngestMeta{SiteLabel: "Nowhere"}, want: 0},
		{name: "no claim at all", claim: domain.IngestMeta{}, want: 0},
	}

	for _, testCase := range cases {
		fixture := newIngestFixture()

		system := fixture.seedKnownSystem()
		system.Sites = domain.Sites{{ID: 5, SiteRef: 7, Label: "North"}}
		fixture.systems.Stored[0] = system

		// Another system's site, so that a claim is only ever answered within the system the
		// call landed on.
		fixture.systems.Stored = append(fixture.systems.Stored, domain.System{
			ID:        2,
			SystemRef: 9,
			Label:     "Harbour",
			Sites:     domain.Sites{{ID: 11, SiteRef: 11, Label: "Nowhere"}},
		})

		call := validIngestCall()
		call.Meta.SystemID = 1
		call.Meta.TalkgroupID = 10
		call.Meta.SiteID = testCase.claim.SiteID
		call.Meta.SiteRef = testCase.claim.SiteRef
		call.Meta.SiteLabel = testCase.claim.SiteLabel

		result, err := fixture.ingest(call)
		if err != nil {
			t.Fatalf("%s: ingest: %v", testCase.name, err)
		}

		if result.Outcome != IngestCallAccepted {
			t.Fatalf("%s: outcome = %q, want %q: a site is not what decides whether a call is a call",
				testCase.name, result.Outcome, IngestCallAccepted)
		}

		if len(fixture.calls.Saved) != 1 {
			t.Fatalf("%s: %d calls stored, want the one call", testCase.name, len(fixture.calls.Saved))
		}

		if stored := fixture.calls.Saved[0]; stored.SiteRef != testCase.want {
			t.Errorf("%s: the stored call names site %d, want %d", testCase.name, stored.SiteRef, testCase.want)
		}
	}
}

// TestIngestCallKeepsASiteItsSourceWroteDirectly: an upload endpoint names the site on the call
// itself, and the resolve only writes a site where a claim exists, so that direct write survives
// it.
func TestIngestCallKeepsASiteItsSourceWroteDirectly(t *testing.T) {
	fixture := newIngestFixture()

	system := fixture.seedKnownSystem()
	system.Sites = domain.Sites{{ID: 5, SiteRef: 7, Label: "North"}}
	fixture.systems.Stored[0] = system

	call := validIngestCall()
	call.System = system
	call.Talkgroup = system.Talkgroups[0]
	call.SiteRef = 2

	result, err := fixture.ingest(call)
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}

	if result.Outcome != IngestCallAccepted {
		t.Fatalf("outcome = %q, want %q", result.Outcome, IngestCallAccepted)
	}

	if stored := fixture.calls.Saved[0]; stored.SiteRef != 2 {
		t.Errorf("the stored call names site %d, want the 2 its source named: a source that wrote the site on the "+
			"call keeps it, because the resolve writes a site only where the source claimed one", stored.SiteRef)
	}
}

// TestACallClaimingASiteTheSystemHasIsADuplicateOfTheCallAlreadyOnThatSite: the site a call
// names is a term of the duplicate match for every call, including one whose site only became
// known when it was resolved. A recording that names site 7 is the same call as the one already
// stored on site 7.
func TestACallClaimingASiteTheSystemHasIsADuplicateOfTheCallAlreadyOnThatSite(t *testing.T) {
	fixture := newIngestFixture()

	system := fixture.seedKnownSystem()
	system.Sites = domain.Sites{{ID: 5, SiteRef: 7, Label: "North"}}
	fixture.systems.Stored[0] = system

	earlier := validIngestCall()
	earlier.ID = 900
	earlier.System = system
	earlier.Talkgroup = system.Talkgroups[0]
	earlier.SiteRef = 7
	earlier.Timestamp = ingestTime.Add(-300 * time.Millisecond)
	fixture.calls.Stored[900] = earlier

	call := validIngestCall()
	call.Meta.SystemID = 1
	call.Meta.TalkgroupID = 10
	call.Meta.SiteRef = 7

	result, err := fixture.ingest(call)
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}

	if result.Outcome != IngestCallDuplicate {
		t.Errorf("outcome = %q, want %q: the resolved site is a term of the duplicate match, the way the site a "+
			"source wrote directly already was", result.Outcome, IngestCallDuplicate)
	}

	if len(fixture.calls.Saved) != 0 {
		t.Error("a duplicate call must not be stored")
	}
}

// TestACallWithNoSiteClaimIsStillADuplicateOfTheCallItMatched: a watch whose Site select is
// unset, which is every watch a 6.6.3 deployment brought over, names no site for its recordings
// and their duplicate readings are the ones they always were.
func TestACallWithNoSiteClaimIsStillADuplicateOfTheCallItMatched(t *testing.T) {
	fixture := newIngestFixture()

	system := fixture.seedKnownSystem()
	system.Sites = domain.Sites{{ID: 5, SiteRef: 7, Label: "North"}}
	fixture.systems.Stored[0] = system

	earlier := validIngestCall()
	earlier.ID = 900
	earlier.System = system
	earlier.Talkgroup = system.Talkgroups[0]
	earlier.Timestamp = ingestTime.Add(-300 * time.Millisecond)
	fixture.calls.Stored[900] = earlier

	call := validIngestCall()
	call.Meta.SystemID = 1
	call.Meta.TalkgroupID = 10

	result, err := fixture.ingest(call)
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}

	if result.Outcome != IngestCallDuplicate {
		t.Errorf("outcome = %q, want %q: a call that names no site is matched against the calls that name no "+
			"site, exactly as before", result.Outcome, IngestCallDuplicate)
	}

	if len(fixture.calls.Saved) != 0 {
		t.Error("a duplicate call must not be stored")
	}
}

func TestIngestCallReportsFailureWhenARepositoryFails(t *testing.T) {
	fixture := newIngestFixture()
	fixture.systems.Err = errors.New("database is locked")

	call := validIngestCall()
	call.Meta.SystemLabel = "Test System"
	call.Meta.TalkgroupRef = 123

	result, err := fixture.ingest(call)

	if result.Outcome != IngestCallFailed {
		t.Errorf("outcome = %q, want %q", result.Outcome, IngestCallFailed)
	}

	if err == nil {
		t.Error("a repository failure must reach the caller")
	}
}

// A read the ingest path depends on is one of the ways an ingest can end, and the record of
// every one of them reaching the server's log view is what lets the upload endpoints answer
// success whatever ingest says and lets a watcher delete the recording it handed over. A read
// that failed is written like every other failure: what the server was trying to do, then the
// failure's own text. Each of the four reads the path depends on is a case: options, systems,
// groups, and tags.
func TestIngestCallReportsAConfigurationReadThatFailed(t *testing.T) {
	cases := []struct {
		name    string
		fail    func(fixture *ingestFixture, err error)
		failure string
	}{
		{
			name:    "options",
			fail:    func(fixture *ingestFixture, err error) { fixture.options.Err = err },
			failure: "options.read: no such table: options",
		},
		{
			name:    "systems",
			fail:    func(fixture *ingestFixture, err error) { fixture.systems.Err = err },
			failure: "systems.read: no such table: systems",
		},
		{
			name:    "groups",
			fail:    func(fixture *ingestFixture, err error) { fixture.groups.Err = err },
			failure: "groups.read: no such table: groups",
		},
		{
			name:    "tags",
			fail:    func(fixture *ingestFixture, err error) { fixture.tags.Err = err },
			failure: "tags.read: no such table: tags",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fixture := newIngestFixture()

			c.fail(fixture, errors.New(c.failure))

			call := validIngestCall()
			call.Meta.SystemLabel = "Test System"
			call.Meta.TalkgroupRef = 123

			result, err := fixture.ingest(call)
			if err == nil {
				t.Fatalf("ingest returned %v, want the failure the repository reported", result)
			}

			if result.Outcome != IngestCallFailed {
				t.Errorf("outcome = %q, want %q", result.Outcome, IngestCallFailed)
			}

			if !fixture.loggedAs(domain.LogSourceIngest, `the call could not be ingested: `+c.failure) {
				t.Errorf("logs = %v, want what the server tried to do and the failure's own text after it", fixture.logMessages())
			}
		})
	}
}

// The server stores one call at a time: the watchers run on their own goroutines and an upload
// is answered on the connection that posted it, so the rule is held on purpose. Duplicate
// detection and creating an unknown system once both depend on it.
func TestIngestCallHandlerStoresOneCallAtATime(t *testing.T) {
	fixture := newIngestFixture()
	fixture.seedKnownSystem()

	// The store signals every write it begins and holds the first one open, so that a second write
	// starting while the first is still open is something the test can see rather than infer.
	fixture.calls.Entered = make(chan struct{}, 8)
	fixture.calls.Hold = make(chan struct{})

	first := validIngestCall()
	first.AudioFilename = "first.wav"
	first.Meta.SystemRef = 1
	first.Meta.TalkgroupRef = 123

	second := validIngestCall()
	second.AudioFilename = "second.wav"
	second.Timestamp = ingestTime.Add(time.Second)
	second.Meta.SystemRef = 1
	second.Meta.TalkgroupRef = 123

	firstDone := make(chan IngestCallResult, 1)

	go func() {
		result, _ := fixture.handler.Handle(context.Background(), IngestCallCommand{Call: first})

		firstDone <- result
	}()

	select {
	case <-fixture.calls.Entered:

	case <-time.After(5 * time.Second):
		t.Fatal("the first call never reached the store")
	}

	secondDone := make(chan IngestCallResult, 1)

	go func() {
		result, _ := fixture.handler.Handle(context.Background(), IngestCallCommand{Call: second})

		secondDone <- result
	}()

	// The second call is given a full second to reach the store, which is far more than the store itself
	// takes. A server that does not serialize its ingests reaches it in microseconds.
	started := 0

observing:
	for {
		select {
		case <-fixture.calls.Entered:
			started++

		case <-time.After(time.Second):
			break observing
		}
	}

	if started != 0 {
		t.Fatalf("%d calls reached the store while the first was still being stored: a call is compared "+
			"against the history the server has already written, and a call that has not been written yet is "+
			"invisible to it", started)
	}

	close(fixture.calls.Hold)

	for name, done := range map[string]<-chan IngestCallResult{"first": firstDone, "second": secondDone} {
		select {
		case result := <-done:
			if result.Outcome != IngestCallAccepted {
				t.Errorf("%s call outcome = %q, want accepted", name, result.Outcome)
			}

		case <-time.After(5 * time.Second):
			t.Fatalf("the %s call never finished", name)
		}
	}

	if len(fixture.calls.Saved) != 2 {
		t.Fatalf("the server stored %v, want both calls", fixture.calls.Saved)
	}

	firstStored, secondStored := fixture.calls.Saved[0].AudioFilename, fixture.calls.Saved[1].AudioFilename

	if !strings.HasPrefix(firstStored, "first") || !strings.HasPrefix(secondStored, "second") {
		t.Errorf("the calls were stored as %s then %s, want them stored one at a time in the order they arrived",
			firstStored, secondStored)
	}
}

// A log view that cannot be written must not lose a recording, stop it reaching a listener, or
// stop it reaching the downstream servers: the call is stored and delivered all the same.
func TestIngestCallStoresAndDeliversACallWhenTheServerLogCannotBeWritten(t *testing.T) {
	fixture := newIngestFixture()
	fixture.logs.Err = errors.New("no such table: logs")

	system := fixture.seedKnownSystem()

	call := validIngestCall()
	call.System = system
	call.Talkgroup = system.Talkgroups[0]

	result, err := fixture.ingest(call)
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}

	if result.Outcome != IngestCallAccepted {
		t.Errorf("outcome = %q, want the call accepted even though the log could not be written", result.Outcome)
	}

	if len(fixture.calls.Saved) != 1 {
		t.Fatalf("stored calls = %v, want the recording stored even though the log could not be written", fixture.calls.Saved)
	}

	if len(fixture.hub.DeliveredCalls["listener"]) != 1 {
		t.Error("the accepted call was not delivered to a listener that asked for it, want the log failure to change nothing about it")
	}

	if len(fixture.logs.Stored) != 0 {
		t.Errorf("logs = %v, want nothing stored by a log view that refuses to store anything", fixture.logs.Stored)
	}
}

// A talkgroup or a system can hold its calls back: the call is recorded and reported like any
// other, and only the telling is held back, until the hold runs out. The delay is set on the
// stored system and talkgroup because those are the ones a call is resolved against.
func TestIngestCallHoldsBackACallOnADelayedTalkgroup(t *testing.T) {
	fixture := newIngestFixture()

	fixture.seedKnownSystem()
	fixture.systems.Stored[0].Talkgroups[0].Delay = 1

	fixture.downstreams.Stored = domain.Downstreams{{
		ID:     1,
		Apikey: "downstream-key",
		URL:    "http://downstream.example",
		Scope:  domain.AccessScope{Present: true, Wildcard: true},
	}}

	call := delayedIngestCall(fixture.systems.Stored[0])

	result, err := fixture.ingest(call)
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}

	if result.Outcome != IngestCallAccepted {
		t.Fatalf("outcome = %q, want %q: a held call is still a call this server accepted", result.Outcome, IngestCallAccepted)
	}

	// Recorded, and reported as recorded: the hold is about who is told, not about whether the
	// recording was kept.
	if got := fixture.calls.Saved; len(got) != 1 {
		t.Fatalf("the server stored %d calls, want the one it accepted", len(got))
	}

	if !fixture.loggedAs(domain.LogSourceIngest, "call from system 1 talkgroup 123 success, test.m4a") {
		t.Errorf("logs = %v, want the success line for a call that was recorded", fixture.logMessages())
	}

	// Handed over to the part that holds it.
	if got := fixture.delayer.Held; len(got) != 1 {
		t.Fatalf("the delayer took %d calls, want the one on a talkgroup delayed 1 minute", len(got))
	}

	// And nobody has been told about it yet.
	if got := fixture.reposted(); len(got) != 0 {
		t.Errorf("the server re-posted %d calls, want none re-posted while the call is being held back", len(got))
	}

	if got := fixture.hub.DeliveredCalls["listener"]; len(got) != 0 {
		t.Errorf("a listener watching the talkgroup received %d calls, want none while the call is being held back", len(got))
	}
}

// A system's delay holds back its calls, but only for the talkgroups that name no delay of their
// own.
func TestIngestCallHoldsBackACallOnADelayedSystemWhenItsTalkgroupNamesNone(t *testing.T) {
	fixture := newIngestFixture()

	fixture.seedKnownSystem()
	fixture.systems.Stored[0].Delay = 1

	call := delayedIngestCall(fixture.systems.Stored[0])

	result, err := fixture.ingest(call)
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}

	if result.Outcome != IngestCallAccepted {
		t.Fatalf("outcome = %q, want %q", result.Outcome, IngestCallAccepted)
	}

	if got := fixture.delayer.Held; len(got) != 1 {
		t.Fatalf("the delayer took %d calls, want the one on a system delayed 1 minute", len(got))
	}

	if got := fixture.hub.DeliveredCalls["listener"]; len(got) != 0 {
		t.Errorf("a listener watching the talkgroup received %d calls, want none while the call is being held back", len(got))
	}
}

// A recording that arrived after its own hold had run out is not held back: the hold is measured from
// the moment the call happened, and that moment plus the hold is already behind it.
func TestIngestCallDeliversACallWhoseHoldRanOutBeforeItArrived(t *testing.T) {
	fixture := newIngestFixture()

	fixture.seedKnownSystem()
	fixture.systems.Stored[0].Talkgroups[0].Delay = 1

	fixture.downstreams.Stored = domain.Downstreams{{
		ID:     1,
		Apikey: "downstream-key",
		URL:    "http://downstream.example",
		Scope:  domain.AccessScope{Present: true, Wildcard: true},
	}}

	call := delayedIngestCall(fixture.systems.Stored[0])
	call.Timestamp = ingestTime.Add(-10 * time.Minute)

	result, err := fixture.ingest(call)
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}

	if result.Outcome != IngestCallAccepted {
		t.Fatalf("outcome = %q, want %q", result.Outcome, IngestCallAccepted)
	}

	if got := fixture.delayer.Held; len(got) != 0 {
		t.Fatalf("the delayer took %d calls, want none: this call's 1 minute hold ran out 9 minutes before it arrived", len(got))
	}

	if got := fixture.reposted(); len(got) != 1 {
		t.Errorf("the server re-posted %d calls, want the one whose hold had already run out", len(got))
	}

	if got := fixture.hub.DeliveredCalls["listener"]; len(got) != 1 {
		t.Errorf("a listener watching the talkgroup received %d calls, want the one whose hold had already run out", len(got))
	}
}

// A hold that could not be written down is reported, and the call is not delivered: the server has no
// way to remember the delivery it would be promising.
func TestIngestCallReportsACallItCouldNotHoldBack(t *testing.T) {
	fixture := newIngestFixture()

	fixture.seedKnownSystem()
	fixture.systems.Stored[0].Talkgroups[0].Delay = 1

	fixture.downstreams.Stored = domain.Downstreams{{
		ID:     1,
		Apikey: "downstream-key",
		URL:    "http://downstream.example",
		Scope:  domain.AccessScope{Present: true, Wildcard: true},
	}}

	fixture.delayer.Failure = errors.New(`delayer.push: no such table: delayed in INSERT INTO "delayed" ("callId", "timestamp") VALUES (7, 1791288060000)`)

	result, err := fixture.ingest(delayedIngestCall(fixture.systems.Stored[0]))
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}

	if result.Outcome != IngestCallAccepted {
		t.Fatalf("outcome = %q, want %q: the recording was kept even though the hold was not", result.Outcome, IngestCallAccepted)
	}

	if !fixture.loggedAs(domain.LogSourceDelayer, "the call could not be held for delivery: delayer.push") {
		t.Errorf("logs = %v, want the hold that did not happen, with the failure's own text after it", fixture.logMessages())
	}

	if got := fixture.reposted(); len(got) != 0 {
		t.Errorf("the server re-posted %d calls, want none: a call nobody can hold is not a call to deliver now", len(got))
	}

	if got := fixture.hub.DeliveredCalls["listener"]; len(got) != 0 {
		t.Errorf("a listener watching the talkgroup received %d calls, want none", len(got))
	}
}

// A call whose hold has run out is delivered by the step an ingested call ends with, which is what
// makes a call that waited reach the same people as one that did not, and by the same code.
func TestDeliveringACallWhoseHoldHasRunOutReachesEveryoneAnIngestedCallReaches(t *testing.T) {
	fixture := newIngestFixture()

	fixture.seedKnownSystem()
	fixture.systems.Stored[0].Talkgroups[0].Delay = 1

	fixture.downstreams.Stored = domain.Downstreams{{
		ID:     1,
		Apikey: "downstream-key",
		URL:    "http://downstream.example",
		Scope:  domain.AccessScope{Present: true, Wildcard: true},
	}}

	fixture.listen()

	call := delayedIngestCall(fixture.systems.Stored[0])
	call.ID = 7
	call.Timestamp = ingestTime.Add(-10 * time.Minute)
	call.Delayed = true

	fixture.handler.DeliverCall(context.Background(), call)

	if got := fixture.hub.DeliveredCalls["listener"]; len(got) != 1 {
		t.Errorf("a listener watching the talkgroup received %d calls, want the one whose hold ran out", len(got))
	}

	if got := fixture.reposted(); len(got) != 1 {
		t.Errorf("the server re-posted %d calls, want the one whose hold ran out", len(got))
	}

	// The hold is not taken again: a call that has already waited is not made to wait again.
	if got := fixture.delayer.Held; len(got) != 0 {
		t.Errorf("the delayer took %d calls a second time, want none", len(got))
	}
}

// delayedIngestCall is a call on the fixture's system and talkgroup that happened half a minute ago,
// so that a hold of a minute has half a minute left to run.
func delayedIngestCall(system domain.System) domain.Call {
	call := validIngestCall()

	call.System = system
	call.Talkgroup = system.Talkgroups[0]
	call.Timestamp = ingestTime.Add(-30 * time.Second)

	return call
}

// A downstream server is another Rdio Scanner this one re-posts its calls to. Which calls it
// gets is decided by the scope configured on it, and what it gets is the call as it was stored.

// claimedIngestCall is a call that names the system and talkgroup the fixture stores, so that
// what gets forwarded is a call the server resolved rather than one it invented.
func claimedIngestCall() domain.Call {
	call := validIngestCall()

	call.Meta.SystemRef = 1
	call.Meta.TalkgroupRef = 123

	return call
}

func TestIngestCallForwardsAcceptedCallToDownstreamCoveringEverySystem(t *testing.T) {
	fixture := newIngestFixture()

	fixture.seedKnownSystem()

	fixture.downstreams.Stored = domain.Downstreams{{
		ID:     1,
		Apikey: "downstream-key",
		URL:    "http://downstream.example",
		Scope:  domain.AccessScope{Present: true, Wildcard: true},
	}}

	result, err := fixture.ingest(claimedIngestCall())
	if err != nil {
		t.Fatalf("ingest failed: %v", err)
	}

	if result.Outcome != IngestCallAccepted {
		t.Fatalf("outcome = %v, want accepted", result.Outcome)
	}

	reposted := fixture.reposted()

	if len(reposted) != 1 {
		t.Fatalf("re-posts = %d, want one", len(reposted))
	}

	want := ports.DownstreamTarget{URL: "http://downstream.example", Apikey: "downstream-key"}

	if reposted[0].Target != want {
		t.Errorf("target = %+v, want %+v", reposted[0].Target, want)
	}

	if reposted[0].Call.ID != result.CallID {
		t.Errorf("re-posted call id = %d, want the stored call %d", reposted[0].Call.ID, result.CallID)
	}
}

func TestIngestCallForwardsOnlyToDownstreamsWhoseScopeCoversTheCall(t *testing.T) {
	fixture := newIngestFixture()

	fixture.seedKnownSystem()

	fixture.downstreams.Stored = domain.Downstreams{
		{
			ID:     1,
			Apikey: "covers-the-call",
			URL:    "http://covering.example",
			Scope: domain.AccessScope{
				Present: true,
				Systems: []domain.ScopedSystem{{SystemRef: 1, TalkgroupRefs: []uint{123}}},
			},
		},
		{
			ID:     2,
			Apikey: "covers-another-talkgroup",
			URL:    "http://other-talkgroup.example",
			Scope: domain.AccessScope{
				Present: true,
				Systems: []domain.ScopedSystem{{SystemRef: 1, TalkgroupRefs: []uint{456}}},
			},
		},
		{
			ID:     3,
			Apikey: "covers-another-system",
			URL:    "http://other-system.example",
			Scope: domain.AccessScope{
				Present: true,
				Systems: []domain.ScopedSystem{{SystemRef: 2, TalkgroupsWildcard: true}},
			},
		},
	}

	if _, err := fixture.ingest(claimedIngestCall()); err != nil {
		t.Fatalf("ingest failed: %v", err)
	}

	reposted := fixture.reposted()

	if len(reposted) != 1 {
		t.Fatalf("re-posts = %d, want only the downstream whose scope covers the call", len(reposted))
	}

	if reposted[0].Target.Apikey != "covers-the-call" {
		t.Errorf("re-posted to %q, want the downstream scoped to this system and talkgroup", reposted[0].Target.Apikey)
	}
}

func TestIngestCallDoesNotForwardToADisabledDownstream(t *testing.T) {
	fixture := newIngestFixture()

	fixture.seedKnownSystem()

	fixture.downstreams.Stored = domain.Downstreams{{
		ID:       1,
		Apikey:   "disabled-key",
		Disabled: true,
		URL:      "http://disabled.example",
		Scope:    domain.AccessScope{Present: true, Wildcard: true},
	}}

	if _, err := fixture.ingest(claimedIngestCall()); err != nil {
		t.Fatalf("ingest failed: %v", err)
	}

	if got := len(fixture.reposted()); got != 0 {
		t.Fatalf("re-posts = %d, want none for a disabled downstream", got)
	}
}

func TestIngestCallDoesNotForwardToADownstreamWithNoAddress(t *testing.T) {
	fixture := newIngestFixture()

	fixture.seedKnownSystem()

	fixture.downstreams.Stored = domain.Downstreams{{
		ID:     1,
		Apikey: "no-url",
		Scope:  domain.AccessScope{Present: true, Wildcard: true},
	}}

	if _, err := fixture.ingest(claimedIngestCall()); err != nil {
		t.Fatalf("ingest failed: %v", err)
	}

	if got := len(fixture.reposted()); got != 0 {
		t.Fatalf("re-posts = %d, want none for a downstream with no address to post to", got)
	}
}

func TestIngestCallDoesNotForwardACallItRejected(t *testing.T) {
	fixture := newIngestFixture()

	fixture.seedKnownSystem()

	fixture.downstreams.Stored = domain.Downstreams{{
		ID:     1,
		Apikey: "downstream-key",
		URL:    "http://downstream.example",
		Scope:  domain.AccessScope{Present: true, Wildcard: true},
	}}

	if _, err := fixture.ingest(claimedIngestCall()); err != nil {
		t.Fatalf("first ingest failed: %v", err)
	}

	second, err := fixture.ingest(claimedIngestCall())
	if err != nil {
		t.Fatalf("second ingest failed: %v", err)
	}

	if second.Outcome != IngestCallDuplicate {
		t.Fatalf("second outcome = %v, want duplicate", second.Outcome)
	}

	if got := len(fixture.reposted()); got != 1 {
		t.Fatalf("re-posts = %d, want only the call that was accepted", got)
	}
}

func TestIngestCallLogsEachCallItForwarded(t *testing.T) {
	fixture := newIngestFixture()

	fixture.seedKnownSystem()

	fixture.downstreams.Stored = domain.Downstreams{{
		ID:     1,
		Apikey: "downstream-key",
		URL:    "http://downstream.example",
		Scope:  domain.AccessScope{Present: true, Wildcard: true},
	}}

	if _, err := fixture.ingest(claimedIngestCall()); err != nil {
		t.Fatalf("ingest failed: %v", err)
	}

	if !fixture.loggedAsEventually(domain.LogSourceDownstream, "call from system 1 talkgroup 123 sent to http://downstream.example: success") {
		t.Fatalf("logs = %q, want the re-post recorded under the downstream it was sent to", fixture.logMessages())
	}
}

func TestIngestCallLogsACallTheDownstreamRefused(t *testing.T) {
	fixture := newIngestFixture()

	fixture.seedKnownSystem()

	fixture.downstreams.Stored = domain.Downstreams{{
		ID:     1,
		Apikey: "downstream-key",
		URL:    "http://downstream.example",
		Scope:  domain.AccessScope{Present: true, Wildcard: true},
	}}

	fixture.forwarder.Err = errors.New("downstream.send: bad status: 500 Internal Server Error")

	if _, err := fixture.ingest(claimedIngestCall()); err != nil {
		t.Fatalf("ingest failed: %v", err)
	}

	if !fixture.loggedAsEventually(domain.LogSourceDownstream, "call from system 1 talkgroup 123 sent to http://downstream.example: downstream.send: bad status: 500 Internal Server Error") {
		t.Fatalf("logs = %q, want the refusal recorded against the downstream that gave it", fixture.logMessages())
	}

	// A downstream that refuses a call is not the ingest's failure: the call was stored and
	// delivered here, and the legacy server says nothing else about it.
	if !fixture.loggedAs(domain.LogSourceIngest, "call from system 1 talkgroup 123 success, test.m4a") {
		t.Errorf("logs = %q, want the call to have been accepted", fixture.logMessages())
	}
}

// TestIngestCallKeepsThePasswordTheDownstreamAddressCarriesOutOfTheLineItLogs: an
// administrator can save a downstream address that carries credentials, and the fan-out
// writes one line naming that address for every call it re-posts. The line names the
// downstream it was sent to — and never the password the address holds.
func TestIngestCallKeepsThePasswordTheDownstreamAddressCarriesOutOfTheLineItLogs(t *testing.T) {
	fixture := newIngestFixture()

	fixture.seedKnownSystem()

	fixture.downstreams.Stored = domain.Downstreams{{
		ID:     1,
		Apikey: "downstream-key",
		URL:    "http://forwarder:hunter2@downstream.example",
		Scope:  domain.AccessScope{Present: true, Wildcard: true},
	}}

	if _, err := fixture.ingest(claimedIngestCall()); err != nil {
		t.Fatalf("ingest failed: %v", err)
	}

	if !fixture.loggedAsEventually(domain.LogSourceDownstream, "downstream.example") {
		t.Fatalf("logs = %q, want the re-post recorded under the downstream it was sent to", fixture.logMessages())
	}

	for _, entry := range fixture.logs.Recorded() {
		if strings.Contains(entry.Message, "hunter2") {
			t.Errorf("logs = %q, want no line to carry the password the downstream address holds", fixture.logMessages())
		}
	}
}

// TestIngestCallKeepsThePasswordTheDownstreamAddressCarriesOutOfTheRefusalLine: the
// refusal names the downstream that gave it, and never the password that downstream's
// address holds.
func TestIngestCallKeepsThePasswordTheDownstreamAddressCarriesOutOfTheRefusalLine(t *testing.T) {
	fixture := newIngestFixture()

	fixture.seedKnownSystem()

	fixture.downstreams.Stored = domain.Downstreams{{
		ID:     1,
		Apikey: "downstream-key",
		URL:    "http://forwarder:hunter2@downstream.example",
		Scope:  domain.AccessScope{Present: true, Wildcard: true},
	}}

	fixture.forwarder.Err = errors.New("downstream.send: bad status: 500 Internal Server Error")

	if _, err := fixture.ingest(claimedIngestCall()); err != nil {
		t.Fatalf("ingest failed: %v", err)
	}

	if !fixture.loggedAsEventually(domain.LogSourceDownstream, "downstream.example") {
		t.Fatalf("logs = %q, want the refusal recorded against the downstream that gave it", fixture.logMessages())
	}

	for _, entry := range fixture.logs.Recorded() {
		if strings.Contains(entry.Message, "hunter2") {
			t.Errorf("logs = %q, want no line to carry the password the downstream address holds", fixture.logMessages())
		}
	}
}

// A downstream list that cannot be read leaves one server log entry naming the failure's own
// text; the call itself is still stored and delivered.
func TestIngestCallReportsDownstreamsItCouldNotRead(t *testing.T) {
	fixture := newIngestFixture()

	fixture.seedKnownSystem()

	fixture.downstreams.Err = errors.New(`downstreams.all: no such table: downstreams in SELECT "id" FROM "downstreams"`)

	if _, err := fixture.ingest(claimedIngestCall()); err != nil {
		t.Fatalf("ingest failed: %v", err)
	}

	if !fixture.loggedAsEventually(domain.LogSourceDownstream, `the downstream servers could not be read: downstreams.all: no such table: downstreams in SELECT "id" FROM "downstreams"`) {
		t.Fatalf("logs = %v, want what the server could not read and the failure's own text after it", fixture.logMessages())
	}
}

func TestIngestCallDoesNotWaitForADownstreamThatTakesItsTime(t *testing.T) {
	fixture := newIngestFixture()

	fixture.seedKnownSystem()

	fixture.downstreams.Stored = domain.Downstreams{{
		ID:     1,
		Apikey: "downstream-key",
		URL:    "http://slow.example",
		Scope:  domain.AccessScope{Present: true, Wildcard: true},
	}}

	// The re-post will not finish until the test lets it, which is how a downstream server
	// that takes thirty seconds is held here without holding the test with it.
	fixture.forwarder.Started = make(chan struct{})
	fixture.forwarder.Finished = make(chan struct{})
	fixture.forwarder.Release = make(chan struct{})

	done := make(chan error, 1)

	go func() {
		_, err := fixture.ingest(claimedIngestCall())

		done <- err
	}()

	select {
	case err := <-done:
		if err != nil {
			close(fixture.forwarder.Release)

			t.Fatalf("ingest failed: %v", err)
		}
	case <-time.After(2 * time.Second):
		close(fixture.forwarder.Release)

		t.Fatal("the ingest never finished while the downstream was still being posted to")
	}

	// The ingest is over. The re-post has been started, and is still not finished: the call
	// was stored, delivered, and acknowledged while the other server hangs. A deployment with
	// an unreachable downstream must not have its own calls held up by it.
	select {
	case <-fixture.forwarder.Started:
	case <-time.After(2 * time.Second):
		close(fixture.forwarder.Release)

		t.Fatal("the ingest never reached the downstream")
	}

	select {
	case <-fixture.forwarder.Finished:
		close(fixture.forwarder.Release)

		t.Fatal("the ingest waited for the downstream to answer")
	default:
	}

	close(fixture.forwarder.Release)
}

// Supplied text is sanitized: one log line per decision, stored labels free of control
// characters, so a newline cannot forge a second line into the server's log view.
func TestIngestCallSanitizesSuppliedTextIntoSingleLogLines(t *testing.T) {
	fixture := newIngestFixture()

	call := validIngestCall()
	call.AudioFilename = "recording.wav\nthe forge line"
	call.Meta.SystemLabel = "Grand Metro\nthe forge line"
	call.Meta.TalkgroupRef = 1514000
	call.Meta.TalkgroupLabel = "FIRE\tDispatch\x1b[31m"
	call.Meta.TalkgroupGroup = []string{"Fire\ngroup"}
	call.Meta.TalkgroupTag = "Fire\n"

	result, err := fixture.ingest(call)
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}

	if result.Outcome != IngestCallAccepted {
		t.Fatalf("outcome = %q, want %q", result.Outcome, IngestCallAccepted)
	}

	for _, message := range fixture.logMessages() {
		if strings.ContainsAny(message, "\r\n\t\x1b") {
			t.Errorf("log line = %q, want one line with no control characters: a posted string "+
				"must not forge a second entry", message)
		}
	}

	created := 0

	for _, message := range fixture.logMessages() {
		if strings.Contains(message, "created the system") {
			created++
		}
	}

	if created != 1 {
		t.Errorf("the log view holds %d system-creation lines, want exactly one: the forged "+
			"line must not read as a second decision", created)
	}

	if len(fixture.systems.Stored) != 1 {
		t.Fatalf("stored %d systems, want the claimed system invented once", len(fixture.systems.Stored))
	}

	if label := fixture.systems.Stored[0].Label; strings.ContainsAny(label, "\r\n\t\x1b") {
		t.Errorf("system label = %q, want the stored label free of control characters", label)
	}
}

// The ingest lock is released before delivery, so one stalled listener cannot serialize the
// next ingest.
func TestIngestCallDeliveryDoesNotSerializeTheNextIngest(t *testing.T) {
	fixture := newIngestFixture()

	system := domain.System{
		ID:        1,
		SystemRef: 1,
		Label:     "Test System",
		Talkgroups: domain.Talkgroups{
			{ID: 10, TalkgroupRef: 123, Label: "Test Talkgroup", Name: "Test Talkgroup", TagID: 10},
			{ID: 11, TalkgroupRef: 124, Label: "Second Talkgroup", Name: "Second Talkgroup", TagID: 10},
		},
	}

	fixture.systems.Stored = append(fixture.systems.Stored, system)

	stall := &fakes.BroadcastStall{Entered: make(chan struct{}), Release: make(chan struct{})}
	fixture.hub.Stall = stall

	first := validIngestCall()
	first.System = system
	first.Talkgroup = system.Talkgroups[0]

	go fixture.ingest(first)

	select {
	case <-stall.Entered:

	case <-time.After(2 * time.Second):
		close(stall.Release)
		t.Fatal("the first call's broadcast never reached the hub gate")
	}

	// A real second call, on the same system and a talkgroup the server stores: the
	// server must be able to take it while the first call's delivery is stuck.
	second := validIngestCall()
	second.System = system
	second.Talkgroup = system.Talkgroups[1]
	second.AudioFilename = "second.wav"

	done := make(chan IngestCallResult, 1)

	go func() {
		result, _ := fixture.ingest(second)

		done <- result
	}()

	select {
	case result := <-done:
		if result.Outcome != IngestCallAccepted {
			close(stall.Release)
			t.Fatalf("outcome = %q, want the second call accepted while the first delivery is stuck",
				result.Outcome)
		}

	case <-time.After(2 * time.Second):
		close(stall.Release)
		t.Fatal("the second ingest was serialized behind the first call's delivery: " +
			"the ingest lock was held across the broadcast")
	}

	if len(fixture.calls.Saved) != 2 {
		close(stall.Release)
		t.Fatalf("stored %d calls, want the second call stored while the first delivery is stuck",
			len(fixture.calls.Saved))
	}

	if !fixture.loggedAs(domain.LogSourceIngest, "call from system 1 talkgroup 124 success, second.m4a") {
		close(stall.Release)
		t.Errorf("logs = %v, want the second call recorded, naming the call it is about",
			fixture.logMessages())
	}

	close(stall.Release)
}

// A burst of ingested calls posts to the downstream servers at most eight calls at a time.
func TestIngestCallPostsNoMoreThanEightCallsToTheDownstreamsAtOnce(t *testing.T) {
	fixture := newIngestFixture()

	fixture.seedKnownSystem()

	fixture.downstreams.Stored = domain.Downstreams{{
		ID:     1,
		Apikey: "downstream-key",
		URL:    "http://downstream.example",
		Scope:  domain.AccessScope{Present: true, Wildcard: true},
	}}

	// Every re-post is held until the test releases it, so the number in flight at
	// once is what the server chose, not what the timing happened to show.
	fixture.forwarder.Release = make(chan struct{})

	for i := 0; i < 12; i++ {
		call := claimedIngestCall()

		call.AudioFilename = fmt.Sprintf("TG1514000-2026100612000%d.wav", i)
		call.Timestamp = ingestTime.Add(time.Duration(i) * time.Second)

		if result, err := fixture.ingest(call); err != nil {
			t.Fatalf("ingest %d failed: %v", i, err)
		} else if result.Outcome != IngestCallAccepted {
			t.Fatalf("ingest %d outcome = %v, want accepted", i, result.Outcome)
		}
	}

	// The posts are held on the gate: the number in flight is settled once it stops
	// growing. Today every call's post runs the moment the call is accepted, so all
	// twelve enter at once — this is where this test fails today.
	deadline := time.Now().Add(5 * time.Second)

	for time.Now().Before(deadline) && fixture.forwarder.MaxInFlight() < 12 {
		time.Sleep(10 * time.Millisecond)
	}

	max := fixture.forwarder.MaxInFlight()

	close(fixture.forwarder.Release)

	if max > 8 {
		t.Errorf("the server posted %d calls to the downstream at once, want no more than 8", max)
	}
}

// A downstream server that accepts the connection but answers slower than calls arrive
// must not make the server grow one goroutine per call, each holding its recording:
// past a bound, later calls are dropped from forwarding like any other forwarding
// failure, and the log says so.
func TestDeliveringCallsToASlowDownstreamDropsThemPastTheForwardingBound(t *testing.T) {
	fixture := newIngestFixture()

	system := fixture.seedKnownSystem()

	fixture.downstreams.Stored = domain.Downstreams{{
		ID:     1,
		Apikey: "downstream-key",
		URL:    "http://downstream.example",
		Scope:  domain.AccessScope{Present: true, Wildcard: true},
	}}

	// Every re-post is held until the test releases it: the downstream never answers,
	// so the eight posts in flight never free their slots and everything else queues.
	fixture.forwarder.Release = make(chan struct{})

	baseline := runtime.NumGoroutine()

	for i := 0; i < 200; i++ {
		call := validIngestCall()

		call.ID = uint64(1000 + i)
		call.System = system
		call.Talkgroup = system.Talkgroups[0]
		call.AudioFilename = fmt.Sprintf("TG123-%03d.wav", i)

		fixture.handler.DeliverCall(context.Background(), call)
	}

	// The posts settle at the eight in flight; what must not keep growing is
	// everything waiting behind them.
	deadline := time.Now().Add(5 * time.Second)

	for time.Now().Before(deadline) && fixture.forwarder.MaxInFlight() < 8 {
		time.Sleep(10 * time.Millisecond)
	}

	time.Sleep(200 * time.Millisecond)

	waiting := runtime.NumGoroutine() - baseline

	close(fixture.forwarder.Release)

	if waiting > 40 {
		t.Errorf("the stalled downstream left %d goroutines waiting to forward, want a bounded few", waiting)
	}

	if !fixture.loggedAs(domain.LogSourceDownstream, "was not forwarded") {
		t.Errorf("logs = %v, want the calls dropped from forwarding to say so", fixture.logMessages())
	}
}
