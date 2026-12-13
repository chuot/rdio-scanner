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

package app

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"rdio-scanner/internal/application"
	"rdio-scanner/internal/application/ports"
	"rdio-scanner/internal/domain"
	"rdio-scanner/internal/infrastructure/dirwatch"
	"rdio-scanner/internal/infrastructure/tokens"
	"rdio-scanner/internal/presentation/common/upgrade"
	mcpbackend "rdio-scanner/internal/presentation/mcp/backend"
	scannerbackend "rdio-scanner/internal/presentation/scanner/backend"
)

const pruneInterval = time.Hour

// RequestDeadline is the bound the composition root puts on an ordinary request. It is
// exported because the acceptance journeys weigh their properties against it: the bound
// they exercise is the bound the wiring tests, and no journey carries a copy of it.
const RequestDeadline = 25 * time.Second

const streamDeadline = 10 * time.Minute

const pruneDeadline = 5 * time.Minute

func withRequestDeadline(next http.Handler, at time.Duration) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), at)
		defer cancel()

		answered := &deadlineAnswer{w: w}

		finished := make(chan struct{})

		go func() {
			defer func() {
				if problem := recover(); problem != nil {
					answered.panic = problem
				}

				close(finished)
			}()

			next.ServeHTTP(answered, r.WithContext(ctx))
		}()

		select {
		case <-finished:
			if answered.panic != nil {
				panic(answered.panic)
			}

			return
		case <-ctx.Done():
		}

		if answered.refuseDeadline() {
			w.WriteHeader(http.StatusServiceUnavailable)
			io.WriteString(w, "the request could not be finished in time")

			return
		}

		<-finished

		if answered.panic != nil {
			panic(answered.panic)
		}
	})
}

func withSubtreeDeadlines(routes http.Handler, streams http.Handler, streamAt, requestAt time.Duration) http.Handler {
	tree := http.NewServeMux()

	if streams != nil {
		bounded := clearWriteDeadline(withRequestDeadline(streams, streamAt))

		tree.Handle(mcpbackend.EndpointPath, bounded)
		tree.Handle(mcpbackend.EndpointPath+"/", bounded)
	}

	tree.Handle("/", withRequestDeadline(routes, requestAt))

	return tree
}

// securityHeaders are the response headers every answer carries, whatever answers it:
// the policy the two applications are built under, the frame and sniffing guards, and
// the referrer bound. The policy holds each source to what the applications actually
// load: scripts, styles, and images from the same origin, with inline styles for the
// widths the dashboard sets on its own elements, data: images for the one graphic a
// stylesheet draws inline, and same-origin connections for the API and the listener
// socket. A page never frames this server, a form never leaves it, and no object is
// ever embedded.
var securityHeaders = map[string]string{
	"Content-Security-Policy": "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
		"img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'self'; " +
		"form-action 'self'; object-src 'none'",
	"X-Frame-Options":        "DENY",
	"X-Content-Type-Options": "nosniff",
	"Referrer-Policy":        "same-origin",
}

// withSecurityHeaders puts the headers every answer carries on every answer: the API
// endpoints, both application shells, the assistant endpoint, and the socket upgrades
// alike. They are set before the handler runs and the deadline wrapper passes the
// header map through, so an answer the handler writes carries them with it.
func withSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for header, value := range securityHeaders {
			w.Header().Set(header, value)
		}

		next.ServeHTTP(w, r)
	})
}

// clearWriteDeadline lifts the listener's write deadline for the handler's
// lifetime. The listener's write timeout is an absolute per-request bound — set
// once when the request is read and never reset per write — and a session stream
// held past it is cut at the transport layer, so the endpoint's subtree runs its
// streams with the deadline cleared and under the stream's own bound alone. The
// listener's setting comes back when the handler returns, and the connection is
// never left without it.
func clearWriteDeadline(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		controller := http.NewResponseController(w)

		if err := controller.SetWriteDeadline(time.Time{}); err != nil {
			// A writer carrying no deadline — the in-memory transports the tests
			// stand up — has nothing to clear, and the stream runs under its own
			// bound alone.
			next.ServeHTTP(w, r)

			return
		}

		defer func() {
			// The listener's write timeout, from this moment: whatever the
			// connection writes after this handler runs under the listener's own
			// setting again.
			_ = controller.SetWriteDeadline(time.Now().Add(httpTimeout))
		}()

		next.ServeHTTP(w, r)
	})
}

