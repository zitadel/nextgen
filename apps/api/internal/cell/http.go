package cell

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ogen-go/ogen/uri"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/httputil"
)

const (
	// RequestedCellHeader asks a create to place the project in a cell; the
	// query parameter "cell" does the same.
	RequestedCellHeader = "X-Zitadel-Cell"
	// ServedByHeader says which cell answered a forwarded request.
	ServedByHeader = "X-Zitadel-Served-Cell"
	// RegionHeader says which Vercel region ran the answering function.
	RegionHeader = "X-Zitadel-Served-Region"
	// RelayedHeader marks a request one server already relayed to a cell, so
	// it is never relayed a second time. Its value is signed for the
	// receiver (signRelayed); one that does not verify is ignored.
	RelayedHeader = "X-Zitadel-Cell-Relayed"
	// ControlPlanePath is the control plane's explicit path prefix: a cell
	// relays what belongs to the platform to Base + "/cp" + path, since the
	// plain path may enter at a cell again.
	ControlPlanePath = "cp"
	// RouteHeader says how a request reached the cell that answered it:
	// "edge" (the edge routed it), "relay" (another server relayed it).
	RouteHeader  = "X-Zitadel-Cell-Route"
	bypassHeader = "x-vercel-protection-bypass"
	apiPrefix    = "/api/v1"
	// oauthLoginPathHeader is oauth.LoginPathHeader (the oauth package
	// imports far more than a router should).
	oauthLoginPathHeader = "X-Zitadel-Login-Path"
	maxBody              = 4 << 20
)

// The hop only reaches this deployment's own origin (NEXTGEN_CELL_BASE or
// VERCEL_URL), which the operator configures; no request picks it.
var client = &http.Client{Timeout: 25 * time.Second, CheckRedirect: keepRedirect} //egress:allow operator-configured cell origin, not user-injectable

// platformClient reaches the control plane in the lead's function, through
// the edge. Its bound is above the cron jobs' budgets (4m30s), which reach
// the control plane this way.
var platformClient = &http.Client{Timeout: 5 * time.Minute, CheckRedirect: keepRedirect} //egress:allow operator-configured lead cell origin, not user-injectable

// keepRedirect hands a redirect back to the caller as it came: a relay
// follows none (an OAuth redirect is the browser's, with its cookies, and a
// fetched redirect target would be answered under the cloud's origin).
func keepRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

// wrap puts the cell behaviour in front of a server's handler: a cell routes
// what reaches it (cellRouter), a control plane forwards what belongs to a
// cell (controlPlane). Anything else gets next as it is.
func wrap(cfg Config, next http.Handler) http.Handler {
	region := servingRegion()
	if (cfg.IsCell() || cfg.IsControlPlane()) && cfg.Base == "" && len(cfg.Bases) == 0 {
		slog.Error("cell: no NEXTGEN_CELL_BASE or NEXTGEN_CELL_BASES: every relay to another server fails")
	}
	switch {
	case cfg.IsCell():
		slog.Info("cell: serving as a cell", slog.String("cell", cfg.Self), slog.Bool("hop_secret", len(cfg.Secret) > 0))
		if len(cfg.Secret) == 0 && len(cfg.HopKey) == 0 {
			slog.Error("cell: no hop secret: this cell believes no relay, hop, signed create or client address")
		}
		return &cellRouter{cfg: cfg, next: next, region: region}
	case cfg.IsControlPlane():
		slog.Info("cell: serving as the control plane", slog.Any("cells", cfg.Cells), slog.String("base", cfg.Base),
			slog.Bool("bypass", cfg.Bypass != ""), slog.Bool("hop_secret", len(cfg.Secret) > 0))
		if len(cfg.Secret) == 0 {
			slog.Error("cell: no hop secret: the control plane can sign nothing a cell believes")
		}
		cp := &controlPlane{cfg: cfg, next: next, dir: cfg.directory(), region: region}
		if cfg.Lead != "" {
			// Alone in the lead's function, whose cell is not set up.
			return platformAlone(cfg, cp)
		}
		return cp
	default:
		if cfg.Lead != "" {
			slog.Info("cell: serving as the control plane alone, in the lead's function", slog.String("lead", cfg.Lead))
			return platformAlone(cfg, next)
		}
		return next
	}
}

// cellRouter serves on a cell what is its own and relays the rest once: a
// project another cell holds to that cell, what no cell holds to the
// control plane (ControlPlanePath).
type cellRouter struct {
	cfg    Config
	next   http.Handler
	region string
}

// entry is how a request reached the cell.
type entry struct {
	// relayed: another of our servers relayed it here (RelayedHeader).
	relayed bool
	// prefixed: its path named this cell ("/eu1/..."), which only our
	// servers and an edge's path routing do.
	prefixed bool
	// signed: the control plane addressed it to this cell (a signed create,
	// a hop); it is served here, whatever the path.
	signed bool
	// secret is the project of the cell secret it carries, if any.
	secret string
}

// destination is where a request goes: target "" serves it here.
type destination struct {
	target string
	// route names the way on the request's span (zitadel.cell.route).
	route string
	// asCame passes the caller's cookies and origin on and its cookies back
	// (see relay).
	asCame  bool
	project string
	attrs   []attribute.KeyValue
}

var platformRelay = destination{target: ControlPlanePath, route: "platform_relay", asCame: true}

func (c *cellRouter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// A health check asks after this server, not the control plane.
	switch strings.TrimPrefix(r.URL.Path, apiPrefix) {
	case "/livez", "/readyz":
		c.next.ServeHTTP(w, r)
		return
	}
	if len(r.Header.Values("Authorization")) > 1 {
		writeError(w, http.StatusBadRequest, "cell.authorization", "a request carries one Authorization header at most")
		return
	}
	var in entry
	var local bool
	r, in.prefixed, local = stripPathPrefix(r, "/"+c.cfg.Self)
	if in.prefixed && !local {
		writeError(w, http.StatusBadRequest, "cell.path", "the path after the cell prefix must not start with two slashes")
		return
	}
	switch {
	// What a cell relayed to the control plane: the lead's cell hands it to
	// the control plane beside it, another cell passes it to the lead, as it
	// came and still signed for the control plane.
	case isControlPlanePath(r.URL.Path) && c.cfg.localPlatform() != nil:
		passOn(w, r, c.cfg, "", false)
		return
	case isControlPlanePath(r.URL.Path) && c.cfg.Lead != "" && c.cfg.Lead != c.cfg.Self && !in.prefixed:
		passOn(w, r, c.cfg, c.cfg.CellBase(c.cfg.Lead), true)
		return
	case isControlPlanePath(r.URL.Path):
		writeUnavailable(w, "cell.platform_elsewhere", "the control plane does not run here")
		return
	case r.URL.Path == AbandonPath && r.Method == http.MethodPost:
		serveAbandon(w, r, c.cfg)
		return
	}
	r, in.relayed = c.arrived(r)
	span := trace.SpanFromContext(r.Context())
	span.SetAttributes(attribute.String("zitadel.cell", c.cfg.Self), attribute.String("cloud.region", c.region))
	// A create the edge sent here is the control plane's to place. A signed
	// create is its answer.
	if !in.relayed && !in.prefixed && isProjectCreate(r) && r.Header.Get(CreateHeader) == "" {
		c.relay(w, r, span, platformRelay)
		return
	}
	r, in.signed = c.admitSigned(w, r, span)
	if r == nil {
		return
	}
	in.secret, _ = secretOf(r)
	d, ok := c.route(w, r, span, in)
	switch {
	case !ok:
	case d.target != "":
		c.relay(w, r, span, d)
	case in.relayed:
		c.serveHere(w, r, span, "relay", in.secret)
	default:
		c.serveHere(w, r, span, "edge", in.secret)
	}
}

