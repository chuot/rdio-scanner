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

import (
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"rdio-scanner/internal/domain"
)

// The recording every captured call carries, byte for byte as the capture wrote it.
var capturedRecording = capturedRecordingBytes()

func capturedRecordingBytes() []byte {
	header, err := hex.DecodeString("524946462400000057415645666d74201000000001000100401f0000803e0000020010006461746100000000")
	if err != nil {
		panic(err)
	}

	return append(header, []byte("a recording long enough to be a recording, and then some more of it")...)
}

// TestCallPayloadMatchesTheCapturedCall matches the legacy bytes,
// byte for byte, for the upload naming all it can name.
func TestCallPayloadMatchesTheCapturedCall(t *testing.T) {
	got := marshal(t, CallPayload{Call: capturedCall()})
	want := capturedAnswer(t, "payload-cal-detailed.json")

	if got != want {
		t.Errorf("call payload =\n  %s\nwant\n  %s", got, want)
	}
}

// TestCallPayloadMatchesTheCapturedCallWithNothingToSay covers the bare
// shape an upload of a single audio part leaves: no
// frequencies, site, units, signal level, or audio type.
func TestCallPayloadMatchesTheCapturedCallWithNothingToSay(t *testing.T) {
	call := domain.NewCall()

	call.ID = 4
	call.Audio = capturedRecording
	call.AudioFilename = "capture.wav"
	call.Timestamp = time.Date(2026, 10, 6, 12, 4, 0, 0, time.UTC)
	call.PatchTalkgroupRefs = nil
	call.System = domain.System{ID: 1, SystemRef: 10001}
	call.Talkgroup = domain.Talkgroup{ID: 1, TalkgroupRef: 1514000, Label: "Ground", Name: "Dispatch 1"}

	got := marshal(t, CallPayload{Call: call})
	want := capturedAnswer(t, "payload-cal-fetch.json")

	if got != want {
		t.Errorf("call payload =\n  %s\nwant\n  %s", got, want)
	}
}

// TestCallPayloadKeepsAbsentPatchesAsNullAndEmptyPatchesAsAnEmptyList proves a
// stored call answers null patches and a live call []: both legacy.
func TestCallPayloadKeepsAbsentPatchesAsNullAndEmptyPatchesAsAnEmptyList(t *testing.T) {
	call := domain.Call{ID: 1, Audio: capturedRecording}

	if got := marshal(t, CallPayload{Call: call}); !carriesKey(t, got, "patches", "null") {
		t.Errorf("a call with no patches list = %s, want \"patches\":null", got)
	}

	call.PatchTalkgroupRefs = []uint{}

	if got := marshal(t, CallPayload{Call: call}); !carriesKey(t, got, "patches", "[]") {
		t.Errorf("a call with an empty patches list = %s, want \"patches\":[]", got)
	}
}

// TestCallPayloadCarriesTheAudioAsByteNumbersUnderABuffer: the audio is byte
// numbers under a buffer wrapper, the clients' shape. No audio is an empty
// list.
func TestCallPayloadCarriesTheAudioAsByteNumbersUnderABuffer(t *testing.T) {
	call := domain.Call{ID: 1, Audio: []byte{82, 73, 70, 70}, PatchTalkgroupRefs: []uint{}}

	if got := marshal(t, CallPayload{Call: call}); !carriesKey(t, got, "audio", `{"data":[82,73,70,70],"type":"Buffer"}`) {
		t.Errorf("a call with four audio bytes = %s, want the four numbers under a Buffer", got)
	}

	call.Audio = nil

	if got := marshal(t, CallPayload{Call: call}); !carriesKey(t, got, "audio", `{"data":[],"type":"Buffer"}`) {
		t.Errorf("a call with no audio = %s, want an empty list of bytes", got)
	}
}