// deadlineAnswer is the response writer the deadline middleware hands the handler,
// passing everything through to the server's own writer, including the hijack the
// websocket endpoints take, while watching what has arrived.
type deadlineAnswer struct {
	w        http.ResponseWriter
	mu       sync.Mutex
	answered bool // the handler began answering, or took over its connection
	refused  bool // the deadline answered

	panic any
}

// refuseDeadline writes the deadline's failure if nothing has answered yet,
// and reports whether it wrote it.
func (d *deadlineAnswer) refuseDeadline() bool {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.answered {
		return false
	}

	d.refused = true

	return true
}

func (d *deadlineAnswer) Header() http.Header { return d.w.Header() }

func (d *deadlineAnswer) WriteHeader(code int) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.refused {
		return // the deadline answered; the handler's late answer is dropped
	}

	d.answered = true

	d.w.WriteHeader(code)
}

func (d *deadlineAnswer) Write(b []byte) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.refused {
		return len(b), nil
	}

	d.answered = true

	return d.w.Write(b)
}

func (d *deadlineAnswer) Flush() {
	if flusher, ok := d.w.(http.Flusher); ok {
		flusher.Flush()
	}
}

// Hijack lets the websocket endpoints take the connection through this writer,
// the whole reason this middleware is not the standard library's.
func (d *deadlineAnswer) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	d.answered = true

	return d.w.(http.Hijacker).Hijack()
}

var (
	_ http.ResponseWriter = (*deadlineAnswer)(nil)
	_ http.Hijacker       = (*deadlineAnswer)(nil)
	_ http.Flusher        = (*deadlineAnswer)(nil)
)

// consoleLog is where the server writes the lines it says out loud: the startup
// lines an operator reads and the lines the endpoints say about a connection
// they could not take over. They are not the server's log and never go into it,
// written in the shape the legacy server's console wrote them.
type consoleLog struct {
	logger *log.Logger
}

func newConsoleLog(out io.Writer) *consoleLog {
	return &consoleLog{logger: log.New(out, "", log.LstdFlags)}
}

func (console *consoleLog) println(a ...any) {
	console.logger.Println(a...)
}

func (console *consoleLog) printf(format string, a ...any) {
	console.logger.Printf(format, a...)
}

// Write lets the console stand in for the plain writer the websocket endpoints
// write whole lines to, since what they say is already a finished line and a
// logger handed a finished line would say it twice.
func (console *consoleLog) Write(b []byte) (int, error) {
	console.logger.Print(strings.TrimRight(string(b), "\n"))

	return len(b), nil
}

// renderLogEntry is the operator's copy of a stored entry: the level it is filed
// under, the part of the server that wrote it, then what happened. This is the
// shape an operator greps for in the system journal. It is a rendering and not
// what the log view holds, so filtering never depends on how one copy is printed.
func renderLogEntry(level string, source domain.LogSource, message string) string {
	return level + " " + string(source) + ": " + message
}

// Echo is the terminal's copy of a log entry. The legacy server's console copy is
// the message on its own, with the moment in front and no level, so an operator
// watching a terminal saw the same line for an info and an error.
func (console *consoleLog) Echo(level string, source domain.LogSource, message string) {
	console.println(renderLogEntry(level, source, message))
}

var _ LogEcho = (*consoleLog)(nil)

// loggedEvents is the server's log and the operator's copy of it. The legacy
// server wrote every entry to the console as well as into the log view, unless
// it ran as a service, which took the line instead. The line is said before the
// entry is stored, and a log that cannot be stored does not take the line back.
type loggedEvents struct {
	logs ports.LogRepository
	echo LogEcho
}

var _ ports.LogRepository = (*loggedEvents)(nil)

