// Command cloud-router routes a container deployment of the hosted cloud the
// way Vercel routes the cloud: by the repo-root vercel.json. Off Vercel each
// of vercel.json's services runs as a process of its own (deploy/cloud/image,
// .github/workflows/cloud-preview.yml: the Go server and the Next.js apps as
// containers of one Cloud Run service), and this router is the one that takes
// the requests. It reads the file's top-level redirects, rewrites and headers
// and answers each request as Vercel would:
//
//   - the first redirect whose source matches answers 308 (permanent) or 307;
//   - else the first rewrite whose source, methods and has conditions all
//     match sends the request, path and query unchanged, to its service,
//     or answers the status its destination names ({"status": 404});
//   - every response gets the headers of each header rule that matches.
//
// A rewrite's has conditions are Vercel's, each {type, key, value}: host (the
// host the client asked for, value required), header and query (key
// present, or its first value matching value, an anchored regular
// expression). One is the router's own: bearer_project (value required)
// matches a request whose bearer is a sealed token (a JWE) whose protected
// header names, in zitadel_project, a project matching value: a project's
// secret, sent to the cell that can open it (ADR 103 §5). The header is read
// without decrypting anything, only to route; the cell checks the secret.
// methods, from Vercel's routes, limits a rewrite to those
// methods. Before a request goes to a service, the request headers
// dropRequestHeaders names are removed, an entry ending in * naming every
// header that starts with it, except those keepRequestHeaders names.
//
// The same binary routes a deployment with cells by deploy/cells/router.json
// (ADR 103 §8, §11): the platform, its built-in cell and the remote cells as
// services, sorted by those rules.
//
// A rewrite to a service the deployment does not run is skipped, so
// go.zitadel.com's falls through as it does for any other host. Sources are
// path-to-regexp patterns as Vercel reads them, the subset vercel.json uses:
// literals, :name, :name(regex), (regex) and a trailing ? that makes the
// segment before it optional. A source outside that subset stops the router
// at start rather than misroute.
//
// With GOOGLE_CLOUD_PROJECT set (Cloud Run), each request is a server span
// named after the rule that matched, with the service it went to, and the
// request to that service a client span under it, whose context travels on
// as traceparent: the trace starts here and runs through the server or the
// Next.js app. Spans and request metrics per route go straight to Google's
// Telemetry API, as the other containers' do.
//
// Configuration, from the environment:
//
//	PORT              the port to listen on (8080)
//	ROUTER_CONFIG     the vercel.json to read (/etc/nextgen/vercel.json)
//	ROUTER_SERVICES   service=URL pairs, comma-separated, such as
//	                  server=http://127.0.0.1:8081,docs=http://127.0.0.1:3003
//	GOOGLE_CLOUD_PROJECT  the project spans and metrics are filed under;
//	                  unset, nothing is exported
//	OTEL_*            OpenTelemetry's own variables (service name
//	                  zitadel.router unless OTEL_SERVICE_NAME names another)
package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/signal"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
	"golang.org/x/oauth2/google"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "urlmap" {
		if err := printURLMap(os.Args[2:]); err != nil {
			log.Fatalf("router: urlmap: %v", err)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "cells-urlmap" {
		if err := printCellsURLMap(os.Args[2:]); err != nil {
			log.Fatalf("router: cells-urlmap: %v", err)
		}
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	shutdown, err := setupTelemetry(ctx)
	if err != nil {
		log.Fatalf("router: telemetry: %v", err)
	}
	router, err := load(envOr("ROUTER_CONFIG", "/etc/nextgen/vercel.json"), os.Getenv("ROUTER_SERVICES"))
	if err != nil {
		log.Fatalf("router: %v", err)
	}
	addr := ":" + envOr("PORT", "8080")
	log.Printf("router: listening on %s, services %s", addr, strings.Join(router.serviceNames(), ", "))
	srv := &http.Server{
		Addr: addr,
		// The span starts as the method alone; ServeHTTP names it after
		// the rule that matched.
		Handler:           otelhttp.NewHandler(router, "router", otelhttp.WithSpanNameFormatter(func(_ string, r *http.Request) string { return r.Method })),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		<-ctx.Done()
		// Cloud Run gives a stopping instance 10 s.
		done, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		_ = srv.Shutdown(done)
		shutdown(done)
	}()
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

// telemetryAPI is Google's OTLP endpoint (the Telemetry API).
const telemetryAPI = "https://telemetry.googleapis.com/v1/"

// setupTelemetry exports spans and metrics over OTLP/HTTP to Google's
// Telemetry API when GOOGLE_CLOUD_PROJECT names the project to file them
// under, and only propagates trace context otherwise.
func setupTelemetry(ctx context.Context) (func(context.Context), error) {
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(propagation.TraceContext{}, propagation.Baggage{}))
	project := os.Getenv("GOOGLE_CLOUD_PROJECT")
	if project == "" {
		return func(context.Context) {}, nil
	}
	if os.Getenv("OTEL_SERVICE_NAME") == "" {
		_ = os.Setenv("OTEL_SERVICE_NAME", "zitadel.router")
	}
	// Google files metrics per instance and location and refuses a batch
	// that lacks either: the instance is made up here, and the deployment
	// names its region in OTEL_RESOURCE_ATTRIBUTES (cloud.region).
	res, err := resource.New(ctx, resource.WithFromEnv(), resource.WithTelemetrySDK(),
		resource.WithAttributes(
			attribute.String("gcp.project_id", project),
			attribute.String("service.instance.id", uuid.NewString()),
		))
	if err != nil {
		return nil, err
	}
	// Google wants a fresh OAuth token on every export, which a static OTLP
	// header can't carry: this client signs each request as the service's
	// own identity.
	client, err := google.DefaultClient(ctx, "https://www.googleapis.com/auth/cloud-platform")
	if err != nil {
		return nil, err
	}
	spans, err := otlptracehttp.New(ctx, otlptracehttp.WithEndpointURL(telemetryAPI+"traces"), otlptracehttp.WithHTTPClient(client))
	if err != nil {
		return nil, err
	}
	metrics, err := otlpmetrichttp.New(ctx, otlpmetrichttp.WithEndpointURL(telemetryAPI+"metrics"), otlpmetrichttp.WithHTTPClient(client))
	if err != nil {
		return nil, err
	}
	opts := []sdktrace.TracerProviderOption{sdktrace.WithResource(res), sdktrace.WithBatcher(spans)}
	// Cloud Run's front end samples few requests and marks the rest
	// unsampled, which a parent-based sampler would follow: the router
	// records every request, and the services below it follow the router,
	// unless OTEL_TRACES_SAMPLER names another sampler.
	if os.Getenv("OTEL_TRACES_SAMPLER") == "" {
		opts = append(opts, sdktrace.WithSampler(sdktrace.AlwaysSample()))
	}
	tp := sdktrace.NewTracerProvider(opts...)
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithResource(res), sdkmetric.WithReader(sdkmetric.NewPeriodicReader(metrics)))
	otel.SetTracerProvider(tp)
	otel.SetMeterProvider(mp)
	return func(ctx context.Context) {
		_ = tp.Shutdown(ctx)
		_ = mp.Shutdown(ctx)
	}, nil
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

// config is the part of vercel.json the router reads.
type config struct {
	Redirects []struct {
		Source      string `json:"source"`
		Destination string `json:"destination"`
		Permanent   bool   `json:"permanent"`
	} `json:"redirects"`
	Rewrites []struct {
		Source  string      `json:"source"`
		Has     []condition `json:"has"`
		Methods []string    `json:"methods"`
		// Destination is {"service": name} for a service rewrite or
		// {"status": code} for an answer of the router's own; any other
		// destination is no route of this router's.
		Destination json.RawMessage `json:"destination"`
	} `json:"rewrites"`
	Headers []struct {
		Source  string `json:"source"`
		Headers []struct {
			Key   string `json:"key"`
			Value string `json:"value"`
		} `json:"headers"`
	} `json:"headers"`
	DropRequestHeaders []string `json:"dropRequestHeaders"`
	KeepRequestHeaders []string `json:"keepRequestHeaders"`
}

type condition struct {
	Type  string `json:"type"`
	Key   string `json:"key"`
	Value string `json:"value"`
}

// destination is a rewrite's destination: a service, or a status.
type destination struct {
	Service string `json:"service"`
	Status  int    `json:"status"`
}

func parseDestination(source string, raw json.RawMessage) (destination, error) {
	var dest destination
	if err := json.Unmarshal(raw, &dest); err != nil || (dest.Service == "") == (dest.Status == 0) {
		return dest, fmt.Errorf(`rewrite %s: a destination is {"service": name} or {"status": code}`, source)
	}
	if dest.Status != 0 && (dest.Status < 400 || dest.Status > 599) {
		return dest, fmt.Errorf("rewrite %s: status %d is not an error status", source, dest.Status)
	}
	return dest, nil
}

type redirect struct {
	raw         string
	source      *regexp.Regexp
	destination string
	status      int
}

type rewrite struct {
	raw     string
	source  *regexp.Regexp
	methods []string // empty for any method
	has     []match
	service string // empty when status answers
	status  int
}

// match is one has condition of a rewrite.
type match struct {
	kind  string // host, header, query or bearer_project
	key   string
	value *regexp.Regexp // nil: the key need only be present; unused for host
	host  string         // the host a host condition names, lowercase
}

type headerRule struct {
	source  *regexp.Regexp
	headers [][2]string
}

// Router answers requests by vercel.json's rules.
type Router struct {
	redirects []redirect
	rewrites  []rewrite
	headers   []headerRule
	proxies   map[string]http.Handler
	drop      headerFilter
}

// headerFilter is which request headers never reach a service: the dropped
// names, lowercase, each a prefix when it ends in *, minus the kept ones.
type headerFilter struct {
	drop []string
	keep map[string]bool
}

func newHeaderFilter(drop, keep []string) (headerFilter, error) {
	f := headerFilter{keep: map[string]bool{}}
	for _, name := range drop {
		if strings.TrimSuffix(name, "*") == "" || strings.Contains(strings.TrimSuffix(name, "*"), "*") {
			return f, fmt.Errorf("dropRequestHeaders: %q is not a header name or a prefix ending in *", name)
		}
		f.drop = append(f.drop, strings.ToLower(name))
	}
	for _, name := range keep {
		if name == "" || strings.Contains(name, "*") {
			return f, fmt.Errorf("keepRequestHeaders: %q is not a header name", name)
		}
		f.keep[strings.ToLower(name)] = true
	}
	return f, nil
}

func (f headerFilter) drops(name string) bool {
	name = strings.ToLower(name)
	if f.keep[name] {
		return false
	}
	for _, d := range f.drop {
		if prefix, ok := strings.CutSuffix(d, "*"); ok && strings.HasPrefix(name, prefix) || d == name {
			return true
		}
	}
	return false
}

func (f headerFilter) apply(h http.Header) {
	for name := range h {
		if f.drops(name) {
			delete(h, name)
		}
	}
}

func load(path, services string) (*Router, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	upstreams, err := parseServices(services)
	if err != nil {
		return nil, err
	}
	return newRouter(data, upstreams)
}

// parseServices reads ROUTER_SERVICES: name=URL pairs, comma-separated.
func parseServices(value string) (map[string]*url.URL, error) {
	upstreams := map[string]*url.URL{}
	for pair := range strings.SplitSeq(value, ",") {
		pair = strings.TrimSpace(pair)
		if pair == "" {
			continue
		}
		name, raw, ok := strings.Cut(pair, "=")
		if !ok || name == "" {
			return nil, fmt.Errorf("ROUTER_SERVICES: %q is not name=URL", pair)
		}
		u, err := url.Parse(raw)
		if err != nil || u.Scheme == "" || u.Host == "" {
			return nil, fmt.Errorf("ROUTER_SERVICES: %s's URL %q is not absolute", name, raw)
		}
		upstreams[name] = u
	}
	if len(upstreams) == 0 {
		return nil, errors.New("ROUTER_SERVICES names no service")
	}
	return upstreams, nil
}

func newRouter(data []byte, upstreams map[string]*url.URL) (*Router, error) {
	var c config
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("vercel.json: %w", err)
	}
	drop, err := newHeaderFilter(c.DropRequestHeaders, c.KeepRequestHeaders)
	if err != nil {
		return nil, err
	}
	r := &Router{proxies: map[string]http.Handler{}, drop: drop}
	for _, h := range c.Headers {
		re, err := compile(h.Source)
		if err != nil {
			return nil, err
		}
		rule := headerRule{source: re}
		for _, kv := range h.Headers {
			rule.headers = append(rule.headers, [2]string{kv.Key, kv.Value})
		}
		r.headers = append(r.headers, rule)
	}
	for _, d := range c.Redirects {
		re, err := compile(d.Source)
		if err != nil {
			return nil, err
		}
		status := http.StatusTemporaryRedirect
		if d.Permanent {
			status = http.StatusPermanentRedirect
		}
		r.redirects = append(r.redirects, redirect{raw: d.Source, source: re, destination: d.Destination, status: status})
	}
	for _, w := range c.Rewrites {
		dest, err := parseDestination(w.Source, w.Destination)
		if err != nil {
			return nil, err
		}
		if _, ok := upstreams[dest.Service]; dest.Service != "" && !ok {
			continue
		}
		re, err := compile(w.Source)
		if err != nil {
			return nil, err
		}
		rule := rewrite{raw: w.Source, source: re, service: dest.Service, status: dest.Status}
		for _, m := range w.Methods {
			if m == "" {
				return nil, fmt.Errorf("rewrite %s: a method is empty", w.Source)
			}
			rule.methods = append(rule.methods, strings.ToUpper(m))
		}
		for _, cond := range w.Has {
			m, err := newMatch(cond)
			if err != nil {
				return nil, fmt.Errorf("rewrite %s: %w", w.Source, err)
			}
			rule.has = append(rule.has, m)
		}
		r.rewrites = append(r.rewrites, rule)
	}
	for name, u := range upstreams {
		r.proxies[name] = r.proxy(u)
	}
	return r, nil
}

// newMatch reads one has condition: host takes a value, header and query a
// key and, optionally, a value that must match the whole of the key's first
// value.
func newMatch(cond condition) (match, error) {
	m := match{kind: cond.Type, key: cond.Key}
	switch cond.Type {
	case "host":
		if cond.Value == "" || cond.Key != "" {
			return m, errors.New("a host condition takes a value and no key")
		}
		m.host = strings.ToLower(cond.Value)
		return m, nil
	case "bearer_project":
		if cond.Value == "" || cond.Key != "" {
			return m, errors.New("a bearer_project condition takes a value and no key")
		}
		re, err := regexp.Compile("^(?:" + cond.Value + ")$")
		if err != nil {
			return m, fmt.Errorf("the bearer_project condition: %w", err)
		}
		m.value = re
		return m, nil
	case "header", "query":
		if cond.Key == "" {
			return m, fmt.Errorf("a %s condition takes a key", cond.Type)
		}
		if cond.Value != "" {
			re, err := regexp.Compile("^(?:" + cond.Value + ")$")
			if err != nil {
				return m, fmt.Errorf("the %s condition on %s: %w", cond.Type, cond.Key, err)
			}
			m.value = re
		}
		return m, nil
	}
	return m, fmt.Errorf("condition type %q is not supported: host, header, query or bearer_project", cond.Type)
}

func (m match) matches(req *http.Request, host string) bool {
	var values []string
	switch m.kind {
	case "host":
		return m.host == host
	case "bearer_project":
		project, ok := bearerProject(req)
		return ok && m.value.MatchString(project)
	case "header":
		values = req.Header.Values(m.key)
	case "query":
		values = req.URL.Query()[m.key]
	}
	if len(values) == 0 {
		return false
	}
	return m.value == nil || m.value.MatchString(values[0])
}

func (rule rewrite) matches(req *http.Request, host, path string) bool {
	if len(rule.methods) > 0 && !slices.Contains(rule.methods, req.Method) {
		return false
	}
	for _, m := range rule.has {
		if !m.matches(req, host) {
			return false
		}
	}
	return rule.source.MatchString(path)
}

// route is the first rewrite that matches req, nil for none.
func (r *Router) route(req *http.Request) *rewrite {
	host := strings.ToLower(req.Host)
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	for i := range r.rewrites {
		if r.rewrites[i].matches(req, host, req.URL.Path) {
			return &r.rewrites[i]
		}
	}
	return nil
}

func (r *Router) serviceNames() []string {
	names := make([]string, 0, len(r.proxies))
	for name := range r.proxies {
		names = append(names, name)
	}
	return names
}

func (r *Router) proxy(target *url.URL) http.Handler {
	return &httputil.ReverseProxy{
		// A client span per request to a service, whose context the
		// request carries on as traceparent.
		// The targets are the sidecars ROUTER_SERVICES names, never a URL
		// a request supplies.
		//egress:allow operator-configured upstreams on localhost, not user-injectable (ADR 061)
		Transport: otelhttp.NewTransport(http.DefaultTransport),
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(target)
			// A header a service trusts comes from the router or another
			// server, never from the client (ADR 103 §8).
			r.drop.apply(pr.Out.Header)
			// The service sees the host the browser asked for, as on
			// Vercel, and the proxy in front of this router stays the
			// first hop of X-Forwarded-For and the scheme's source.
			pr.Out.Host = pr.In.Host
			pr.Out.Header["X-Forwarded-For"] = pr.In.Header["X-Forwarded-For"]
			pr.SetXForwarded()
			if proto := pr.In.Header.Get("X-Forwarded-Proto"); proto != "" {
				pr.Out.Header.Set("X-Forwarded-Proto", proto)
			}
		},
		// Streams (server-sent events, MCP) reach the client as written.
		FlushInterval: -1,
		ModifyResponse: func(res *http.Response) error {
			r.setHeaders(res.Header, res.Request.URL.Path)
			return nil
		},
	}
}

