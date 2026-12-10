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

package parsers

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"strconv"
	"strings"
	"testing"
	"time"

	"rdio-scanner/internal/domain"
)

// The call-upload endpoints declare the reading they need themselves,
// because they may not import this package, and the shape is asserted
// here so a parser change is caught by this suite, not by a build of
// the composition root.
var _ interface {
	ApplyMultipart(part *multipart.Part, data []byte, call domain.Call) (domain.Call, string)
	ApplyTrunkRecorderSidecar(call *domain.Call, sidecar []byte) error
} = (*Parsers)(nil)

// uploadField builds one field of a call upload and hands back the part and its contents,
// which is the pair the upload endpoint hands the parser for each field it reads.
func uploadField(t *testing.T, name, value string) (*multipart.Part, []byte) {
	t.Helper()

	return uploadFileField(t, name, "", value)
}

// uploadFileField builds one field of a call upload, with a filename when the field is the
// recording itself.
func uploadFileField(t *testing.T, name, filename, value string) (*multipart.Part, []byte) {
	t.Helper()

	body := bytes.Buffer{}
	writer := multipart.NewWriter(&body)

	var (
		part io.Writer
		err  error
	)

	if len(filename) > 0 {
		part, err = writer.CreateFormFile(name, filename)
	} else {
		part, err = writer.CreateFormField(name)
	}

	if err != nil {
		t.Fatalf("CreateFormField(%s): %v", name, err)
	}

	if _, err := part.Write([]byte(value)); err != nil {
		t.Fatalf("writing the %s field: %v", name, err)
	}

	if err := writer.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	reader := multipart.NewReader(&body, writer.Boundary())

	field, err := reader.NextPart()
	if err != nil {
		t.Fatalf("NextPart: %v", err)
	}

	data, err := io.ReadAll(field)
	if err != nil {
		t.Fatalf("reading the %s field: %v", name, err)
	}

	return field, data
}

// applyUploadFields reads a list of fields into one call, in the order an upload carries them.
func applyUploadFields(t *testing.T, call domain.Call, fields ...[2]string) domain.Call {
	t.Helper()

	for _, field := range fields {
		part, data := uploadField(t, field[0], field[1])

		call, _ = ApplyMultipart(part, data, call)
	}

	return call
}

// TestApplyMultipartUnitsPairEachSourceWithItsLabel: the units heard
// during a call are the call's own history, and the labels pair with
// the references they describe.
func TestApplyMultipartUnitsPairEachSourceWithItsLabel(t *testing.T) {
	call := applyUploadFields(t, domain.NewCall(),
		[2]string{"units", `[{"id":710618,"label":"Gastonia PD Dispatch","offset":0.03}]`},
	)

	if len(call.Units) != 1 || call.Units[0].UnitRef != 710618 || call.Units[0].Offset != 0.03 {
		t.Fatalf("the call units are %#v, want one unit at reference 710618, 0.03 in", call.Units)
	}

	if len(call.Meta.UnitRefs) != 1 || call.Meta.UnitRefs[0] != 710618 {
		t.Errorf("the unit references are %#v, want it paired with the label", call.Meta.UnitRefs)
	}

	if len(call.Meta.UnitLabels) != 1 || call.Meta.UnitLabels[0] != "Gastonia PD Dispatch" {
		t.Errorf("the unit labels are %#v, want the label the upload named", call.Meta.UnitLabels)
	}
}

// TestApplyMultipartUnlabeledUnitDoesNotInventMetadata is the other half of the pairing: a
// radio the upload names without naming it is recorded, and nothing is invented for it.
func TestApplyMultipartUnlabeledUnitDoesNotInventMetadata(t *testing.T) {
	call := applyUploadFields(t, domain.NewCall(),
		[2]string{"units", `[{"id":710618,"offset":0.03}]`},
	)

	if len(call.Units) != 1 || call.Units[0].UnitRef != 710618 || call.Units[0].Offset != 0.03 {
		t.Fatalf("the call units are %#v, want the unit the upload named", call.Units)
	}

	if len(call.Meta.UnitRefs) != 0 || len(call.Meta.UnitLabels) != 0 {
		t.Errorf("an unlabeled unit produced metadata: references %#v labels %#v, want none",
			call.Meta.UnitRefs, call.Meta.UnitLabels)
	}
}

// TestApplyMultipartUnitsPairEachLabelOnce: a label is claimed once for
// one radio, not once per chunk an application reports it in.
func TestApplyMultipartUnitsPairEachLabelOnce(t *testing.T) {
	call := applyUploadFields(t, domain.NewCall(),
		[2]string{"units", `[
			{"id":100,"label":"Engine 1","offset":0.01},
			{"id":200,"label":"Engine 2","offset":0.02},
			{"id":100,"label":"Engine 1 duplicate","offset":0.03}
		]`},
	)

	if len(call.Units) != 3 {
		t.Fatalf("the call units are %#v, want all three times the radio spoke", call.Units)
	}

	wantRefs := []uint{100, 200}
	if len(call.Meta.UnitRefs) != len(wantRefs) {
		t.Fatalf("the unit references are %#v, want %#v", call.Meta.UnitRefs, wantRefs)
	}

	for i, ref := range wantRefs {
		if call.Meta.UnitRefs[i] != ref {
			t.Errorf("the unit references are %#v, want %#v", call.Meta.UnitRefs, wantRefs)
		}
	}

	wantLabels := []string{"Engine 1", "Engine 2"}
	if len(call.Meta.UnitLabels) != len(wantLabels) {
		t.Fatalf("the unit labels are %#v, want %#v", call.Meta.UnitLabels, wantLabels)
	}

	for i, label := range wantLabels {
		if call.Meta.UnitLabels[i] != label {
			t.Errorf("the unit labels are %#v, want %#v", call.Meta.UnitLabels, wantLabels)
		}
	}
}

