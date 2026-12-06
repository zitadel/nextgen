package middleware

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/http/httputil"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	semconv "go.opentelemetry.io/otel/semconv/v1.39.0"
	"go.opentelemetry.io/otel/trace"

	ogenmiddleware "github.com/ogen-go/ogen/middleware"

	oasapi "github.com/zitadel/nextgen/internal/api/generated"
	zhttputil "github.com/zitadel/nextgen/internal/httputil"
	"github.com/zitadel/nextgen/internal/region"
)

// Region forwarding (multi-region spike). On a database whose rows are homed
// per project region, a write served far from its project's region pays a
// cross-region round trip for every lookup each statement makes. When
// forwarding is on, a request that names a project homed elsewhere is sent
// once, as it is, to the server in that region, so its statements run next
// to the data. Reads stay where they land: follower reads answer them
// locally.
//
// The region is addressed by the header [RegionHeader] on the same public
// origin; the platform in front maps it to the server pinned there (on
// Vercel a rewrite to a region-pinned service). A forwarded request carries
// a signed hop header: it is never forwarded again, and only a valid
// signature makes the receiver trust the client IP it names.
//
// Every request's server span says how its region was decided: the region
// that served it, the project's home region and where that came from, and
// the decision (zitadel.region.decision), one of the decision* values.
const (
	// RegionHeader names the region code a request is to be served in.
	RegionHeader = "X-Zitadel-Region"
	// hopHeader marks a forwarded request: "from;unix;client-ip;hmac".
	hopHeader = "X-Zitadel-Hop"
	// ServedRegionHeader says which region answered, for debugging.
	ServedRegionHeader = "X-Zitadel-Served-Region"
	// forwardedByHeader says which region forwarded the request.
	forwardedByHeader = "X-Zitadel-Forwarded-By"

	regionForwardEnv       = "ZITADEL_REGION_FORWARD"
	regionForwardSecretEnv = "ZITADEL_REGION_FORWARD_SECRET"
	// vercelBypassEnv is the deployment protection bypass Vercel exposes when
	// "Protection Bypass for Automation" is on; the hop needs it on a
	// protected preview.
	vercelBypassEnv = "VERCEL_AUTOMATION_BYPASS_SECRET"
	// regionServersEnv maps Vercel regions to region codes ("fra1=E,iad1=N"):
	// the codes with a server pinned in their region.
	regionServersEnv = "ZITADEL_ID_REGIONS"

	hopMaxAge      = time.Minute
	maxForwardBody = 4 << 20
	// hopHeaderTimeout bounds the wait for the home server's answer, under
	// the server's own 30 s write timeout.
	hopHeaderTimeout = 25 * time.Second
)

// The decisions a request's region can end in.
const (
	decisionForward       = "forward"
	decisionLocalHome     = "local:home"        // the project is homed here
	decisionLocalRead     = "local:read"        // a read, or an operation the API marks read-only
	decisionLocalNoProj   = "local:no_project"  // the request names no project
	decisionLocalHop      = "local:hop"         // forwarded here; never forwarded again
	decisionLocalBadHop   = "local:invalid_hop" // a hop header whose signature does not hold
	decisionLocalOff      = "local:off"         // forwarding is off on this server
	decisionLocalNoRoute  = "local:no_route"    // no API operation takes the request
	decisionLocalNoServer = "local:no_server"   // no server is pinned in the home region
	decisionLocalOrigin   = "local:origin"      // the request's origin is not this deployment's
	decisionLocalBody     = "local:body"        // the body is too large to replay
	decisionLocalFallback = "local:fallback"    // the hop was refused before the request was sent
	decisionFailed        = "failed"            // the hop failed after the request was sent
)

// Span attributes of the region decision.
const (
	attrRegionServed      = attribute.Key("zitadel.region.served")
	attrRegionHome        = attribute.Key("zitadel.region.home")
	attrRegionHomeSource  = attribute.Key("zitadel.region.home_source")
	attrRegionDecision    = attribute.Key("zitadel.region.decision")
	attrRegionForwarded   = attribute.Key("zitadel.region.forwarded")
	attrRegionForwardedTo = attribute.Key("zitadel.region.forwarded_to")
	attrRegionFrom        = attribute.Key("zitadel.region.forwarded_from")
	attrRegionHopValid    = attribute.Key("zitadel.region.hop_valid")
)