func (r *Router) setHeaders(h http.Header, path string) {
	for _, rule := range r.headers {
		if rule.source.MatchString(path) {
			for _, kv := range rule.headers {
				h.Set(kv[0], kv[1])
			}
		}
	}
}

func (r *Router) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	path := req.URL.Path
	span := trace.SpanFromContext(req.Context())
	for _, d := range r.redirects {
		if m := d.source.FindStringSubmatch(path); m != nil {
			name(span, req, d.raw, "redirect")
			location := expand(d.destination, d.source, m)
			if req.URL.RawQuery != "" && !strings.Contains(location, "?") {
				location += "?" + req.URL.RawQuery
			}
			r.setHeaders(w.Header(), path)
			http.Redirect(w, req, location, d.status)
			return
		}
	}
	if rule := r.route(req); rule != nil {
		if rule.status != 0 {
			name(span, req, rule.raw, "refused")
			r.setHeaders(w.Header(), path)
			http.Error(w, http.StatusText(rule.status), rule.status)
			return
		}
		name(span, req, rule.raw, rule.service)
		r.proxies[rule.service].ServeHTTP(w, req)
		return
	}
	name(span, req, "", "none")
	r.setHeaders(w.Header(), path)
	http.NotFound(w, req)
}

// name names a request's span after the rule that matched, as a route,
// and records where the request went.
func name(span trace.Span, req *http.Request, route, service string) {
	if route != "" {
		span.SetName(req.Method + " " + route)
		span.SetAttributes(attribute.String("http.route", route))
	}
	span.SetAttributes(attribute.String("zitadel.router.service", service))
}