// TestApplyMultipartUnitsMixLabeledAndUnlabeled keeps the pairing lined up when only some of
// the times a radio spoke came with a name.
func TestApplyMultipartUnitsMixLabeledAndUnlabeled(t *testing.T) {
	call := applyUploadFields(t, domain.NewCall(),
		[2]string{"units", `[
			{"id":100,"label":"Engine 1","offset":0.01},
			{"id":200,"offset":0.02},
			{"id":300,"label":"Engine 3","offset":0.03}
		]`},
	)

	if len(call.Units) != 3 {
		t.Fatalf("the call units are %#v, want all three times a radio spoke", call.Units)
	}

	if len(call.Meta.UnitRefs) != 2 || call.Meta.UnitRefs[0] != 100 || call.Meta.UnitRefs[1] != 300 {
		t.Errorf("the unit references are %#v, want 100 and 300", call.Meta.UnitRefs)
	}

	if len(call.Meta.UnitLabels) != 2 || call.Meta.UnitLabels[0] != "Engine 1" || call.Meta.UnitLabels[1] != "Engine 3" {
		t.Errorf("the unit labels are %#v, want Engine 1 and Engine 3", call.Meta.UnitLabels)
	}
}

// TestApplyMultipartMalformedUnitLabelsDoNotBreakHistory: the pairing
// is a pairing, not a position - a label that is not a label costs the
// call its name for that radio and nothing else.
func TestApplyMultipartMalformedUnitLabelsDoNotBreakHistory(t *testing.T) {
	call := applyUploadFields(t, domain.NewCall(),
		[2]string{"units", `[
			{"id":100,"label":123,"offset":0.01},
			{"id":200,"label":"","offset":0.02},
			{"id":300,"label":null,"offset":0.03},
			{"id":400,"label":"Valid","offset":0.04}
		]`},
	)

	if len(call.Units) != 4 {
		t.Fatalf("the call units are %#v, want all four times a radio spoke", call.Units)
	}

	if len(call.Meta.UnitRefs) != 1 || call.Meta.UnitRefs[0] != 400 {
		t.Errorf("the unit references are %#v, want only 400", call.Meta.UnitRefs)
	}

	if len(call.Meta.UnitLabels) != 1 || call.Meta.UnitLabels[0] != "Valid" {
		t.Errorf("the unit labels are %#v, want only Valid", call.Meta.UnitLabels)
	}
}

// TestApplyMultipartUnitEntryNamingNoReferenceStoresNoUnit: a list entry that names no radio
// carries no radio. Every entry here is one a real uploader writes or the upload endpoint
// documents, and each stands for a call whose history gains a radio numbered 0 today.
func TestApplyMultipartUnitEntryNamingNoReferenceStoresNoUnit(t *testing.T) {
	entries := []string{
		`{"pos":1.5}`,
		`{}`,
		`{"Id":8,"CallId":42,"Offset":0.5,"UnitRef":6789}`,
	}

	for _, field := range []string{"units", "sources"} {
		for _, entry := range entries {
			call := applyUploadFields(t, domain.NewCall(),
				[2]string{field, "[" + entry + "]"},
			)

			if len(call.Units) != 0 {
				t.Errorf("posted as %s, the entry %s files %d units %#v, want no unit at all",
					field, entry, len(call.Units), call.Units)
			}

			if len(call.Meta.UnitRefs) != 0 || len(call.Meta.UnitLabels) != 0 {
				t.Errorf("posted as %s, the entry %s claims references %#v labels %#v, want nothing claimed",
					field, entry, call.Meta.UnitRefs, call.Meta.UnitLabels)
			}
		}
	}
}