// routedIDPrefixes are the ids whose region code names the project's home
// region, so a path that carries one can be routed by it.
var routedIDPrefixes = []string{"proj_", "user_", "sess_", "att_", "flow_", "inv_", "authreq_"}

// RegionRoute is the API operation a request is for, as the forwarding side
// names it before the home server's router does.
type RegionRoute struct {
	// Pattern is the operation's path template without the API prefix, such
	// as /projects/{project_id}.
	Pattern string
	// OperationID is the operation's id in the API document.
	OperationID string
	// ReadOnly says the operation only reads, whatever its method
	// (x-zitadel-read-only): it stays where it lands.
	ReadOnly bool
}

// RegionForwardConfig configures [WithRegionForward].
type RegionForwardConfig struct {
	Provider   trace.TracerProvider
	Propagator propagation.TextMapPropagator
	// Route returns the operation that takes a request; a request without
	// one is never forwarded.
	Route func(method string, u *url.URL) (RegionRoute, bool)
	// Origins are the origins a request may arrive at to be forwarded, such
	// as the deployment's public base. The hop goes to the request's own
	// origin, so any other origin stays local. On Vercel the deployment's own
	// hostnames are added.
	Origins []string
}

type regionForwarder struct {
	local string
	// localCodes are the codes this server's region serves: its own, and a
	// region without a server of its own that it stands in for (sin1 for
	// Jakarta).
	localCodes []string
	enabled    bool
	secret     []byte
	bypass     string
	servers    []string
	origins    []string
	route      func(method string, u *url.URL) (RegionRoute, bool)
	propagator propagation.TextMapPropagator
	tracer     trace.Tracer
	transport  http.RoundTripper
}

// WithRegionForward returns the region middleware: it records each request's
// region decision on its server span, and forwards a write to its project's
// home region when forwarding is on (ZITADEL_REGION_FORWARD set, a secret in
// ZITADEL_REGION_FORWARD_SECRET to sign hops). Without regions or without a
// region code for this server it returns the identity.
func WithRegionForward(cfg RegionForwardConfig) func(http.Handler) http.Handler {
	local := localRegionCode()
	if local == "" || len(region.List()) < 2 {
		return func(next http.Handler) http.Handler { return next }
	}
	f := &regionForwarder{
		local:      local,
		localCodes: localRegionCodes(local),
		enabled:    os.Getenv(regionForwardEnv) != "",
		secret:     []byte(os.Getenv(regionForwardSecretEnv)),
		bypass:     os.Getenv(vercelBypassEnv),
		servers:    regionServerCodes(),
		origins:    forwardOrigins(cfg.Origins),
		route:      cfg.Route,
		propagator: cfg.Propagator,
		tracer:     cfg.Provider.Tracer("github.com/zitadel/nextgen/internal/api/middleware/region_forward"),
		//egress:allow region hops go only to this deployment's own servers (regionServerCodes), never to user-supplied hosts
		transport: &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			ForceAttemptHTTP2:     true,
			MaxIdleConnsPerHost:   16,
			IdleConnTimeout:       90 * time.Second,
			DialContext:           (&net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}).DialContext, //egress:allow same fixed region-hop targets as the transport
			TLSHandshakeTimeout:   5 * time.Second,
			ResponseHeaderTimeout: hopHeaderTimeout,
		},
	}
	if f.enabled && len(f.secret) == 0 {
		// Unsigned hops would make every forwarded request look as if it
		// came from the forwarding server.
		slog.Error("region forwarding is off: " + regionForwardSecretEnv + " is not set")
		f.enabled = false
	}
	if f.route == nil {
		f.route = func(string, *url.URL) (RegionRoute, bool) { return RegionRoute{}, false }
	}
	return f.middleware
}