// arrived is r with what a relay signed for this cell believed: the caller's
// address, and the host the caller asked at the cell that relayed it, which
// Origin checks, cookies and redirects follow as they would have had the
// request come here directly. relayed says another of our servers sent it.
func (c *cellRouter) arrived(r *http.Request) (_ *http.Request, relayed bool) {
	now := time.Now()
	relayed = c.cfg.relayedTo(r, c.cfg.Self, now)
	r = c.cfg.trustClientIP(r, c.cfg.Self, now)
	if host, ok := c.cfg.trustedHost(r, c.cfg.Self, now); ok && relayed {
		r.Host = host
	}
	r.Header.Del(HostHeader)
	return r, relayed
}

// admitSigned holds what the control plane signed for this cell to the
// request it signed it for: only the control plane creates a project in a
// cell, and a hop serves the one request it was signed for. It answers
// itself, and returns nil, when one does not hold. A hop this cell cannot
// verify (a hop secret rotating, a hop that expired on its way) is a fault
// between our servers, not the person's credential: 503.
func (c *cellRouter) admitSigned(w http.ResponseWriter, r *http.Request, span trace.Span) (_ *http.Request, signed bool) {
	if isProjectCreate(r) {
		var ok bool
		if r, ok = admitCreate(w, r, c.cfg); !ok {
			return nil, false
		}
		signed = true
	}
	if bearer := BearerOf(r); strings.HasPrefix(bearer, HopPrefix) {
		h, err := c.cfg.VerifyHop(bearer)
		if err != nil {
			slog.WarnContext(r.Context(), "cell: a hop could not be verified", slog.Any("err", err))
			writeError(w, http.StatusServiceUnavailable, "cell.hop_unavailable", "the hop could not be verified")
			return nil, false
		}
		var ok bool
		if r, ok = admitHop(w, r, bearer, h); !ok {
			return nil, false
		}
		span.SetAttributes(attribute.String("zitadel.cell.credential", "hop"))
		signed = true
	}
	return r, signed
}

// route is where an admitted request goes. ok is false when route answered
// it itself: 503 when nothing can say where its project is, which served
// here would be refused or not found as another cell's.
func (c *cellRouter) route(w http.ResponseWriter, r *http.Request, span trace.Span, in entry) (_ destination, ok bool) {
	switch {
	case in.secret != "":
		return c.routeSecret(w, r, span, in)
	case in.signed:
		return destination{}, true
	// The MCP endpoint is the control plane's: its tool calls run
	// in-process, behind no routing, so on a cell they would be answered
	// from this cell's database. A project secret stays: its data is here.
	case isMCPPath(r.URL.Path):
		return platformRelay, true
	case in.relayed:
		return destination{}, true
	// The platform's own surface is the control plane's.
	case isPlatformPath(r.URL.Path):
		return platformRelay, true
	}
	projectID := publicRoute(r)
	named := projectID != ""
	if !named {
		projectID, named = requestProject(r.URL.Path)
		// A project's lifecycle and access are the control plane's,
		// whatever cell holds the project.
		if named && controlPlaneServes(r.Method, strings.TrimPrefix(r.URL.Path, apiPrefix)) {
			projectID, named = "", false
		}
	}
	known := false
	if named {
		pl, found, err := lookupPlacement(r.Context(), c.cfg, projectID)
		if err != nil && !errors.Is(err, errNoPlatform) {
			placementUnknown(w, span, projectID)
			return destination{}, false
		}
		known = found || err != nil
		if found && pl.Cell != c.cfg.Self {
			// relay holds the answer to the policy the home cell stamps on it.
			return destination{target: pl.Cell, route: "placement_relay", asCame: true, project: projectID, attrs: []attribute.KeyValue{
				attribute.String("zitadel.cell.jurisdiction", pl.Jurisdiction), attribute.String("zitadel.cell.edge_cache", pl.EdgeCache)}}, true
		}
	}
	// What entered here and no cell holds (the platform's own login, a
	// project created before this cell's copy caught up, a flow the control
	// plane started) is the control plane's, which passes it on if its
	// directory names a cell.
	if !in.prefixed && !known {
		d := platformRelay
		d.project = projectID
		return d, true
	}
	return destination{}, true
}

// routeSecret routes a request that carries a cell secret. The platform's own
// paths are the control plane's whatever the credential; a project's own
// paths are the secret's cell's to authenticate: relayed here, this cell;
// entered here, the one the placements say, or the control plane's to find.
// A secret this cell holds stays here whatever the path names: the API
// refuses a path project that is not the secret's.
func (c *cellRouter) routeSecret(w http.ResponseWriter, r *http.Request, span trace.Span, in entry) (_ destination, ok bool) {
	if in.relayed {
		return destination{}, true
	}
	if !in.prefixed && !in.signed && secretGoesToPlatform(r) {
		return platformRelay, true
	}
	pl, found, err := lookupPlacement(r.Context(), c.cfg, in.secret)
	switch {
	case errors.Is(err, errNoPlatform):
	case err != nil:
		placementUnknown(w, span, in.secret)
		return destination{}, false
	case !found:
		return destination{target: ControlPlanePath, route: "platform_relay", project: in.secret}, true
	case pl.Cell != c.cfg.Self:
		// As it came: the SDK proxy sends the browser's cookies and its
		// forwarded origin with the secret (the session exchange), and the
		// session cookie the home cell sets has to reach the browser.
		return destination{target: pl.Cell, route: "relay_out", asCame: true, attrs: []attribute.KeyValue{attribute.Bool("zitadel.cell.edge_miss", true)}}, true
	}
	return destination{}, true
}

// relay sends r on to d, naming the way on span.
func (c *cellRouter) relay(w http.ResponseWriter, r *http.Request, span trace.Span, d destination) {
	span.SetAttributes(append(d.attrs, attribute.String("zitadel.cell.route", d.route))...)
	var attrs []attribute.KeyValue
	if d.project != "" {
		attrs = append(attrs, attribute.String("zitadel.project_id", d.project))
		span.SetAttributes(attrs...)
	}
	relay(w, r, c.cfg, d.target, r.Header.Get("Authorization"), d.asCame, attrs...)
}

// serveHere serves r on this cell, under its project's cache policy: no
// shared cache keeps the answer unless the project allows that everywhere.
func (c *cellRouter) serveHere(w http.ResponseWriter, r *http.Request, span trace.Span, route, secretProject string) {
	span.SetAttributes(attribute.String("zitadel.cell.route", route))
	policy, jurisdiction := EdgeCacheNone, ""
	if projectID := servedProject(r, secretProject); projectID != "" {
		if pl, found, _ := lookupPlacement(r.Context(), c.cfg, projectID); found && pl.Cell == c.cfg.Self {
			policy, jurisdiction = pl.EdgeCache, pl.Jurisdiction
		}
	}
	span.SetAttributes(attribute.String("zitadel.cell.edge_cache", policy))
	if pf := c.cfg.platform(); pf != nil {
		pf.lastSource().Annotate(RequestSpan(r.Context()))
	}
	w = &answerWriter{ResponseWriter: w, before: func(h http.Header) { limitEdgeCaching(r, h, policy, jurisdiction) }}
	w.Header().Set(ServedByHeader, c.cfg.Self)
	w.Header().Set(RegionHeader, c.region)
	w.Header().Set(RouteHeader, route)
	c.next.ServeHTTP(w, r)
}

