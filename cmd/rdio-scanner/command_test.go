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

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"rdio-scanner/internal/app"
)

// Every command mode test runs the program, flags in and exit code
// out, against a server answering on a real address.

// logging in once leaves a session that the commands which follow use
// from the token file
func TestTheCommandModeLogsInAndKeepsTheSessionForTheCommandsThatFollow(t *testing.T) {
	url := commandTestServer(t)

	baseDir := t.TempDir()
	tokenFile := tokenFileOf(baseDir)

	code, out := runTheCommandMode(t, baseDir, "login", commandArgURL, url, commandArgPassword, "rdio-scanner")

	if code != 0 {
		t.Fatalf("the login ended with %d, want the code of a login that worked: %s", code, out)
	}

	if out != "Logged in.\n" {
		t.Errorf("the login said %q, want the operator to be told it worked", out)
	}

	// The session token file sits inside the base directory, named
	// after the executable, and the test pins that placement.
	if filepath.Dir(tokenFile) != baseDir {
		t.Errorf("the session is kept at %s, want it inside the base directory %s", tokenFile, baseDir)
	}

	if name := filepath.Base(tokenFile); !strings.HasSuffix(name, ".token") || name == ".token" {
		t.Errorf("the session file is named %s, want the name of the executable with the token suffix", name)
	}

	info, err := os.Stat(tokenFile)
	if err != nil {
		t.Fatalf("the session token is not where the mode keeps it: %v", err)
	}

	// A session credential is readable by the operator who logged in and by nobody else.
	if perm := info.Mode().Perm(); perm != 0600 {
		t.Errorf("the session token file has permissions %o, want %o", perm, 0600)
	}

	if token, err := os.ReadFile(tokenFile); err != nil || len(token) == 0 {
		t.Fatalf("the session token file holds nothing: %v", err)
	}

	// The command that follows names no credential at all, and is answered.
	out2 := filepath.Join(t.TempDir(), "snapshot")

	code, out = runTheCommandMode(t, baseDir, "config-get", commandArgURL, url, commandArgOut, out2)

	if code != 0 {
		t.Fatalf("config-get ended with %d, want the code of a command that worked: %s", code, out)
	}

	if !strings.Contains(out, "Server's configuration saved to") {
		t.Errorf("config-get said %q, want the operator to be told where the configuration went", out)
	}
}

// config-get writes the server's configuration to the file the
// operator names, adding the extension when none is named
func TestTheCommandModeWritesTheServersConfigurationToAFileTheOperatorNames(t *testing.T) {
	url := commandTestServer(t)

	baseDir := t.TempDir()

	if code, out := runTheCommandMode(t, baseDir, "login", commandArgURL, url); code != 0 {
		t.Fatalf("login ended with %d: %s", code, out)
	}

	named := filepath.Join(t.TempDir(), "configuration")

	code, out := runTheCommandMode(t, baseDir, "config-get", commandArgURL, url, commandArgOut, named)

	if code != 0 {
		t.Fatalf("config-get ended with %d, want the code of a command that worked: %s", code, out)
	}

	// The mode writes the file the operator named with `.json` added, and says the name it wrote.
	if _, err := os.Stat(named); !os.IsNotExist(err) {
		t.Errorf("config-get wrote %s, want the name the operator gave with .json added", named)
	}

	if !strings.Contains(out, named+".json") {
		t.Errorf("config-get said %q, want it to name %s", out, named+".json")
	}

	config := readConfigurationFile(t, named+".json")

	// the file holds the configuration itself, the endpoint wrapper taken off
	for _, section := range []string{"access", "apikeys", "dirwatch", "downstreams", "groups", "options", "systems", "tags"} {
		if _, found := config[section]; !found {
			t.Errorf("the configuration file holds no %s section, want the whole configuration", section)
		}
	}

	if _, found := config["config"]; found {
		t.Errorf("the configuration file is wrapped in a config entry, want the configuration on its own")
	}
}