// localRegionCode is ZITADEL_ID_REGION, or the code ZITADEL_ID_REGIONS
// ("fra1=E,iad1=N") gives the Vercel region this server runs in.
func localRegionCode() string {
	if code := os.Getenv("ZITADEL_ID_REGION"); code != "" {
		return code
	}
	here := os.Getenv("VERCEL_REGION")
	for _, pair := range strings.Split(os.Getenv(regionServersEnv), ",") {
		if name, code, ok := strings.Cut(strings.TrimSpace(pair), "="); ok && name == here {
			return code
		}
	}
	return ""
}

// localRegionCodes are the codes ZITADEL_ID_REGIONS gives this server's
// Vercel region, local first: "sin1=A,sin1=J" serves A and J.
func localRegionCodes(local string) []string {
	codes := []string{local}
	here := os.Getenv("VERCEL_REGION")
	for _, pair := range strings.Split(os.Getenv(regionServersEnv), ",") {
		if name, code, ok := strings.Cut(strings.TrimSpace(pair), "="); ok && name == here && !slices.Contains(codes, code) {
			codes = append(codes, code)
		}
	}
	return codes
}

// targets are the codes a write homed in home is forwarded to, in order:
// home's own server, then the servers of the other regions of its super
// region, where its rows' leases move when home is down. A region this
// server serves ends the list: past it, the request runs here.
func (f *regionForwarder) targets(home string) []string {
	candidates := []string{home}
	for _, r := range region.Siblings(home) {
		candidates = append(candidates, r.Code)
	}
	var out []string
	for _, code := range candidates {
		if slices.Contains(f.localCodes, code) {
			break
		}
		if slices.Contains(f.servers, code) && !slices.Contains(out, code) {
			out = append(out, code)
		}
	}
	return out
}

// regionServerCodes are the codes of the regions a server is pinned in.
func regionServerCodes() []string {
	var codes []string
	for _, pair := range strings.Split(os.Getenv(regionServersEnv), ",") {
		if _, code, ok := strings.Cut(strings.TrimSpace(pair), "="); ok && code != "" {
			codes = append(codes, code)
		}
	}
	return codes
}

// forwardOrigins are the hosts a request may arrive at to be forwarded: the
// configured origins, and on Vercel the deployment's own hostnames.
func forwardOrigins(configured []string) []string {
	var hosts []string
	for _, o := range configured {
		if u, err := url.Parse(o); err == nil && u.Host != "" {
			hosts = append(hosts, strings.ToLower(u.Host))
		}
	}
	for _, env := range []string{"VERCEL_URL", "VERCEL_BRANCH_URL", "VERCEL_PROJECT_PRODUCTION_URL"} {
		if h := os.Getenv(env); h != "" {
			hosts = append(hosts, strings.ToLower(h))
		}
	}
	return hosts
}

// regionDecision is what the middleware decided for a request, kept in its
// context so a later stage (authentication) can add the home region.
type regionDecision struct {
	span     trace.Span
	home     string
	source   string
	decision string
	// late is set on a request that names no project and could be
	// forwarded once its credential names one (see [ForwardByCredential]).
	late *lateForward
}

// lateForward is what forwarding a request after authentication needs: the
// response writer before the local handler's, the request with its body
// kept, and the operation.
type lateForward struct {
	f     *regionForwarder
	w     http.ResponseWriter
	local *takenWriter
	r     *http.Request
	body  []byte
	rt    RegionRoute
}

type regionDecisionKey struct{}

// MarkHomeRegion records the home region of projectID on the request's server
// span when the request named none, such as a request whose project only its
// credential says (source "credential"). [ForwardByCredential] forwards it
// afterwards where the region calls for it.
func MarkHomeRegion(ctx context.Context, projectID, source string) {
	d, ok := ctx.Value(regionDecisionKey{}).(*regionDecision)
	if !ok || d.home != "" || projectID == "" {
		return
	}
	d.home, d.source = region.CodeOfProject(projectID), source
	if d.home == "" {
		return
	}
	d.span.SetAttributes(attrRegionHome.String(d.home), attrRegionHomeSource.String(d.source))
}