// TestApplyMultipartEveryUnitEntrySpellingAnswersTheSameUnit: the product has published one
// shape and earlier releases wrote another, and the same radio heard at the same instant must
// file the same unit whichever name an uploader wrote it under.
func TestApplyMultipartEveryUnitEntrySpellingAnswersTheSameUnit(t *testing.T) {
	entries := []struct {
		entry  string
		offset float32
		label  string
	}{
		{`{"id":6789,"label":"Mobile 8","offset":0.5}`, 0.5, "Mobile 8"},
		{`{"unitRef":6789,"label":"Mobile 8","offset":0.5}`, 0.5, "Mobile 8"},
		{`{"unit":6789,"name":"Mobile 8","pos":0.5}`, 0.5, "Mobile 8"},
		{`{"src":6789,"tag":"Mobile 8","pos":0.5}`, 0.5, "Mobile 8"},
		{`{"src":6789,"name":"Mobile 8","pos":0.5}`, 0.5, "Mobile 8"},
		{`6789`, 0, ""},
	}

	for _, field := range []string{"units", "sources"} {
		for _, test := range entries {
			call := applyUploadFields(t, domain.NewCall(),
				[2]string{field, "[" + test.entry + "]"},
			)

			if len(call.Units) != 1 {
				t.Fatalf("posted as %s, the entry %s files %d units %#v, want one unit",
					field, test.entry, len(call.Units), call.Units)
			}

			unit := call.Units[0]

			if unit.UnitRef != 6789 {
				t.Errorf("posted as %s, the entry %s files reference %d, want 6789",
					field, test.entry, unit.UnitRef)
			}

			if unit.Offset != test.offset {
				t.Errorf("posted as %s, the entry %s files position %v, want %v",
					field, test.entry, unit.Offset, test.offset)
			}

			if test.label == "" {
				if len(call.Meta.UnitRefs) != 0 || len(call.Meta.UnitLabels) != 0 {
					t.Errorf("posted as %s, the entry %s claims %#v %#v, want no name for a bare reference",
						field, test.entry, call.Meta.UnitRefs, call.Meta.UnitLabels)
				}

				continue
			}

			if len(call.Meta.UnitRefs) != 1 || call.Meta.UnitRefs[0] != 6789 {
				t.Errorf("posted as %s, the entry %s claims the references %#v, want 6789",
					field, test.entry, call.Meta.UnitRefs)
			}

			if len(call.Meta.UnitLabels) != 1 || call.Meta.UnitLabels[0] != test.label {
				t.Errorf("posted as %s, the entry %s claims the labels %#v, want %q",
					field, test.entry, call.Meta.UnitLabels, test.label)
			}
		}
	}
}

// TestApplyMultipartLegacySourceAndSourcesRemainCompatible: the pre-v7
// source and sources fields are still read, and record their units the
// way the current fields do.
func TestApplyMultipartLegacySourceAndSourcesRemainCompatible(t *testing.T) {
	call := applyUploadFields(t, domain.NewCall(),
		[2]string{"source", "42"},
		[2]string{"sources", `[
			{"src":42,"pos":0.01},
			{"src":43,"pos":0.02,"tag":"Legacy Unit"}
		]`},
	)

	if len(call.Units) != 3 {
		t.Fatalf("the call units are %#v, want the unit from source and the two from sources", call.Units)
	}

	if call.Units[0].UnitRef != 42 || call.Units[1].UnitRef != 42 || call.Units[2].UnitRef != 43 {
		t.Errorf("the call units are %#v, want references 42, 42, 43", call.Units)
	}

	if len(call.Meta.UnitRefs) != 1 || call.Meta.UnitRefs[0] != 43 {
		t.Errorf("the unit references are %#v, want only 43", call.Meta.UnitRefs)
	}

	if len(call.Meta.UnitLabels) != 1 || call.Meta.UnitLabels[0] != "Legacy Unit" {
		t.Errorf("the unit labels are %#v, want only Legacy Unit", call.Meta.UnitLabels)
	}
}

// TestApplyMultipartChannelTypeKeepsTheTwoNamesItAccepts pins the field that says what kind
// of channel the call was on, and that anything else is not a channel type.
func TestApplyMultipartChannelTypeKeepsTheTwoNamesItAccepts(t *testing.T) {
	call := applyUploadFields(t, domain.NewCall(),
		[2]string{"channelType", " conventional "},
		[2]string{"talkgroupLabel", "GASTON-FIRE"},
	)

	if call.Meta.ChannelType != "conventional" {
		t.Errorf("the channel type is %q, want conventional, trimmed and lowercased", call.Meta.ChannelType)
	}

	if call.Meta.TalkgroupLabel != "GASTON-FIRE" {
		t.Errorf("the talkgroup label is %q, want GASTON-FIRE", call.Meta.TalkgroupLabel)
	}

	other := applyUploadFields(t, domain.NewCall(), [2]string{"channelType", "frequency-ish"})

	if other.Meta.ChannelType != "" {
		t.Errorf("the channel type is %q, want a name the server does not know to be read as nothing", other.Meta.ChannelType)
	}
}

// TestApplyMultipartAudioPartCarriesTheRecordingAndItsFilename is the field every upload
// sends: the recording, under the filename the uploading application gave it.
func TestApplyMultipartAudioPartCarriesTheRecordingAndItsFilename(t *testing.T) {
	part, data := uploadFileField(t, "audio", "TG1514000-20261006120000.wav", "a recording")

	call, _ := ApplyMultipart(part, data, domain.NewCall())

	if call.AudioFilename != "TG1514000-20261006120000.wav" {
		t.Errorf("the audio filename is %q, want the name the upload gave the recording", call.AudioFilename)
	}

	if string(call.Audio) != "a recording" {
		t.Errorf("the audio is %q, want the recording byte for byte", call.Audio)
	}
}

// TestApplyMultipartAudioFilenameDerivesTheMediaTypeFromIt: a filename
// names the media type, and an upload naming both fields keeps what the
// last one said.
func TestApplyMultipartAudioFilenameDerivesTheMediaTypeFromIt(t *testing.T) {
	call := applyUploadFields(t, domain.NewCall(),
		[2]string{"audioName", "call.mp3"},
	)

	if call.AudioFilename != "call.mp3" {
		t.Errorf("the audio filename is %q, want the name the upload gave the recording", call.AudioFilename)
	}

	if call.AudioMime != "audio/mpeg" {
		t.Errorf("the audio media type is %q, want the one the filename's extension names", call.AudioMime)
	}

	call = applyUploadFields(t, call,
		[2]string{"audioType", "audio/ogg"},
	)

	if call.AudioMime != "audio/ogg" {
		t.Errorf("the audio media type is %q, want the one the later field named", call.AudioMime)
	}
}