func (events *loggedEvents) AppendLog(ctx context.Context, entry domain.LogEntry) error {
	events.echo.Echo(entry.Level, entry.Source, entry.Message)

	return events.logs.AppendLog(ctx, entry)
}

func (events *loggedEvents) SearchLogs(ctx context.Context, search domain.LogSearch) (ports.LogSearchPage, error) {
	return events.logs.SearchLogs(ctx, search)
}

func (events *loggedEvents) DeleteLogsBefore(ctx context.Context, before time.Time) (int, error) {
	return events.logs.DeleteLogsBefore(ctx, before)
}

// listenerSettings answers what the server requires of listeners, from the
// configuration in effect, asked at the moment of the question so the answer
// comes from the access list as it is now.
type listenerSettings struct {
	accesses ports.AccessRepository
	options  ports.OptionsRepository
}

var _ scannerbackend.ServerSettings = (*listenerSettings)(nil)

func (settings *listenerSettings) Settings() scannerbackend.Settings {
	ctx := context.Background()

	options, err := settings.options.ReadOptions(ctx)
	if err != nil {
		// A server that cannot read its own options has nothing to report about itself,
		// so it answers with the shipped defaults, the least surprising thing to give
		// and not a lie about a fresh deployment.
		options = domain.DefaultOptions()
	}

	accesses, err := settings.accesses.AllAccesses(ctx)
	if err != nil {
		// Not knowing who is allowed is not the same as everybody being allowed, but it
		// is not a reason to turn every listener away: an unreadable access list is a
		// broken deployment, and the log view is where that becomes visible.
		return settingsOf(options, false)
	}

	return settingsOf(options, accesses.Restricted())
}

func settingsOf(options domain.Options, restricted bool) scannerbackend.Settings {
	return scannerbackend.Settings{
		Branding:   options.Branding,
		Email:      options.Email,
		MaxClients: options.MaxClients,
		Restricted: restricted,
	}
}

// optionsSecrets hands the token adapter the signing secret the server is running
// with, read when a token is made rather than remembered, and an options read
// that fails is reported instead of answered with an empty string.
type optionsSecrets struct {
	options ports.OptionsRepository
}

var _ tokens.Secrets = optionsSecrets{}

func (secrets optionsSecrets) Secret() (string, error) {
	options, err := secrets.options.ReadOptions(context.Background())
	if err != nil {
		// The failure is reported, not answered with the empty string: Issue fails beside
		// it, and the login handler's existing failure report is the one log entry the
		// operator reads.
		return "", fmt.Errorf("tokens: reading the signing secret: %w", err)
	}

	return options.Secret, nil
}

// ingestSink hands a call a directory watcher found to the use case that decides
// what to do with it, discarding the outcome for the same reason the watcher
// discards the error: nobody waits for an answer about a file that appeared.
type ingestSink struct {
	ingest *application.IngestCallHandler
}

var _ dirwatch.IngestSink = (*ingestSink)(nil)

func (sink *ingestSink) IngestCall(ctx context.Context, call domain.Call) error {
	_, err := sink.ingest.Handle(ctx, application.IngestCallCommand{Call: call})

	return err
}

// listenerChanges is what the hub tells when the number of listeners is no longer
// what it was. The hub and the debouncer need each other, and the composition
// root breaks the circle by giving the hub a forwarder first.
type listenerChanges struct {
	debouncer *application.ListenerCountDebouncer
}

var _ scannerbackend.ListenerChanges = (*listenerChanges)(nil)

func (changes *listenerChanges) ListenerChanged() {
	if changes.debouncer == nil {
		return
	}

	changes.debouncer.ListenerChanged()
}

// catchAll routes a request that is not an API call: one that asks to become a
// listener connection goes to the listener endpoint, everything else to the
// application the binary carries, decided by the upgrade header alone.
func catchAll(listener http.Handler, app http.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if upgrade.Wanted(r) {
			listener.ServeHTTP(w, r)

			return
		}

		app.ServeHTTP(w, r)
	}
}

// mcpSessionIDHeader names the header the MCP Streamable HTTP transport
// carries on every request that belongs to an established session. The SDK
// keeps its own copy of the name unexported, so the gate names it itself.
const mcpSessionIDHeader = "Mcp-Session-Id"