// TestCallPayloadCarriesFrequenciesAndOnlyASignalLevelAboveZero proves a frequency
// appears only when the call carries them, and its signal
// level only when above zero. The server stores a zero
// level, drops a negative one, and emits neither.
func TestCallPayloadCarriesFrequenciesAndOnlyASignalLevelAboveZero(t *testing.T) {
	call := domain.Call{
		ID:                 1,
		Audio:              capturedRecording,
		PatchTalkgroupRefs: []uint{},
		Frequencies: []domain.CallFrequency{
			{Errors: 1, Frequency: 151400000, Offset: 0.5, Spikes: 2, Dbm: 0},
			{Errors: 2, Frequency: 151500000, Offset: 1.5, Spikes: 3, Dbm: 48},
		},
	}

	want := `[{"errorCount":1,"freq":151400000,"pos":0.5,"spikeCount":2},` +
		`{"dbm":48,"errorCount":2,"freq":151500000,"pos":1.5,"spikeCount":3}]`

	if got := marshal(t, CallPayload{Call: call}); !carriesKey(t, got, "frequencies", want) {
		t.Errorf("frequencies = %s, want %s", got, want)
	}

	call.Frequencies = nil

	if got := marshal(t, CallPayload{Call: call}); carriesKey(t, got, "frequencies", "") {
		t.Errorf("a call with no frequencies = %s, want no frequencies key at all", got)
	}
}

// TestCallPayloadNamesTheFirstCarrierAsTheFrequencyAndNullWhenThereIsNone pins the scalar the
// native applications read beside the carrier list: the first carrier the call names, and null
// when it names none. The key is always present, the way the legacy server carried it, so a
// call naming no carrier still answers the key.
func TestCallPayloadNamesTheFirstCarrierAsTheFrequencyAndNullWhenThereIsNone(t *testing.T) {
	call := domain.Call{
		ID:                 1,
		Audio:              capturedRecording,
		PatchTalkgroupRefs: []uint{},
		Frequencies: []domain.CallFrequency{
			{Errors: 1, Frequency: 151400000, Offset: 0.5, Spikes: 2},
			{Errors: 2, Frequency: 151500000, Offset: 1.5, Spikes: 3},
		},
	}

	if got := marshal(t, CallPayload{Call: call}); !carriesKey(t, got, "frequency", "151400000") {
		t.Errorf("a call on two carriers = %s, want \"frequency\":151400000, the first carrier's frequency", got)
	}

	call.Frequencies = []domain.CallFrequency{}

	if got := marshal(t, CallPayload{Call: call}); !carriesKey(t, got, "frequency", "null") {
		t.Errorf("a call holding an empty list of carriers = %s, want \"frequency\":null", got)
	}

	call.Frequencies = nil

	if got := marshal(t, CallPayload{Call: call}); !carriesKey(t, got, "frequency", "null") {
		t.Errorf("a call naming no carrier = %s, want \"frequency\":null", got)
	}
}

// TestCallPayloadNamesTheFirstRadioHeardAsTheSourceAndNullWhenThereWasNone pins the scalar the
// native applications read beside the list of radios heard: the first radio the call heard, and
// null when it heard none. A call that heard no radio still answers the key.
func TestCallPayloadNamesTheFirstRadioHeardAsTheSourceAndNullWhenThereWasNone(t *testing.T) {
	call := domain.Call{
		ID:                 1,
		Audio:              capturedRecording,
		PatchTalkgroupRefs: []uint{},
		Units: []domain.CallUnit{
			{Offset: 0.5, UnitRef: 1001},
			{Offset: 1.5, UnitRef: 1002},
		},
	}

	if got := marshal(t, CallPayload{Call: call}); !carriesKey(t, got, "source", "1001") {
		t.Errorf("a call that heard two radios = %s, want \"source\":1001, the first radio's reference", got)
	}

	call.Units = []domain.CallUnit{}

	if got := marshal(t, CallPayload{Call: call}); !carriesKey(t, got, "source", "null") {
		t.Errorf("a call holding an empty list of radios = %s, want \"source\":null", got)
	}

	call.Units = nil

	if got := marshal(t, CallPayload{Call: call}); !carriesKey(t, got, "source", "null") {
		t.Errorf("a call that heard no radio = %s, want \"source\":null", got)
	}
}

