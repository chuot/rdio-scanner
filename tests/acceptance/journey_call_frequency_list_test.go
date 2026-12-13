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

package acceptance

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

// A call upload that names both a frequency list and a single frequency keeps the list's
// measurements. A server forwarding a call writes the list first and the single frequency last,
// and the single frequency used to replace the whole list, so a forwarded call arrived with every
// error count, spike count, and position the recording measured on each channel lost. This
// journey posts that upload through one real server and reads back what the server filed and what
// it answers on its call-history surface.

const frequencyListKey = "the-credential-a-forwarded-call-arrives-with"

// The channel measurements of a forwarded call survive the single frequency written beside them:
// the filed call keeps every entry of the list with its error counts, spike counts, and positions,
// and the call-history answer says the same.
func TestAForwardedCallKeepsEveryChannelMeasurementWhenASingleFrequencyIsWrittenBesideTheList(t *testing.T) {
	srv := journeyServerIn(t, t.TempDir())

	seedUploadTarget(t, srv.db, 0, frequencyListKey)

	if err := srv.server.Start(context.Background()); err != nil {
		t.Fatalf("start: %v", err)
	}

	// The upload a 6.6.3 server forwards: a three-entry frequencies list whose entries carry the
	// keys the forwarder writes — errorCount, freq, len, pos, and spikeCount — then the single
	// frequency, written last, which used to replace the whole list. len has no field in the
	// stored measurement and reads as nothing.
	posted := srv.uploadRecording(t, uploadedRecording{
		key:       frequencyListKey,
		systemRef: 10001,
		talkgroup: 1514000,
		filename:  "forwarded-call.wav",
		audio:     recording(2048),
		at:        time.Now().Add(-time.Minute),
		frequencies: `[
			{"errorCount":2,"freq":770756250,"len":12,"pos":0.5,"spikeCount":1},
			{"errorCount":0,"freq":770856250,"len":9,"pos":2.5,"spikeCount":0},
			{"errorCount":5,"freq":770956250,"len":3,"pos":4.5,"spikeCount":2}
		]`,
		frequency: "770700000",
	})

	if posted.Code != http.StatusOK {
		t.Fatalf("the upload was answered %d: %s", posted.Code, posted.Body.String())
	}

	// The server filed every entry of the list, with every measurement the list named: the single
	// frequency replaced nothing.
	if got, want := measuredChannels(t, srv.db), "770756250@0.5=0,2,1,770856250@2.5=0,0,0,770956250@4.5=0,5,2"; got != want {
		t.Errorf("the server stored %q, want every channel the list named with its measurements", got)
	}

	// The call-history answer says the same: every channel with its error counts and spike counts,
	// the measurements the single frequency used to erase. The call is the one this upload filed.
	call := srv.get(historyCallPath(1))

	if call.Code != http.StatusOK {
		t.Fatalf("the call was answered %d, want the call the upload filed: %s", call.Code, call.Body.String())
	}

	var answered map[string]any

	if err := json.Unmarshal(call.Body.Bytes(), &answered); err != nil {
		t.Fatalf("reading the call answer: %v", err)
	}

	compareCanonical(t, "the channels the call answer names",
		json.RawMessage(`[
			{"errorCount":2,"freq":770756250,"pos":0.5,"spikeCount":1},
			{"errorCount":0,"freq":770856250,"pos":2.5,"spikeCount":0},
			{"errorCount":5,"freq":770956250,"pos":4.5,"spikeCount":2}
		]`),
		answered["frequencies"],
	)
}