// config-set makes the server run with the configuration held in the
// file the operator names
func TestTheCommandModeAppliesAConfigurationTheOperatorHoldsInAFile(t *testing.T) {
	url := commandTestServer(t)

	baseDir := t.TempDir()

	if code, out := runTheCommandMode(t, baseDir, "login", commandArgURL, url); code != 0 {
		t.Fatalf("login ended with %d: %s", code, out)
	}

	file := filepath.Join(t.TempDir(), "incoming.json")

	body := `{"access":[{"id":0,"code":"dispatch-code","expiration":"2027-01-01T00:00:00Z","ident":"Dispatch","limit":3,"systems":"*"}]}`

	if err := os.WriteFile(file, []byte(body), 0600); err != nil {
		t.Fatalf("write %s: %v", file, err)
	}

	code, out := runTheCommandMode(t, baseDir, "config-set", commandArgURL, url, commandArgIn, file)

	if code != 0 {
		t.Fatalf("config-set ended with %d, want the code of a command that worked: %s", code, out)
	}

	if out != "Server's configuration applied.\n" {
		t.Errorf("config-set said %q, want the operator to be told it was applied", out)
	}

	// The configuration the file held is the configuration the server runs with now.
	access := accessNamed(t, readConfigurationFile(t, getConfiguration(t, baseDir, url)), "Dispatch")

	if access == nil {
		t.Fatalf("the server runs with no access named Dispatch, want the one the file held")
	}

	if access["code"] != "dispatch-code" {
		t.Errorf("the access code is %v, want the one the file held", access["code"])
	}

	if access["limit"] != float64(3) {
		t.Errorf("the access limit is %v, want the one the file held", access["limit"])
	}
}

// admin-password replaces the credential a running server answers
// with, and the old one stops working
func TestTheCommandModeChangesTheAdministratorCredential(t *testing.T) {
	url := commandTestServer(t)

	baseDir := t.TempDir()

	if code, out := runTheCommandMode(t, baseDir, "login", commandArgURL, url); code != 0 {
		t.Fatalf("login ended with %d: %s", code, out)
	}

	code, out := runTheCommandMode(t, baseDir, "admin-password", commandArgURL, url, commandArgPassword, "a-new-credential")

	if code != 0 {
		t.Fatalf("admin-password ended with %d, want the code of a command that worked: %s", code, out)
	}

	// The notice is the legacy server's, period and all: it has none.
	if out != "New admin password applied\n" {
		t.Errorf("admin-password said %q, want the notice the legacy server writes", out)
	}

	// The credential the server used to answer with is refused.
	if code, out := runTheCommandMode(t, baseDir, "login", commandArgURL, url, commandArgPassword, "rdio-scanner"); code == 0 {
		t.Errorf("the old credential logged in after the change, want it refused: %s", out)
	} else if !strings.Contains(out, "401") {
		t.Errorf("the old credential was answered %q, want the operator to be told the credential was refused", out)
	}

	// The credential the operator named is the one the server answers with.
	if code, out := runTheCommandMode(t, baseDir, "login", commandArgURL, url, commandArgPassword, "a-new-credential"); code != 0 {
		t.Fatalf("the new credential did not log in, want it to: %s", out)
	}
}