func (f *regionForwarder) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set(ServedRegionHeader, f.local)
		span, ok := ServerSpan(r.Context())
		if !ok {
			span = trace.SpanFromContext(r.Context())
		}
		d := &regionDecision{span: span}
		d.home, d.source = homeRegion(r)
		r = r.WithContext(context.WithValue(r.Context(), regionDecisionKey{}, d))
		attrs := []attribute.KeyValue{attrRegionServed.String(f.local)}
		if d.home != "" {
			attrs = append(attrs, attrRegionHome.String(d.home), attrRegionHomeSource.String(d.source))
		}
		span.SetAttributes(attrs...)

		if hop := r.Header.Get(hopHeader); hop != "" {
			// Never forward twice. A valid hop restores the client's IP,
			// which the platform replaced with the forwarding server's.
			from, ip, valid := f.verifyHop(r, hop)
			span.SetAttributes(attrRegionHopValid.Bool(valid))
			if valid {
				span.SetAttributes(attrRegionFrom.String(from))
				r.Header.Set("X-Forwarded-For", ip)
			}
			r.Header.Del(hopHeader)
			if !valid {
				f.serveLocal(w, r, next, d, decisionLocalBadHop)
				return
			}
			// Both halves of a forwarded request say so, so a dashboard
			// counts it once.
			d.decision = decisionLocalHop
			span.SetAttributes(attrRegionDecision.String(decisionLocalHop), attrRegionForwarded.Bool(true))
			next.ServeHTTP(w, r)
			return
		}

		decision, rt := f.decide(r, d.home)
		if decision == decisionLocalNoProj {
			w, r = f.prepareLate(w, r, d)
		}
		if decision != decisionForward {
			f.serveLocal(w, r, next, d, decision)
			return
		}
		f.forward(w, r, next, d, rt)
	})
}

func (f *regionForwarder) serveLocal(w http.ResponseWriter, r *http.Request, next http.Handler, d *regionDecision, decision string) {
	d.decision = decision
	d.span.SetAttributes(attrRegionDecision.String(decision), attrRegionForwarded.Bool(false))
	next.ServeHTTP(w, r)
}

// nearHome says whether a read of data homed in home is served well here:
// without super regions always (every region holds a copy to read), with
// them only inside home's super region, the only place its replicas are. A
// read that lands outside is forwarded like a write: one hop beats every
// statement crossing an ocean.
func (f *regionForwarder) nearHome(home string) bool {
	here, ok := region.ByCode(f.local)
	if !ok || here.Super == "" {
		return true
	}
	h, ok := region.ByCode(home)
	return !ok || h.Super == here.Super
}

// decide says whether a request is forwarded, and why not when it is not.
func (f *regionForwarder) decide(r *http.Request, home string) (string, RegionRoute) {
	switch {
	case home == "":
		return decisionLocalNoProj, RegionRoute{}
	case slices.Contains(f.localCodes, home):
		return decisionLocalHome, RegionRoute{}
	case isReadMethod(r.Method) && f.nearHome(home):
		return decisionLocalRead, RegionRoute{}
	case !f.enabled:
		return decisionLocalOff, RegionRoute{}
	}
	rt, ok := f.route(r.Method, r.URL)
	switch {
	case !ok:
		return decisionLocalNoRoute, rt
	case (rt.ReadOnly || isReadMethod(r.Method)) && f.nearHome(home):
		return decisionLocalRead, rt
	case len(f.targets(home)) == 0:
		return decisionLocalNoServer, rt
	case !f.originAllowed(r):
		return decisionLocalOrigin, rt
	case r.ContentLength > maxForwardBody:
		return decisionLocalBody, rt
	}
	return decisionForward, rt
}

func isReadMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace, "QUERY":
		return true
	}
	return false
}

// originAllowed says the request arrived at one of this deployment's own
// origins, the one the hop is sent to.
func (f *regionForwarder) originAllowed(r *http.Request) bool {
	u, err := url.Parse(zhttputil.ForwardedOrigin(r))
	if err != nil || u.Host == "" {
		return false
	}
	return slices.Contains(f.origins, strings.ToLower(u.Host))
}