// platformAlone serves a deployment without cells, whose lead's function
// runs the control plane alone (cmd/cloud-launcher): the other regions'
// functions send it everything on the lead's path, "/<lead>/cp/...", with
// the caller's host and address signed. It strips the path and believes
// them, and serves the rest as the edge sent it.
func platformAlone(cfg Config, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r, under, local := stripPathPrefix(r, "/"+cfg.Lead)
		if local || !under {
			r, under, local = stripPathPrefix(r, "/"+ControlPlanePath)
		}
		if under && !local {
			writeError(w, http.StatusBadRequest, "cell.path", "the path after the control plane prefix must not start with two slashes")
			return
		}
		r = r.Clone(r.Context())
		now := time.Now()
		if host, ok := cfg.trustedHost(r, ControlPlanePath, now); ok {
			r.Host = host
			r.Header.Set("X-Forwarded-Host", host)
		}
		r.Header.Del(HostHeader)
		r.Header.Del(platformForwardedHeader)
		next.ServeHTTP(w, cfg.trustClientIP(r, ControlPlanePath, now))
	})
}

// ForwardToPlatform serves a cell's function in a deployment that has not
// set the cell up: everything goes to the control plane in the lead's
// function (cmd/cloud-launcher).
func (rt *Runtime) ForwardToPlatform() http.Handler {
	cfg := rt.Config()
	base := cfg.CellBase(ControlPlanePath)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		passOn(w, r, cfg, base, true)
	})
}

// forwardPersons is the control plane's forwarding alone, for requests that
// reach the API in-process and not through [Wrap]: the MCP endpoint's tool
// calls. A person's call about a project in a cell goes to that cell on a
// hop that names them, as it would over HTTP; everything else, and anything
// off the control plane, goes to next.
func forwardPersons(cfg Config, next http.Handler) http.Handler {
	if !cfg.IsControlPlane() {
		return next
	}
	return &controlPlane{cfg: cfg, next: next, dir: cfg.directory(), region: servingRegion(), inProcess: true}
}

type controlPlane struct {
	cfg    Config
	next   http.Handler
	dir    *Directory
	region string
	// inProcess is the MCP endpoint's forwarding (forwardPersons): its
	// bearer is a token issued for the endpoint, which only this server
	// takes, so nothing is relayed with it as it came; a person's call goes
	// on a hop.
	inProcess bool
}

var propagator = propagation.TraceContext{}

func (c *controlPlane) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Zitadel-Control-Plane-Region", c.region)
	r = c.cfg.trustClientIP(r, ControlPlanePath, time.Now())
	r, under, local := stripPathPrefix(r, "/"+ControlPlanePath)
	if under && !local {
		writeError(w, http.StatusBadRequest, "cell.path", "the path after the control plane prefix must not start with two slashes")
		return
	}
	if r.URL.Path == ClaimPath && r.Method == http.MethodPost {
		c.serveClaim(w, r)
		return
	}
	if r.URL.Path == EventsPath && r.Method == http.MethodPost {
		c.serveEvents(w, r)
		return
	}
	span := trace.SpanFromContext(r.Context())
	span.SetAttributes(attribute.String("zitadel.cell", "control-plane"), attribute.String("cloud.region", c.region))
	// A secret goes to the cell the directory names for its project, also
	// when a cell relayed it here (its copy did not have the project yet).
	// A platform call is the control plane's own, whatever the credential.
	if secretProject, ok := secretOf(r); ok && c.dir != nil && !secretGoesToPlatform(r) {
		cellID, ok := c.cellOf(w, r, secretProject)
		if !ok {
			return
		}
		if c.cfg.Knows(cellID) {
			span.SetAttributes(attribute.String("zitadel.cell.route", "relay_out"), attribute.String("zitadel.project_id", secretProject))
			relay(w, r, c.cfg, cellID, r.Header.Get("Authorization"), false, attribute.String("zitadel.project_id", secretProject))
			return
		}
	}
	// What a browser or an SDK proxy calls without a credential for a cell
	// project (its OAuth server, its end-user session, its flows) goes on
	// once, as it came, to the project's cell, which answers as if it had
	// been called directly.
	if projectID := publicRoute(r); projectID != "" && c.dir != nil && !c.inProcess {
		cellID, ok := c.cellOf(w, r, projectID)
		if !ok {
			return
		}
		if c.cfg.Knows(cellID) {
			span.SetAttributes(attribute.String("zitadel.cell.route", "public_relay"), attribute.String("zitadel.project_id", projectID))
			relay(w, r, c.cfg, cellID, r.Header.Get("Authorization"), true, attribute.String("zitadel.project_id", projectID))
			return
		}
	}
	rest := strings.TrimPrefix(r.URL.Path, apiPrefix)
	if r.Method == http.MethodPost && (rest == "/projects" || rest == "/projects/") {
		c.create(w, r)
		return
	}
	projectID, ok := cellProjectOf(rest)
	if !ok || c.dir == nil || controlPlaneServes(r.Method, rest) {
		c.next.ServeHTTP(w, r)
		return
	}
	cellID, found := c.cellOf(w, r, projectID)
	if !found {
		return
	}
	if cellID == "" {
		c.next.ServeHTTP(w, r)
		return
	}
	// A state-changing cookie request must come from the page's own origin
	// (the CSRF token stays in the control plane, which never reads it
	// here). What the person may do is the cell's Check to decide.
	if !safeOrigin(r) {
		writeError(w, http.StatusForbidden, "cell.origin", "a cookie request must come from this origin")
		return
	}
	c.forward(w, r, cellID, projectID)
}

// cellOf is the cell the directory names for projectID, "" for none. It answers 503 itself, with ok false,
// when the directory could not be read.
func (c *controlPlane) cellOf(w http.ResponseWriter, r *http.Request, projectID string) (_ string, ok bool) {
	cellID, err := c.dir.Get(r.Context(), projectID)
	if err != nil {
		slog.ErrorContext(r.Context(), "cell: directory lookup failed", slog.Any("err", err))
		writeError(w, http.StatusServiceUnavailable, "cell.directory_unavailable", "the cell directory could not be read")
		return "", false
	}
	return cellID, true
}

// create takes ?cell= (or the header) off a create and records it for the
// handler, which creates the project in that cell.
func (c *controlPlane) create(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	id := strings.TrimSpace(q.Get("cell"))
	if id == "" {
		id = strings.TrimSpace(r.Header.Get(RequestedCellHeader))
	}
	ctx := r.Context()
	if id != "" {
		// Naming a cell is a platform operator's call (the handler checks);
		// everyone else names a residency and the handler picks the cell.
		if !c.cfg.Knows(id) {
			writeError(w, http.StatusBadRequest, "cell.unknown", "there is no such cell")
			return
		}
		ctx = WithRequestedCell(ctx, id)
	}
	// The console signs people in with a session cookie, which createProject
	// takes no part in (it takes a person's token or nothing). So the
	// control plane asks itself who the cookie's person is, so a console
	// session owns the project it places; an unsafe cookie request must come
	// from the page's own origin. Without a session (the CLI's setup before
	// sign-in) the project is unowned until it is claimed.
	if r.Header.Get("Authorization") == "" && hasSessionCookie(r) {
		if origin := r.Header.Get("Origin"); origin == "" || !sameHost(origin, r.Host) {
			writeError(w, http.StatusForbidden, "cell.origin", "a cookie request must come from this origin")
			return
		}
		userID, err := c.sessionPerson(r)
		if err != nil {
			// The error can carry what the caller sent; the span keeps it.
			trace.SpanFromContext(r.Context()).RecordError(err)
			slog.InfoContext(r.Context(), "cell: create without a person")
			writeSessionError(w, err)
			return
		}
		ctx = WithCreator(ctx, userID)
	}
	q.Del("cell")
	r = r.WithContext(ctx)
	r.URL.RawQuery = q.Encode()
	c.next.ServeHTTP(w, r)
}