// TestCallPayloadLeavesOutWhatTheCallDoesNotHave proves site, system, talkgroup,
// channel type, and units heard appear only when the call has them.
func TestCallPayloadLeavesOutWhatTheCallDoesNotHave(t *testing.T) {
	call := domain.Call{
		ID:                 1,
		Audio:              capturedRecording,
		PatchTalkgroupRefs: []uint{},
		SiteRef:            101,
		System:             domain.System{ID: 1, SystemRef: 10001},
		Talkgroup:          domain.Talkgroup{ID: 1, TalkgroupRef: 1514000},
		Meta:               domain.IngestMeta{ChannelType: "Chat"},
		Units:              []domain.CallUnit{{Offset: 0.5, UnitRef: 1001}},
	}

	got := marshal(t, CallPayload{Call: call})

	for key, want := range map[string]string{
		"site":        "101",
		"system":      "10001",
		"talkgroup":   "1514000",
		"channelType": `"Chat"`,
		"sources":     `[{"pos":0.5,"src":1001}]`,
	} {
		if !carriesKey(t, got, key, want) {
			t.Errorf("a call that has %s = %s, want %s:%s", key, got, key, want)
		}
	}

	if carriesKey(t, got, "talkgroupLabel", "") || carriesKey(t, got, "talkgroupName", "") {
		t.Errorf("a call on a talkgroup with no label or name = %s, want neither key", got)
	}

	call.SiteRef = 0
	call.Meta = domain.IngestMeta{}
	call.Units = nil

	got = marshal(t, CallPayload{Call: call})

	for _, key := range []string{"site", "channelType", "sources"} {
		if carriesKey(t, got, key, "") {
			t.Errorf("a call without %s = %s, want no %s key", key, got, key)
		}
	}
}

// TestCallPayloadSaysNothingAboutRadiosWhenTheCallHeardNone pins the answer a call that
// heard no radio gives a listener: no sources key at all, rather than a list holding a
// radio numbered 0. An empty list of heard radios says the same as no list.
func TestCallPayloadSaysNothingAboutRadiosWhenTheCallHeardNone(t *testing.T) {
	call := domain.Call{
		ID:                 1,
		Audio:              capturedRecording,
		PatchTalkgroupRefs: []uint{},
		Units:              []domain.CallUnit{},
	}

	if got := marshal(t, CallPayload{Call: call}); carriesKey(t, got, "sources", "") {
		t.Errorf("a call holding an empty list of radios = %s, want no sources key at all", got)
	}

	call.Units = nil

	if got := marshal(t, CallPayload{Call: call}); carriesKey(t, got, "sources", "") {
		t.Errorf("a call holding no radios = %s, want no sources key at all", got)
	}
}

// TestCallPayloadNamesEachRadioTheCallHeardByItsReference pins what a listener is handed for a
// call that heard its radios: each radio's own reference and the position it spoke at, which is
// what the listening screen resolves a name from.
func TestCallPayloadNamesEachRadioTheCallHeardByItsReference(t *testing.T) {
	call := domain.Call{
		ID:                 1,
		Audio:              capturedRecording,
		PatchTalkgroupRefs: []uint{},
		Units: []domain.CallUnit{
			{Offset: 0.5, UnitRef: 1001},
			{Offset: 1.5, UnitRef: 1002},
		},
	}

	want := `[{"pos":0.5,"src":1001},{"pos":1.5,"src":1002}]`

	if got := marshal(t, CallPayload{Call: call}); !carriesKey(t, got, "sources", want) {
		t.Errorf("sources = %s, want %s", got, want)
	}
}