// expand replaces each :name of a redirect's destination with what the
// source's group of that name matched.
func expand(destination string, source *regexp.Regexp, match []string) string {
	return namedParam.ReplaceAllStringFunc(destination, func(param string) string {
		if i := source.SubexpIndex(param[1:]); i > 0 {
			return match[i]
		}
		return param
	})
}

var namedParam = regexp.MustCompile(`:[A-Za-z0-9_]+`)

// compile turns a path-to-regexp source, as vercel.json spells it, into an
// anchored regular expression that matches the whole path.
func compile(source string) (*regexp.Regexp, error) {
	var b strings.Builder
	b.WriteString("^")
	for i := 0; i < len(source); {
		c := source[i]
		if c == '/' && i+1 < len(source) && (source[i+1] == ':' || source[i+1] == '(') {
			group, n, err := param(source[i+1:])
			if err != nil {
				return nil, fmt.Errorf("source %s: %w", source, err)
			}
			j := i + 1 + n
			if j < len(source) && source[j] == '?' {
				b.WriteString("(?:/" + group + ")?")
				j++
			} else {
				b.WriteString("/" + group)
			}
			i = j
			continue
		}
		if c == ':' || c == '(' {
			group, n, err := param(source[i:])
			if err != nil {
				return nil, fmt.Errorf("source %s: %w", source, err)
			}
			b.WriteString(group)
			i += n
			continue
		}
		if c == '?' || c == '*' || c == '+' || c == '{' || c == ')' {
			return nil, fmt.Errorf("source %s: %q at %d is not supported", source, c, i)
		}
		b.WriteString(regexp.QuoteMeta(string(c)))
		i++
	}
	b.WriteString("$")
	re, err := regexp.Compile(b.String())
	if err != nil {
		return nil, fmt.Errorf("source %s: %w", source, err)
	}
	return re, nil
}