// user-add creates exactly the access the operator described,
// including what only the optional arguments name
func TestTheCommandModeAddsAListenerAccessWithTheOptionsTheOperatorNames(t *testing.T) {
	url := commandTestServer(t)

	baseDir := t.TempDir()

	if code, out := runTheCommandMode(t, baseDir, "login", commandArgURL, url); code != 0 {
		t.Fatalf("login ended with %d: %s", code, out)
	}

	code, out := runTheCommandMode(t, baseDir,
		"user-add", commandArgURL, url,
		commandArgIdent, "Dispatch",
		commandArgCode, "dispatch-code",
		commandArgLimit, "3",
		commandArgExpiration, "2027-01-01T00:00:00Z",
		commandArgSystems, "10001,20002",
	)

	if code != 0 {
		t.Fatalf("user-add ended with %d, want the code of a command that worked: %s", code, out)
	}

	if out != "User Dispatch added.\n" {
		t.Errorf("user-add said %q, want the operator to be told the access was added", out)
	}

	access := accessNamed(t, readConfigurationFile(t, getConfiguration(t, baseDir, url)), "Dispatch")

	if access == nil {
		t.Fatalf("the server runs with no access named Dispatch, want the one the operator added")
	}

	if access["code"] != "dispatch-code" {
		t.Errorf("the access code is %v, want the one the operator named", access["code"])
	}

	if access["limit"] != float64(3) {
		t.Errorf("the access limit is %v, want the one +limit named", access["limit"])
	}

	if access["expiration"] != "2027-01-01T00:00:00Z" {
		t.Errorf("the access expires at %v, want the moment +expiration named", access["expiration"])
	}

	// The systems the operator named by reference become the access's scope, with every talkgroup of each.
	scopes, ok := access["systems"].([]any)
	if !ok {
		t.Fatalf("the access scope is %v, want the two systems +systems named", access["systems"])
	}

	if len(scopes) != 2 {
		t.Fatalf("the access scope covers %d systems, want the two +systems named", len(scopes))
	}

	for i, want := range []any{float64(10001), float64(20002)} {
		scope, ok := scopes[i].(map[string]any)
		if !ok {
			t.Fatalf("the %d system in the access scope is %v, want an entry naming a system", i+1, scopes[i])
		}

		if scope["id"] != want {
			t.Errorf("the %d system in the access scope is %v, want the reference %v", i+1, scope["id"], want)
		}

		if scope["talkgroups"] != "*" {
			t.Errorf("the %d system in the access scope covers talkgroups %v, want every one of them", i+1, scope["talkgroups"])
		}
	}
}

// TestTheCommandModeRemovesAListenerAccess is user-remove.
func TestTheCommandModeRemovesAListenerAccess(t *testing.T) {
	url := commandTestServer(t)

	baseDir := t.TempDir()

	if code, out := runTheCommandMode(t, baseDir, "login", commandArgURL, url); code != 0 {
		t.Fatalf("login ended with %d: %s", code, out)
	}

	if code, out := runTheCommandMode(t, baseDir, "user-add", commandArgURL, url, commandArgIdent, "Dispatch", commandArgCode, "dispatch-code"); code != 0 {
		t.Fatalf("user-add ended with %d: %s", code, out)
	}

	code, out := runTheCommandMode(t, baseDir, "user-remove", commandArgURL, url, commandArgIdent, "Dispatch")

	if code != 0 {
		t.Fatalf("user-remove ended with %d, want the code of a command that worked: %s", code, out)
	}

	if out != "User Dispatch removed.\n" {
		t.Errorf("user-remove said %q, want the operator to be told the access was removed", out)
	}

	if access := accessNamed(t, readConfigurationFile(t, getConfiguration(t, baseDir, url)), "Dispatch"); access != nil {
		t.Errorf("the server still runs with the access the operator removed: %v", access)
	}
}

// logout leaves the server refusing the credential and the
// operator's script with no session
func TestTheCommandModeEndsTheSessionAndThrowsTheTokenAway(t *testing.T) {
	url := commandTestServer(t)

	baseDir := t.TempDir()

	if code, out := runTheCommandMode(t, baseDir, "login", commandArgURL, url); code != 0 {
		t.Fatalf("login ended with %d: %s", code, out)
	}

	code, out := runTheCommandMode(t, baseDir, "logout", commandArgURL, url)

	if code != 0 {
		t.Fatalf("logout ended with %d, want the code of a command that worked: %s", code, out)
	}

	if out != "Logged out.\n" {
		t.Errorf("logout said %q, want the operator to be told the session is over", out)
	}

	if _, err := os.Stat(tokenFileOf(baseDir)); !os.IsNotExist(err) {
		t.Errorf("the session token file is still there after a logout, want it thrown away")
	}

	// The commands that need a session now say so, instead of doing something with no credential.
	if code, out := runTheCommandMode(t, baseDir, "config-get", commandArgURL, url, commandArgOut, filepath.Join(t.TempDir(), "none")); code == 0 {
		t.Errorf("config-get worked without a session, want it refused: %s", out)
	}
}

