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

// The admin API key opens the call history surface: the raw key in Authorization
// reaches search, one call's metadata, and one recording, with the whole history
// in view — the administrator's unscoped view, the same view the session's caller
// gets. The server is made restricted first, as the key-tier journeys make it, so
// the key's unscoped view is told apart from the anonymous one, and an access code
// keeps the scoped view it was given while the key stands beside it.
func TestTheStoredAdminKeyOpensTheCallHistorySurfaceWithTheWholeHistory(t *testing.T) {
	srv := journeyServerIn(t, t.TempDir())

	seedUploadTarget(t, srv.db, 0, historyKey)
	seedSecondSystem(t, srv.db)

	if err := srv.server.Start(context.Background()); err != nil {
		t.Fatalf("start: %v", err)
	}

	for _, upload := range []uploadedRecording{
		{key: historyKey, systemRef: 10001, talkgroup: 1514000, filename: "granted.wav", audioName: "granted.wav", audio: recording(2048), at: time.Now().Add(-3 * time.Minute)},
		{key: historyKey, systemRef: 10002, talkgroup: 1515000, filename: "outside.wav", audioName: "outside.wav", audio: recording(1024), at: time.Now().Add(-2 * time.Minute)},
	} {
		if answered := srv.uploadRecording(t, upload); answered.Code != http.StatusOK {
			t.Fatalf("the upload for system %d was answered %d: %s", upload.systemRef, answered.Code, answered.Body.String())
		}
	}

	token := srv.loginAnswered(t)

	// an access list makes the server restricted, and names a scoped code for the
	// first system: the call on the second system is the one a scoped caller is
	// turned away from, and the key is the credential that is not.
	if saved := srv.put("/api/admin/config/access", token, `[
	  { "id": 0, "code": "`+historyScopedKey+`", "ident": "History scoped", "systems": [{ "id": 10001, "talkgroups": "*" }] }
	]`); saved.Code != http.StatusOK {
		t.Fatalf("saving the access list was answered %d: %s", saved.Code, saved.Body.String())
	}

	key := theAdminAPIKey(t, srv)

	// the key reaches the search with the whole history in view: both systems.
	searched := srv.authorizedRequest(t, http.MethodPost, "/api/calls/search", key, `{"limit":10}`)

	if searched.Code != http.StatusOK {
		t.Fatalf("POST /api/calls/search with the stored admin key = %d, want the page: %s",
			searched.Code, searched.Body.String())
	}

	var page struct {
		Count   uint `json:"count"`
		Results []struct {
			ID     uint64 `json:"id"`
			System uint   `json:"system"`
		} `json:"results"`
	}

	if err := json.Unmarshal(searched.Body.Bytes(), &page); err != nil {
		t.Fatalf("the search answer is not a page: %v", err)
	}

	if page.Count != 2 || len(page.Results) != 2 {
		t.Fatalf("the key found %d calls in %d rows, want the whole history the two uploads recorded: %s",
			page.Count, len(page.Results), searched.Body.String())
	}

	// the call on the system the scoped access does not name, found through the
	// key's own answer: the metadata and the recording of a call a scoped caller
	// is refused.
	other := uint64(0)

	for _, row := range page.Results {
		if row.System != 10001 {
			other = row.ID
		}
	}

	if other == 0 {
		t.Fatalf("the key's page carries no call outside the scoped system: %s", searched.Body.String())
	}

	metadata := srv.authorizedRequest(t, http.MethodGet, historyCallPath(other), key, "")

	if metadata.Code != http.StatusOK {
		t.Fatalf("GET %s with the stored admin key = %d, want the call: %s",
			historyCallPath(other), metadata.Code, metadata.Body.String())
	}

	clip := srv.authorizedRequest(t, http.MethodGet, historyAudioPath(other), key, "")

	if clip.Code != http.StatusOK || clip.Body.Len() == 0 {
		t.Fatalf("GET %s with the stored admin key = %d with %d bytes, want the recording: %s",
			historyAudioPath(other), clip.Code, clip.Body.Len(), clip.Body.String())
	}

	// the access code keeps its scoped view with the key standing beside it: its
	// caller sees its system and nothing else, and the call outside is refused the
	// way a call that is not there is.
	scoped := srv.codeRequest(http.MethodPost, "/api/calls/search", historyScopedKey, `{"limit":10}`)

	if scoped.Code != http.StatusOK {
		t.Fatalf("a scoped access code was answered %d, want the page: %s", scoped.Code, scoped.Body.String())
	}

	var scopedPage struct {
		Count   uint `json:"count"`
		Results []struct {
			ID     uint64 `json:"id"`
			System uint   `json:"system"`
		} `json:"results"`
	}

	if err := json.Unmarshal(scoped.Body.Bytes(), &scopedPage); err != nil {
		t.Fatalf("the scoped search answer is not a page: %v", err)
	}

	if scopedPage.Count != 1 || len(scopedPage.Results) != 1 || scopedPage.Results[0].System != 10001 {
		t.Fatalf("the scoped caller found %d calls in %d rows, want the one on the system its access "+
			"names: %s", scopedPage.Count, len(scopedPage.Results), scoped.Body.String())
	}

	refused := srv.codeRequest(http.MethodGet, historyCallPath(other), historyScopedKey, "")

	if refused.Code != http.StatusNotFound {
		t.Errorf("GET %s with the scoped access code = %d, want the refusal a call that is not there "+
			"gets: %s", historyCallPath(other), refused.Code, refused.Body.String())
	}

	refusedClip := srv.codeRequest(http.MethodGet, historyAudioPath(other), historyScopedKey, "")

	if refusedClip.Code != http.StatusNotFound {
		t.Errorf("GET %s with the scoped access code = %d, want the refusal a call that is not there "+
			"gets: %s", historyAudioPath(other), refusedClip.Code, refusedClip.Body.String())
	}

	// the session path is unchanged: the administrator's own credential reaches the
	// same whole history the key does.
	bySession := srv.authorizedRequest(t, http.MethodPost, "/api/calls/search", token, `{"limit":10}`)

	if bySession.Code != http.StatusOK {
		t.Fatalf("POST /api/calls/search with an administrator session = %d, want the page: %s",
			bySession.Code, bySession.Body.String())
	}

	var sessionPage struct {
		Count uint `json:"count"`
	}

	if err := json.Unmarshal(bySession.Body.Bytes(), &sessionPage); err != nil {
		t.Fatalf("the session's search answer is not a page: %v", err)
	}

	if sessionPage.Count != 2 {
		t.Errorf("the session's caller found %d calls, want the whole history: %s",
			sessionPage.Count, bySession.Body.String())
	}
}

