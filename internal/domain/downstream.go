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

package domain

import (
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strings"
)

// Downstream is another Rdio Scanner server this one re-posts its calls to, and the
// scope of systems and talkgroups whose calls get re-posted.
type Downstream struct {
	ID       uint64
	Apikey   string
	Disabled bool
	Order    uint
	Scope    AccessScope
	URL      string
}

// ApplyMap reads a downstream out of an administrator configuration payload. As with an
// access and an apikey, omitting the systems key clears the scope — and a downstream
// with no scope forwards nothing, which is how the legacy server behaves.
func (downstream Downstream) ApplyMap(m map[string]any) Downstream {
	if v, ok := m["id"].(float64); ok {
		downstream.ID = uint64(v)
	}

	if v, ok := m["apikey"].(string); ok {
		downstream.Apikey = v
	}

	if v, ok := m["disabled"].(bool); ok {
		downstream.Disabled = v
	}

	if v, ok := m["order"].(float64); ok {
		downstream.Order = uint(v)
	}

	downstream.Scope, _ = ParseAccessScope(m["systems"])

	if v, ok := m["url"].(string); ok {
		downstream.URL = v
	}

	return downstream
}

// Accepts reports whether this downstream should receive a given call. A disabled
// downstream receives nothing, and so does one with no scope.
func (downstream Downstream) Accepts(call Call) bool {
	if downstream.Disabled {
		return false
	}

	return downstream.Scope.Grants(call)
}

// Forwards reports whether there is anything to forward to: a downstream with no URL
// cannot be posted to.
func (downstream Downstream) Forwards() bool {
	return !downstream.Disabled && downstream.URL != ""
}

// Downstreams is the server's list of downstream servers.
type Downstreams []Downstream

// Validate reports the first reason the list cannot be stored. The forwarder
// posts recordings and the apikey to the address the administrator typed, so
// only http and https are accepted: a foreign scheme or a redirect must not be
// able to carry the recording elsewhere. An empty address forwards nothing.
func (downstreams Downstreams) Validate() error {
	for _, downstream := range downstreams {
		if err := downstream.Validate(); err != nil {
			return err
		}
	}

	return nil
}

// Validate reports the first reason this downstream's address cannot be posted to. The
// refusals name the address the way the server may write it down — the password masked —
// since the error text can travel into a log line, and the log line never names the
// credential.
func (downstream Downstream) Validate() error {
	if len(downstream.URL) == 0 {
		return nil
	}

	parsed, err := url.Parse(downstream.URL)
	if err != nil {
		// The parser's own error carries the address exactly as it was typed,
		// password and all: the report names the address with the password
		// masked, and the parser's reason for refusing it after.
		var parseErr *url.Error
		if errors.As(err, &parseErr) {
			return fmt.Errorf("the downstream address %s is not an address: %s", RedactedAddress(downstream.URL), parseErr.Err.Error())
		}

		return fmt.Errorf("the downstream address %s is not an address", RedactedAddress(downstream.URL))
	}

	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return fmt.Errorf("the downstream address %s must be an http or https address", RedactedAddress(downstream.URL))
	}

	// An http address with no host names no server: there is nothing to post to.
	if parsed.Host == "" {
		return fmt.Errorf("the downstream address %s must name a server to post to", RedactedAddress(downstream.URL))
	}

	return nil
}

// RedactedAddress returns the address as the server may write it down: the password it
// carries is masked, and the rest of it — the scheme, the user, the host, the path —
// survives, so a log line can name the address a call was posted to without naming the
// credential posted with it. An address the parser cannot read is masked by hand, since
// the parser's own redaction needs the address it refused.
func RedactedAddress(address string) string {
	if parsed, err := url.Parse(address); err == nil {
		return parsed.Redacted()
	}

	prefix := ""
	rest := address

	if i := strings.Index(address, "://"); i >= 0 {
		prefix = address[:i+3]
		rest = address[i+3:]
	}

	authority := rest
	suffix := ""

	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		authority = rest[:i]
		suffix = rest[i:]
	}

	at := strings.LastIndex(authority, "@")
	if at < 0 {
		return address
	}

	// A userinfo section with no colon carries a user and no password: nothing to hide.
	colon := strings.Index(authority[:at], ":")
	if colon < 0 {
		return address
	}

	return prefix + authority[:colon+1] + "xxxxx" + authority[at:] + suffix
}

// ApplyList replaces the whole list with an administrator payload.
func (downstreams Downstreams) ApplyList(list []any) Downstreams {
	out := Downstreams{}

	for _, item := range list {
		if m, ok := item.(map[string]any); ok {
			out = append(out, Downstream{}.ApplyMap(m))
		}
	}

	return out
}

// Ordered returns the downstreams sorted by their display order.
func (downstreams Downstreams) Ordered() Downstreams {
	out := append(Downstreams{}, downstreams...)

	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Order < out[j].Order
	})

	return out
}

// Accepting reports the downstreams that should receive a given call.
func (downstreams Downstreams) Accepting(call Call) Downstreams {
	out := Downstreams{}

	for _, downstream := range downstreams {
		if downstream.Forwards() && downstream.Accepts(call) {
			out = append(out, downstream)
		}
	}

	return out
}