// cellProjectOf is the project of a path under /api/v1 that a cell serves:
// /projects/{project_id}/... and nothing else. The platform's own surface
// (/platform/...) is the control plane's.
func cellProjectOf(rest string) (string, bool) {
	segs := strings.Split(strings.Trim(rest, "/"), "/")
	if len(segs) >= 3 && segs[0] == "projects" && domain.ValidCellSecretProject(segs[1]) {
		return segs[1], true
	}
	return "", false
}

// subStatusError is a sub-request that answered other than OK: a refusal
// (401, 403, 404) or a failure (subFailed).
type subStatusError struct {
	what string
	code int
}

func (e subStatusError) Error() string {
	return fmt.Sprintf("%s answered %d", e.what, e.code)
}

// subFailed says a sub-request's status means the control plane could not
// tell, not that it refused: a server error or a rate limit.
func subFailed(code int) bool {
	return code >= 500 || code == http.StatusTooManyRequests
}

// writeSessionError answers a request whose session's person could not be
// named: 401 when the session was refused, 503 when the control plane could
// not tell.
func writeSessionError(w http.ResponseWriter, err error) {
	if e, ok := errors.AsType[subStatusError](err); ok && subFailed(e.code) {
		writeUnavailable(w, "cell.session_unavailable", "the session could not be checked right now; try again shortly")
		return
	}
	writeError(w, http.StatusUnauthorized, "cell.session", "the session does not sign a person in")
}

// placementUnknown answers a request for a project whose cell neither of the
// control plane's databases could say.
func placementUnknown(w http.ResponseWriter, span trace.Span, projectID string) {
	span.SetAttributes(attribute.Bool("zitadel.cell.placement_unknown", true), attribute.String("zitadel.project_id", projectID))
	// The answer is kept that long: a retry sooner gets it again.
	w.Header().Set("Retry-After", strconv.Itoa(int(placementRetry/time.Second)))
	writeError(w, http.StatusServiceUnavailable, "cell.directory_unavailable", "the project's cell could not be looked up")
}

// writeUnavailable answers 503 with a short Retry-After.
func writeUnavailable(w http.ResponseWriter, code, message string) {
	w.Header().Set("Retry-After", "1")
	writeError(w, http.StatusServiceUnavailable, code, message)
}

// sessionPerson is the person the request's session cookie signs in, as the
// control plane's own GET /platform/me answers.
func (c *controlPlane) sessionPerson(r *http.Request) (string, error) {
	sub, err := http.NewRequestWithContext(r.Context(), http.MethodGet, apiPrefix+"/platform/me", nil)
	if err != nil {
		return "", err
	}
	sub.Host = r.Host
	for _, h := range []string{"Cookie", "User-Agent", "X-Forwarded-For", "X-Forwarded-Host", "X-Forwarded-Proto"} {
		if v := r.Header.Values(h); len(v) > 0 {
			sub.Header[h] = v
		}
	}
	rec := httptest.NewRecorder()
	c.serveSub(rec, sub)
	if rec.Code != http.StatusOK {
		return "", subStatusError{what: "users/me", code: rec.Code}
	}
	var me struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &me); err != nil || me.ID == "" {
		return "", fmt.Errorf("users/me named no person")
	}
	return me.ID, nil
}

// serveSub runs an in-process sub-request in a child span of its own, so the
// API's route naming lands on that span and not on the request's server span.
func (c *controlPlane) serveSub(w http.ResponseWriter, sub *http.Request) {
	ctx, span := startSpan(sub.Context(), "cell.subrequest "+sub.URL.Path, trace.SpanKindInternal)
	defer span.End()
	c.next.ServeHTTP(w, sub.WithContext(ctx))
}

// safeOrigin reports whether a request may change state with a cookie: a
// read, a bearer, or the page's own origin.
func safeOrigin(r *http.Request) bool {
	if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Header.Get("Authorization") != "" {
		return true
	}
	origin := r.Header.Get("Origin")
	return origin != "" && sameHost(origin, r.Host)
}

func sameHost(origin, host string) bool {
	u, err := url.Parse(origin)
	return err == nil && strings.EqualFold(u.Host, host)
}

// PersonOf tells the control plane who a request signs in: the person, or
// ok=false for anything that is not one. The server installs it
// (SetPersonOf); this package reads no credentials itself.
type PersonOf func(r *http.Request) (person Person, ok bool, err error)

// ErrUnauthenticated is a PersonOf error for a person's credential that is
// not good (an expired or revoked session): the caller is told 401, so a
// client signs in again, not 403.
var ErrUnauthenticated = errors.New("cell: the credential is no longer valid")

// forward sends the request once to its project's cell, with a hop that
// names the person in place of the caller's credential, and copies the
// answer back. A caller who is no person is refused: the control plane holds
// only the project's registry entry.
func (c *controlPlane) forward(w http.ResponseWriter, r *http.Request, cellID, projectID string) {
	find := c.cfg.personOf()
	if find == nil {
		writeError(w, http.StatusServiceUnavailable, "cell.hop_unavailable", "the control plane cannot name the person to the cell")
		return
	}
	person, ok, err := find(r)
	if errors.Is(err, ErrUnauthenticated) {
		writeError(w, http.StatusUnauthorized, "cell.unauthenticated", "the session or token is no longer valid")
		return
	}
	if err != nil {
		slog.ErrorContext(r.Context(), "cell: person lookup failed", slog.Any("err", err))
		writeError(w, http.StatusServiceUnavailable, "cell.hop_unavailable", "the caller could not be authenticated")
		return
	}
	if !ok {
		// No credential at all (cookies that are no session, such as an
		// edge's own, are none): the control plane's own 401. Anything else
		// (a secret, a team key, a token short of a scope) is not served from
		// a cell project's registry entry.
		if r.Header.Get("Authorization") == "" && !hasSessionCookie(r) {
			c.next.ServeHTTP(w, r)
			return
		}
		writeError(w, http.StatusForbidden, "cell.not_forwarded", "only a person's session or token can make this call for a project in another region")
		return
	}
	r, body, ok := bufferBody(w, r)
	if !ok {
		return
	}
	hop, err := c.cfg.SignHop(projectID, cellID, person, RequestBinding(r.Method, boundPath(r.URL), r.URL.RawQuery, body))
	if err != nil {
		slog.ErrorContext(r.Context(), "cell: hop unavailable", slog.Any("err", err))
		writeError(w, http.StatusServiceUnavailable, "cell.hop_unavailable", "the hop to the project's cell could not be signed")
		return
	}
	relay(w, r, c.cfg, cellID, "Bearer "+hop, false, attribute.String("zitadel.project_id", projectID),
		attribute.Bool("zitadel.cell.hop_limited", person.Limited))
}

// admitHop holds a verified hop to the one request the control plane signed
// it for: the project the path names and the request's method, path, query
// and body. It answers 403 itself when they differ, and otherwise marks the
// request's context with the hop, which the API takes on no other.
func admitHop(w http.ResponseWriter, r *http.Request, bearer string, h Hop) (*http.Request, bool) {
	// The control plane signs hops for a project's own paths only, so a
	// path that names no project is not one a hop was signed for.
	if p, ok := ProjectOfPath(r.URL.Path); !ok || p != h.Project {
		writeError(w, http.StatusForbidden, "cell.hop_project", "the hop is for another project")
		return r, false
	}
	r, body, ok := bufferBody(w, r)
	if !ok {
		return r, false
	}
	if RequestBinding(r.Method, boundPath(r.URL), r.URL.RawQuery, body) != h.Request {
		writeError(w, http.StatusForbidden, "cell.hop_request", "the hop is for another request")
		return r, false
	}
	return r.WithContext(context.WithValue(r.Context(), admittedHopKey{}, bearer)), true
}