// With the switch off the key is refused at the call history endpoints the way a
// credential-less caller is, and saving the switch on admits the same key again
// without a restart — the stored key unchanged by the flip.
func TestTheSwitchOffTakesTheKeyDownAtTheCallHistorySurfaceAndSavingItOnRestoresIt(t *testing.T) {
	srv := journeyServerIn(t, t.TempDir())

	seedUploadTarget(t, srv.db, 0, historyKey)

	if err := srv.server.Start(context.Background()); err != nil {
		t.Fatalf("start: %v", err)
	}

	if answered := srv.uploadRecording(t, uploadedRecording{
		key: historyKey, systemRef: 10001, talkgroup: 1514000, filename: "flipped.wav",
		audioName: "flipped.wav", audio: recording(2048), at: time.Now().Add(-time.Minute),
	}); answered.Code != http.StatusOK {
		t.Fatalf("the upload was answered %d: %s", answered.Code, answered.Body.String())
	}

	token := srv.loginAnswered(t)

	// an access list makes the server restricted, so a refused caller is one the
	// server turns away rather than one the anonymous tier answers.
	if saved := srv.put("/api/admin/config/access", token, `[
	  { "id": 0, "code": "the-flip-journey-access-code", "ident": "Flip desk", "systems": "*" }
	]`); saved.Code != http.StatusOK {
		t.Fatalf("saving the access list was answered %d: %s", saved.Code, saved.Body.String())
	}

	key := theAdminAPIKey(t, srv)

	// the key reaches the surface while the switch is on, and the history's one
	// call is read through it: its identifier is the one the recording knock uses.
	searched := srv.authorizedRequest(t, http.MethodPost, "/api/calls/search", key, `{"limit":10}`)

	if searched.Code != http.StatusOK {
		t.Fatalf("POST /api/calls/search with the stored admin key = %d, want the page: %s",
			searched.Code, searched.Body.String())
	}

	var page struct {
		Results []struct {
			ID uint64 `json:"id"`
		} `json:"results"`
	}

	if err := json.Unmarshal(searched.Body.Bytes(), &page); err != nil {
		t.Fatalf("the search answer is not a page: %v", err)
	}

	if len(page.Results) != 1 {
		t.Fatalf("the key found %d calls, want the one the upload recorded: %s", len(page.Results), searched.Body.String())
	}

	callPath := historyAudioPath(page.Results[0].ID)

	turnTheSwitch(t, srv, token, key, false)

	// the key is refused the very way a credential-less caller is: the same answer,
	// at the search and at a recording.
	refused := srv.authorizedRequest(t, http.MethodPost, "/api/calls/search", key, `{"limit":10}`)
	credentialless := srv.post("/api/calls/search", `{"limit":10}`)

	if refused.Code != credentialless.Code || refused.Body.String() != credentialless.Body.String() {
		t.Fatalf("with the switch off the key was answered %d %q and a credential-less caller %d %q: "+
			"the refusals must be indistinguishable",
			refused.Code, refused.Body.String(), credentialless.Code, credentialless.Body.String())
	}

	refusedClip := srv.authorizedRequest(t, http.MethodGet, callPath, key, "")
	credentiallessClip := srv.get(callPath)

	if refusedClip.Code != credentiallessClip.Code || refusedClip.Body.String() != credentiallessClip.Body.String() {
		t.Fatalf("with the switch off the key's recording knock was answered %d %q and a credential-less "+
			"caller's %d %q: the refusals must be indistinguishable",
			refusedClip.Code, refusedClip.Body.String(), credentiallessClip.Code, credentiallessClip.Body.String())
	}

	// the flip leaves the stored key unchanged.
	if after := theAdminAPIKey(t, srv); after != key {
		t.Fatal("the stored key changed across the flip: the switch is not the regeneration")
	}

	turnTheSwitch(t, srv, token, key, true)

	// the same key is admitted again, on the same server: no restart happened, and
	// the surface reads the settings per request.
	if restored := srv.authorizedRequest(t, http.MethodPost, "/api/calls/search", key, `{"limit":10}`); restored.Code != http.StatusOK {
		t.Fatalf("the same key was refused after the switch was saved on again, without a restart: %d: %s",
			restored.Code, restored.Body.String())
	}
}