// homeRegion returns the code of the project's home region and what named
// it: the project_id query parameter, or the first routed id in the path.
// Requests that name no project have none ("").
func homeRegion(r *http.Request) (string, string) {
	if id := r.URL.Query().Get("project_id"); id != "" {
		return region.CodeOfProject(id), "project_id"
	}
	for _, seg := range strings.Split(r.URL.Path, "/") {
		for _, p := range routedIDPrefixes {
			if strings.HasPrefix(seg, p) && len(seg) == len(p)+26 {
				return region.CodeOfProject(seg), "path:" + strings.TrimSuffix(p, "_")
			}
		}
	}
	return "", ""
}

// errHopRefused is a hop the platform in front answered without a server
// (protection, no route): the request never ran, so it is served here.
var errHopRefused = errors.New("hop refused by the platform")

// vercelErrorHeader names the error of a response Vercel answered itself,
// without the function: a region that is down, a function that is not
// ready, a deployment it cannot find.
const vercelErrorHeader = "X-Vercel-Error"

// platformNeverRan says whether a Vercel error proves the function did not
// run the request. Errors of a function that started (it crashed, timed
// out or never answered) may follow a committed write, so they end the
// hop as failed.
func platformNeverRan(code string) bool {
	if code == "" {
		return false
	}
	switch code {
	case "FUNCTION_INVOCATION_FAILED", "FUNCTION_INVOCATION_TIMEOUT", "NO_RESPONSE_FROM_FUNCTION",
		"EDGE_FUNCTION_INVOCATION_FAILED", "EDGE_FUNCTION_INVOCATION_TIMEOUT":
		return false
	}
	return true
}

func (f *regionForwarder) forward(w http.ResponseWriter, r *http.Request, next http.Handler, d *regionDecision, rt RegionRoute) {
	_, method := requestMethod(r.Method)
	// Name the server span as the home server's router names its own, so both
	// halves of a forwarded request group under one route.
	d.span.SetName(method + " " + rt.Pattern)
	d.span.SetAttributes(semconv.HTTPRoute(rt.Pattern), attribute.String("oas.operation", rt.OperationID))

	// Keep the body so the request can still be served here if the hop is
	// refused before it is sent.
	var body []byte
	var err error
	if r.Body != nil && r.Body != http.NoBody {
		orig := r.Body
		body, err = io.ReadAll(io.LimitReader(orig, maxForwardBody+1))
		if err != nil {
			// The client went away; there is nothing to serve.
			_ = orig.Close()
			return
		}
		if len(body) > maxForwardBody {
			r.Body = struct {
				io.Reader
				io.Closer
			}{io.MultiReader(bytes.NewReader(body), orig), orig}
			f.serveLocal(w, r, next, d, decisionLocalBody)
			return
		}
		_ = orig.Close()
	}

	result, to := f.send(w, r, d, rt, body)
	if result == decisionLocalFallback {
		r.Body = io.NopCloser(bytes.NewReader(body))
		f.serveLocal(w, r, next, d, decisionLocalFallback)
		return
	}
	d.markForwarded(result, to)
}

// markForwarded records how a forward the request was sent on ended.
func (d *regionDecision) markForwarded(result, to string) {
	d.decision = result
	d.span.SetAttributes(
		attrRegionDecision.String(result),
		attrRegionForwarded.Bool(result == decisionForward),
		attrRegionForwardedTo.String(to),
	)
}