// boundPath is the path a hop binds: escaped, with the escapes of unreserved
// characters undone, as the API's generated router matches it, so a hop for
// .../a%2Fb is none for .../a/b.
func boundPath(u *url.URL) string {
	if p, ok := uri.NormalizeEscapedPath(u.EscapedPath()); ok {
		return p
	}
	return u.EscapedPath()
}

// ProjectOfPath is the project a path under /api/v1/projects/ names: the
// project's own resource (/api/v1/projects/{id}) or one below it.
func ProjectOfPath(path string) (string, bool) {
	rest, ok := strings.CutPrefix(path, apiPrefix+"/projects/")
	if !ok {
		return "", false
	}
	id, _, _ := strings.Cut(rest, "/")
	if !domain.ValidCellSecretProject(id) {
		return "", false
	}
	return id, true
}

// bufferBody reads the body of a request that may carry one (not GET or
// HEAD, which relay never sends a body for) and puts it back, so the request
// can still be served or relayed. It answers 413 itself when the body is too
// large.
func bufferBody(w http.ResponseWriter, r *http.Request) (*http.Request, []byte, bool) {
	if r.Body == nil || r.Method == http.MethodGet || r.Method == http.MethodHead {
		return r, nil, true
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
	if err != nil || len(b) > maxBody {
		writeError(w, http.StatusRequestEntityTooLarge, "cell.body_too_large", "the request body is too large")
		return r, nil, false
	}
	r2 := r.Clone(r.Context())
	r2.Body = io.NopCloser(bytes.NewReader(b))
	r2.ContentLength = int64(len(b))
	return r2, b, true
}

// relay sends the request once to a cell, or to the control plane
// (ControlPlanePath), with the given Authorization, and copies the answer
// back. It marks the request as relayed, so the receiver never relays it
// again. asCame also passes the caller's cookies and origin there and its
// cookies back: the request goes on as the caller sent it, for the receiver
// to authenticate. The control plane in this process (the lead's, or this
// region's read side) is handed the request in memory.
func relay(w http.ResponseWriter, r *http.Request, cfg Config, cellID, authorization string, asCame bool, attrs ...attribute.KeyValue) {
	r, body, ok := bufferBody(w, r)
	if !ok {
		return
	}
	local, reading := cfg.inProcess(r, cellID, asCame)
	out, err := cfg.relayRequest(r, cellID, authorization, asCame, local != nil, body)
	if err != nil {
		writeError(w, http.StatusBadGateway, "cell.forward_failed", "the request could not be built for the project's cell")
		return
	}
	start := time.Now()
	ctx, span := startSpan(r.Context(), "cell.forward "+cellID, trace.SpanKindClient, append(attrs, attribute.String("zitadel.cell.target", cellID))...)
	defer span.End()
	out = out.WithContext(ctx)
	propagator.Inject(ctx, propagation.HeaderCarrier(out.Header))
	switch {
	case reading:
		read := &readAnswer{header: http.Header{}, anonymous: anonymous(r)}
		local.ServeHTTP(read, serverRequest(out, r, "/"+ControlPlanePath+r.URL.EscapedPath()))
		if read.final() {
			span.SetAttributes(attribute.String("zitadel.cell.platform_read", "copy"))
			read.writeTo(relayAnswer(w, r, cfg, cellID, asCame, start, true))
			return
		}
		// The copy said no, or could not say: only the lead's word counts.
		span.SetAttributes(attribute.String("zitadel.cell.platform_read", "lead"), attribute.Int("zitadel.cell.platform_read.copy_status", read.status))
		span.End()
		relay(w, r.WithContext(context.WithValue(r.Context(), leadOnlyKey{}, true)), cfg, cellID, authorization, asCame, attrs...)
	case local != nil:
		local.ServeHTTP(relayAnswer(w, r, cfg, cellID, asCame, start, false), serverRequest(out, r, "/"+ControlPlanePath+r.URL.EscapedPath()))
	default:
		relayHTTP(w, r, out, cfg, cellID, asCame, start, span)
	}
}

// inProcess is the control plane in this process that answers a relay to
// it: the control plane itself, beside the lead's cell, or this region's
// read side for a read it may answer (readsHere).
func (c Config) inProcess(r *http.Request, cellID string, asCame bool) (_ http.Handler, reading bool) {
	if cellID != ControlPlanePath || c.Bases[ControlPlanePath] != "" {
		return nil, false
	}
	if local := c.localPlatform(); local != nil {
		return local, false
	}
	if asCame && readsHere(r, c) {
		return c.platformReader(), true
	}
	return nil, false
}

// relayRequest is the request relay sends for r.
func (c Config) relayRequest(r *http.Request, cellID, authorization string, asCame, inProcess bool, body []byte) (*http.Request, error) {
	target := c.CellBase(cellID) + r.URL.EscapedPath()
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	out, err := http.NewRequestWithContext(r.Context(), r.Method, target, rd)
	if err != nil {
		return nil, err
	}
	toPlatform := cellID == ControlPlanePath
	if toPlatform {
		// The control plane gets every header as it came (MCP's,
		// idempotency, fetch metadata, CORS preflight, Vercel's request id),
		// not a cell-to-cell relay's few. The markers below are this cell's.
		copyRequestHeaders(out.Header, r.Header)
		for _, h := range []string{RelayedHeader, ClientIPHeader, HostHeader, bypassHeader, platformForwardedHeader} {
			out.Header.Del(h)
		}
	}
	pass := []string{"Content-Type", "Accept", "Accept-Language", "User-Agent"}
	if asCame {
		// The forwarded headers and the login path decide the issuer and
		// the redirects an OAuth answer names (the SDK proxy's origin and
		// prefix); the fetch metadata is what the receiver's CSRF check
		// reads first.
		pass = append(pass, "Cookie", "Origin", "X-Zitadel-CSRF", "X-Forwarded-Host", "X-Forwarded-Proto", "X-Forwarded-Prefix", oauthLoginPathHeader,
			"Sec-Fetch-Site", "Sec-Fetch-Mode", "Sec-Fetch-Dest")
	}
	for _, h := range pass {
		if v := r.Header.Values(h); len(v) > 0 {
			out.Header[h] = v
		}
	}
	if authorization != "" {
		out.Header.Set("Authorization", authorization)
	}
	now := time.Now()
	switch {
	case inProcess:
		out.Host = r.Host
	case toPlatform:
		// Through the edge to the lead, whose host the request then has:
		// the lead's cell gives the control plane this one back.
		out.Header.Set(platformForwardedHeader, "1")
		if v := c.signHost(ControlPlanePath, r.Host, now); v != "" {
			out.Header.Set(HostHeader, v)
		}
	default:
		// A cell's own base has another host on Vercel (the deployment's,
		// not the branch's or the custom domain's).
		if v := c.signHost(cellID, r.Host, now); v != "" {
			out.Header.Set(HostHeader, v)
		}
	}
	out.Header.Set(RelayedHeader, c.signRelayed(cellID, now))
	if v := c.signClientIP(cellID, httputil.ClientIP(r), now); v != "" {
		out.Header.Set(ClientIPHeader, v)
	}
	if c.Bypass != "" {
		out.Header.Set(bypassHeader, c.Bypass)
	}
	return out, nil
}

// relayAnswer is w with what relayHTTP does to an answer it copies, done
// when a handler in this process starts its answer.
func relayAnswer(w http.ResponseWriter, r *http.Request, cfg Config, cellID string, asCame bool, start time.Time, reading bool) http.ResponseWriter {
	return &answerWriter{ResponseWriter: w, before: func(h http.Header) {
		h.Del("Strict-Transport-Security")
		if !asCame {
			h.Del("Set-Cookie")
		}
		policy, jurisdiction := policyFromAnswer(h)
		limitEdgeCaching(r, h, policy, jurisdiction)
		h.Set(ServedByHeader, cellID)
		h.Set("X-Zitadel-Hop-Ms", fmt.Sprint(time.Since(start).Milliseconds()))
		if reading {
			h.Set(PlatformReadHeader, cfg.Self)
		}
	}}
}

// relayHTTP sends out over HTTP and copies the answer back. Nothing past the
// home cell keeps the answer unless its project allows it, by the policy the
// home cell stamped on it.
func relayHTTP(w http.ResponseWriter, r, out *http.Request, cfg Config, cellID string, asCame bool, start time.Time, span trace.Span) {
	relayClient := client
	toPlatform := cellID == ControlPlanePath
	if toPlatform {
		if r.Header.Get(platformForwardedHeader) != "" {
			writeError(w, http.StatusLoopDetected, "cell.platform_loop", "the control plane's lead does not run it")
			return
		}
		relayClient = platformClient
	}
	resp, err := relayClient.Do(out)
	if err != nil {
		// The target cell can come from the caller's bearer, so it stays off
		// the log line; the span names it and keeps the error.
		span.RecordError(err)
		slog.ErrorContext(r.Context(), "cell: forward failed", slog.Bool("timeout", os.IsTimeout(err)))
		writeError(w, http.StatusBadGateway, "cell.forward_failed", "the project's cell did not answer")
		return
	}
	defer resp.Body.Close()
	slog.InfoContext(r.Context(), "cell: forwarded", slog.Int("status", resp.StatusCode), slog.Duration("took", time.Since(start)))
	drop := []string{"Strict-Transport-Security"}
	if !asCame {
		drop = append(drop, "Set-Cookie")
	}
	copyAnswerHeaders(w.Header(), resp.Header, drop...)
	policy, jurisdiction := policyFromAnswer(resp.Header)
	limitEdgeCaching(r, w.Header(), policy, jurisdiction)
	if toPlatform && asCame && wroteToPlatform(r, resp.StatusCode) && cfg.platformReader() != nil {
		// The caller's next reads see this write: they go to the lead
		// until the region's copy has it (readsHere).
		w.Header().Add("Set-Cookie", freshCookie(r))
	}
	w.Header().Set(ServedByHeader, cellID)
	w.Header().Set("X-Zitadel-Hop-Ms", fmt.Sprint(time.Since(start).Milliseconds()))
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

// cutPathPrefix cuts prefix, such as "/eu1" or "/cp", off path. under
// reports whether path is the prefix itself or a path below it ("/eu1" and
// "/eu1/x" are under "/eu1", "/eu10" is not), and rest is then what
// follows it: "/" for the prefix itself. local is false for a rest that
// starts with "//" or "/\", which would read as another origin wherever it
// ends up in a redirect; the caller refuses such a request. Both checks stay
// on one value, here: code scanning's redirect check recognizes them only so.
func cutPathPrefix(path, prefix string) (rest string, under, local bool) {
	rest, ok := strings.CutPrefix(path, prefix)
	switch {
	case !ok:
		return path, false, false
	case rest == "":
		return "/", true, true
	case rest[0] != '/':
		return path, false, false
	case len(rest) > 1 && (rest[1] == '/' || rest[1] == '\\'):
		return rest, true, false
	}
	return rest, true, true
}

// stripPathPrefix is r with prefix cut off its path (cutPathPrefix), and off
// its escaped path alike, so an id that holds an escaped "/" stays one
// segment. It is r itself when the path is not under prefix or not local.
func stripPathPrefix(r *http.Request, prefix string) (_ *http.Request, under, local bool) {
	rest, under, local := cutPathPrefix(r.URL.Path, prefix)
	if !under || !local {
		return r, under, local
	}
	r = r.Clone(r.Context())
	raw, ok := strings.CutPrefix(r.URL.RawPath, prefix)
	if !ok || !strings.HasPrefix(raw, "/") {
		raw = ""
	}
	r.URL.Path, r.URL.RawPath = rest, raw
	r.RequestURI = r.URL.RequestURI()
	return r, true, true
}

// isControlPlanePath reports whether path is under the control plane's
// explicit prefix ("/cp", "/cp/...").
func isControlPlanePath(path string) bool {
	p, ok := strings.CutPrefix(path, "/"+ControlPlanePath)
	return ok && (p == "" || p[0] == '/')
}

// passOn sends a request on to base unchanged (its path, query, headers and
// body, under its own Host) and copies the answer back: a request for the
// control plane, which only the control plane checks. Through the edge
// (overEdge, to the lead's cell) it carries the deployment's protection
// bypass; to the control plane in this process (not overEdge, base unused)
// it is handed over in memory, nothing added.
func passOn(w http.ResponseWriter, r *http.Request, cfg Config, base string, overEdge bool) {
	target := base + r.URL.EscapedPath()
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}
	var body io.Reader
	if r.Body != nil && r.Method != http.MethodGet && r.Method != http.MethodHead {
		body = r.Body
	}
	out, err := http.NewRequestWithContext(r.Context(), r.Method, target, body)
	if err != nil {
		writeError(w, http.StatusBadGateway, "cell.forward_failed", "the request could not be built for the control plane")
		return
	}
	if body != nil {
		out.ContentLength = r.ContentLength
	}
	copyRequestHeaders(out.Header, r.Header)
	out.Header.Del(HostHeader)
	c := platformClient
	if overEdge {
		// One trip through the edge toward the control plane: a second
		// means the lead names no function that runs it.
		if r.Header.Get(platformForwardedHeader) != "" {
			writeError(w, http.StatusLoopDetected, "cell.platform_loop", "the control plane's lead does not run it")
			return
		}
		out.Header.Set(platformForwardedHeader, "1")
		if cfg.Bypass != "" {
			out.Header.Set(bypassHeader, cfg.Bypass)
		}
		now := time.Now()
		if v := cfg.signHost(ControlPlanePath, r.Host, now); v != "" {
			out.Header.Set(HostHeader, v)
		}
		// The caller's address, as this function read it or as a relay
		// here signed it, signed again for the control plane: past the
		// edge the request comes from this function.
		out.Header.Del(ClientIPHeader)
		if v := cfg.signClientIP(ControlPlanePath, httputil.ClientIP(cfg.trustClientIP(r, ControlPlanePath, now)), now); v != "" {
			out.Header.Set(ClientIPHeader, v)
		}
	} else {
		// The control plane answers for the host the caller asked, as it
		// did when the edge sent it the request itself: the request's, or
		// the one the cell that sent it here signed.
		out.Host = r.Host
		if host, ok := cfg.trustedHost(r, ControlPlanePath, time.Now()); ok {
			out.Host = host
			out.Header.Set("X-Forwarded-Host", host)
		}
		local := cfg.localPlatform()
		if local == nil {
			writeUnavailable(w, "cell.platform_elsewhere", "the control plane does not run here")
			return
		}
		// In memory, on the path as it came ("/cp/..."): the control plane
		// writes its answer straight to the caller, streams included.
		local.ServeHTTP(w, serverRequest(out, r, r.URL.EscapedPath()))
		return
	}
	resp, err := c.Do(out)
	if err != nil {
		slog.ErrorContext(r.Context(), "cell: control plane did not answer", slog.Bool("local", !overEdge), slog.Bool("timeout", os.IsTimeout(err)))
		writeError(w, http.StatusBadGateway, "cell.forward_failed", "the control plane did not answer")
		return
	}
	defer resp.Body.Close()
	copyAnswerHeaders(w.Header(), resp.Header)
	w.WriteHeader(resp.StatusCode)
	flushCopy(w, resp.Body)
}

// copyRequestHeaders copies a request's headers to the next hop's, without
// the hop-by-hop ones and Host (the next request's own).
func copyRequestHeaders(dst, src http.Header) {
	for k, v := range src {
		switch http.CanonicalHeaderKey(k) {
		case "Connection", "Keep-Alive", "Proxy-Connection", "Proxy-Authorization", "Te", "Trailer", "Transfer-Encoding", "Upgrade", "Host", "Content-Length":
			continue
		}
		dst[k] = v
	}
}

// copyAnswerHeaders copies an answer's headers to the caller's, without the
// hop-by-hop ones and drop.
func copyAnswerHeaders(dst, src http.Header, drop ...string) {
	for k, v := range src {
		switch ck := http.CanonicalHeaderKey(k); {
		case ck == "Connection", ck == "Keep-Alive", ck == "Transfer-Encoding", ck == "Content-Length", slices.Contains(drop, ck):
			continue
		}
		dst[k] = v
	}
}

// flushCopy copies an answer and flushes as it goes, so a stream (an MCP
// session's events) reaches the caller as the control plane writes it.
func flushCopy(w http.ResponseWriter, src io.Reader) {
	f, _ := w.(http.Flusher)
	buf := make([]byte, 32<<10)
	for {
		n, err := src.Read(buf)
		if n > 0 {
			if _, werr := w.Write(buf[:n]); werr != nil {
				return
			}
			if f != nil {
				f.Flush()
			}
		}
		if err != nil {
			return
		}
	}
}

// servedProject is the project a request a cell serves itself is about:
// its secret's, or the one its path or query names.
func servedProject(r *http.Request, secretProject string) string {
	if secretProject != "" {
		return secretProject
	}
	if p := publicRoute(r); p != "" {
		return p
	}
	p, _ := requestProject(r.URL.Path)
	return p
}

// requestProject is the project a request to a cell names by its path: a
// project's resources (/api/v1/projects/{id}/...).
func requestProject(path string) (string, bool) {
	rest, ok := strings.CutPrefix(path, apiPrefix)
	if !ok {
		return "", false
	}
	return cellProjectOf(rest)
}

// secretOf is the project a request's bearer names when it is a cell's
// secret (zsk_<project>.<jwe>), whose cell the placements say.
func secretOf(r *http.Request) (projectID string, ok bool) {
	secret, ok := domain.SplitCellSecret(BearerOf(r))
	return secret.Project, ok
}

// CreateIn creates a project in a cell under the id the control plane
// reserved for it (D94), as the cloud sign-up does there: no person's
// credential, so the project starts unowned in the cell, and the control
// plane's registry entry carries its owner. The control plane signs the
// create for the cell, the id and the body (CreateHeader); a cell refuses a
// create without it. It returns the cell's answer as it came.
func (rt *Runtime) CreateIn(ctx context.Context, cellID, projectID string, request any) (int, []byte, error) {
	cfg := rt.Config()
	payload, err := json.Marshal(request)
	if err != nil {
		return 0, nil, err
	}
	create, err := cfg.SignCreate(cellID, projectID, time.Now(), payload)
	if err != nil {
		return 0, nil, err
	}
	return cfg.send(ctx, "cell.create "+cellID, http.MethodPost, cfg.CellBase(cellID)+apiPrefix+"/projects", payload,
		http.Header{CreateHeader: {create}}, attribute.String("zitadel.cell.target", cellID), attribute.String("zitadel.project_id", projectID))
}

// HopIn sends a request about a project the control plane makes for person
// on to the project's cell: a hop for that one request, so the cell's Check
// decides as it would for the person's own request. The control plane
// answers a project's own record (its GET and PATCH) itself, with the owner
// it keeps, from what the cell holds: its settings (password hashing among
// them), name and origins.
func (rt *Runtime) HopIn(ctx context.Context, cellID, projectID string, person Person, method string, request any) (int, []byte, error) {
	cfg := rt.Config()
	var payload []byte
	if request != nil {
		var err error
		if payload, err = json.Marshal(request); err != nil {
			return 0, nil, err
		}
	}
	path := apiPrefix + "/projects/" + projectID
	hop, err := cfg.SignHop(projectID, cellID, person, RequestBinding(method, path, "", payload))
	if err != nil {
		return 0, nil, err
	}
	return cfg.send(ctx, "cell."+strings.ToLower(method)+" "+cellID, method, cfg.CellBase(cellID)+path, payload,
		http.Header{"Authorization": {"Bearer " + hop}}, attribute.String("zitadel.cell.target", cellID), attribute.String("zitadel.project_id", projectID))
}

// send sends a request this server makes for another (a cell, the control
// plane) in a client span of its own, past the deployment's protection, and
// reads the answer.
func (c Config) send(ctx context.Context, spanName, method, url string, body []byte, header http.Header, attrs ...attribute.KeyValue) (int, []byte, error) {
	ctx, span := startSpan(ctx, spanName, trace.SpanKindClient, attrs...)
	defer span.End()
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, rd)
	if err != nil {
		return 0, nil, err
	}
	for k, v := range header {
		req.Header[http.CanonicalHeaderKey(k)] = v
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	if c.Bypass != "" {
		req.Header.Set(bypassHeader, c.Bypass)
	}
	propagator.Inject(ctx, propagation.HeaderCarrier(req.Header))
	resp, err := client.Do(req)
	if err != nil {
		span.RecordError(err)
		return 0, nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	return resp.StatusCode, b, err
}

// startSpan starts a span of this package's tracer under ctx's span.
func startSpan(ctx context.Context, name string, kind trace.SpanKind, attrs ...attribute.KeyValue) (context.Context, trace.Span) {
	return trace.SpanFromContext(ctx).TracerProvider().Tracer("github.com/zitadel/nextgen/internal/cell").
		Start(ctx, name, trace.WithSpanKind(kind), trace.WithAttributes(attrs...))
}

// writeError answers with the API's error shape. code and message are this
// package's own, which name cells, hops and the control plane: an error a
// caller can meet goes out in the words the rest of the API uses
// (PublicError), with code kept as details.reason for whoever reads the
// answer with the runbook open. A server that could not answer (502, 503)
// says when to try again.
func writeError(w http.ResponseWriter, status int, code, message string) {
	body := map[string]any{"code": code, "message": message}
	if pub, ok := PublicError(code); ok {
		body = map[string]any{"code": pub.Code, "message": pub.Message, "details": map[string]string{"reason": code}}
	}
	if (status == http.StatusServiceUnavailable || status == http.StatusBadGateway) && w.Header().Get("Retry-After") == "" {
		w.Header().Set("Retry-After", "1")
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// PublicErrorBody is what a caller reads in place of one of this package's
// codes.
type PublicErrorBody struct {
	Code    string
	Message string
}

// The API's own codes, from its error catalogue, that this package's
// answers go out as.
const (
	publicUnavailable  = "unavailable"
	publicUnauthorized = "auth.unauthorized"
	publicInvalid      = "req.invalid"
	publicCSRF         = "auth.csrf_invalid"
	publicScope        = "auth.scope_insufficient"
	publicCellCreate   = "proj.cell_forbidden"
)

var publicErrors = map[string]PublicErrorBody{
	// The servers could not reach or believe each other. Nothing in it is
	// the caller's to fix, and nothing in it names how regions are wired.
	"cell.hop_unavailable":       {publicUnavailable, "The service could not complete the request right now. Try again shortly."},
	"cell.directory_unavailable": {publicUnavailable, "The service could not find the project's region right now. Try again shortly."},
	"cell.session_unavailable":   {publicUnavailable, "The session could not be checked right now. Try again shortly."},
	"cell.platform_elsewhere":    {publicUnavailable, "The service could not complete the request right now. Try again shortly."},
	"cell.platform_unavailable":  {publicUnavailable, "The service is starting. Try again shortly."},
	"cell.starting":              {publicUnavailable, "The service is starting. Try again shortly."},
	"cell.platform_loop":         {publicUnavailable, "The service could not complete the request right now. Try again shortly."},
	"cell.forward_failed":        {publicUnavailable, "The project's region did not answer. Try again shortly."},
	"cell.not_provisioned":       {publicUnavailable, "This region is not available in this deployment."},
	// The credential no longer signs anyone in.
	"cell.session":         {publicUnauthorized, "The session is no longer valid. Sign in again."},
	"cell.unauthenticated": {publicUnauthorized, "The session or token is no longer valid. Sign in again."},
	// The request is refused as it was sent.
	"cell.authorization":    {publicInvalid, "A request carries one Authorization header at most."},
	"cell.path":             {publicInvalid, "The path must not contain two slashes in a row."},
	"cell.unknown":          {publicInvalid, "There is no such region."},
	"cell.body_too_large":   {publicInvalid, "The request body is too large."},
	"cell.origin":           {publicCSRF, "A request with a session cookie must come from this site's own origin."},
	"cell.create_forbidden": {publicCellCreate, "Create a project at the API's own address, not at a region's."},
	"cell.not_forwarded":    {publicScope, "Only a person's session or token can make this call for a project in another region."},
	"cell.hop_project":      {publicScope, "The credential does not cover this request."},
	"cell.hop_request":      {publicScope, "The credential does not cover this request."},
}

// PublicError is what a caller reads for one of this package's codes: ok is
// false for a code that goes out as it is (a claim, events or abandon
// answer, which only our servers ask for).
func PublicError(code string) (PublicErrorBody, bool) {
	pub, ok := publicErrors[code]
	return pub, ok
}

// PublicErrorJSON is the error body for one of this package's codes, for a
// server that answers before an app is built (the launcher, a cell or the
// control plane beside it while it starts).
func PublicErrorJSON(code, message string) []byte {
	body := map[string]any{"code": code, "message": message}
	if pub, ok := PublicError(code); ok {
		body = map[string]any{"code": pub.Code, "message": pub.Message, "details": map[string]string{"reason": code}}
	}
	b, _ := json.Marshal(body)
	return b
}

// isMCPPath reports whether path is the MCP endpoint or a URL below it that
// chooses its tool sets.
func isMCPPath(path string) bool {
	rest, ok := strings.CutPrefix(path, apiPrefix+"/mcp")
	return ok && (rest == "" || rest[0] == '/')
}

// isPlatformPath reports whether path is under /api/v1/platform, the
// control plane's own surface.
func isPlatformPath(path string) bool {
	rest, ok := strings.CutPrefix(path, apiPrefix+"/platform")
	return ok && (rest == "" || rest[0] == '/')
}

// secretGoesToPlatform reports whether a request carrying a cell-issued
// project secret is the control plane's: a platform path, or a project
// create. Everything else under /projects is the secret's cell's, which
// asks the control plane what it needs (a claim).
func secretGoesToPlatform(r *http.Request) bool {
	return isPlatformPath(r.URL.Path) || isProjectCreate(r)
}

// hasSessionCookie says the request carries a platform session cookie (other
// cookies, such as a hosting provider's, sign no one in).
func hasSessionCookie(r *http.Request) bool {
	for _, name := range []string{"__Host-zitadel_session", "zitadel_session"} {
		if c, err := r.Cookie(name); err == nil && c.Value != "" {
			return true
		}
	}
	return false
}

// servingRegion names where this server runs, for the region header and
// spans: NEXTGEN_REGION where the platform says nothing (Cloud Run), else
// Vercel's VERCEL_REGION, else AWS_REGION (ECS; a Vercel function has it
// too, hence last).
func servingRegion() string {
	for _, key := range []string{"NEXTGEN_REGION", "VERCEL_REGION", "AWS_REGION"} {
		if r := strings.TrimSpace(os.Getenv(key)); r != "" {
			return r
		}
	}
	return ""
}

// lookupPlacement is the cell of projectID from the cell's copy of the
// control plane's directory (Platform.Placement): found=false when the
// project is in no cell, an error when nothing could say, also on a cell
// that reads no copy.
func lookupPlacement(ctx context.Context, cfg Config, projectID string) (Placement, bool, error) {
	pf := cfg.platform()
	if pf == nil {
		return Placement{}, false, errNoPlatform
	}
	return pf.Placement(ctx, projectID)
}

var errNoPlatform = errors.New("cell: no platform databases")

// BearerOf is the request's bearer token, read as the API's generated server
// reads it (the scheme in any case), and "" without one or with more than one
// Authorization header, which a cell refuses.
func BearerOf(r *http.Request) string {
	values := r.Header.Values("Authorization")
	if len(values) != 1 {
		return ""
	}
	scheme, token, ok := strings.Cut(values[0], " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return ""
	}
	return token
}

type admittedHopKey struct{}

// AdmittedHop is the hop bearer a cell's router held to the request it came
// with (admitHop); "" when it held none.
func AdmittedHop(ctx context.Context) string {
	hop, _ := ctx.Value(admittedHopKey{}).(string)
	return hop
}

// serverRequest is out, built as a request to send, as the request a handler
// in this process serves: path (escaped, with its query), host, caller
// address and protocol of the request r it came from, its body and headers.
func serverRequest(out, r *http.Request, escapedPath string) *http.Request {
	in := out.Clone(out.Context())
	u, err := url.ParseRequestURI(escapedPath)
	if err != nil {
		u = &url.URL{Path: escapedPath}
	}
	u.RawQuery = r.URL.RawQuery
	in.URL = u
	in.RequestURI = u.RequestURI()
	in.RemoteAddr = r.RemoteAddr
	in.Proto, in.ProtoMajor, in.ProtoMinor = r.Proto, r.ProtoMajor, r.ProtoMinor
	in.TLS = r.TLS
	if in.Body == nil {
		in.Body = http.NoBody
	}
	return in
}

// answerWriter runs before on the answer's headers once, when the handler
// starts its answer, as a relay does to an answer it copies.
type answerWriter struct {
	http.ResponseWriter
	before  func(http.Header)
	started bool
}

func (a *answerWriter) WriteHeader(code int) {
	if !a.started {
		a.started = true
		a.before(a.ResponseWriter.Header())
	}
	a.ResponseWriter.WriteHeader(code)
}

func (a *answerWriter) Write(b []byte) (int, error) {
	if !a.started {
		a.WriteHeader(http.StatusOK)
	}
	return a.ResponseWriter.Write(b)
}

func (a *answerWriter) Flush() {
	if !a.started {
		a.WriteHeader(http.StatusOK)
	}
	if f, ok := a.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Unwrap lets http.ResponseController reach the connection (write deadlines).
func (a *answerWriter) Unwrap() http.ResponseWriter { return a.ResponseWriter }