// a command that needs a session refuses, naming the reason, before
// it sends anything to the server
func TestACommandThatNeedsASessionSaysItIsNotLoggedIn(t *testing.T) {
	url := commandTestServer(t)

	code, out := runTheCommandMode(t, t.TempDir(), "config-get", commandArgURL, url, commandArgOut, filepath.Join(t.TempDir(), "none"))

	if code == 0 {
		t.Fatalf("config-get ended with the code of a command that worked, want a failure: %s", out)
	}

	if out != "Not logged in.\n" {
		t.Errorf("config-get said %q, want the operator to be told there is no session", out)
	}
}

// Every command run against a server that is not answering names the
// failure and ends as a failure.
func TestEveryCommandAgainstAServerThatIsNotAnsweringIsReported(t *testing.T) {
	url := commandTestServer(t)

	baseDir := t.TempDir()

	if code, out := runTheCommandMode(t, baseDir, "login", commandArgURL, url); code != 0 {
		t.Fatalf("login ended with %d: %s", code, out)
	}

	dead := anAddressNothingAnswersOn(t)

	in := filepath.Join(t.TempDir(), "configuration.json")
	if err := os.WriteFile(in, []byte(`{"options":{"maxClients":60}}`), 0600); err != nil {
		t.Fatalf("writing the configuration the operator holds: %v", err)
	}

	for _, action := range []struct {
		name string
		args []string
	}{
		{commandConfigGet, []string{commandArgOut, filepath.Join(t.TempDir(), "none")}},
		{commandConfigSet, []string{commandArgIn, in}},
		{commandAdminPassword, []string{commandArgPassword, "a new credential"}},
		{commandUserAdd, []string{commandArgIdent, "car-4", commandArgCode, "a-code"}},
		{commandUserRemove, []string{commandArgIdent, "car-4"}},
	} {
		code, console := runTheCommandMode(t, baseDir, append([]string{action.name, commandArgURL, dead}, action.args...)...)

		if code == 0 {
			t.Errorf("%s against a server that is not answering ended with the code of a command that worked, "+
				"want a failure: %s", action.name, console)
		}

		if console == "" {
			t.Errorf("%s against a server that is not answering said nothing, want the operator to be told "+
				"the request could not be made", action.name)

			continue
		}

		if !strings.Contains(console, strings.TrimPrefix(dead, "http://")) {
			t.Errorf("%s said %q, want a message naming the address it could not reach, %s", action.name, console, dead)
		}
	}
}

// a login against a server that is not answering reports the failure
// instead of claiming success
func TestALoginAgainstAServerThatIsNotAnsweringIsReported(t *testing.T) {
	dead := anAddressNothingAnswersOn(t)

	code, out := runTheCommandMode(t, t.TempDir(), "login", commandArgURL, dead)

	if code == 0 {
		t.Fatalf("login against a server that is not answering ended with the code of a command that worked, want a failure: %s", out)
	}

	if out == "" {
		t.Errorf("login against a server that is not answering said nothing, want the operator to be told it could not be done")
	}

	// Logout is the other command the legacy server reported, and it keeps its report.
	baseDir := t.TempDir()

	if code, out := runTheCommandMode(t, baseDir, "login", commandArgURL, commandTestServer(t)); code != 0 {
		t.Fatalf("login ended with %d: %s", code, out)
	}

	code, out = runTheCommandMode(t, baseDir, "logout", commandArgURL, dead)

	if code == 0 {
		t.Errorf("logout against a server that is not answering ended with the code of a command that worked, want a failure: %s", out)
	}

	if out == "" {
		t.Errorf("logout against a server that is not answering said nothing, want the operator to be told it could not be done")
	}
}