// send forwards r to the servers of d.home's targets in turn, until one
// takes it, and says how that ended and where it went. On
// [decisionLocalFallback] nothing was written to w and the request ran
// nowhere.
func (f *regionForwarder) send(w http.ResponseWriter, r *http.Request, d *regionDecision, rt RegionRoute, body []byte) (string, string) {
	_, method := requestMethod(r.Method)
	base, err := url.Parse(zhttputil.ForwardedOrigin(r))
	if err != nil || base.Host == "" {
		return decisionLocalFallback, ""
	}

	// hop sends the request to the server of the region of code to once,
	// and says how it ended.
	hop := func(to string) string {
		ctx, span := f.tracer.Start(r.Context(), method+" "+rt.Pattern, trace.WithSpanKind(trace.SpanKindClient), trace.WithAttributes(
			semconv.HTTPRequestMethodKey.String(r.Method),
			semconv.HTTPRoute(rt.Pattern),
			attribute.String("url.template", rt.Pattern),
			semconv.ServerAddress(base.Hostname()),
			attribute.String("zitadel.region.from", f.local),
			attribute.String("zitadel.region.to", to),
			attribute.String("zitadel.region.reason", d.source),
		))
		defer span.End()
		// The hop goes to the deployment's public host, through Vercel's
		// edge. Named so, the service map shows one edge node instead of
		// one inferred service per preview host.
		if os.Getenv("VERCEL_REGION") != "" {
			span.SetAttributes(attribute.String("peer.service", "vercel.edge-network"))
		}

		var sent atomic.Bool
		ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
			GotConn: func(info httptrace.GotConnInfo) {
				span.AddEvent("got_conn", trace.WithAttributes(attribute.Bool("reused", info.Reused), attribute.Bool("was_idle", info.WasIdle)))
			},
			WroteHeaders:         func() { sent.Store(true) },
			GotFirstResponseByte: func() { span.AddEvent("first_response_byte") },
		})

		clientIP := clientIP(r)
		result := decisionForward
		// The answering server names itself; the proxy adds its headers to
		// those already set, so drop this region's own.
		w.Header().Del(ServedRegionHeader)
		proxy := &httputil.ReverseProxy{
			Rewrite: func(pr *httputil.ProxyRequest) {
				pr.SetURL(base)
				pr.Out.Host = base.Host
				pr.Out.Header.Set(RegionHeader, to)
				pr.Out.Header.Set(hopHeader, f.signHop(pr.Out, clientIP))
				if f.bypass != "" {
					pr.Out.Header.Set("X-Vercel-Protection-Bypass", f.bypass)
				}
				f.propagator.Inject(pr.Out.Context(), propagation.HeaderCarrier(pr.Out.Header))
			},
			Transport:     f.transport,
			FlushInterval: -1,
			ModifyResponse: func(resp *http.Response) error {
				span.SetAttributes(semconv.HTTPResponseStatusCode(resp.StatusCode))
				if resp.Header.Get(ServedRegionHeader) == "" && (resp.StatusCode < http.StatusInternalServerError || platformNeverRan(resp.Header.Get(vercelErrorHeader))) {
					// A refusal by the platform in front, not the server's
					// answer: the request never ran, so the next region
					// may take it.
					return errHopRefused
				}
				resp.Header.Set(forwardedByHeader, f.local)
				return nil
			},
			ErrorHandler: func(_ http.ResponseWriter, _ *http.Request, err error) {
				span.RecordError(err)
				span.SetStatus(codes.Error, err.Error())
				w.Header().Set(ServedRegionHeader, f.local)
				if r.Context().Err() != nil {
					result = decisionFailed
					return
				}
				if !sent.Load() || errors.Is(err, errHopRefused) {
					result = decisionLocalFallback
					return
				}
				// The home server may have run the request: running it here
				// too could repeat a write.
				result = decisionFailed
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusBadGateway)
				_, _ = io.WriteString(w, `{"code":"region_forward_failed","message":"The request could not be completed in its project's region."}`)
			},
		}
		fr := r.Clone(ctx)
		fr.Body = io.NopCloser(bytes.NewReader(body))
		fr.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(body)), nil }
		fr.ContentLength = int64(len(body))
		proxy.ServeHTTP(w, fr)
		span.SetAttributes(attribute.String("zitadel.region.outcome", result))
		return result
	}

	result, to := decisionLocalFallback, ""
	for _, to = range f.targets(d.home) {
		// A hop refused before it was sent ran nowhere: the next region of
		// the super region may take it.
		if result = hop(to); result != decisionLocalFallback {
			break
		}
	}
	return result, to
}