// mcpSwitch gates the assistant endpoint by the switch in the MCP Server section:
// every request reads the stored settings, and the surface answers only while the
// switch is on, so a save takes effect the moment it lands and needs no restart
// either way. A switch that is off leaves /mcp answering as any unmatched path
// does, through the same fallback the catch-all routes to. A store that cannot be
// read is a transient failure, not a switch that is off: a request that carries a
// session ID is answered with a status the MCP client treats as transient and
// keeps its connection for, so the session survives the window the store could
// not be read, while a request without one keeps the fallback's answer and a
// probe still cannot tell whether the path exists.
func mcpSwitch(settings ports.McpSettingsStore, surface, fallback http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		stored, err := settings.ReadMcpSettings(r.Context())
		if err == nil && stored.Enabled {
			surface.ServeHTTP(w, r)

			return
		}

		if err != nil && r.Header.Get(mcpSessionIDHeader) != "" {
			// The client treats 503 as a transient failure: the connection stays
			// open, the session survives the window the store could not be read,
			// and the session's next request is answered once the store answers.
			w.WriteHeader(http.StatusServiceUnavailable)

			return
		}

		fallback.ServeHTTP(w, r)
	})
}

// serveApplications registers the two applications the binary carries and the
// paths they are served from. The scanner path is also the listener path, told
// apart by the upgrade header. The admin app keeps its own subtree, and /admin
// itself is left unregistered so the subtree redirect resolves its relative URLs.
func serveApplications(mux *http.ServeMux, listener, scannerApp, adminApp http.Handler) {
	mux.HandleFunc("/", catchAll(listener, scannerApp))
	mux.HandleFunc("/admin/", catchAll(listener, adminApp))
}

// pruneHourly reproduces the legacy scheduler: a pruning an hour, each reading
// the retention configured at the moment it runs, a failure reported in the log
// view and otherwise forgotten. It uses a fresh timer after each pruning, and
// cancelling ends the whole schedule, taking the scheduler so the schedule tests.
func pruneHourly(scheduler ports.Scheduler, prune pruneRunner) *hourlyPruning {
	schedule := &hourlyPruning{scheduler: scheduler, prune: prune}

	schedule.next()

	return schedule
}

// pruneRunner is the retention pass as the schedule sees it: the schedule runs
// the pass and nothing else, and the seam is what lets a test record the context
// the pass ran under, where the deadline is visible.
type pruneRunner interface {
	Handle(ctx context.Context, cmd application.PruneOldCallsCommand) (application.PruneOldCallsResult, error)
}

var _ pruneRunner = (*application.PruneOldCallsHandler)(nil)

// hourlyPruning is the server's retention schedule.
type hourlyPruning struct {
	scheduler ports.Scheduler
	prune     pruneRunner

	mutex   sync.Mutex
	pending ports.Timer
	stopped bool
}

var _ ports.Timer = (*hourlyPruning)(nil)

// next puts the next pruning on the scheduler, unless the schedule has been ended.
func (schedule *hourlyPruning) next() {
	timer := schedule.scheduler.Schedule(pruneInterval, func() {
		// The pass runs under the deadline: a pass blocked on a database that does not
		// answer stops at its bound, the next hour always arrives, and the failure is
		// already in the log view for the legacy scheduler to keep going past.
		ctx, cancel := context.WithTimeout(context.Background(), pruneDeadline)
		defer cancel()

		_, _ = schedule.prune.Handle(ctx, application.PruneOldCallsCommand{})

		schedule.next()
	})

	schedule.mutex.Lock()
	defer schedule.mutex.Unlock()

	if schedule.stopped {
		timer.Cancel()

		return
	}

	schedule.pending = timer
}

// Cancel ends the schedule: the pruning that is waiting is abandoned, and no further hour is scheduled.
func (schedule *hourlyPruning) Cancel() {
	schedule.mutex.Lock()
	defer schedule.mutex.Unlock()

	schedule.stopped = true

	if schedule.pending != nil {
		schedule.pending.Cancel()
	}
}
