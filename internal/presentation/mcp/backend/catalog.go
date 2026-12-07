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

package backend

import (
	"fmt"
	"slices"
)

// This file is the surface's inventory: every capability it registers, who
// may reach it, what it changes, and the entry point its answer comes
// from. A capability not listed here is one nobody reviewed.

// Kind is what shape a capability takes.
type Kind string

const (
	// KindTool is a capability an assistant calls with arguments and gets an answer from.
	KindTool Kind = "tool"

	// KindResource is a capability an assistant reads by URI, with no arguments at all.
	KindResource Kind = "resource"

	// KindTemplate is a resource an assistant reads by a URI it fills in, for a dataset too large
	// and too paged to be one resource.
	KindTemplate Kind = "resource-template"

	// KindPrompt is a standing question an operator starts a session with.
	KindPrompt Kind = "prompt"
)

// Effect is what a capability does to the deployment when it is used.
type Effect string

const (
	// EffectRead changes nothing.
	EffectRead Effect = "read"

	// EffectWrite changes something, and is reversible by the same surface.
	EffectWrite Effect = "write"

	// EffectDestructive removes something. The surface says so in its
	// annotations, and the assistant is expected to confirm first.
	EffectDestructive Effect = "destructive"
)

// Reach is who the gate lets in front of a capability.
type Reach int

const (
	// ReachReadonly is in front of both tiers: an access code, an administrator's session, and an
	// anonymous caller on a deployment that lists no access codes.
	ReachReadonly Reach = iota

	// ReachAdministrator stands behind the administrator's credential and nothing else.
	ReachAdministrator
)

// Capability is one entry of the inventory.
type Capability struct {
	// Name is the name the protocol carries: the tool name, the resource URI, the prompt name.
	Name string

	// Description is the words the surface registers for this capability, the
	// words the command list serves. The tests keep it in step with the
	// registration, so the page never carries words the surface no longer speaks.
	Description string

	// Kind is the shape it takes.
	Kind Kind

	// Reach is who may use it.
	Reach Reach

	// Effect is what using it does.
	Effect Effect

	// Endpoints are the documented entry points its answer is built from, named
	// as the OpenAPI document names them. The reserved listener and
	// administrator sockets are not in this inventory.
	Endpoints []string
}

// String is the inventory line an operator reads.
func (c Capability) String() string {
	return fmt.Sprintf("%s %s (%s, %s) from %v", c.Kind, c.Name, c.Reach, c.Effect, c.Endpoints)
}

// Reach is the reach of a capability in words, for the inventory line.
func (r Reach) String() string {
	if r == ReachAdministrator {
		return "administrator only"
	}

	return "read-only tier and administrator"
}