// TestApplyMultipartAudioLengthReadsTheUploadersOwnCount: a recorder
// that says its recording is N seconds gets that length onto the call,
// at the millisecond the count names.
func TestApplyMultipartAudioLengthReadsTheUploadersOwnCount(t *testing.T) {
	call := applyUploadFields(t, domain.NewCall(), [2]string{"audioLength", "2.5"})

	if call.AudioLength != 2500*time.Millisecond {
		t.Errorf("the audio length is %v, want the 2.5 seconds the upload counted", call.AudioLength)
	}

	call = applyUploadFields(t, domain.NewCall(), [2]string{"audioLength", "3.010667"})

	if call.AudioLength != 3011*time.Millisecond {
		t.Errorf("the audio length is %v, want the count rounded to the millisecond it names", call.AudioLength)
	}

	call = applyUploadFields(t, domain.NewCall(), [2]string{"audioLength", "7"})

	if call.AudioLength != 7*time.Second {
		t.Errorf("the audio length is %v, want 7 seconds", call.AudioLength)
	}
}

// A length the upload cannot state is no length at all: the server keeps the call and leaves
// the length unmeasured, and it never invents a negative one.
func TestApplyMultipartAudioLengthReadsNonsenseAsNoLength(t *testing.T) {
	for _, value := range []string{"", "not-a-number", "-2.5", "NaN", "Inf"} {
		call := applyUploadFields(t, domain.NewCall(), [2]string{"audioLength", value})

		if call.AudioLength != 0 {
			t.Errorf("audioLength %q lands as %v, want no length", value, call.AudioLength)
		}
	}
}

// TestApplyMultipartReadsTheInstantFromEveryNameTheEndpointAccepts pins the three fields that
// carry the moment the call happened, in the two vocabularies the endpoint has carried.
func TestApplyMultipartReadsTheInstantFromEveryNameTheEndpointAccepts(t *testing.T) {
	fromSeconds := applyUploadFields(t, domain.NewCall(), [2]string{"dateTime", "1791288000"})

	if !fromSeconds.Timestamp.Equal(time.Unix(1791288000, 0)) {
		t.Errorf("dateTime as a second count is %v, want that moment", fromSeconds.Timestamp)
	}

	fromText := applyUploadFields(t, domain.NewCall(), [2]string{"dateTime", "2026-10-06T12:00:00Z"})

	if !fromText.Timestamp.Equal(time.Date(2026, 10, 6, 12, 0, 0, 0, time.UTC)) {
		t.Errorf("dateTime as an instant is %v, want 2026-10-06T12:00:00Z", fromText.Timestamp)
	}

	fromMillis := applyUploadFields(t, domain.NewCall(), [2]string{"timestamp", "1791288000123"})

	if !fromMillis.Timestamp.Equal(time.UnixMilli(1791288000123)) {
		t.Errorf("timestamp is %v, want the millisecond the upload named", fromMillis.Timestamp)
	}

	unreadable := applyUploadFields(t, domain.NewCall(), [2]string{"dateTime", "not a moment"})

	if !unreadable.Timestamp.IsZero() {
		t.Errorf("dateTime is %v, want a value that is neither a second count nor an instant to leave the call undated", unreadable.Timestamp)
	}
}

// TestApplyMultipartFrequenciesReadEveryQualityMeasurementAndReplaceTheList pins the carrier
// list, and that a second frequency field replaces the first rather than adding to it.
func TestApplyMultipartFrequenciesReadEveryQualityMeasurementAndReplaceTheList(t *testing.T) {
	call := applyUploadFields(t, domain.NewCall(),
		[2]string{"frequency", "1514000"},
		[2]string{"frequencies", `[
			{"dbm":-95,"errorCount":1,"freq":1514000,"pos":1.5,"spikeCount":2},
			{"dbm":72,"freq":1514001},
			{"freq":0,"pos":-1}
		]`},
	)

	if len(call.Frequencies) != 3 {
		t.Fatalf("the call carries %d frequencies, want the three the list named and not the one the single field named", len(call.Frequencies))
	}

	first := call.Frequencies[0]

	// The signal level is the one measurement the parser refuses to store
	// as the upload named it: levels are negative in the unit the recording
	// tools report, and only a non-negative one is stored.
	if first.Dbm != 0 {
		t.Errorf("the first frequency's signal level is %d, want the negative level the upload named to be left at zero", first.Dbm)
	}

	if first.Errors != 1 || first.Frequency != 1514000 || first.Offset != 1.5 || first.Spikes != 2 {
		t.Errorf("the first frequency is %#v, want every other measurement the upload named", first)
	}

	if second := call.Frequencies[1]; second.Dbm != 72 || second.Frequency != 1514001 {
		t.Errorf("the second frequency is %#v, want a level that is not negative to be stored", second)
	}

	if third := call.Frequencies[2]; third.Frequency != 0 || third.Offset != 0 {
		t.Errorf("the third frequency is %#v, want a carrier of zero and a negative position to be read as nothing", third)
	}
}