// an action the mode does not know prints the usage and changes
// nothing, and is not treated as a failure
func TestAnActionTheCommandModeDoesNotKnowPrintsTheUsageAndChangesNothing(t *testing.T) {
	exePath, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}

	app := filepath.Base(exePath)

	baseDir := t.TempDir()

	code, out := runTheCommandMode(t, baseDir, "bogus")

	if code != 0 {
		t.Fatalf("an unknown action ended with %d, want the code of a command that printed the usage: %s", code, out)
	}

	for _, want := range []string{
		"Available Commands:",
		"admin-password – Change administrator password.",
		"$ RDIO_ADMIN_PASSWORD=<password> ./" + app + " -cmd login",

		// The session file the usage text promises is the one the mode
		// keeps: inside the base directory, named after the executable.
		"Session token keystore. Default is `" + tokenFileOf(baseDir) + "`.",

		"Server remote address. Default is `http://localhost:3000/`.",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the usage text does not hold %q, want it to:\n%s", want, out)
		}
	}
}

// the mode reads the credential from the environment when the operator
// names none, keeping it out of the process list
func TestTheCommandModeTakesTheCredentialFromTheEnvironmentWhenTheOperatorNamesNone(t *testing.T) {
	url := commandTestServer(t)

	t.Setenv("RDIO_ADMIN_PASSWORD", "rdio-scanner")

	if code, out := runTheCommandMode(t, t.TempDir(), "login", commandArgURL, url); code != 0 {
		t.Fatalf("login with the credential in the environment ended with %d: %s", code, out)
	}

	// The environment is what was used, not a credential the mode made up: a wrong one is refused.
	t.Setenv("RDIO_ADMIN_PASSWORD", "not-the-credential")

	if code, out := runTheCommandMode(t, t.TempDir(), "login", commandArgURL, url); code == 0 {
		t.Errorf("login with the wrong credential in the environment worked, want it refused: %s", out)
	}
}

// TestACommandGivenAnAddressThatIsNotAServerAddressIsRefused is the +url check: the mode will not send a
// session credential to an address that is not an address it can talk to.
func TestACommandGivenAnAddressThatIsNotAServerAddressIsRefused(t *testing.T) {
	code, out := runTheCommandMode(t, t.TempDir(), "config-get", commandArgOut, filepath.Join(t.TempDir(), "none"), commandArgURL, "ftp://elsewhere/")

	if code == 0 {
		t.Fatalf("config-get with a non-http address ended with the code of a command that worked, want a failure: %s", out)
	}

	if !strings.Contains(out, "invalid URL") {
		t.Errorf("config-get with a non-http address said %q, want the operator to be told the address is not one", out)
	}
}

// An invalid address is refused before anything else the operator
// named is read, the file included.
func TestAnAddressThatIsNotOneIsRefusedBeforeAnythingElseIsNamed(t *testing.T) {
	code, out := runTheCommandMode(t, t.TempDir(), "config-get", commandArgURL, "ftp://elsewhere/", commandArgOut, filepath.Join(t.TempDir(), "none"))

	if code == 0 {
		t.Fatalf("config-get with the address first ended with the code of a command that worked, want a failure: %s", out)
	}

	if !strings.Contains(out, "invalid URL") {
		t.Errorf("config-get with the address first said %q, want the address to be what the operator was told about", out)
	}
}

