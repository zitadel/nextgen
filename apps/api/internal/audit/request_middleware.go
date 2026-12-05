package audit

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"go.opentelemetry.io/otel/trace"

	"github.com/zitadel/nextgen/api/client"
	"github.com/zitadel/nextgen/internal/api/middleware"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/events"
)

// Untrusted header persist caps (Go's default header limit is ~1 MiB).
const (
	maxEventUserAgentBytes = 1024
	maxEventOriginBytes    = 512
	// maxEventMCPClientBytes bounds each of the clientInfo fields and the
	// revision an MCP client sends, which it chooses.
	maxEventMCPClientBytes = 256
)

type statusCapturingWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusCapturingWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusCapturingWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

func (w *statusCapturingWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (w *statusCapturingWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// WithRequestEventMiddleware enqueues Path A request.api events after the
// handler when project_id is known (authenticated API, public login/flow, or
// POST /projects after the new id is stamped). Probes (livez, readyz) leave
// project_id empty and are skipped.
func WithRequestEventMiddleware(buf *RequestBuffer, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		ctx := WithActorSlot(r.Context())
		r = r.WithContext(ctx)
		sw := &statusCapturingWriter{ResponseWriter: w}
		next.ServeHTTP(sw, r)

		// A request sent on to its home region after authentication is
		// recorded there, where it ran.
		if buf == nil || middleware.RegionForwarded(r.Context()) {
			return
		}
		ac, ok := ActorSlotFromContext(r.Context())
		if !ok || ac == nil || ac.ProjectID == "" {
			return
		}
		// The request's server span is on ctx and still open: the middleware
		// that starts it runs outside this one. A request the sampler dropped
		// starts no span here either, and its event names no trace: there is
		// none to find.
		var traceID string
		if server := trace.SpanContextFromContext(ctx); server.IsSampled() {
			traceID = server.TraceID().String()
			var span trace.Span
			ctx, span = tracer.Start(ctx, "audit.EnqueueRequestEvent")
			defer span.End()
		}
		status := sw.status
		if status == 0 {
			status = http.StatusOK
		}
		operationID, _ := middleware.GetOperationIDContext(r.Context())
		// The operation names the route, never the raw path, which leaks
		// resource ids. The API answers under client.PathPrefix and, until
		// 1.0.0, at the root (ADR 077), so a ServeMux pattern there names only
		// the mount: a request the server refused before the operation ran
		// records no route. A path of its own (the IdP callback) records its
		// pattern.
		route := operationID
		if route == "" && !isAPIMount(r.Pattern) {
			route = r.Pattern
		}
		request := domain.RequestAPIPayload{
			OperationID:   operationID,
			Method:        r.Method,
			RouteTemplate: route,
			Status:        status,
			DurationMs:    time.Since(start).Milliseconds(),
		}
		payload, err := events.MarshalPayload(request)
		if err != nil {
			return
		}
		ev := FromContext(WithActorContext(r.Context(), *ac), domain.EventTypeRequestAPI, domain.EventCategoryRequest)
		// The request is recorded in the project it acted on, as its Path B
		// events are: the one project its access checks allowed. Only a
		// request allowed on none, or on several, is recorded in the
		// actor's own project. Under regional data a request that acts on
		// a project runs in that project's residency (writes, and with
		// super regions reads too, are forwarded there), while the actor's
		// project (the platform project for every Console user) may be
		// across an ocean, and the response waits for this write. Without
		// super regions a read served far from its project's home pays
		// that trip here instead.
		ev.ProjectID = ac.ProjectID
		if allowed := AllowedProjectFromContext(r.Context()); allowed != "" {
			ev.ProjectID = allowed
		}
		ev.Payload = payload
		ev.OperationID, ev.StatusClass = request.Indexed()
		invokedBy := middleware.InvokedByFromContext(r.Context())
		mcp := mcpFromRequest(r)
		// The caller's IP, user agent and origin stay in the caller's own
		// project. Another project may sit in another residency, and its
		// admins should not see the network details of outside callers
		// (Zitadel operators among them); the trace id still leads there.
		var c *domain.EventClientMetadata
		if ev.ProjectID == ac.ProjectID {
			c = clientFromRequest(r)
		}
		if c != nil || traceID != "" || invokedBy != "" || mcp != nil {
			if meta, err := withObserved(ev.Metadata, c, traceID, invokedBy, mcp); err == nil {
				ev.Metadata = meta
			}
		}
		// With events.request.flush_wait the response stays open until the
		// flusher is done with the event, written or given up on, for that
		// long at most.
		buf.EnqueueSince(ctx, ev, start)
	})
}

// isAPIMount reports a ServeMux pattern the API is mounted at: the prefix,
// bare and as a subtree, and the root alias.
func isAPIMount(pattern string) bool {
	return pattern == "/" || pattern == client.PathPrefix || pattern == client.PathPrefix+"/"
}

// withObserved merges what the middleware observed of the request, its
// requestor context, its trace and what invoked it, into the
// metadata FromContext wrote, so every metadata field has one writer.
func withObserved(raw json.RawMessage, client *domain.EventClientMetadata, traceID, invokedBy string, mcp *domain.EventMCPMetadata) (json.RawMessage, error) {
	var meta domain.EventMetadata
	if err := json.Unmarshal(raw, &meta); err != nil {
		return nil, err
	}
	meta.Client = client
	meta.TraceID = traceID
	meta.InvokedBy = invokedBy
	meta.MCP = mcp
	return events.MarshalPayload(meta)
}

// mcpFromRequest is the MCP client the endpoint recorded for a tool call,
// each field the client chose made printable and cut to
// maxEventMCPClientBytes.
func mcpFromRequest(r *http.Request) *domain.EventMCPMetadata {
	call, ok := middleware.MCPCallFromContext(r.Context())
	if !ok {
		return nil
	}
	call.ClientName = boundHeader(printable(call.ClientName), maxEventMCPClientBytes)
	call.ClientVersion = boundHeader(printable(call.ClientVersion), maxEventMCPClientBytes)
	call.ProtocolVersion = boundHeader(printable(call.ProtocolVersion), maxEventMCPClientBytes)
	if call == (domain.EventMCPMetadata{}) {
		return nil
	}
	return &call
}

func clientFromRequest(r *http.Request) *domain.EventClientMetadata {
	var c domain.EventClientMetadata
	if ua, ok := middleware.UserAgentFromContext(r.Context()); ok {
		c.IP = ua.IP
	}
	c.UserAgent = boundHeader(r.UserAgent(), maxEventUserAgentBytes)
	c.Origin = boundHeader(r.Header.Get("Origin"), maxEventOriginBytes)
	if c == (domain.EventClientMetadata{}) {
		return nil
	}
	return &c
}

// printable is s without control characters and with invalid UTF-8
// replaced. The MCP client's name and version come from a JSON body, where a
// string may hold anything, unlike a header value, which the HTTP server has
// already refused control characters in. A NUL would make Postgres refuse
// the metadata (jsonb cannot hold \u0000) and with it the whole batch of
// request events it is flushed in; a newline or an escape sequence would
// reach whoever reads the event in a terminal.
func printable(s string) string {
	if utf8.ValidString(s) && !strings.ContainsFunc(s, unicode.IsControl) {
		return s
	}
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, "\uFFFD"))
}

func boundHeader(s string, max int) string {
	if len(s) <= max {
		return s
	}
	for max > 0 && !utf8.RuneStart(s[max]) {
		max--
	}
	return strings.Clone(s[:max])
}