// TestApplyMultipartFrequenciesThatAreNotAListLeaveTheCallAlone covers an upload whose JSON is
// broken or is an object: the field is read as nothing, and the rest of the upload still lands.
func TestApplyMultipartFrequenciesThatAreNotAListLeaveTheCallAlone(t *testing.T) {
	call := applyUploadFields(t, domain.NewCall(),
		[2]string{"frequency", "1514000"},
		[2]string{"frequencies", `{"freq":1514000}`},
		[2]string{"talkgroup", "1514000"},
	)

	if len(call.Frequencies) != 1 {
		t.Errorf("the call carries %d frequencies, want the one the single field named", len(call.Frequencies))
	}

	if call.Meta.TalkgroupRef != 1514000 {
		t.Errorf("the talkgroup reference is %d, want the field after the broken one to still land", call.Meta.TalkgroupRef)
	}
}

// TestApplyMultipartTheListKeepsEveryMeasurementWhenTheScalarArrivesAfterIt pins the
// 6.6.3 forwarder's own arrival order — the frequencies list, then the frequency scalar —
// and that the list's measurements survive it: the scalar stands only when no list names
// a carrier. The entries carry the keys the forwarder writes, errorCount, freq, len, pos,
// and spikeCount; len has no field in the stored measurement and reads as nothing.
func TestApplyMultipartTheListKeepsEveryMeasurementWhenTheScalarArrivesAfterIt(t *testing.T) {
	call := applyUploadFields(t, domain.NewCall(),
		[2]string{"frequencies", `[
			{"errorCount":2,"freq":770756250,"len":12,"pos":0.25,"spikeCount":1},
			{"errorCount":0,"freq":770856250,"len":9,"pos":1.5,"spikeCount":0},
			{"errorCount":5,"freq":770956250,"len":3,"pos":4.75,"spikeCount":2}
		]`},
		[2]string{"frequency", "770700000"},
	)

	if len(call.Frequencies) != 3 {
		t.Fatalf("the call carries %d frequencies, want the three the list named and not the one the single field named", len(call.Frequencies))
	}

	first := call.Frequencies[0]

	if first.Frequency != 770756250 || first.Errors != 2 || first.Spikes != 1 || first.Offset != 0.25 {
		t.Errorf("the first frequency is %#v, want every measurement the list named", first)
	}

	if second := call.Frequencies[1]; second.Frequency != 770856250 || second.Errors != 0 || second.Spikes != 0 || second.Offset != 1.5 {
		t.Errorf("the second frequency is %#v, want every measurement the list named", second)
	}

	if third := call.Frequencies[2]; third.Frequency != 770956250 || third.Errors != 5 || third.Spikes != 2 || third.Offset != 4.75 {
		t.Errorf("the third frequency is %#v, want every measurement the list named", third)
	}
}

// TestApplyMultipartAnEmptyListDoesNotEraseTheScalarThatPrecededIt pins the scalar-only
// shape's neighbours: a frequency scalar read as the call's single carrier, then an empty
// frequencies list that erases nothing.
func TestApplyMultipartAnEmptyListDoesNotEraseTheScalarThatPrecededIt(t *testing.T) {
	call := applyUploadFields(t, domain.NewCall(),
		[2]string{"frequency", "1514000"},
		[2]string{"frequencies", `[]`},
	)

	if len(call.Frequencies) != 1 || call.Frequencies[0].Frequency != 1514000 {
		t.Fatalf("the call carries %#v, want the single entry the scalar named to survive the empty list", call.Frequencies)
	}
}

// TestApplyMultipartAnEmptyListDoesNotEraseTheListThatPrecededIt pins the rule's other
// half: an empty frequencies list replaces nothing, so the entries a prior list named
// stand.
func TestApplyMultipartAnEmptyListDoesNotEraseTheListThatPrecededIt(t *testing.T) {
	call := applyUploadFields(t, domain.NewCall(),
		[2]string{"frequencies", `[{"freq":1514000},{"freq":1514001}]`},
		[2]string{"frequencies", `[]`},
	)

	if len(call.Frequencies) != 2 || call.Frequencies[0].Frequency != 1514000 || call.Frequencies[1].Frequency != 1514001 {
		t.Fatalf("the call carries %#v, want the two entries the first list named to survive the empty second list", call.Frequencies)
	}
}

// TestApplyMultipartTheScalarAfterTheEmptyListIsTheSingleCarrier pins the shape a 6.6.3
// forwarder sends for a scalar-only call: an empty frequencies list, then the frequency
// scalar. The empty list names no carrier, so the scalar's single entry stands — this is
// the scalar-only reading the fix must not change.
func TestApplyMultipartTheScalarAfterTheEmptyListIsTheSingleCarrier(t *testing.T) {
	call := applyUploadFields(t, domain.NewCall(),
		[2]string{"frequencies", `[]`},
		[2]string{"frequency", "1514000"},
	)

	if len(call.Frequencies) != 1 || call.Frequencies[0].Frequency != 1514000 {
		t.Fatalf("the call carries %#v, want the single entry the scalar named", call.Frequencies)
	}
}

// TestApplyMultipartTwoFrequencyScalarsTheFirstWins pins the consequence the coexistence
// rule records: the scalar case assigns only while the call carries no frequencies, so
// the first scalar stands and a second one replaces nothing.
func TestApplyMultipartTwoFrequencyScalarsTheFirstWins(t *testing.T) {
	call := applyUploadFields(t, domain.NewCall(),
		[2]string{"frequency", "1514000"},
		[2]string{"frequency", "1515000"},
	)

	if len(call.Frequencies) != 1 || call.Frequencies[0].Frequency != 1514000 {
		t.Fatalf("the call carries %#v, want the first scalar's entry to stand", call.Frequencies)
	}
}