func (f *regionForwarder) mac(method, uri, from, ts, ip string) string {
	m := hmac.New(sha256.New, f.secret)
	_, _ = io.WriteString(m, method+"\n"+uri+"\n"+from+"\n"+ts+"\n"+ip)
	return hex.EncodeToString(m.Sum(nil))
}

func (f *regionForwarder) signHop(out *http.Request, ip string) string {
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	return f.local + ";" + ts + ";" + ip + ";" + f.mac(out.Method, out.URL.RequestURI(), f.local, ts, ip)
}

// verifyHop checks a hop header; without a secret no hop is trusted.
func (f *regionForwarder) verifyHop(r *http.Request, hop string) (string, string, bool) {
	parts := strings.Split(hop, ";")
	if len(f.secret) == 0 || len(parts) != 4 {
		return "", "", false
	}
	from, ts, ip, sig := parts[0], parts[1], parts[2], parts[3]
	unix, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return "", "", false
	}
	if age := time.Since(time.Unix(unix, 0)); age > hopMaxAge || age < -hopMaxAge {
		return "", "", false
	}
	want := f.mac(r.Method, r.URL.RequestURI(), from, ts, ip)
	if !hmac.Equal([]byte(want), []byte(sig)) {
		return "", "", false
	}
	return from, ip, true
}

// prepareLate readies a request that names no project to be forwarded once
// its credential names one: it keeps the body, so the request can be sent
// on after the local handler started reading it, and hands the local
// handler a writer that a forward can silence. It changes nothing when
// such a request could not be forwarded anyway.
func (f *regionForwarder) prepareLate(w http.ResponseWriter, r *http.Request, d *regionDecision) (http.ResponseWriter, *http.Request) {
	if !f.enabled || r.ContentLength > maxForwardBody || !f.originAllowed(r) {
		return w, r
	}
	rt, ok := f.route(r.Method, r.URL)
	if !ok {
		return w, r
	}
	var body []byte
	if r.Body != nil && r.Body != http.NoBody {
		orig := r.Body
		var err error
		body, err = io.ReadAll(io.LimitReader(orig, maxForwardBody+1))
		if err != nil || len(body) > maxForwardBody {
			r.Body = struct {
				io.Reader
				io.Closer
			}{io.MultiReader(bytes.NewReader(body), orig), orig}
			return w, r
		}
		_ = orig.Close()
		r.Body = io.NopCloser(bytes.NewReader(body))
	}
	local := &takenWriter{ResponseWriter: w}
	d.late = &lateForward{f: f, w: w, local: local, r: r, body: body, rt: rt}
	return local, r
}

// RegionForwarded reports whether the request of ctx was sent on to its
// home region, which then ran it and records it: its audit event, for one,
// is written there, not here as well.
func RegionForwarded(ctx context.Context) bool {
	d, ok := ctx.Value(regionDecisionKey{}).(*regionDecision)
	return ok && (d.decision == decisionForward || d.decision == decisionFailed)
}

// ErrRegionForwarded ends the local handling of a request that
// [ForwardByCredential] sent on to its home region: the response has been
// written. An error handler answers it with [RegionForwardedError.Status]
// written to its writer, which drops it, and nothing else.
var ErrRegionForwarded = errors.New("request forwarded to its home region")

// RegionForwardedError carries the status the home region answered a
// forwarded request with.
type RegionForwardedError struct{ Status int }

func (e *RegionForwardedError) Error() string { return ErrRegionForwarded.Error() }
func (e *RegionForwardedError) Unwrap() error { return ErrRegionForwarded }

// ForwardByCredential forwards a request that names no project once its
// credential named one ([MarkHomeRegion] with source "credential") or its
// decoded body does ([markHomeFromBody]), under
// the same rules as one that names it: a write, or a read outside the
// project's super region, homed in another region with a server. It is the
// ogen middleware that runs after authentication. A forwarded request ends
// in a [RegionForwardedError]; any other goes on here.
func ForwardByCredential() oasapi.Middleware {
	return func(req ogenmiddleware.Request, next ogenmiddleware.Next) (ogenmiddleware.Response, error) {
		markHomeFromBody(req.Context, req.Body)
		if status, ok := forwardLate(req.Context); ok {
			return ogenmiddleware.Response{}, &RegionForwardedError{Status: status}
		}
		return next(req)
	}
}