// capabilityCatalog is the inventory of every capability the surface
// registers, and the tests keep the two in step: an unregistered entry is
// an unkept promise, an unlisted capability is an unreviewed one.
var capabilityCatalog = []Capability{
	{
		Name:      "search_calls",
		Kind:      KindTool,
		Reach:     ReachReadonly,
		Effect:    EffectRead,
		Endpoints: []string{"POST /api/calls/search"},
		Description: "One page of recorded calls, filtered by system, talkgroup, group label, tag label, day, paging, and sort " +
			"direction. Every filter is an argument of this tool; there is no per-filter sibling to choose between. The " +
			"answer is the page itself: the total the filters match, the earliest and latest call they match, the rows, " +
			"oldest or newest first, and the page as this server applied it, so the next page can be asked for by " +
			"adding that page size to the offset. A filter naming something outside what this caller may see answers an " +
			"empty page, the same answer a history with nothing in it gets. Built from POST /api/calls/search, the " +
			"entry point a listener's own history search uses.",
	},
	{
		Name:      "get_call",
		Kind:      KindTool,
		Reach:     ReachReadonly,
		Effect:    EffectRead,
		Endpoints: []string{"GET /api/calls/{callId}", "GET /api/calls/{callId}/audio"},
		Description: "Everything one recorded call carries except its recording: the system and talkgroup it ran on, when it " +
			"began, how long its recording lasts, the channel type, the site, the units heard on it, the talkgroups it " +
			"was patched to, and where its recording is served from. The recording itself is not in the answer: " +
			"audioUrl names the entry point that serves it, so the answer stays small and the bytes are fetched on " +
			"their own. A call this caller may not see is answered exactly as a call that is not there. Built from GET " +
			"/api/calls/{callId}; the recording is served by GET /api/calls/{callId}/audio.",
	},
	{
		Name:      "list_systems",
		Kind:      KindTool,
		Reach:     ReachReadonly,
		Effect:    EffectRead,
		Endpoints: []string{"GET /api/admin/config/{section}"},
		Description: "The references every other capability asks for: system, talkgroup, site, and unit identifiers, with their " +
			"labels. The list is projected through what this caller is allowed to see, so an access code that names two " +
			"systems sees those two and nothing else, and an administrator sees the whole configuration. Read this " +
			"before searching: a reference an assistant invented answers as an empty page. Built from the systems " +
			"section of GET /api/admin/config/{section}, projected through this caller's reach.",
	},
	{
		Name:      versionURI,
		Kind:      KindResource,
		Reach:     ReachReadonly,
		Effect:    EffectRead,
		Endpoints: []string{"GET /api/admin/config/{section}"},
		Description: "The version the server reports, whether it thinks it is running in a container, and whether the " +
			"administrator credential still needs to be replaced.",
	},
	{
		Name:      systemsURI,
		Kind:      KindResource,
		Reach:     ReachReadonly,
		Effect:    EffectRead,
		Endpoints: []string{"GET /api/admin/config/{section}"},
		Description: "The references every other capability names its filters with, projected through what this caller is " +
			"allowed to see: an access code that names two systems sees those two and nothing else, an administrator " +
			"sees the whole configuration. Read this before searching: a reference an assistant invented answers as an " +
			"empty page.",
	},
	{
		Name:      callURITemplate,
		Kind:      KindTemplate,
		Reach:     ReachReadonly,
		Effect:    EffectRead,
		Endpoints: []string{"POST /api/calls/search"},
		Description: "One talkgroup on one system, narrowed to one day when the date argument is given, newest first. Fill the " +
			"arguments from the systems projection. A slice naming a system outside what this caller may see answers " +
			"the empty slice, the same answer a talkgroup with nothing recorded gets. Use the search tool when the " +
			"slice is not enough: it takes every filter the history accepts.",
	},
	{
		Name:      "inspect_system",
		Kind:      KindTool,
		Reach:     ReachAdministrator,
		Effect:    EffectRead,
		Endpoints: []string{"GET /api/admin/config", "GET /api/admin/alerts"},
		Description: "A summary of this deployment: its version, whether it runs in a container, how many systems, talkgroups, " +
			"sites, units, groups, tags, access codes, upload credentials, watched directories, and downstream servers " +
			"it holds, how many watched directories and downstreams are disabled, the prune horizon, the listener " +
			"ceiling, whether recordings are converted and duplicates detected, whether the administrator password " +
			"still needs changing, and the alert sequences the server carries. Read this before changing anything: it " +
			"is a summary built from the configuration and the alert sequences, not the configuration document. " +
			"Composed from GET /api/admin/config and GET /api/admin/alerts.",
	},
	{
		Name:      "search_logs",
		Kind:      KindTool,
		Reach:     ReachAdministrator,
		Effect:    EffectRead,
		Endpoints: []string{"POST /api/admin/logs"},
		Description: "One page of the server's own log, filtered by severity, subsystem, a substring of the message, and day, " +
			"with paging and sort direction. Every filter is an argument of this one tool; there is no per-filter " +
			"sibling to choose between. The answer is the page: the total the filters match, the earliest and latest " +
			"instant they match, the criteria as this server applied them, and the entries. The subsystem filter takes " +
			"the names the server files entries under, and a name outside that vocabulary is reported, not ignored. " +
			"Answers POST /api/admin/logs.",
	},
	{
		Name:      "explain_error",
		Kind:      KindTool,
		Reach:     ReachAdministrator,
		Effect:    EffectRead,
		Endpoints: []string{"POST /api/admin/logs"},
		Description: "One line of the log, the lines the same subsystem wrote that day in order on both sides of it, and the " +
			"lines the other subsystems wrote in the same window, grouped by subsystem. A single line is almost never " +
			"the cause: the answer is the neighbourhood. Name the line by its subsystem, a substring of its message, " +
			"and its day. The subsystem's own lines come back oldest first, so what led up to the line and what " +
			"followed it are both there. Composed from POST /api/admin/logs, asked three times: the line, the " +
			"subsystem's own day, and the same day across every subsystem.",
	},
	{
		Name:      "analyze_health",
		Kind:      KindTool,
		Reach:     ReachAdministrator,
		Effect:    EffectRead,
		Endpoints: []string{"POST /api/admin/logs", "GET /api/admin/config"},
		Description: "One day of the deployment read as a whole: the warning and error lines counted per subsystem, the server's " +
			"own restart markers, the watched directories and downstream servers that are switched off, the retention " +
			"horizon, the listener ceiling, the version, and the server's notice that the administrator password still " +
			"needs changing — assembled into the findings that need a decision. Composed from POST /api/admin/logs, " +
			"asked once per severity and once for the restart markers, and from GET /api/admin/config. No single entry " +
			"point answers this question.",
	},
	{
		Name:   "diagnose_feed_problem",
		Kind:   KindTool,
		Reach:  ReachReadonly,
		Effect: EffectRead,
		Endpoints: []string{
			"POST /api/calls/search",
			"POST /api/admin/logs",
			"GET /api/admin/config/{section}",
		},
		Description: "One talkgroup on one system read from every side at once: its last recorded call and how many it has, the " +
			"log lines naming it in the day reviewed, the system's own delay, auto-populate, and blacklist count, the " +
			"watched directories feeding that system and whether they are switched off, and the downstream servers " +
			"whose scope forwards it. Composed from POST /api/calls/search, POST /api/admin/logs, and GET " +
			"/api/admin/config/{section}. An access-code caller gets the same question for the talkgroups its code " +
			"grants, and the log view and the configuration it cannot see are named as unavailable, not left out. A " +
			"talkgroup outside what this caller may see is answered as a talkgroup with nothing recorded.",
	},
	{
		Name:   "manage_config",
		Kind:   KindTool,
		Reach:  ReachAdministrator,
		Effect: EffectWrite,
		Endpoints: []string{
			"GET /api/admin/config/{section}",
			"PUT /api/admin/config/{section}",
			"GET /api/admin/config/systems/{systemId}/{sites|talkgroups|units}",
			"PUT /api/admin/config/systems/{systemId}/{sites|talkgroups|units}",
		},
		Description: "Change one section of this server's configuration, or one level of one system, as a whole-section replace: " +
			"the payload is the section as it should be after the change, in the shape the configuration endpoints " +
			"take. The tool reads the section as it is, works out the entries it will add, change, and remove, shows " +
			"them, and asks the operator to confirm; it writes only in the confirmed round, and a submission that " +
			"changes nothing asks nothing and writes nothing. A section replace deletes the entries the payload does " +
			"not carry, and the ask names them. For the settings, the server's own save resets every setting a " +
			"submission does not name to its default, and the ask names those too. Credentials the change touches are " +
			"masked in the answer. Reads and writes GET and PUT /api/admin/config/{section}, and GET and PUT " +
			"/api/admin/config/systems/{systemId}/{sites|talkgroups|units}.",
	},
	{
		Name:      "manage_access_user",
		Kind:      KindTool,
		Reach:     ReachAdministrator,
		Effect:    EffectWrite,
		Endpoints: []string{"GET /api/admin/config/{access}", "POST /api/admin/user-add", "POST /api/admin/user-remove"},
		Description: "Add a listener access code, or remove every code carrying one identity. The add form names the identity, " +
			"the systems and talkgroups the code is entitled to, and optionally when it stops working, how many " +
			"listeners it lets in at once, its display order, and the code itself; when no code is named the server " +
			"generates one, and no answer of this tool carries a code — the operator reads it from the administrator's " +
			"access page. The remove form deletes every code sharing the identity, and the ask names each one that will " +
			"go. Both forms show the change and ask the operator first, and write only in the confirmed round. Reads " +
			"GET /api/admin/config/{access}, and writes POST /api/admin/user-add and POST /api/admin/user-remove.",
	},
	{
		Name:      "rotate_admin_password",
		Kind:      KindTool,
		Reach:     ReachAdministrator,
		Effect:    EffectWrite,
		Endpoints: []string{"POST /api/admin/password"},
		Description: "Replace the credential an administrator signs in with. Every open administrator session stops working the " +
			"moment it is replaced, and the operator has to sign in again. The tool shows what it is about to do, asks " +
			"the operator to confirm, and writes only in the confirmed round; the new credential is never repeated in " +
			"the answer. A current credential is compared only when the caller names one, which is what this server's " +
			"credential change does. Writes POST /api/admin/password.",
	},
	{
		Name:      optionsURI,
		Kind:      KindResource,
		Reach:     ReachAdministrator,
		Effect:    EffectRead,
		Endpoints: []string{"GET /api/admin/config/{section}"},
		Description: "The options section as this server runs it: branding, the listener ceiling, the retention horizon, audio " +
			"conversion, duplicate detection, auto-populate, and the server's notice that the administrator password " +
			"still needs changing. The session-signing secret and the password hash are not in the answer: they are " +
			"marked as masked. Changing an option is done with the configuration tool, not by reading this.",
	},
	{
		Name:      configSystemsURI,
		Kind:      KindResource,
		Reach:     ReachAdministrator,
		Effect:    EffectRead,
		Endpoints: []string{"GET /api/admin/config/{section}"},
		Description: "Every system with its talkgroups, sites, and units under it, as this server holds them. The whole tree is " +
			"long: an assistant that needs one system's talkgroups reads the level template beside this one, and an " +
			"assistant that needs the references to name filters reads the caller's own projection.",
	},
	{
		Name:      groupsURI,
		Kind:      KindResource,
		Reach:     ReachAdministrator,
		Effect:    EffectRead,
		Endpoints: []string{"GET /api/admin/config/{section}"},
		Description: "The groups this server sorts talkgroups into, with the alert and the display hint each one carries. A " +
			"search by group label stands for the talkgroups of that label the caller may see.",
	},
	{
		Name:      tagsURI,
		Kind:      KindResource,
		Reach:     ReachAdministrator,
		Effect:    EffectRead,
		Endpoints: []string{"GET /api/admin/config/{section}"},
		Description: "The tags this server sorts talkgroups into, with the alert and the display hint each one carries. A search " +
			"by tag label stands for the talkgroups of that tag the caller may see.",
	},
	{
		Name:      accessURI,
		Kind:      KindResource,
		Reach:     ReachAdministrator,
		Effect:    EffectRead,
		Endpoints: []string{"GET /api/admin/config/{section}"},
		Description: "One row per access code this server entitles: whose code it is, when it stops working, how many listeners " +
			"it lets in at once, and which systems and talkgroups it grants. The code itself is marked as masked: the " +
			"point of reading this inventory is to know which listeners exist and what they may see, and a code " +
			"repeated into a chat log is a leaked credential. An expired code is named as expired against this server's " +
			"own clock.",
	},
	{
		Name:      apikeysURI,
		Kind:      KindResource,
		Reach:     ReachAdministrator,
		Effect:    EffectRead,
		Endpoints: []string{"GET /api/admin/config/{section}"},
		Description: "One row per upload credential this server accepts: which capture tool it belongs to, whether it is " +
			"switched off, and which systems and talkgroups it may upload to. The key itself is marked as masked, for " +
			"the same reason the access codes are.",
	},
	{
		Name:      dirwatchesURI,
		Kind:      KindResource,
		Reach:     ReachAdministrator,
		Effect:    EffectRead,
		Endpoints: []string{"GET /api/admin/config/{section}"},
		Description: "One row per directory this server watches for recordings arriving from another application: the folder, " +
			"the filename mask it matches, the delay before a file is read, whether the source file is deleted, and the " +
			"system, site, and talkgroup the recordings are filed under. A switched-off watch is named as switched off, " +
			"because that is the answer when the history has stopped growing.",
	},
	{
		Name:      downstreamsURI,
		Kind:      KindResource,
		Reach:     ReachAdministrator,
		Effect:    EffectRead,
		Endpoints: []string{"GET /api/admin/config/{section}"},
		Description: "One row per server this server re-posts its recordings to: the address, whether it is switched off, and " +
			"which systems and talkgroups it forwards. The credential it posts with is marked as masked: a forwarder's " +
			"credential is a credential, and this inventory is read to know where recordings go, not to hand the " +
			"credential out.",
	},
	{
		Name:      alertsURI,
		Kind:      KindResource,
		Reach:     ReachAdministrator,
		Effect:    EffectRead,
		Endpoints: []string{"GET /api/admin/alerts"},
		Description: "The named alert sequences this server carries, with the tones each one is made of. They are not " +
			"configuration: nothing here changes them, and every client that shows alerts reads the same set. An alert " +
			"is named by its name in a capture payload.",
	},
	{
		Name:   systemLevelURI,
		Kind:   KindTemplate,
		Reach:  ReachAdministrator,
		Effect: EffectRead,
		Endpoints: []string{
			"GET /api/admin/config/systems/{systemId}/sites",
			"GET /api/admin/config/systems/{systemId}/talkgroups",
			"GET /api/admin/config/systems/{systemId}/units",
		},
		Description: "The talkgroups, the sites, or the units of one system, named by the reference the systems projection names " +
			"it with, and the level's name: talkgroups, sites, or units. A system this server does not hold answers the " +
			"empty list, the same answer a system with nothing under it gets.",
	},
	{
		Name:      logSliceURI,
		Kind:      KindTemplate,
		Reach:     ReachAdministrator,
		Effect:    EffectRead,
		Endpoints: []string{"POST /api/admin/logs"},
		Description: "One severity of the server's own log, narrowed to one day, oldest first: info, warn, or error. A severity " +
			"the server does not file entries under answers the empty slice. Use the log search tool when the slice is " +
			"not enough: it takes the subsystem, the message substring, and the paging the log view accepts.",
	},
	{
		Name:      "daily_health_review",
		Kind:      KindPrompt,
		Reach:     ReachAdministrator,
		Effect:    EffectRead,
		Endpoints: []string{"POST /api/admin/logs", "GET /api/admin/config"},
		Description: "One day of this deployment reviewed as a whole, with the log lines behind the counts read and the findings " +
			"named as the decisions they need.",
	},
	{
		Name:   "troubleshoot_silent_talkgroup",
		Kind:   KindPrompt,
		Reach:  ReachAdministrator,
		Effect: EffectRead,
		Endpoints: []string{
			"POST /api/calls/search",
			"POST /api/admin/logs",
			"GET /api/admin/config/{section}",
		},
		Description: "One talkgroup read from every side at once, and the two fixes worth trying, in the order they are worth " +
			"trying.",
	},
	{
		Name:      "explain_recent_errors",
		Kind:      KindPrompt,
		Reach:     ReachAdministrator,
		Effect:    EffectRead,
		Endpoints: []string{"POST /api/admin/logs"},
		Description: "Each distinct error of the window, explained by what its own subsystem said around it and what the other " +
			"subsystems said in the same window.",
	},
	{
		Name:      "audit_access_codes",
		Kind:      KindPrompt,
		Reach:     ReachAdministrator,
		Effect:    EffectRead,
		Endpoints: []string{"GET /api/admin/config/{section}"},
		Description: "The listener access codes read as an inventory: which ones are expired, which grant everything, which name " +
			"no scope, and where a code's use is answered.",
	},
	{
		Name:      "onboard_listener",
		Kind:      KindPrompt,
		Reach:     ReachAdministrator,
		Effect:    EffectWrite,
		Endpoints: []string{"GET /api/admin/config/{section}", "POST /api/admin/user-add"},
		Description: "The exact write call for a new access code, with the scope spelled out system by system, asked before " +
			"anything is written.",
	},
}

// catalogOf is one capability of the inventory by its protocol name.
func catalogOf(name string) (Capability, bool) {
	for _, capability := range capabilityCatalog {
		if capability.Name == name {
			return capability, true
		}
	}

	return Capability{}, false
}

// Capabilities is the inventory in the order it lists the capabilities. The
// admin's command list answers from this, so the page shows what the surface
// carries, and a copy comes back: the inventory is the surface's own record and
// no caller shapes it.
func Capabilities() []Capability {
	return slices.Clone(capabilityCatalog)
}