// TestApplyMultipartTalkgroupFieldsIgnoreTheDashRecordingToolsWrite pins the value every
// recording tool writes when it has nothing to say, and that it is not a name.
func TestApplyMultipartTalkgroupFieldsIgnoreTheDashRecordingToolsWrite(t *testing.T) {
	call := applyUploadFields(t, domain.NewCall(),
		[2]string{"talkgroupGroup", "-"},
		[2]string{"talkgroupLabel", "-"},
		[2]string{"talkgroupName", "-"},
		[2]string{"talkgroupTag", "-"},
	)

	if len(call.Meta.TalkgroupGroup) != 0 {
		t.Errorf("the talkgroup groups are %#v, want a dash to name no group", call.Meta.TalkgroupGroup)
	}

	if call.Meta.TalkgroupLabel != "" || call.Meta.TalkgroupName != "" || call.Meta.TalkgroupTag != "" {
		t.Errorf("the talkgroup names are %q %q %q, want a dash to name none of them",
			call.Meta.TalkgroupLabel, call.Meta.TalkgroupName, call.Meta.TalkgroupTag)
	}

	named := applyUploadFields(t, domain.NewCall(),
		[2]string{"talkgroupGroups", "Ground,Air"},
	)

	if len(named.Meta.TalkgroupGroup) != 2 || named.Meta.TalkgroupGroup[0] != "Ground" || named.Meta.TalkgroupGroup[1] != "Air" {
		t.Errorf("the talkgroup groups are %#v, want the comma-separated list split", named.Meta.TalkgroupGroup)
	}
}

// TestApplyMultipartPatchesAcceptBothNames is the field that says which talkgroups the call
// was patched to, under the name v7 writes and the name the older applications send.
func TestApplyMultipartPatchesAcceptBothNames(t *testing.T) {
	call := applyUploadFields(t, domain.NewCall(),
		[2]string{"patched_talkgroups", "[1514001,0]"},
		[2]string{"patches", "[1514002]"},
	)

	if len(call.PatchTalkgroupRefs) != 2 || call.PatchTalkgroupRefs[0] != 1514001 || call.PatchTalkgroupRefs[1] != 1514002 {
		t.Errorf("the patched talkgroups are %#v, want both names read and a zero reference left out", call.PatchTalkgroupRefs)
	}
}

// TestApplyMultipartSiteNamesTheSiteTheUploadHeardAt pins the one site the call carries: the
// reference the upload names, which is stored with the call and shown to clients.
func TestApplyMultipartSiteNamesTheSiteTheUploadHeardAt(t *testing.T) {
	call := applyUploadFields(t, domain.NewCall(), [2]string{"site", "7"})

	if call.SiteRef != 7 {
		t.Errorf("the site reference is %d, want the one the upload named", call.SiteRef)
	}

	unknown := applyUploadFields(t, domain.NewCall(), [2]string{"site", "somewhere"})

	if unknown.SiteRef != 0 {
		t.Errorf("the site reference is %d, want a value that is not a reference to name no site", unknown.SiteRef)
	}
}

// TestApplyMultipartUnknownFieldIsReadAsNothing: an upload naming a
// field the server has never heard of is not refused, and its known
// fields still land - what lets the endpoint grow.
func TestApplyMultipartUnknownFieldIsReadAsNothing(t *testing.T) {
	call := applyUploadFields(t, domain.NewCall(),
		[2]string{"talkgroupLabel", "Dispatch 1"},
		[2]string{"someFutureField", "whatever"},
		[2]string{"talkgroup", "1514000"},
	)

	if call.Meta.TalkgroupLabel != "Dispatch 1" || call.Meta.TalkgroupRef != 1514000 {
		t.Errorf("the call names talkgroup %d %q, want the fields around the unknown one to land",
			call.Meta.TalkgroupRef, call.Meta.TalkgroupLabel)
	}
}

// Field arrival order decides which of two fields naming the same thing
// wins: each writes over what an earlier one wrote. The legacy trunk-
// recorder endpoint applied them in Go map order, a preserved quirk
// and not reproduced: both endpoints now apply fields as they arrive.
func TestApplyMultipartAppliesFieldsInTheOrderTheyArrived(t *testing.T) {
	call := domain.NewCall()

	part, data := uploadFileField(t, "audio", "first.wav", "a recording")
	call, _ = ApplyMultipart(part, data, call)

	part, data = uploadField(t, "audioFilename", "second.wav")
	call, _ = ApplyMultipart(part, data, call)

	if call.AudioFilename != "second.wav" {
		t.Errorf("the recording is named %q, want the name that arrived last", call.AudioFilename)
	}

	reversed := domain.NewCall()

	part, data = uploadField(t, "audioFilename", "second.wav")
	reversed, _ = ApplyMultipart(part, data, reversed)

	part, data = uploadFileField(t, "audio", "first.wav", "a recording")
	reversed, _ = ApplyMultipart(part, data, reversed)

	if reversed.AudioFilename != "first.wav" {
		t.Errorf("the recording is named %q, want the name that arrived last", reversed.AudioFilename)
	}
}