// param reads one :name, :name(regex) or (regex) at the start of s and
// returns it as a group, with the number of bytes it took.
func param(s string) (string, int, error) {
	i := 0
	name := ""
	if s[0] == ':' {
		i = 1
		for i < len(s) && (isWord(s[i])) {
			i++
		}
		name = s[1:i]
		if name == "" {
			return "", 0, errors.New("a parameter has no name")
		}
		if i >= len(s) || s[i] != '(' {
			return "(?P<" + name + ">[^/]+)", i, nil
		}
	}
	// A parenthesised regex, nested groups and escapes included.
	start := i + 1
	depth := 0
	for ; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				body := s[start:i]
				if name != "" {
					return "(?P<" + name + ">" + body + ")", i + 1, nil
				}
				return "(" + body + ")", i + 1, nil
			}
		}
	}
	return "", 0, errors.New("a group is not closed")
}

func isWord(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// bearerProject is the project a request's bearer names, when the bearer is
// a sealed token: a compact JWE (five parts), after any zs_<cell>_ prefix,
// whose protected header names it in zitadel_project. Nothing is decrypted
// or verified.
func bearerProject(req *http.Request) (string, bool) {
	raw, ok := strings.CutPrefix(req.Header.Get("Authorization"), "Bearer ")
	if !ok {
		return "", false
	}
	// A project secret of a cell's project starts with zs_<cell>_ (ADR 103
	// §8); the server holds the prefix to the header, so routing reads the
	// header past it.
	if rest, prefixed := strings.CutPrefix(raw, "zs_"); prefixed {
		if _, sealed, found := strings.Cut(rest, "_"); found {
			raw = sealed
		}
	}
	if strings.Count(raw, ".") != 4 {
		return "", false
	}
	encoded, _, _ := strings.Cut(raw, ".")
	decoded, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return "", false
	}
	var header struct {
		Project string `json:"zitadel_project"`
	}
	if json.Unmarshal(decoded, &header) != nil || header.Project == "" {
		return "", false
	}
	return header.Project, true
}