// markHomeFromBody records the home region of a request whose project only
// its body names: the project a sign-in flow starts in (createFlow).
// [ForwardByCredential] then forwards it like one whose path names the
// project. Run here, every statement of such a request crosses to the home
// region: from Virginia, a flow of a Frankfurt project took 2.4 s at the
// median. The body wins over the credential.
//
// A new project (createProject) goes to the primary region whatever region
// its body names: nearly everything it writes (the project, its keys,
// grants, schemas and flows) is in GLOBAL tables, whose leaseholders are
// there, and only its first event row lives in its own region. Served in
// its own region, a project created in Virginia would cross the Atlantic
// for every GLOBAL statement instead of once.
//
// Only a request that is still local for want of a project is marked, so
// a span never shows a home it was not routed by.
func markHomeFromBody(ctx context.Context, body any) {
	var code, source string
	switch b := body.(type) {
	case *oasapi.CreateFlowRequest:
		code, source = region.CodeOfProject(string(b.ProjectID)), "body:project_id"
	case *oasapi.CreateProjectRequest:
		r, ok := region.Primary()
		if !ok {
			return
		}
		code, source = r.Code, "global_writes"
	default:
		return
	}
	d, ok := ctx.Value(regionDecisionKey{}).(*regionDecision)
	if !ok || code == "" || d.decision != decisionLocalNoProj {
		return
	}
	d.home, d.source = code, source
	d.span.SetAttributes(attrRegionHome.String(d.home), attrRegionHomeSource.String(d.source))
}

// forwardLate forwards the request of ctx to the home region its
// credential named, and says whether it did, with the status written.
func forwardLate(ctx context.Context) (int, bool) {
	d, ok := ctx.Value(regionDecisionKey{}).(*regionDecision)
	if !ok || d.late == nil || d.home == "" || d.decision != decisionLocalNoProj {
		return 0, false
	}
	late, f := d.late, d.late.f
	d.late = nil
	setDecision := func(decision string) {
		d.decision = decision
		d.span.SetAttributes(attrRegionDecision.String(decision))
	}
	switch {
	case slices.Contains(f.localCodes, d.home):
		setDecision(decisionLocalHome)
		return 0, false
	case (late.rt.ReadOnly || isReadMethod(late.r.Method)) && f.nearHome(d.home):
		setDecision(decisionLocalRead)
		return 0, false
	case len(f.targets(d.home)) == 0:
		setDecision(decisionLocalNoServer)
		return 0, false
	}
	recorder := &statusRecorder{ResponseWriter: late.w}
	r := late.r.Clone(late.r.Context())
	r.Body = io.NopCloser(bytes.NewReader(late.body))
	result, to := f.send(recorder, r, d, late.rt, late.body)
	if result == decisionLocalFallback {
		setDecision(decisionLocalFallback)
		return 0, false
	}
	late.local.taken.Store(true)
	d.markForwarded(result, to)
	return recorder.status, true
}

// takenWriter is the local handler's writer of a request that may still be
// forwarded: once a forward wrote the response, it drops what the local
// handler writes.
type takenWriter struct {
	http.ResponseWriter
	taken atomic.Bool
}

func (w *takenWriter) WriteHeader(status int) {
	if !w.taken.Load() {
		w.ResponseWriter.WriteHeader(status)
	}
}

func (w *takenWriter) Write(p []byte) (int, error) {
	if w.taken.Load() {
		return len(p), nil
	}
	return w.ResponseWriter.Write(p)
}

func (w *takenWriter) Flush() {
	if !w.taken.Load() {
		_ = http.NewResponseController(w.ResponseWriter).Flush()
	}
}

func (w *takenWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// statusRecorder notes the status a forward answered with.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (w *statusRecorder) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusRecorder) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(p)
}

func (w *statusRecorder) Unwrap() http.ResponseWriter { return w.ResponseWriter }