// The moment is rendered to the second, which is what every client already parses.
func TestCallPayloadRendersTheMomentToTheSecond(t *testing.T) {
	call := domain.Call{
		ID:                 1,
		Audio:              capturedRecording,
		PatchTalkgroupRefs: []uint{},
		Timestamp:          time.Date(2026, 10, 6, 12, 0, 0, 123, time.UTC),
	}

	got := marshal(t, CallPayload{Call: call})

	if !carriesKey(t, got, "dateTime", `"2026-10-06T12:00:00Z"`) {
		t.Errorf("a call at 12:00:00.123 = %s, want the moment without its milliseconds", got)
	}
}

// TestCallPayloadCarriesTheAudioLengthInSecondsToTheMillisecond proves the length
// is seconds to the millisecond, on the wire only when known:
// unknown says nothing, never a zero-second recording.
func TestCallPayloadCarriesTheAudioLengthInSecondsToTheMillisecond(t *testing.T) {
	call := domain.Call{
		ID:                 1,
		Audio:              capturedRecording,
		PatchTalkgroupRefs: []uint{},
		AudioLength:        3500 * time.Millisecond,
	}

	if got := marshal(t, CallPayload{Call: call}); !carriesKey(t, got, "audioLength", "3.500") {
		t.Errorf("a call three and a half seconds long = %s, want \"audioLength\":3.500", got)
	}

	call.AudioLength = 3010667 * time.Microsecond

	if got := marshal(t, CallPayload{Call: call}); !carriesKey(t, got, "audioLength", "3.011") {
		t.Errorf("a call 3.010667 seconds long = %s, want the length rounded to the millisecond it names", got)
	}
}

// TestCallPayloadLeavesOutTheAudioLengthWhenItWasNeverMeasured proves a call with no measured
// length carries no length key.
func TestCallPayloadLeavesOutTheAudioLengthWhenItWasNeverMeasured(t *testing.T) {
	call := domain.Call{
		ID:                 1,
		Audio:              capturedRecording,
		PatchTalkgroupRefs: []uint{},
	}

	if got := marshal(t, CallPayload{Call: call}); strings.Contains(got, `"audioLength"`) {
		t.Errorf("a call whose length was never measured = %s, want no audioLength key at all", got)
	}
}

// capturedCall is the call the capture uploaded first, rebuilt from what the capture named.
func capturedCall() domain.Call {
	return domain.Call{
		ID:                 1,
		Audio:              capturedRecording,
		AudioFilename:      "capture.wav",
		AudioMime:          "audio/wav",
		Frequencies:        []domain.CallFrequency{{Errors: 1, Frequency: 151400000, Offset: 0.5, Spikes: 2}},
		PatchTalkgroupRefs: []uint{1514100},
		SiteRef:            101,
		System:             domain.System{ID: 1, SystemRef: 10001},
		Talkgroup:          domain.Talkgroup{ID: 1, TalkgroupRef: 1514000, Label: "Ground", Name: "Dispatch 1"},
		Timestamp:          time.Date(2026, 10, 6, 12, 0, 0, 0, time.UTC),
		Units: []domain.CallUnit{
			{Offset: 0.5, UnitRef: 1001},
			{Offset: 1.5, UnitRef: 1002},
		},
	}
}

func marshal(t *testing.T, payload any) string {
	t.Helper()

	b, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshaling the payload: %v", err)
	}

	return string(b)
}

// carriesKey reports whether the marshaled object carries key at its own top level. With a value it
// must be exactly that value; with none it only has to be there. It looks at the bytes rather than
// parsing, because nothing here should re-render what it is checking.
func carriesKey(t *testing.T, body string, key string, value string) bool {
	t.Helper()

	needle := `"` + key + `":`
	depth := 0

	for i := range body {
		switch body[i] {
		case '{', '[':
			depth++
		case '}', ']':
			depth--
		}

		if depth != 1 || !strings.HasPrefix(body[i:], needle) {
			continue
		}

		return value == "" || strings.HasPrefix(body[i+len(needle):], value)
	}

	return false
}
