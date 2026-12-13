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

package docs

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"rdio-scanner/internal/application/ports"
	"rdio-scanner/internal/domain"
	"rdio-scanner/internal/infrastructure/dirwatch/parsers"
	"rdio-scanner/internal/presentation/common/dto"
	mcpbackend "rdio-scanner/internal/presentation/mcp/backend"
)

// These checks hold the published contract to the server that answers it. The shapes come
// from the server's own types, so what a client is told the server mounts, sends, and
// accepts is what the server actually mounts, sends, and accepts.

// contractPaths reads the endpoints the published contract declares.
func contractPaths(t *testing.T) map[string]json.RawMessage {
	t.Helper()

	var contract struct {
		Paths map[string]json.RawMessage `json:"paths"`
	}
	if err := json.Unmarshal([]byte(repoFile(t, "docs", "openapi.json")), &contract); err != nil {
		t.Fatalf("reading the OpenAPI contract: %v", err)
	}
	return contract.Paths
}

// contractSchema reads one schema of the published contract as the properties it declares
// with the JSON type each declares for them.
func contractSchema(t *testing.T, name string) map[string]string {
	t.Helper()

	var contract struct {
		Components struct {
			Schemas map[string]struct {
				Properties map[string]struct {
					Type json.RawMessage `json:"type"`
				} `json:"properties"`
			} `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal([]byte(repoFile(t, "docs", "openapi.json")), &contract); err != nil {
		t.Fatalf("reading the OpenAPI contract: %v", err)
	}

	schema, ok := contract.Components.Schemas[name]
	if !ok {
		t.Fatalf("the published contract carries no schema named %q", name)
	}

	properties := make(map[string]string, len(schema.Properties))
	for property, declaration := range schema.Properties {
		properties[property] = declaredType(declaration.Type)
	}
	return properties
}

// declaredType names the JSON type one property declaration declares. A declaration may
// name several types at once, which reads here as the names joined in the order they are
// written.
func declaredType(raw json.RawMessage) string {
	var one string
	if err := json.Unmarshal(raw, &one); err == nil {
		return one
	}

	var many []string
	if err := json.Unmarshal(raw, &many); err == nil {
		return strings.Join(many, "|")
	}

	return ""
}

// jsonKeysOf reads the JSON keys one Go type marshals as, straight from its field tags. An
// unexported field's type is still readable here, which is how the log page's criteria are
// compared against the contract without exporting them.
func jsonKeysOf(t *testing.T, model any) []string {
	t.Helper()
	return jsonKeysOfField(t, reflect.TypeOf(model))
}

func jsonKeysOfField(t *testing.T, fieldType reflect.Type) []string {
	t.Helper()

	for fieldType.Kind() == reflect.Pointer {
		fieldType = fieldType.Elem()
	}
	if fieldType.Kind() != reflect.Struct {
		return nil
	}

	keys := make([]string, 0, fieldType.NumField())
	for i := 0; i < fieldType.NumField(); i++ {
		field := fieldType.Field(i)
		if field.PkgPath != "" {
			continue
		}

		key := strings.Split(field.Tag.Get("json"), ",")[0]
		if key == "" || key == "-" {
			continue
		}
		keys = append(keys, key)
	}

	sort.Strings(keys)
	return keys
}

// TestTheContractDeclaresTheModelContextProtocolSurface proves the contract names the
// surface the server mounts beside its router, which no router table lists.
func TestTheContractDeclaresTheModelContextProtocolSurface(t *testing.T) {
	if _, ok := contractPaths(t)[mcpbackend.EndpointPath]; !ok {
		t.Errorf("the server answers the model context protocol surface at %q, which the published contract does not declare",
			mcpbackend.EndpointPath)
	}
}

// TestTheContractDeclaresTheModelContextProtocolAdminSurface proves the contract names
// the MCP Server section's two endpoints and describes the shapes they answer with,
// keyed to the payloads the section's own code writes.
func TestTheContractDeclaresTheModelContextProtocolAdminSurface(t *testing.T) {
	paths := contractPaths(t)

	for _, path := range []string{"/api/admin/mcp", "/api/admin/mcp/capabilities"} {
		if _, ok := paths[path]; !ok {
			t.Errorf("the server answers the MCP Server section at %q, which the published contract does not declare", path)
		}
	}

	// Each response schema is held to the payload the section writes in both directions:
	// every key the payload carries is declared, and every declared key is one the
	// payload carries.
	for _, pair := range []struct {
		schema string
		model  any
	}{
		{"AdminMcpSettings", dto.AdminMcpReply{}},
		{"AdminMcpCapabilities", dto.AdminMcpCapabilitiesReply{}},
		{"AdminMcpCapabilityGroup", dto.AdminMcpCapabilityGroup{}},
		{"AdminMcpCapability", dto.AdminMcpCapability{}},
	} {
		declared := contractSchema(t, pair.schema)
		written := jsonKeysOf(t, pair.model)

		for _, key := range written {
			if _, ok := declared[key]; !ok {
				t.Errorf("the MCP Server section writes the field %q of its %s, which the published contract does not declare",
					key, pair.schema)
			}
		}

		for key := range declared {
			found := false

			for _, writtenKey := range written {
				if key == writtenKey {
					found = true

					break
				}
			}

			if !found {
				t.Errorf("the published contract declares the field %q of its %s, which the MCP Server section never writes",
					key, pair.schema)
			}
		}
	}
}

// TestTheContractDeclaresEveryLogCriterionTheServerReads proves the criteria a log client
// is told it may send are the criteria the server reads and echoes back.
func TestTheContractDeclaresEveryLogCriterionTheServerReads(t *testing.T) {
	declared := contractSchema(t, "LogsQueryRequest")

	criteria, ok := reflect.TypeOf(dto.AdminLogsPagePayload{}).FieldByName("Options")
	if !ok {
		t.Fatalf("the server's log page carries no criteria to compare the contract against")
	}

	for _, key := range jsonKeysOfField(t, criteria.Type) {
		if _, ok := declared[key]; !ok {
			t.Errorf("the server reads and echoes the log criterion %q, which the published contract does not declare", key)
		}
	}
}

// TestTheContractDeclaresEveryPartOfTheLogPageTheServerWrites proves the log page a client
// is told to expect carries everything the server writes into it.
func TestTheContractDeclaresEveryPartOfTheLogPageTheServerWrites(t *testing.T) {
	declared := contractSchema(t, "LogsQueryResponse")

	for _, key := range jsonKeysOf(t, dto.AdminLogsPagePayload{}) {
		if _, ok := declared[key]; !ok {
			t.Errorf("the server writes the log page field %q, which the published contract does not declare", key)
		}
	}
}

// TestTheContractDeclaresEveryFieldOfTheLogEntryTheServerWrites proves one server log entry
// as a client is told it looks carries every field the server writes for it.
func TestTheContractDeclaresEveryFieldOfTheLogEntryTheServerWrites(t *testing.T) {
	declared := contractSchema(t, "Log")

	for _, key := range jsonKeysOf(t, dto.AdminLogEntry{}) {
		if _, ok := declared[key]; !ok {
			t.Errorf("the server writes the log entry field %q, which the published contract does not declare", key)
		}
	}
}

// TestTheContractTypesTheLogLevelAsTheServerWritesIt proves the contract types the level of
// a server log entry the way the server writes it.
func TestTheContractTypesTheLogLevelAsTheServerWritesIt(t *testing.T) {
	declared := contractSchema(t, "Log")

	field, ok := reflect.TypeOf(dto.AdminLogEntry{}).FieldByName("Level")
	if !ok {
		t.Fatalf("the server's log entry carries no level to compare the contract against")
	}
	if field.Type.Kind() != reflect.String {
		t.Fatalf("the server's log level is a %s, not the string kind the log entry has always carried", field.Type.Kind())
	}

	if declared["level"] != "string" {
		t.Errorf("the server writes the level of a log entry as a string, while the published contract declares it as %q",
			declared["level"])
	}
}

// TestTheContractDeclaresOnlyOptionsTheServerShows proves every options key a client is
// told it may send is a key the server answers with, so no configuration client is told to
// send a key the server drops.
func TestTheContractDeclaresOnlyOptionsTheServerShows(t *testing.T) {
	declared := contractSchema(t, "Options")

	body, err := json.Marshal(dto.AdminConfigPayload{
		Snapshot: ports.ConfigSnapshot{Options: domain.DefaultOptions()},
		Version:  "8.0.0-test",
	})
	if err != nil {
		t.Fatalf("marshalling the server's own configuration payload: %v", err)
	}

	shown := map[string]any{}
	if err := json.Unmarshal(body, &shown); err != nil {
		t.Fatalf("reading back the server's own configuration payload: %v", err)
	}

	options, ok := shown["options"].(map[string]any)
	if !ok {
		t.Fatalf("the server's own configuration payload answers no options object")
	}

	for key := range declared {
		if _, ok := options[key]; !ok {
			t.Errorf("the published contract declares the options key %q, which the server never answers with", key)
		}
	}
}

// TestTheContractDeclaresEveryEntryKeyTheAdministratorAnswersWrite holds the entry
// schemas of the published contract to the entries the administrator endpoints actually
// write. Each fixture fills every field of its type, so every key the server's own
// payload code can write appears, and each written key has to be a property the schema
// for that entry declares. A key the answers write without a declaration is a key no
// client written from the contract knows to read.
func TestTheContractDeclaresEveryEntryKeyTheAdministratorAnswersWrite(t *testing.T) {
	fullyPopulatedAccess := domain.Access{
		ID:         1,
		Code:       "harbour-code",
		Expiration: 1_800_000_000,
		Ident:      "harbour",
		Limit:      2,
		Order:      1,
		Scope:      domain.AccessScope{Present: true, Wildcard: true},
	}
	fullyPopulatedSite := domain.Site{ID: 1, Label: "downtown", Order: 1, SiteRef: 100, SystemID: 1}
	fullyPopulatedTalkgroup := domain.Talkgroup{
		ID:           1,
		Alert:        "emergency",
		Delay:        1000,
		Frequency:    154_000_000,
		GroupIDs:     []uint64{1},
		Kind:         "radio",
		Label:        "dispatch",
		LED:          "red",
		Name:         "dispatch main",
		Order:        1,
		TagID:        1,
		TalkgroupRef: 101,
	}
	fullyPopulatedUnit := domain.Unit{ID: 1, Label: "car 1", Order: 1, SystemID: 1, UnitRef: 1001, UnitFrom: 1001, UnitTo: 1010}
	fullyPopulatedDirwatch := domain.Dirwatch{
		ID:          1,
		DeleteAfter: true,
		Delay:       1000,
		Directory:   "/var/spool/recordings",
		Disabled:    false,
		Extension:   "mp3",
		Frequency:   154_000_000,
		Kind:        "radio",
		Mask:        "*.mp3",
		Order:       1,
		SiteID:      1,
		SystemID:    1,
		TalkgroupID: 1,
	}
	fullyPopulatedDownstream := domain.Downstream{
		ID:       1,
		Apikey:   "upload-key",
		Disabled: false,
		Order:    1,
		Scope:    domain.AccessScope{Present: true, Wildcard: true},
		URL:      "https://other.example/api/trunk-recorder-call-upload",
	}

	answers := []struct {
		schema  string
		payload any
	}{
		{"Access", dto.AccessListPayload([]domain.Access{fullyPopulatedAccess})},
		{"Apikey", dto.ApikeyListPayload([]domain.Apikey{{ID: 1, Ident: "recorder", Key: "upload-key", Order: 1, Scope: domain.AccessScope{Present: true, Wildcard: true}}})},
		{"Dirwatch", dto.DirwatchListPayload([]domain.Dirwatch{fullyPopulatedDirwatch})},
		{"Downstream", dto.DownstreamListPayload([]domain.Downstream{fullyPopulatedDownstream})},
		{"Group", dto.GroupListPayload([]domain.Group{{ID: 1, Alert: "emergency", Label: "proc", LED: "red", Order: 1}})},
		{"Tag", dto.TagListPayload([]domain.Tag{{ID: 1, Alert: "emergency", Label: "priority", LED: "red", Order: 1}})},
		{"System", dto.SystemListPayload([]domain.System{{
			ID: 1, Alert: "emergency", AutoPopulate: true, Delay: 1000, Kind: "type25",
			Label: "county", LED: "red", Order: 1, SystemRef: 7001,
			Sites:      domain.Sites{fullyPopulatedSite},
			Talkgroups: domain.Talkgroups{fullyPopulatedTalkgroup},
			Units:      domain.Units{fullyPopulatedUnit},
		}})},
		{"Site", dto.SiteListPayload(domain.Sites{fullyPopulatedSite})},
		{"Talkgroup", dto.TalkgroupListPayload(domain.Talkgroups{fullyPopulatedTalkgroup})},
		{"Unit", dto.UnitListPayload(domain.Units{fullyPopulatedUnit})},
	}

	for _, answer := range answers {
		body, err := json.Marshal(answer.payload)
		if err != nil {
			t.Fatalf("marshalling the server's own %s answer: %v", answer.schema, err)
		}

		entries := []map[string]any{}
		if err := json.Unmarshal(body, &entries); err != nil {
			t.Fatalf("reading back the server's own %s answer: %v", answer.schema, err)
		}
		if len(entries) != 1 {
			t.Fatalf("the server's own %s answer writes %d entries, want 1", answer.schema, len(entries))
		}

		declared := contractSchema(t, answer.schema)
		for _, key := range sortedKeys(entries[0]) {
			if _, ok := declared[key]; !ok {
				t.Errorf("the administrator answer for a %s writes the key %q, which the published contract never declares",
					strings.ToLower(answer.schema), key)
			}
		}
	}
}

// sortedKeys names one entry's keys in a stable order, so a failure lists them the
// same way every run.
func sortedKeys(entry map[string]any) []string {
	keys := make([]string, 0, len(entry))
	for key := range entry {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// deadlineAnswerCodes reads the failure answers the composition root's own deadline
// middleware writes, so the comparison below asks the server what it answers rather than
// answering for it.
func deadlineAnswerCodes(t *testing.T) []string {
	t.Helper()

	// Every route the server answers is mounted under one handler, and that handler is
	// wrapped once in the composition root: the read below confirms the wrap still covers
	// the whole route set before it compares anything.
	wiring := repoFile(t, "internal", "app", "wiring.go")
	if !strings.Contains(wiring, `tree.Handle("/", withRequestDeadline(`) {
		t.Fatalf("the composition root no longer bounds the whole route set in one place, " +
			"and this check no longer knows which routes the deadline reaches")
	}

	writes := regexp.MustCompile(`WriteHeader\((http\.Status[A-Za-z0-9]+)\)`)

	// The names the middleware writes mapped to the numbers a client sees. A name the
	// middleware starts writing without a number here fails this read, because a new
	// failure the server can answer on a handler's behalf has to be declared as well.
	numbers := map[string]string{
		"http.StatusServiceUnavailable": "503",
	}

	found := map[string]bool{}

	for _, match := range writes.FindAllStringSubmatch(wiring, -1) {
		code, ok := numbers[match[1]]
		if !ok {
			t.Fatalf("the composition root writes %s, which this check has no number for", match[1])
		}

		found[code] = true
	}

	if len(found) == 0 {
		t.Fatalf("no failure answer found in the composition root's deadline middleware")
	}

	codes := make([]string, 0, len(found))
	for code := range found {
		codes = append(codes, code)
	}

	sort.Strings(codes)

	return codes
}

// contractOperations reads the answers each published operation declares, keyed by
// "METHOD /path", so the check below can ask whether one operation's answer is missing.
func contractOperations(t *testing.T) map[string]map[string]json.RawMessage {
	t.Helper()

	operations := map[string]map[string]json.RawMessage{}

	for path, item := range contractPaths(t) {
		var entries map[string]json.RawMessage
		if err := json.Unmarshal(item, &entries); err != nil {
			t.Fatalf("reading the contract's entry for %s: %v", path, err)
		}

		for method, entry := range entries {
			if !httpMethods[method] {
				continue
			}

			var operation struct {
				Responses map[string]json.RawMessage `json:"responses"`
			}
			if err := json.Unmarshal(entry, &operation); err != nil {
				t.Fatalf("reading the contract's %s answer for %s: %v", method, path, err)
			}

			if operation.Responses == nil {
				t.Fatalf("the contract's %s %s declares no answers at all", strings.ToUpper(method), path)
			}

			operations[strings.ToUpper(method)+" "+path] = operation.Responses
		}
	}

	return operations
}

// TestTheContractDeclaresTheDeadlineAnswerEveryOperationCanGet proves every operation a
// client is told about declares the answer the server's own request deadline writes when
// the deadline passes before the handler has answered, so no client is surprised by a
// failure the composition root can answer on its behalf.
func TestTheContractDeclaresTheDeadlineAnswerEveryOperationCanGet(t *testing.T) {
	codes := deadlineAnswerCodes(t)
	operations := contractOperations(t)

	if len(operations) == 0 {
		t.Fatalf("the published contract declares no operations to compare the deadline answer against")
	}

	names := make([]string, 0, len(operations))
	for name := range operations {
		names = append(names, name)
	}

	sort.Strings(names)

	for _, name := range names {
		for _, code := range codes {
			if _, ok := operations[name][code]; !ok {
				t.Errorf("the server answers %s on %s when its request deadline passes, which the published contract does not declare",
					code, name)
			}
		}
	}
}

// The two upload endpoints tell a recorder which names to write the radios and the measured
// channels of a call under. The reading of those names lives in one place in the server, so one
// mismatch between a published key list and that reading strands a call with no radios and no
// measurements on the server that receives it.

// contractUploadPaths are the upload endpoints whose published descriptions carry the key lists.
var contractUploadPaths = []string{"/api/call-upload", "/api/trunk-recorder-call-upload"}

// contractUploadDescriptions reads the description each part of an upload body carries in the
// published contract, for each upload endpoint.
func contractUploadDescriptions(t *testing.T) map[string]map[string]string {
	t.Helper()

	paths := contractPaths(t)
	descriptions := make(map[string]map[string]string, len(contractUploadPaths))

	for _, path := range contractUploadPaths {
		var operation struct {
			Post struct {
				RequestBody struct {
					Content map[string]struct {
						Schema struct {
							Properties map[string]struct {
								Description string `json:"description"`
							} `json:"properties"`
						} `json:"schema"`
					} `json:"content"`
				} `json:"requestBody"`
			} `json:"post"`
		}

		raw, ok := paths[path]
		if !ok {
			t.Fatalf("the published contract declares no %s", path)
		}

		if err := json.Unmarshal(raw, &operation); err != nil {
			t.Fatalf("reading the %s operation: %v", path, err)
		}

		content, ok := operation.Post.RequestBody.Content["multipart/form-data"]
		if !ok {
			t.Fatalf("the published contract declares no multipart body for %s", path)
		}

		byPart := make(map[string]string, len(content.Schema.Properties))
		for part, declaration := range content.Schema.Properties {
			byPart[part] = declaration.Description
		}

		descriptions[path] = byPart
	}

	return descriptions
}

// contractEntryKeys reads the entry keys one part description names, which is what it writes
// between braces. A description naming no braces names no entry keys.
func contractEntryKeys(t *testing.T, description string) []string {
	t.Helper()

	keys := []string{}

	for _, list := range regexp.MustCompile(`\{([^{}]*)\}`).FindAllStringSubmatch(description, -1) {
		for _, key := range strings.Split(list[1], ",") {
			key = strings.TrimSpace(key)
			if key != "" {
				keys = append(keys, key)
			}
		}
	}

	sort.Strings(keys)
	return keys
}

// contractUploadList hands one list body to the upload reader under the named part.
func contractUploadList(t *testing.T, part, body string) domain.Call {
	t.Helper()

	var out bytes.Buffer

	writer := multipart.NewWriter(&out)

	field, err := writer.CreateFormField(part)
	if err != nil {
		t.Fatalf("writing the %s part: %v", part, err)
	}

	if _, err := field.Write([]byte(body)); err != nil {
		t.Fatalf("writing the %s value: %v", part, err)
	}

	if err := writer.Close(); err != nil {
		t.Fatalf("closing the upload body: %v", err)
	}

	reader := multipart.NewReader(&out, writer.Boundary())

	uploaded, err := reader.NextPart()
	if err != nil {
		t.Fatalf("reading the %s part: %v", part, err)
	}

	data, err := io.ReadAll(uploaded)
	if err != nil {
		t.Fatalf("reading the %s value: %v", part, err)
	}

	call, _ := parsers.ApplyMultipart(uploaded, data, domain.NewCall())
	return call
}

// contractSidecar hands one list body to the trunk-recorder sidecar reader under `srcList`, the
// name a sidecar writes its radio list under and the published contract declares no part for.
func contractSidecar(t *testing.T, body string) domain.Call {
	t.Helper()

	call := domain.NewCall()

	if err := parsers.New(nil, contractClock{}).ApplyTrunkRecorderSidecar(&call, []byte(`{"srcList": `+body+`}`)); err != nil {
		t.Fatalf("reading the sidecar: %v", err)
	}

	return call
}

// contractClock is the clock a reader is handed when nothing about the moment it reads matters.
type contractClock struct{}

var _ ports.Clock = contractClock{}

func (contractClock) Now() time.Time { return time.Unix(1791288000, 0).UTC() }

// contractEntryKey is one key the server's readers fill a call from, the half of the entry that
// key names, and the value a probe writes under it.
type contractEntryKey struct {
	key   string
	role  string
	value string
}

// contractEntryKeyNames lists the keys of one table in the order a description writes them.
func contractEntryKeyNames(keys []contractEntryKey) []string {
	names := make([]string, 0, len(keys))
	for _, entry := range keys {
		names = append(names, entry.key)
	}

	sort.Strings(names)
	return names
}

// TestTheContractNamesEveryKeyAnUploadedEntryUses proves the descriptions of the uploaded unit
// and frequency lists name exactly the keys the server's readers fill a call from: a key a reader
// fills from that no description names leaves a recorder guessing, and a key a description names
// that no reader fills from tells a recorder its call carries something the server throws away.
func TestTheContractNamesEveryKeyAnUploadedEntryUses(t *testing.T) {
	// Each key the server reads a heard radio from, and the half of the entry each one names:
	// which radio it is, how far into the recording it spoke, or what it is called.
	unitKeys := []contractEntryKey{
		{key: "unitRef", role: "reference"},
		{key: "unit", role: "reference"},
		{key: "src", role: "reference"},
		{key: "id", role: "reference"},
		{key: "offset", role: "position"},
		{key: "pos", role: "position"},
		{key: "label", role: "name"},
		{key: "tag", role: "name"},
		{key: "name", role: "name"},
	}

	// Each key the server reads a measured channel from, and the value a probe writes under it.
	// No reader fills anything from `len`: how long a channel held is what the recording says,
	// not what an uploader claims.
	frequencyKeys := []contractEntryKey{
		{key: "freq", value: "1514000"},
		{key: "dbm", value: "72"},
		{key: "errorCount", value: "1"},
		{key: "spikeCount", value: "2"},
		{key: "pos", value: "1.5"},
	}

	// Every reader that takes a list of heard radios: the upload answers both of its unit part
	// names the same way, and a sidecar names the same list `srcList`.
	unitReaders := []string{"units", "sources", "srcList"}

	// The contract half: what each endpoint's description names, against what a reader fills from.
	descriptions := contractUploadDescriptions(t)

	declared := map[string][]string{
		"units":       contractEntryKeyNames(unitKeys),
		"sources":     contractEntryKeyNames(unitKeys),
		"frequencies": contractEntryKeyNames(frequencyKeys),
	}

	parts := []string{"frequencies", "sources", "units"}

	for _, path := range contractUploadPaths {
		for _, part := range parts {
			want := declared[part]

			got := contractEntryKeys(t, descriptions[path][part])

			if !reflect.DeepEqual(got, want) {
				t.Errorf("%s names %v as the keys of one %s entry, which is not the set the server reads them from: %v",
					path, got, part, want)
			}
		}
	}

	// The reading half: one entry naming one key at a time, handed to every reader that takes
	// that list. Every key the descriptions name must reach the call, and no key may be the one
	// that decides whether the entry names a radio at all unless the entry names one.
	for _, reader := range unitReaders {
		for _, entry := range unitKeys {
			body := `{"` + entry.key + `": `

			switch entry.role {
			case "reference":
				body += "101}"
			case "position":
				body = `{"unitRef": 101, "` + entry.key + `": 1.5}`
			case "name":
				body = `{"unitRef": 101, "` + entry.key + `": "Dispatch 101"}`
			}

			call := readContractUnitList(t, reader, "["+body+"]")

			if len(call.Units) != 1 {
				t.Errorf("the %s reader took %s and filed %d radios, want one", reader, body, len(call.Units))
				continue
			}

			switch entry.role {
			case "reference":
				if call.Units[0].UnitRef != 101 {
					t.Errorf("the %s reader read %s as radio %d, want 101", reader, body, call.Units[0].UnitRef)
				}
			case "position":
				if call.Units[0].Offset != 1.5 {
					t.Errorf("the %s reader read %s at %v in, want 1.5", reader, body, call.Units[0].Offset)
				}
			case "name":
				if len(call.Meta.UnitLabels) != 1 || call.Meta.UnitLabels[0] != "Dispatch 101" {
					t.Errorf("the %s reader read %s with labels %#v, want it labelled Dispatch 101",
						reader, body, call.Meta.UnitLabels)
				}
			}
		}

		// An entry naming no radio reference names no radio, and a bare number is a reference on
		// its own: what an uploader that cannot name its radios must not file, and what one that
		// can still writes.
		for _, body := range []string{`{}`, `{"pos": 1.5}`, `{"label": "Dispatch 101"}`} {
			if call := readContractUnitList(t, reader, "["+body+"]"); len(call.Units) != 0 {
				t.Errorf("the %s reader took %s and filed %d radios, want none: %#v",
					reader, body, len(call.Units), call.Units)
			}
		}

		if call := readContractUnitList(t, reader, `[101]`); len(call.Units) != 1 || call.Units[0].UnitRef != 101 {
			t.Errorf("the %s reader took a bare 101 and filed %#v, want one radio at 101", reader, call.Units)
		}
	}

	// The measured channels of a call arrive under one part name, and each key of one entry is
	// read on its own.
	for _, entry := range frequencyKeys {
		const part = "frequencies"

		body := `{"` + entry.key + `": ` + entry.value + `}`

		call := contractUploadList(t, part, "["+body+"]")

		if len(call.Frequencies) != 1 {
			t.Errorf("the %s reader took %s and filed %d channels, want one", part, body, len(call.Frequencies))
			continue
		}

		got := call.Frequencies[0]

		switch entry.key {
		case "freq":
			if got.Frequency != 1514000 {
				t.Errorf("the %s reader read %s as channel %d, want 1514000", part, body, got.Frequency)
			}
		case "dbm":
			if got.Dbm != 72 {
				t.Errorf("the %s reader read %s at %d dBm, want 72", part, body, got.Dbm)
			}
		case "errorCount":
			if got.Errors != 1 {
				t.Errorf("the %s reader read %s with %d errors, want 1", part, body, got.Errors)
			}
		case "spikeCount":
			if got.Spikes != 2 {
				t.Errorf("the %s reader read %s with %d spikes, want 2", part, body, got.Spikes)
			}
		case "pos":
			if got.Offset != 1.5 {
				t.Errorf("the %s reader read %s at %v in, want 1.5", part, body, got.Offset)
			}
		}
	}
}

// readContractUnitList hands one unit list to one of the readers that takes it: the upload's
// `units` part, the upload's `sources` part, or the trunk-recorder sidecar's `srcList`.
func readContractUnitList(t *testing.T, reader, body string) domain.Call {
	t.Helper()

	switch reader {
	case "units", "sources":
		return contractUploadList(t, reader, body)
	case "srcList":
		return contractSidecar(t, body)
	}

	t.Fatalf("no unit list reader named %q", reader)
	return domain.Call{}
}

// The key reaches past the protocol surface: the call history endpoints carry the
// administrator API key beside the session and the access code, so the contract names every
// credential a client may present where the key authenticates.
func TestTheCallHistoryPathsPublishTheAdministratorKeyBesideTheSessionAndTheCode(t *testing.T) {
	paths := contractPaths(t)

	for _, endpoint := range []struct{ path, method string }{
		{"/api/calls/search", "post"},
		{"/api/calls/{callId}", "get"},
		{"/api/calls/{callId}/audio", "get"},
	} {
		var operations map[string]json.RawMessage

		if err := json.Unmarshal(paths[endpoint.path], &operations); err != nil {
			t.Fatalf("the contract's %s does not read: %v", endpoint.path, err)
		}

		var operation struct {
			Security []map[string][]string `json:"security"`
		}

		if err := json.Unmarshal(operations[endpoint.method], &operation); err != nil {
			t.Fatalf("the contract's %s %s does not read: %v", strings.ToUpper(endpoint.method), endpoint.path, err)
		}

		names := []string{}

		for _, requirement := range operation.Security {
			for name := range requirement {
				names = append(names, name)
			}
		}

		sort.Strings(names)

		for _, want := range []string{"accessCode", "adminJwt", "adminMcpKey"} {
			if !slices.Contains(names, want) {
				t.Errorf("the contract publishes %s %s with the credentials %v, which is missing %s",
					strings.ToUpper(endpoint.method), endpoint.path, names, want)
			}
		}
	}
}

// The message frame is the listener protocol's one command a client may meet without knowing:
// the contract says so, and says the shape both halves carry — the pull the device asks with
// once it holds a cursor, and the push the server makes when a window opens. A client author
// reads these keys before writing a handler, so each names what it carries: the frame itself,
// the cursor the pull acknowledges to, and the {id, text} both halves travel as.
func TestTheContractNamesTheMessageFrameTheListenerProtocolCarries(t *testing.T) {
	var contract struct {
		Components struct {
			Websockets struct {
				Listener struct {
					Commands map[string]struct {
						Direction string `json:"direction"`
						Pull      string `json:"pull"`
						Push      string `json:"push"`
						Additive  string `json:"additive"`
					} `json:"commands"`
				} `json:"listener"`
			} `json:"x-websockets"`
		} `json:"components"`
	}

	if err := json.Unmarshal([]byte(repoFile(t, "docs", "openapi.json")), &contract); err != nil {
		t.Fatalf("reading the contract's listener protocol: %v", err)
	}

	command, ok := contract.Components.Websockets.Listener.Commands["MSG"]
	if !ok {
		t.Fatalf("the listener protocol names no MSG command, so an operator's message has no frame to travel on")
	}

	if command.Direction != "client → server, server → client" {
		t.Errorf("the MSG command's direction reads %q; the frame travels both ways, the pull and the push", command.Direction)
	}

	for key, text := range map[string]string{"pull": command.Pull, "push": command.Push} {
		if !strings.Contains(text, `["MSG"`) {
			t.Errorf("the MSG command's %s never writes the frame it describes", key)
		}
	}

	if !strings.Contains(command.Pull, "cursor") {
		t.Errorf("the MSG command's pull never names the cursor, so a client cannot read what it asks with and what the server answers past")
	}

	if !strings.Contains(command.Pull, "{id, text, notBefore}") || !strings.Contains(command.Push, "{id, text, notBefore}") {
		t.Errorf("the MSG command's pull and push do not both name the {id, text, notBefore} the message travels as, so the two halves of the frame read as different things")
	}

	for key, text := range map[string]string{"pull": command.Pull, "push": command.Push} {
		if !strings.Contains(strings.ToLower(text), "window") {
			t.Errorf("the MSG command's %s never names the message's window, so a client cannot read why a scheduled message has not arrived yet", key)
		}
	}

	if !strings.Contains(strings.ToLower(command.Push), "one at a time") || !strings.Contains(strings.ToLower(command.Push), "order") {
		t.Errorf("the MSG command's push does not say messages reach the screens one at a time in the order their windows open, so a pile of scheduled sends reads as a pile of dialogs")
	}

	if !strings.Contains(strings.ToLower(command.Additive), "additive") {
		t.Errorf("the MSG command carries no additive note, so a client that meets the frame without knowing it cannot read whether its connection survives")
	}
}

// The send the dashboard's card posts is the section's one write, and the contract publishes it
// as the session's alone, as the sibling admin writes are: the request names the text — required,
// because a send with no text is refused — and the two optional instants, and the answer carries
// the identifier the server assigned. The identifier is a number because a listener acknowledges
// with it and every send after takes a greater one; a send that cannot carry a message is refused
// rather than held.
func TestTheContractPublishesTheMessageSendAndWhatItAnswers(t *testing.T) {
	path, ok := contractPaths(t)["/api/admin/message"]
	if !ok {
		t.Fatalf("the contract carries no /api/admin/message path, so the dashboard's send posts to nothing the contract names")
	}

	var operations map[string]json.RawMessage

	if err := json.Unmarshal(path, &operations); err != nil {
		t.Fatalf("reading the contract's /api/admin/message: %v", err)
	}

	var operation struct {
		Security []map[string][]string `json:"security"`
	}

	if err := json.Unmarshal(operations["post"], &operation); err != nil {
		t.Fatalf("reading the contract's POST /api/admin/message: %v", err)
	}

	names := []string{}

	for _, requirement := range operation.Security {
		for name := range requirement {
			names = append(names, name)
		}
	}

	if len(names) != 1 || names[0] != "adminJwt" {
		t.Errorf("the contract publishes POST /api/admin/message with the credentials %v; the send belongs to the session alone, as the sibling admin writes do", names)
	}

	body := string(operations["post"])

	for _, want := range []string{
		`#/components/schemas/MessageRequest`,
		`#/components/schemas/MessageSendReply`,
		`"400"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("the contract's POST /api/admin/message never carries %s", want)
		}
	}

	request := contractSchema(t, "MessageRequest")

	for property, kind := range map[string]string{"text": "string", "notBefore": "string", "notAfter": "string"} {
		if request[property] != kind {
			t.Errorf("the contract's MessageRequest declares %s as %q, and the send needs it a %s", property, request[property], kind)
		}
	}

	var contract struct {
		Components struct {
			Schemas map[string]struct {
				Required []string `json:"required"`
			} `json:"schemas"`
		} `json:"components"`
	}

	if err := json.Unmarshal([]byte(repoFile(t, "docs", "openapi.json")), &contract); err != nil {
		t.Fatalf("reading the contract's schemas: %v", err)
	}

	if required := contract.Components.Schemas["MessageRequest"].Required; !slices.Contains(required, "text") {
		t.Errorf("the contract's MessageRequest requires %v; the send with no text is refused, and the request says so", required)
	}

	if reply := contractSchema(t, "MessageSendReply"); reply["id"] != "integer" {
		t.Errorf("the contract's MessageSendReply declares id as %q; the identifier is a number because a listener acknowledges with it and every send after takes a greater one", reply["id"])
	}

	var send struct {
		Description string `json:"description"`
	}

	if err := json.Unmarshal(operations["post"], &send); err != nil {
		t.Fatalf("reading the contract's POST /api/admin/message description: %v", err)
	}

	if strings.Contains(send.Description, "in memory only") {
		t.Errorf("the contract's POST /api/admin/message still says the message is held %q, but the server saves every message in its store and a restart loses none", "in memory only")
	}
}

// The section's list and the rows' delete are the send's siblings, and the contract publishes
// them the way the server answers them: the list is the session's read of every message the
// store holds, newest send first; the delete names one message by the identifier the send was
// answered with, and an identifier the store does not hold is answered with not-found rather
// than a pretended removal.
func TestTheContractPublishesTheMessageListAndTheDeleteTheSectionRowsCarry(t *testing.T) {
	path, ok := contractPaths(t)["/api/admin/message"]
	if !ok {
		t.Fatalf("the contract carries no /api/admin/message path, so the section's list reads from nothing the contract names")
	}

	var operations map[string]json.RawMessage

	if err := json.Unmarshal(path, &operations); err != nil {
		t.Fatalf("reading the contract's /api/admin/message: %v", err)
	}

	if _, ok := operations["get"]; !ok {
		t.Fatalf("the contract carries no GET on /api/admin/message, so the section's list reads from nothing the contract names")
	}

	var list struct {
		Security  []map[string][]string `json:"security"`
		Responses map[string]struct {
			Content map[string]struct {
				Schema struct {
					Ref string `json:"$ref"`
				} `json:"schema"`
			} `json:"content"`
		} `json:"responses"`
		Description string `json:"description"`
	}

	if err := json.Unmarshal(operations["get"], &list); err != nil {
		t.Fatalf("reading the contract's GET /api/admin/message: %v", err)
	}

	names := []string{}

	for _, requirement := range list.Security {
		for name := range requirement {
			names = append(names, name)
		}
	}

	if len(names) != 1 || names[0] != "adminJwt" {
		t.Errorf("the contract publishes GET /api/admin/message with the credentials %v; the list belongs to the session alone, as the send does", names)
	}

	answered := list.Responses["200"]

	if len(answered.Content["application/json"].Schema.Ref) == 0 ||
		answered.Content["application/json"].Schema.Ref != "#/components/schemas/MessageListReply" {
		t.Errorf("the contract's GET /api/admin/message answers 200 with %q, not the MessageListReply the section's rows are built from",
			answered.Content["application/json"].Schema.Ref)
	}

	if _, ok := list.Responses["401"]; !ok {
		t.Errorf("the contract's GET /api/admin/message carries no 401, though a list without a session is refused at the door")
	}

	if !strings.Contains(strings.ToLower(list.Description), "newest") {
		t.Errorf("the contract's GET /api/admin/message never says the list comes newest send first, so a reader cannot read the rows' order from the contract")
	}

	deletePath, ok := contractPaths(t)["/api/admin/message/{messageId}"]
	if !ok {
		t.Fatalf("the contract carries no /api/admin/message/{messageId} path, so the rows' delete names nothing the contract publishes")
	}

	var deleteOperations map[string]json.RawMessage

	if err := json.Unmarshal(deletePath, &deleteOperations); err != nil {
		t.Fatalf("reading the contract's /api/admin/message/{messageId}: %v", err)
	}

	if _, ok := deleteOperations["delete"]; !ok {
		t.Fatalf("the contract carries no DELETE on /api/admin/message/{messageId}, so the rows' delete posts to nothing the contract names")
	}

	var removal struct {
		Security  []map[string][]string      `json:"security"`
		Responses map[string]json.RawMessage `json:"responses"`
	}

	if err := json.Unmarshal(deleteOperations["delete"], &removal); err != nil {
		t.Fatalf("reading the contract's DELETE /api/admin/message/{messageId}: %v", err)
	}

	names = nil

	for _, requirement := range removal.Security {
		for name := range requirement {
			names = append(names, name)
		}
	}

	if len(names) != 1 || names[0] != "adminJwt" {
		t.Errorf("the contract publishes DELETE /api/admin/message/{messageId} with the credentials %v; the delete belongs to the session alone, as the send does", names)
	}

	for _, code := range []string{"200", "401", "404"} {
		if _, ok := removal.Responses[code]; !ok {
			t.Errorf("the contract's DELETE /api/admin/message/{messageId} carries no %s; an unknown identifier is answered with not-found, and a delete without a session is refused", code)
		}
	}

	reply := contractSchema(t, "MessageListReply")

	if reply["messages"] != "array" {
		t.Errorf("the contract's MessageListReply declares messages as %q, and the list answers with an array of rows", reply["messages"])
	}

	entry := contractSchema(t, "MessageListEntry")

	for property, kind := range map[string]string{
		"id":        "integer",
		"text":      "string",
		"sentAt":    "string",
		"notBefore": "string",
		"notAfter":  "string",
	} {
		if entry[property] != kind {
			t.Errorf("the contract's MessageListEntry declares %s as %q, and a row needs it a %s", property, entry[property], kind)
		}
	}
}
