package middleware

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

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

	hopMaxAge      = time.Minute
	maxForwardBody = 4 << 20
)

// routedIDPrefixes are the ids whose region code names the project's home
// region, so a path that carries one can be routed by it.
var routedIDPrefixes = []string{"proj_", "user_", "sess_", "att_", "flow_", "inv_", "authreq_"}

type regionForwarder struct {
	local      string
	secret     []byte
	bypass     string
	propagator propagation.TextMapPropagator
	tracer     trace.Tracer
	transport  http.RoundTripper
}

// WithRegionForward returns the forwarding middleware, or the identity when
// forwarding is off: ZITADEL_REGION_FORWARD unset, no regions configured, or
// no region code for this server. ZITADEL_REGION_FORWARD_SECRET signs hops.
func WithRegionForward(provider trace.TracerProvider, propagator propagation.TextMapPropagator) func(http.Handler) http.Handler {
	local := localRegionCode()
	if os.Getenv(regionForwardEnv) == "" || local == "" || len(region.List()) < 2 {
		return func(next http.Handler) http.Handler { return next }
	}
	f := &regionForwarder{
		local:      local,
		secret:     []byte(os.Getenv(regionForwardSecretEnv)),
		bypass:     os.Getenv(vercelBypassEnv),
		propagator: propagator,
		tracer:     provider.Tracer("github.com/zitadel/nextgen/internal/api/middleware/region_forward"),
		transport: &http.Transport{
			Proxy:               http.ProxyFromEnvironment,
			ForceAttemptHTTP2:   true,
			MaxIdleConnsPerHost: 16,
			IdleConnTimeout:     90 * time.Second,
		},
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
	for _, pair := range strings.Split(os.Getenv("ZITADEL_ID_REGIONS"), ",") {
		if name, code, ok := strings.Cut(strings.TrimSpace(pair), "="); ok && name == here {
			return code
		}
	}
	return ""
}

func (f *regionForwarder) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set(ServedRegionHeader, f.local)
		if hop := r.Header.Get(hopHeader); hop != "" {
			// Never forward twice. A valid hop restores the client's IP,
			// which the platform replaced with the forwarding server's.
			from, ip, ok := f.verifyHop(r, hop)
			span := trace.SpanFromContext(r.Context())
			span.SetAttributes(attribute.String("zitadel.region.served", f.local), attribute.Bool("zitadel.region.hop_valid", ok))
			if ok {
				span.SetAttributes(attribute.String("zitadel.region.forwarded_from", from))
				r.Header.Set("X-Forwarded-For", ip)
			}
			r.Header.Del(hopHeader)
			next.ServeHTTP(w, r)
			return
		}
		target, reason := targetRegion(r)
		if target == "" || target == f.local {
			next.ServeHTTP(w, r)
			return
		}
		f.forward(w, r, next, target, reason)
	})
}

// targetRegion returns the code of the region a write should run in and
// what named it: the project_id query parameter, or the first routed id in
// the path. Reads, and requests that name no project, stay ("").
func targetRegion(r *http.Request) (string, string) {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return "", ""
	}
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

func (f *regionForwarder) forward(w http.ResponseWriter, r *http.Request, next http.Handler, target, reason string) {
	ctx, span := f.tracer.Start(r.Context(), "RegionForward", trace.WithSpanKind(trace.SpanKindClient), trace.WithAttributes(
		attribute.String("zitadel.region.from", f.local),
		attribute.String("zitadel.region.to", target),
		attribute.String("zitadel.region.reason", reason),
		attribute.String("http.request.method", r.Method),
		attribute.String("url.path", r.URL.Path),
	))
	defer span.End()

	origin := zhttputil.ForwardedOrigin(r)
	base, err := url.Parse(origin)
	if origin == "" || err != nil {
		span.SetStatus(codes.Error, "no origin")
		next.ServeHTTP(w, r)
		return
	}
	// Keep the body so the request can still be served here if the hop
	// fails before an answer comes back.
	var body []byte
	if r.Body != nil {
		body, err = io.ReadAll(io.LimitReader(r.Body, maxForwardBody+1))
		_ = r.Body.Close()
		if err != nil || len(body) > maxForwardBody {
			span.SetAttributes(attribute.String("zitadel.region.fallback", "body"))
			r.Body = io.NopCloser(bytes.NewReader(body))
			next.ServeHTTP(w, r)
			return
		}
	}
	clientIP := clientIP(r)
	failed := false
	// The answering server names itself; the proxy adds its headers to
	// those already set, so drop this region's own.
	w.Header().Del(ServedRegionHeader)
	proxy := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(base)
			pr.Out.Host = base.Host
			pr.Out.Header.Set(RegionHeader, target)
			pr.Out.Header.Set(hopHeader, f.signHop(pr.Out, clientIP))
			if f.bypass != "" {
				pr.Out.Header.Set("X-Vercel-Protection-Bypass", f.bypass)
			}
			f.propagator.Inject(pr.Out.Context(), propagation.HeaderCarrier(pr.Out.Header))
		},
		Transport:     f.transport,
		FlushInterval: -1,
		ModifyResponse: func(resp *http.Response) error {
			span.SetAttributes(attribute.Int("http.response.status_code", resp.StatusCode))
			// A refusal by the platform in front (protection, no route) is
			// not the server's answer: serve the request here instead.
			if resp.Header.Get(ServedRegionHeader) == "" {
				return errors.New("hop not answered by a server: " + strconv.Itoa(resp.StatusCode))
			}
			resp.Header.Set(forwardedByHeader, f.local)
			return nil
		},
		ErrorHandler: func(_ http.ResponseWriter, _ *http.Request, err error) {
			failed = true
			w.Header().Set(ServedRegionHeader, f.local)
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
		},
	}
	fr := r.Clone(ctx)
	fr.Body = io.NopCloser(bytes.NewReader(body))
	fr.ContentLength = int64(len(body))
	start := time.Now()
	proxy.ServeHTTP(w, fr)
	span.SetAttributes(attribute.Int64("zitadel.region.hop_ms", time.Since(start).Milliseconds()))
	if failed {
		span.SetAttributes(attribute.String("zitadel.region.fallback", "hop failed"))
		r.Body = io.NopCloser(bytes.NewReader(body))
		next.ServeHTTP(w, r)
	}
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