// The dash some recording tools write in place of a name is a value for
// a system and not for a talkgroup: the legacy asymmetry is preserved -
// a system label of "-" is looked up as a system actually named "-", a
// talkgroup label of "-" reads as no label at all.
func TestApplyMultipartSystemLabelTakesTheDashRecordingToolsWrite(t *testing.T) {
	call := applyUploadFields(t, domain.NewCall(),
		[2]string{"systemLabel", "-"},
		[2]string{"talkgroupLabel", "-"},
	)

	if call.Meta.SystemLabel != "-" {
		t.Errorf("the call names system label %q, want the dash the upload carried: the legacy server reads a "+
			"system label with no guard on it at all", call.Meta.SystemLabel)
	}

	if len(call.Meta.TalkgroupLabel) != 0 {
		t.Errorf("the call names talkgroup label %q, want nothing: the talkgroup fields ignore the dash",
			call.Meta.TalkgroupLabel)
	}
}

// A timestamp of zero is the one moment this guard refuses: a submission
// naming no moment at all is recorded at the year 1, the legacy quirk
// preserved, and an upload explicitly naming the epoch is what it catches.
func TestApplyMultipartTimestampOfZeroIsTheMomentTheServerRefuses(t *testing.T) {
	const recording = "a recording long enough to be a recording, and then some more of it"

	stamped := applyUploadFields(t, domain.NewCall(),
		[2]string{"audio", recording},
		[2]string{"system", "10001"},
		[2]string{"talkgroup", "1514000"},
		[2]string{"timestamp", "0"},
	)

	if err := stamped.IsValid(); err == nil || err.Error() != "no timestamp" {
		t.Errorf("a call stamped at the epoch reports %v, want the refusal the guard was written for", err)
	}

	unstamped := applyUploadFields(t, domain.NewCall(),
		[2]string{"audio", recording},
		[2]string{"system", "10001"},
		[2]string{"talkgroup", "1514000"},
	)

	if err := unstamped.IsValid(); err != nil {
		t.Errorf("a call naming no moment reports %v, want it accepted: the preserved quirk stands", err)
	}

	if unstamped.Timestamp.Year() != 1 {
		t.Errorf("a call naming no moment is dated to the year %d, want the year 1 the guard was written to "+
			"catch and does not", unstamped.Timestamp.Year())
	}
}

// oversizedList posts one list field with more entries than the server will read, the way a
// hostile upload does.
func oversizedList(t *testing.T, entries int) []any {
	t.Helper()

	list := make([]any, entries)
	for i := range list {
		list[i] = map[string]any{"freq": float64(1514000 + i), "src": float64(i + 1), "dbm": float64(-100)}
	}

	return list
}

func postListField(t *testing.T, name string, list []any) (domain.Call, string) {
	t.Helper()

	raw, err := json.Marshal(list)
	if err != nil {
		t.Fatalf("marshaling the %s list: %v", name, err)
	}

	part, data := uploadField(t, name, string(raw))

	return ApplyMultipart(part, data, domain.NewCall())
}

// TestApplyMultipartTruncatesOversizedFrequencyList: the list fields are
// read into server memory and stored with the call, so a five-thousand-
// entry list is not a recording; the decode keeps the first
// maxListEntries entries and warns that it truncated.
func TestApplyMultipartTruncatesOversizedFrequencyList(t *testing.T) {
	call, warning := postListField(t, "frequencies", oversizedList(t, 5000))

	if len(call.Frequencies) != maxListEntries {
		t.Errorf("frequencies = %d entries, want truncation at %d", len(call.Frequencies), maxListEntries)
	}

	if !strings.Contains(warning, "frequencies") || !strings.Contains(warning, "truncated") {
		t.Errorf("warning = %q, want it to name the field that was truncated", warning)
	}
}

func TestApplyMultipartTruncatesOversizedUnitsList(t *testing.T) {
	call, warning := postListField(t, "sources", oversizedList(t, 5000))

	if len(call.Units) != maxListEntries {
		t.Errorf("units = %d entries, want truncation at %d", len(call.Units), maxListEntries)
	}

	if !strings.Contains(warning, "sources") {
		t.Errorf("warning = %q, want it to name the field that was truncated", warning)
	}
}

func TestApplyMultipartTruncatesOversizedPatchList(t *testing.T) {
	refs := make([]any, 5000)
	for i := range refs {
		refs[i] = float64(1514000 + i)
	}

	call, warning := postListField(t, "patches", refs)

	if len(call.PatchTalkgroupRefs) != maxListEntries {
		t.Errorf("patches = %d entries, want truncation at %d", len(call.PatchTalkgroupRefs), maxListEntries)
	}

	if !strings.Contains(warning, "patches") {
		t.Errorf("warning = %q, want it to name the field that was truncated", warning)
	}
}

// The cap must not cost the server its endpoint: a list under it is read whole and says nothing
// about truncation.
func TestApplyMultipartReadsAListUnderTheCapWholeAndQuiet(t *testing.T) {
	call, warning := postListField(t, "frequencies", oversizedList(t, 10))

	if len(call.Frequencies) != 10 {
		t.Errorf("frequencies = %d entries, want all 10 read", len(call.Frequencies))
	}

	if warning != "" {
		t.Errorf("warning = %q, want nothing said about a list under the cap", warning)
	}
}