// a session file that cannot be read is reported, not carried on as
// no session at all
func TestASessionFileThatCannotBeReadIsReported(t *testing.T) {
	url := commandTestServer(t)

	baseDir := t.TempDir()

	// A directory where the session is kept is a file that is there and cannot be read, whatever account
	// these tests happen to run as.
	if err := os.Mkdir(tokenFileOf(baseDir), 0700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	code, out := runTheCommandMode(t, baseDir, "config-get", commandArgURL, url, commandArgOut, filepath.Join(t.TempDir(), "none"))

	if code == 0 {
		t.Fatalf("config-get with an unreadable session file ended with the code of a command that worked, want a failure: %s", out)
	}

	if strings.Contains(out, "Not logged in.") {
		t.Errorf("config-get with an unreadable session file said %q, want the mode to report the file rather than claim there is no session", out)
	}
}

// config-set refuses to apply a file that does not hold a
// configuration
func TestACommandGivenAFileThatIsNotAConfigurationIsRefused(t *testing.T) {
	url := commandTestServer(t)

	baseDir := t.TempDir()

	if code, out := runTheCommandMode(t, baseDir, "login", commandArgURL, url); code != 0 {
		t.Fatalf("login ended with %d: %s", code, out)
	}

	file := filepath.Join(t.TempDir(), "not-a-configuration.json")

	if err := os.WriteFile(file, []byte(`["access","apikeys"]`), 0600); err != nil {
		t.Fatalf("write %s: %v", file, err)
	}

	code, out := runTheCommandMode(t, baseDir, "config-set", commandArgURL, url, commandArgIn, file)

	if code == 0 {
		t.Fatalf("config-set with a file that is not a configuration worked, want it refused: %s", out)
	}

	if !strings.Contains(out, "Invalid Data") {
		t.Errorf("config-set with a file that is not a configuration said %q, want the legacy server's refusal", out)
	}
}

// anAddressNothingAnswersOn is a port with nothing behind it, the
// way a down server looks to a script
func anAddressNothingAnswersOn(t *testing.T) string {
	t.Helper()

	dead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))

	url := dead.URL

	dead.Close()

	return url
}

// commandTestServer is a server answering on a real address: the
// mode reaches servers only over the network
func commandTestServer(t *testing.T) string {
	t.Helper()

	srv, err := app.New(commandTestConfig(t))
	if err != nil {
		t.Fatalf("app.New: %v", err)
	}

	t.Cleanup(func() { srv.Close() })

	if err := srv.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}

	httpServer := httptest.NewServer(srv)

	t.Cleanup(httpServer.Close)

	return httpServer.URL
}

// station search with a limit larger than the total returns everything,
// no station is repeated across pages, and the results match the seeded
// titles.
func runTheCommandMode(t *testing.T, baseDir string, args ...string) (int, string) {
	t.Helper()

	var out bytes.Buffer

	code := run(append([]string{"-base_dir", baseDir, "-cmd"}, args...), &out, noBundlesUnbuilt)

	return code, out.String()
}

// tokenFileOf is where the command mode keeps the session of a deployment with this base directory: inside
// it, named after the executable.
func tokenFileOf(baseDir string) string {
	exePath, err := os.Executable()
	if err != nil {
		exePath = ""
	}

	return filepath.Join(baseDir, filepath.Base(exePath)+".token")
}

// getConfiguration asks a running server for its configuration through the command mode and reports the file
// it wrote, so that a test can see what the server runs with after the mode changed it.
func getConfiguration(t *testing.T, baseDir, url string) string {
	t.Helper()

	out := filepath.Join(t.TempDir(), "configuration")

	if code, console := runTheCommandMode(t, baseDir, "config-get", commandArgURL, url, commandArgOut, out); code != 0 {
		t.Fatalf("config-get ended with %d: %s", code, console)
	}

	return out + ".json"
}

// readConfigurationFile reads back a configuration the command mode wrote.
func readConfigurationFile(t *testing.T, path string) map[string]any {
	t.Helper()

	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}

	defer f.Close()

	var data map[string]any
	if err := json.NewDecoder(f).Decode(&data); err != nil {
		t.Fatalf("read %s: %v", path, err)
	}

	return data
}

// accessNamed finds the access code an operator with this ident is given, or nothing when the server gives
// none.
func accessNamed(t *testing.T, config map[string]any, ident string) map[string]any {
	t.Helper()

	entries, ok := config["access"].([]any)
	if !ok {
		t.Fatalf("the configuration holds %v where its access codes should be", config["access"])
	}

	for _, entry := range entries {
		access, ok := entry.(map[string]any)
		if !ok {
			continue
		}

		if access["ident"] == ident {
			return access
		}
	}

	return nil
}