// TestTheReaderTakesAPostedTestFieldAsTheUploadersClaimThatASubmissionIsACheck pins the part an
// uploader posts to say its submission only asks whether this server will take a recording. The
// part is claimed on the call and carries nothing else: the number one and the word true are the two
// values that claim it, every other value claims nothing and is read as nothing - the way a name the
// reader has no case for is read today - and a submission that posts no such part claims nothing
// however short it is. The announcement is the part's name and not its contents, so a JSON body that
// names a test inside itself claims nothing here: the sidecar trunk-recorder posts beside a recording
// is read by the reader that reads that JSON, and that reading is unchanged.
func TestTheReaderTakesAPostedTestFieldAsTheUploadersClaimThatASubmissionIsACheck(t *testing.T) {
	cases := []struct {
		name   string
		fields [][2]string
		want   bool
	}{
		{
			name:   "a test part carrying the number one",
			fields: [][2]string{{"test", "1"}},
			want:   true,
		},
		{
			name:   "a test part carrying the word true",
			fields: [][2]string{{"test", "true"}},
			want:   true,
		},
		{
			name:   "a test part carrying the number zero",
			fields: [][2]string{{"test", "0"}},
			want:   false,
		},
		{
			name:   "a test part carrying the word false",
			fields: [][2]string{{"test", "false"}},
			want:   false,
		},
		{
			name:   "a test part carrying a word that is neither a number nor a bool",
			fields: [][2]string{{"test", "yes"}},
			want:   false,
		},
		{
			name:   "a test part carrying no value at all",
			fields: [][2]string{{"test", ""}},
			want:   false,
		},
		{
			name:   "a submission that posts no test part beside its system",
			fields: [][2]string{{"system", "10001"}},
			want:   false,
		},
	}

	for _, testCase := range cases {
		call := applyUploadFields(t, domain.NewCall(), testCase.fields...)

		if call.Meta.ConnectionCheck != testCase.want {
			t.Errorf("the connection check claim for %s = %t, want %t: the part named test is the uploader's "+
				"own word that its submission is a check, and a value the server has no word for claims nothing",
				testCase.name, call.Meta.ConnectionCheck, testCase.want)
		}
	}

	// The body a broadcaster's connection check posts, part for part: its credential, a system number,
	// and the announcement, and no recording. The credential is not a field this reader reads - the
	// endpoint reads it - and it is posted here so the rows below are the bodies a real client posts.
	const postedMoment = 1794907800 // 2026-11-17 09:30:00 UTC

	check := applyUploadFields(t, domain.NewCall(),
		[2]string{"key", "check-apikey-open"},
		[2]string{"system", "10001"},
		[2]string{"dateTime", strconv.Itoa(postedMoment)},
		[2]string{"test", "1"},
	)

	if !check.Meta.ConnectionCheck {
		t.Errorf("the connection check claim for the posted check = %t, want it claimed: the announcement is read "+
			"whatever the submission names beside it", check.Meta.ConnectionCheck)
	}

	if check.Meta.SystemRef != 10001 {
		t.Errorf("the posted check names system %d, want 10001: the announcement does not stop the system part "+
			"from landing", check.Meta.SystemRef)
	}

	if !check.Timestamp.Equal(time.Unix(postedMoment, 0)) {
		t.Errorf("the posted check is stamped %v, want %v: the announcement does not stop the moment part from "+
			"landing", check.Timestamp, time.Unix(postedMoment, 0))
	}

	if len(check.Audio) != 0 {
		t.Errorf("the posted check carries %d bytes of audio, want none: a body posting no recording part is not "+
			"given one", len(check.Audio))
	}

	named := applyUploadFields(t, domain.NewCall(),
		[2]string{"key", "check-apikey-open"},
		[2]string{"system", "10001"},
		[2]string{"dateTime", strconv.Itoa(postedMoment)},
		[2]string{"talkgroup", "999999"},
		[2]string{"talkgroupLabel", "Unknown Dispatch"},
		[2]string{"test", "1"},
	)

	if !named.Meta.ConnectionCheck {
		t.Errorf("the connection check claim for a posted check that names a talkgroup it has no recording for = "+
			"%t, want it claimed", named.Meta.ConnectionCheck)
	}

	if named.Meta.TalkgroupRef != 999999 || named.Meta.TalkgroupLabel != "Unknown Dispatch" {
		t.Errorf("it names talkgroup %d %q, want 999999 \"Unknown Dispatch\": the announcement does not stop the "+
			"talkgroup parts from landing", named.Meta.TalkgroupRef, named.Meta.TalkgroupLabel)
	}

	sidecar := applyUploadFields(t, domain.NewCall(),
		[2]string{"meta", `{"talkgroup":1514000,"test":true}`},
	)

	if sidecar.Meta.ConnectionCheck {
		t.Errorf("a meta part whose JSON names a test is read as the announcement that a submission is a check, " +
			"want it read as nothing: the announcement is a part named test, and the sidecar trunk-recorder posts " +
			"is read by the reader that reads its JSON, not here")
	}

	if sidecar.Meta.TalkgroupRef != 0 {
		t.Errorf("a meta part claimed talkgroup %d through the multipart reader, want nothing read from its JSON "+
			"here: that body is read by the sidecar reader alone", sidecar.Meta.TalkgroupRef)
	}
}