// the usage text names the login line the mode prints, spelled for the test binary
func TestTheUsageTextNamesTheLoginTheOperatorRuns(t *testing.T) {
	exePath, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}

	baseDir := t.TempDir()

	_, out := runTheCommandMode(t, baseDir, "help")

	if !strings.Contains(out, filepath.Base(exePath)+" -cmd login +password <password>") {
		t.Errorf("the usage text does not show the login with the name of the executable the operator is holding:\n%s", out)
	}

	// The token file the usage text promises is the one the mode actually writes: inside the base
	// directory, named after the executable.
	if !strings.Contains(out, "Default is `"+tokenFileOf(baseDir)+"`") {
		t.Errorf("the usage text does not name the session file the mode keeps, %s:\n%s", tokenFileOf(baseDir), out)
	}
}

// config-get writes the server's whole configuration, secrets
// included, to the file the operator names, and that file
// is created readable and writable by its owner alone.
func TestTheCommandModeCreatesTheConfigurationFileForItsOwnerOnly(t *testing.T) {
	url := commandTestServer(t)

	baseDir := t.TempDir()

	if code, out := runTheCommandMode(t, baseDir, "login", commandArgURL, url); code != 0 {
		t.Fatalf("login ended with %d: %s", code, out)
	}

	named := filepath.Join(t.TempDir(), "configuration")

	if code, out := runTheCommandMode(t, baseDir, "config-get", commandArgURL, url, commandArgOut, named); code != 0 {
		t.Fatalf("config-get ended with %d: %s", code, out)
	}

	info, err := os.Stat(named + ".json")
	if err != nil {
		t.Fatalf("stat %s: %v", named+".json", err)
	}

	if mode := info.Mode().Perm(); mode != 0600 {
		t.Errorf("config-get created %s with mode %o, want 0600: the file holds the signing secret and the database password", named+".json", mode)
	}
}

// The command mode ends a request the server never answers: against a server
// that accepts the connection, reads what the client sends, and never answers,
// the mode's bound cuts the request and the mode ends with the failure, the
// operator told of it. The bound the test sets is the mechanism under test,
// not the production number — the wiring test that follows pins the number
// the mode runs with in the field.
func TestTheCommandModeCutsARequestTheServerNeverAnswers(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("stand up the listener that answers nothing: %v", err)
	}

	defer listener.Close()

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}

			go func() {
				defer conn.Close()

				buf := make([]byte, 4096)

				for {
					if _, err := conn.Read(buf); err != nil {
						return
					}
				}
			}()
		}
	}()

	config := &Config{
		Command: commandLogin,
		CommandArgs: []string{
			commandLogin,
			commandArgURL, "http://" + listener.Addr().String(),
			commandArgPassword, "rdio-scanner",
		},
	}

	config.BaseDir = t.TempDir()

	out := &bytes.Buffer{}

	cmd := newCommand(config, "", func(string) string { return "" }, out)
	cmd.requestTimeout = 500 * time.Millisecond

	done := make(chan int, 1)

	go func() {
		done <- cmd.do(commandLogin)
	}()

	select {
	case code := <-done:
		if code != 1 {
			t.Errorf("the mode ended with %d against a server that never answered, want the code of a failure: %s", code, out.String())
		}

		if text := out.String(); !strings.Contains(text, "timeout") && !strings.Contains(text, "deadline") {
			t.Errorf("the mode says nothing of the cut request:\n%s", text)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the mode held a server that accepted and never answered: no bound cut the request")
	}
}

// The mode built for the field carries the production request bound: the
// bound the command runs with is the one it was built with, not a scaled
// stand-in a test left behind.
func TestTheCommandModeCarriesTheProductionRequestBound(t *testing.T) {
	config := &Config{}
	config.BaseDir = t.TempDir()

	cmd := newCommand(config, "", func(string) string { return "" }, io.Discard)

	if cmd.requestTimeout != commandRequestTimeout {
		t.Errorf("the mode carries a %v request bound, want the production bound %v", cmd.requestTimeout, commandRequestTimeout)
	}
}
