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
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"github.com/zitadel/nextgen/internal/domain"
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

// Wrap puts the cell behaviour in front of a server's handler: a cell strips
// its prefix, a control plane forwards what belongs to a cell. Anything else
// gets next as it is.
func wrap(cfg Config, next http.Handler) http.Handler {
	region := servingRegion()
	switch {
	case cfg.IsCell():
		prefix := "/" + cfg.Self
		slog.Info("cell: serving as a cell", slog.String("cell", cfg.Self), slog.Bool("hop_secret", len(cfg.Secret) > 0))
		if len(cfg.Secret) == 0 && len(cfg.HopKey) == 0 {
			slog.Error("cell: no hop secret: this cell believes no relay, hop, signed create or client address")
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if len(r.Header.Values("Authorization")) > 1 {
				writeError(w, http.StatusBadRequest, "cell.authorization", "a request carries one Authorization header at most")
				return
			}
			// A path under the cell's own prefix was sent to this cell by
			// name; anything else entered here as the deployment's entry
			// cell and is routed by its project.
			r, prefixed, local := stripPathPrefix(r, prefix)
			if prefixed && !local {
				writeError(w, http.StatusBadRequest, "cell.path", "the path after the cell prefix must not start with two slashes")
				return
			}
			// The control plane's explicit path: what a cell relayed to the
			// control plane, which runs in the lead's function. The lead's
			// cell hands it to the control plane beside it; another cell
			// passes it to the lead. Neither looks at it: it goes on as it
			// came, still signed for the control plane.
			if isControlPlanePath(r.URL.Path) {
				switch {
				case cfg.localPlatform() != nil:
					passOn(w, r, cfg, "", false)
				case cfg.Lead != "" && cfg.Lead != cfg.Self && !prefixed:
					passOn(w, r, cfg, cfg.CellBase(cfg.Lead), true)
				default:
					writeUnavailable(w, "cell.platform_elsewhere", "the control plane does not run here")
				}
				return
			}
			// The control plane removing a project it abandoned (D94).
			if r.URL.Path == AbandonPath && r.Method == http.MethodPost {
				serveAbandon(w, r, cfg)
				return
			}
			route := "edge"
			if cfg.relayedTo(r, cfg.Self, time.Now()) {
				route = "relay"
			}
			r = cfg.trustClientIP(r, cfg.Self, time.Now())
			// A relay from another cell names the host the caller asked
			// there, signed for this cell: Origin checks, cookies and
			// redirects follow it, as they would have had the request come
			// here directly.
			if route == "relay" {
				if host, ok := cfg.trustedHost(r, cfg.Self, time.Now()); ok {
					r.Host = host
				}
			}
			r.Header.Del(HostHeader)
			// signed is a request the control plane addressed to this cell
			// itself (a signed create, a hop): it is served here, whatever
			// the path, and never routed again. Without the cell prefix (a
			// direct base, NEXTGEN_CELL_BASES) it would otherwise look like
			// one that entered here and go back to the control plane.
			signed := false
			// With the control plane in the lead's function, a create the
			// edge sent here is the control plane's to place: it goes there
			// as it came. A signed create is the control plane's answer.
			if route == "edge" && !prefixed && cfg.Regional() && isProjectCreate(r) && r.Header.Get(CreateHeader) == "" {
				trace.SpanFromContext(r.Context()).SetAttributes(attribute.String("zitadel.cell.route", "platform_relay"))
				relay(w, r, cfg, ControlPlanePath, r.Header.Get("Authorization"), true)
				return
			}
			// Only the control plane places a project in a cell.
			if isProjectCreate(r) {
				var ok bool
				if r, ok = admitCreate(w, r, cfg); !ok {
					return
				}
				signed = true
			}
			span := trace.SpanFromContext(r.Context())
			span.SetAttributes(attribute.String("zitadel.cell", cfg.Self), attribute.String("cloud.region", region))
			// A hop serves the one project the control plane forwarded it for.
			// One this cell cannot verify (a hop secret rotating, a hop that
			// expired on its way) is a fault between our servers, not the
			// person's credential: 503, which the control plane relays, never
			// a 401 that signs the console out.
			if bearer := bearerOf(r); strings.HasPrefix(bearer, HopPrefix) {
				h, err := cfg.VerifyHop(bearer)
				if err != nil {
					slog.WarnContext(r.Context(), "cell: a hop could not be verified", slog.Any("err", err))
					writeError(w, http.StatusServiceUnavailable, "cell.hop_unavailable", "the hop could not be verified")
					return
				}
				var ok bool
				if r, ok = admitHop(w, r, bearer, h); !ok {
					return
				}
				signed = true
				span.SetAttributes(attribute.String("zitadel.cell.credential", "hop"))
			}
			secretProject, hasSecret := secretOf(r)
			// The platform's own paths are the control plane's, whatever
			// credential comes with them: a cell has no platform data to
			// answer them from. A project's own paths, also those the
			// control plane serves a person (its members, its claim), are the
			// secret's cell's: it authenticates the secret and asks the
			// control plane what it needs, as for a claim.
			if hasSecret && route == "edge" && !prefixed && !signed && secretGoesToPlatform(r) {
				span.SetAttributes(attribute.String("zitadel.cell.route", "platform_relay"))
				relay(w, r, cfg, ControlPlanePath, r.Header.Get("Authorization"), true)
				return
			}
			// A secret is its project's cell's to authenticate: relayed here,
			// that is this cell; entered here, the one the placements say, or
			// the control plane's to find. When nothing can say where the
			// project is, the answer is 503: served here, a secret of another
			// cell's project would be refused as an unknown one. A cell that
			// reads no platform data serves everything here.
			if hasSecret && route != "relay" {
				pl, found, err := lookupPlacement(r.Context(), cfg, secretProject)
				switch {
				case errors.Is(err, errNoPlatform):
				case err != nil:
					placementUnknown(w, span, secretProject)
					return
				case !found:
					span.SetAttributes(attribute.String("zitadel.cell.route", "platform_relay"), attribute.String("zitadel.project_id", secretProject))
					relay(w, r, cfg, ControlPlanePath, r.Header.Get("Authorization"), false, attribute.String("zitadel.project_id", secretProject))
					return
				case pl.Cell != cfg.Self:
					span.SetAttributes(attribute.String("zitadel.cell.route", "relay_out"), attribute.Bool("zitadel.cell.edge_miss", true))
					// As it came: the SDK proxy sends the browser's cookies
					// and its forwarded origin with the secret (the session
					// exchange), and the session cookie the home cell sets
					// has to reach the browser, as it does when the request
					// enters there.
					relay(w, r, cfg, pl.Cell, r.Header.Get("Authorization"), true)
					return
				}
			}
			// A request for a project another cell holds (it reached the
			// nearest cell, not the project's): send it there once, as it
			// came, by the cell's own copy of the placements. The home cell
			// authenticates it. A secret this cell issued stays here whatever
			// the path names: this cell authenticates it and refuses a path
			// project that is not the secret's, so a mismatch never costs a hop.
			// The MCP endpoint, for a person or for no one yet (its
			// discovery and its 401), is the control plane's: its tool
			// calls run in-process, behind no routing, so on a cell a
			// person's call about the platform or another cell's project
			// would be answered from this cell's database. A project secret
			// stays: its project's data is here.
			if isMCPPath(r.URL.Path) && !hasSecret && !signed {
				span.SetAttributes(attribute.String("zitadel.cell.route", "platform_relay"))
				relay(w, r, cfg, ControlPlanePath, r.Header.Get("Authorization"), true)
				return
			}
			if route == "edge" && !hasSecret && !signed {
				// The platform's own surface (/api/v1/platform) is the
				// control plane's: it goes there, as it came.
				if isPlatformPath(r.URL.Path) {
					span.SetAttributes(attribute.String("zitadel.cell.route", "platform_relay"))
					relay(w, r, cfg, ControlPlanePath, r.Header.Get("Authorization"), true)
					return
				}
				projectID := publicRoute(r)
				ok := projectID != ""
				if !ok {
					projectID, ok = requestProject(r.URL.Path)
					// A project's lifecycle and access are the control
					// plane's, whatever cell holds the project.
					if ok && controlPlaneServes(r.Method, strings.TrimPrefix(r.URL.Path, apiPrefix)) {
						projectID, ok = "", false
					}
				}
				known := false
				if ok {
					pl, found, err := lookupPlacement(r.Context(), cfg, projectID)
					// Nothing could say where the project is (the control
					// plane's databases cannot be read, and this instance
					// never placed it): 503, not a 404 for a project
					// another cell holds.
					if err != nil && !errors.Is(err, errNoPlatform) {
						placementUnknown(w, span, projectID)
						return
					}
					known = found || err != nil
					if found && pl.Cell != cfg.Self {
						span.SetAttributes(attribute.String("zitadel.cell.route", "placement_relay"), attribute.String("zitadel.project_id", projectID),
							attribute.String("zitadel.cell.jurisdiction", pl.Jurisdiction), attribute.String("zitadel.cell.edge_cache", pl.EdgeCache))
						// relay holds the answer to the policy the home
						// cell stamps on it (limitEdgeCaching).
						relay(w, r, cfg, pl.Cell, r.Header.Get("Authorization"), true, attribute.String("zitadel.project_id", projectID))
						return
					}
				}
				// What entered here and no cell holds (the platform's own
				// login, a project the control plane serves, one created
				// before this cell's copy caught up, a flow the control plane
				// started) is the control plane's: it goes there once, on its
				// explicit path, and the control plane passes it on if its
				// directory names a cell.
				if !prefixed && !known {
					span.SetAttributes(attribute.String("zitadel.cell.route", "platform_relay"), attribute.String("zitadel.project_id", projectID))
					relay(w, r, cfg, ControlPlanePath, r.Header.Get("Authorization"), true, attribute.String("zitadel.project_id", projectID))
					return
				}
			}
			span.SetAttributes(attribute.String("zitadel.cell.route", route))
			// The answer carries the project's cache policy, and no shared
			// cache keeps it unless the project allows that everywhere.
			policy, jurisdiction := EdgeCacheNone, ""
			if projectID := servedProject(r, secretProject); projectID != "" {
				if pl, found, _ := lookupPlacement(r.Context(), cfg, projectID); found && pl.Cell == cfg.Self {
					policy, jurisdiction = pl.EdgeCache, pl.Jurisdiction
				}
			}
			span.SetAttributes(attribute.String("zitadel.cell.edge_cache", policy))
			if pf := cfg.platform(); pf != nil {
				pf.lastSource().Annotate(RequestSpan(r.Context()))
			}
			w = &policyWriter{ResponseWriter: w, r: r, policy: policy, jurisdiction: jurisdiction}
			w.Header().Set(ServedByHeader, cfg.Self)
			w.Header().Set(RegionHeader, region)
			w.Header().Set(RouteHeader, route)
			next.ServeHTTP(w, r)
		})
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

// forwardToPlatform serves a cell's function in a deployment that has not
// set the cell up: everything goes to the control plane in the lead's
// function, as the edge would have sent it to the control plane before
// cells (cmd/cloud-launcher).
func forwardToPlatform(cfg Config) http.Handler {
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
	// A platform call is the control plane's own, whatever the credential:
	// a project secret on one is refused here, never relayed to its cell,
	// unless it is for a project's own platform resources, which the
	// secret's cell authenticates.
	// A secret is relayed to the cell the directory names for its project,
	// also when a cell relayed it here (its copy did not have the project
	// yet): the cell it reaches serves it.
	secretProject, hasSecret := secretOf(r)
	if hasSecret && c.dir != nil && !secretGoesToPlatform(r) {
		got, err := c.dir.Get(r.Context(), secretProject)
		if err != nil {
			slog.ErrorContext(r.Context(), "cell: directory lookup failed", slog.Any("err", err))
			writeError(w, http.StatusServiceUnavailable, "cell.directory_unavailable", "the cell directory could not be read")
			return
		}
		if got != "" && c.cfg.Knows(got) {
			span.SetAttributes(attribute.String("zitadel.cell.route", "relay_out"), attribute.String("zitadel.project_id", secretProject))
			relay(w, r, c.cfg, got, r.Header.Get("Authorization"), false, attribute.String("zitadel.project_id", secretProject))
			return
		}
	}
	// What a browser or an SDK proxy calls without a credential for a cell
	// project (its OAuth server, its end-user session, its flows): the
	// control plane holds none of it, so it goes on once, as it came, to the
	// project's cell, which answers as if it had been called directly.
	// A cell relays here what its copy of the placements did not name, so a
	// relayed request is routed too: the cell it reaches serves it, whatever
	// it is, and never relays it again.
	if !c.inProcess {
		if projectID := publicRoute(r); projectID != "" && c.dir != nil {
			cellID, err := c.dir.Get(r.Context(), projectID)
			if err != nil {
				slog.ErrorContext(r.Context(), "cell: directory lookup failed", slog.Any("err", err))
				writeError(w, http.StatusServiceUnavailable, "cell.directory_unavailable", "the cell directory could not be read")
				return
			}
			if cellID != "" && c.cfg.Knows(cellID) {
				span.SetAttributes(attribute.String("zitadel.cell.route", "public_relay"), attribute.String("zitadel.project_id", projectID))
				relay(w, r, c.cfg, cellID, r.Header.Get("Authorization"), true, attribute.String("zitadel.project_id", projectID))
				return
			}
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
	cellID, err := c.dir.Get(r.Context(), projectID)
	if err != nil {
		slog.ErrorContext(r.Context(), "cell: directory lookup failed", slog.Any("err", err))
		writeError(w, http.StatusServiceUnavailable, "cell.directory_unavailable", "the cell directory could not be read")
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
// named: 401 when the session was refused, 503 (retried by clients, keeping
// the console's cookies) when the control plane could not tell. A false 401
// signs the console out.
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
	writeUnavailable(w, "cell.directory_unavailable", "the project's cell could not be looked up")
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
	parent := trace.SpanFromContext(sub.Context())
	ctx, span := parent.TracerProvider().Tracer("github.com/zitadel/nextgen/internal/cell").
		Start(sub.Context(), "cell.subrequest "+sub.URL.Path, trace.WithSpanKind(trace.SpanKindInternal))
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
// ErrUnauthenticated is a PersonOf error for a person's credential that is
// no longer good (an expired or revoked session): the caller is told 401, so
// a client signs in again, not 403.
type PersonOf func(r *http.Request) (person Person, ok bool, err error)

// ErrUnauthenticated: see PersonOf.
var ErrUnauthenticated = errors.New("cell: the credential is no longer valid")

// forward sends the request once to its project's cell, with a hop that
// names the person in place of the caller's credential, and copies the
// answer back. The hop grants nothing: the cell's Check decides what the
// person may do. A caller who is no person
// is refused: the control plane holds only the project's registry entry.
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
	hop, err := c.cfg.SignHop(projectID, cellID, person, RequestBinding(r.Method, r.URL.Path, r.URL.RawQuery, body))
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
	if p, ok := hopPathProject(r.URL.Path); !ok || p != h.Project {
		writeError(w, http.StatusForbidden, "cell.hop_project", "the hop is for another project")
		return r, false
	}
	r, body, ok := bufferBody(w, r)
	if !ok {
		return r, false
	}
	if RequestBinding(r.Method, r.URL.Path, r.URL.RawQuery, body) != h.Request {
		writeError(w, http.StatusForbidden, "cell.hop_request", "the hop is for another request")
		return r, false
	}
	return r.WithContext(context.WithValue(r.Context(), admittedHopKey{}, bearer)), true
}

// hopPathProject is the project a path a hop may serve names: the
// project's own resource (/api/v1/projects/{id}) or one below it.
func hopPathProject(path string) (string, bool) {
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

// relay sends the request once to a cell with the given Authorization and
// copies the answer back. It marks the request as relayed, so the cell that
// receives it never relays it again. asCame also passes the caller's cookies
// and origin there and its cookies back: the request goes on as the caller
// sent it, for the other cell to authenticate.
func relay(w http.ResponseWriter, r *http.Request, cfg Config, cellID, authorization string, asCame bool, attrs ...attribute.KeyValue) {
	var body io.Reader
	var raw []byte
	if r.Body != nil && r.Method != http.MethodGet && r.Method != http.MethodHead {
		b, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
		if err != nil || len(b) > maxBody {
			writeError(w, http.StatusRequestEntityTooLarge, "cell.body_too_large", "the request body is too large to forward")
			return
		}
		body, raw = bytes.NewReader(b), b
	}
	target := cfg.CellBase(cellID) + r.URL.EscapedPath()
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}
	out, err := http.NewRequestWithContext(r.Context(), r.Method, target, body)
	if err != nil {
		writeError(w, http.StatusBadGateway, "cell.forward_failed", "the request could not be built for the project's cell")
		return
	}
	toPlatform := cellID == ControlPlanePath
	var local http.Handler
	// reading: this region's copy answers, and the lead is asked only when
	// the copy says no (readsHere).
	reading := false
	if toPlatform && cfg.Bases[ControlPlanePath] == "" {
		local = cfg.localPlatform()
		if local == nil && asCame && readsHere(r, cfg) {
			local, reading = cfg.platformReader(), true
		}
	}
	if toPlatform {
		// What the edge used to send the control plane itself: every header
		// as it came (MCP's, idempotency, fetch metadata, CORS preflight,
		// Vercel's request id), not a cell-to-cell relay's few. The markers
		// below are this cell's own.
		copyRequestHeaders(out.Header, r.Header)
		for _, h := range []string{RelayedHeader, ClientIPHeader, HostHeader, bypassHeader, platformForwardedHeader} {
			out.Header.Del(h)
		}
	}
	pass := []string{"Content-Type", "Accept", "Accept-Language", "User-Agent"}
	if asCame {
		// The forwarded headers and the login path decide the issuer and
		// the redirects an OAuth answer names (the SDK proxy's origin and
		// prefix), so the cell answers as it would have directly.
		// The fetch metadata goes too: the receiving cell's CSRF check
		// reads the browser's Sec-Fetch-Site before it falls back to
		// comparing Origin with Host.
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
	relayClient := client
	switch {
	case local != nil:
		// The control plane in this process answers for the request's
		// host, as it does when the edge sends it a request.
		out.Host = r.Host
	case toPlatform:
		// Through the edge to the lead, whose host the request then has:
		// the lead's cell gives the control plane this one back.
		if r.Header.Get(platformForwardedHeader) != "" {
			writeError(w, http.StatusLoopDetected, "cell.platform_loop", "the control plane's lead does not run it")
			return
		}
		out.Header.Set(platformForwardedHeader, "1")
		if v := cfg.signHost(ControlPlanePath, r.Host, time.Now()); v != "" {
			out.Header.Set(HostHeader, v)
		}
		relayClient = platformClient
	}
	if !toPlatform {
		// The caller's host, for the receiving cell to answer as it would
		// have directly (its own base has another host on Vercel: the
		// deployment's, not the branch's or the custom domain's).
		if v := cfg.signHost(cellID, r.Host, time.Now()); v != "" {
			out.Header.Set(HostHeader, v)
		}
	}
	out.Header.Set(RelayedHeader, cfg.signRelayed(cellID, time.Now()))
	if v := cfg.signClientIP(cellID, requestClientIP(r), time.Now()); v != "" {
		out.Header.Set(ClientIPHeader, v)
	}
	if cfg.Bypass != "" {
		out.Header.Set(bypassHeader, cfg.Bypass)
	}
	start := time.Now()
	ctx, span := trace.SpanFromContext(r.Context()).TracerProvider().Tracer("github.com/zitadel/nextgen/internal/cell").
		Start(r.Context(), "cell.forward "+cellID, trace.WithSpanKind(trace.SpanKindClient),
			trace.WithAttributes(append(attrs, attribute.String("zitadel.cell.target", cellID))...))
	defer span.End()
	out = out.WithContext(ctx)
	propagator.Inject(ctx, propagation.HeaderCarrier(out.Header))
	if local != nil {
		// In memory: the control plane writes its answer here, through
		// what the HTTP answer below goes through.
		in := serverRequest(out, r, "/"+ControlPlanePath+r.URL.EscapedPath())
		answer := &answerWriter{ResponseWriter: w, before: func(h http.Header) {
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
		if !reading {
			local.ServeHTTP(answer, in)
			return
		}
		read := &readAnswer{header: http.Header{}, anonymous: anonymous(r)}
		local.ServeHTTP(read, in)
		if read.final() {
			span.SetAttributes(attribute.String("zitadel.cell.platform_read", "copy"))
			read.writeTo(answer)
			return
		}
		// The copy said no, or could not say: only the lead's word counts.
		span.SetAttributes(attribute.String("zitadel.cell.platform_read", "lead"), attribute.Int("zitadel.cell.platform_read.copy_status", read.status))
		span.End()
		lead := r.WithContext(context.WithValue(r.Context(), leadOnlyKey{}, true))
		if raw != nil {
			// A POST query's body was read above: the lead gets it whole.
			lead.Body, lead.ContentLength = io.NopCloser(bytes.NewReader(raw)), int64(len(raw))
		}
		relay(w, lead, cfg, cellID, authorization, asCame, attrs...)
		return
	}
	resp, err := relayClient.Do(out)
	if err != nil {
		// The target cell can come from the caller's bearer, so it stays off
		// the log line; the span names it (zitadel.cell.target) and keeps
		// the error.
		span.RecordError(err)
		slog.ErrorContext(r.Context(), "cell: forward failed", slog.Bool("timeout", os.IsTimeout(err)))
		writeError(w, http.StatusBadGateway, "cell.forward_failed", "the project's cell did not answer")
		return
	}
	defer resp.Body.Close()
	slog.InfoContext(r.Context(), "cell: forwarded", slog.Int("status", resp.StatusCode), slog.Duration("took", time.Since(start)))
	for k, v := range resp.Header {
		switch http.CanonicalHeaderKey(k) {
		case "Connection", "Keep-Alive", "Transfer-Encoding", "Content-Length", "Strict-Transport-Security":
			continue
		case "Set-Cookie":
			if !asCame {
				continue
			}
		}
		w.Header()[k] = v
	}
	// Nothing past the home cell keeps the answer unless its project allows
	// it, by the policy the home cell stamped on it ("none" without one).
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
		if v := cfg.signClientIP(ControlPlanePath, requestClientIP(cfg.trustClientIP(r, ControlPlanePath, now)), now); v != "" {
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
	for k, v := range resp.Header {
		switch http.CanonicalHeaderKey(k) {
		case "Connection", "Keep-Alive", "Transfer-Encoding", "Content-Length":
			continue
		}
		w.Header()[k] = v
	}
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
// project's resources (/api/v1/projects/{id}/...), or a project's OAuth
// endpoints (/oauth/{id}/...), which carry no credential.
func requestProject(path string) (string, bool) {
	if rest, ok := strings.CutPrefix(path, "/oauth/"); ok {
		id, _, _ := strings.Cut(rest, "/")
		if !domain.ValidCellSecretProject(id) {
			return "", false
		}
		return id, true
	}
	rest, ok := strings.CutPrefix(path, apiPrefix)
	if !ok {
		return "", false
	}
	return cellProjectOf(rest)
}

// secretOf is the project a request's bearer names when it is a cell's
// secret (zsk_<project>.<jwe>), whose cell the placements say.
func secretOf(r *http.Request) (projectID string, ok bool) {
	secret, ok := domain.SplitCellSecret(bearerOf(r))
	return secret.Project, ok
}

// createIn creates a project in a cell under the id the control plane
// reserved for it (D94), as the cloud sign-up does there: no person's
// credential, so the project starts unowned in the cell, and the control
// plane's registry entry carries its owner. The control plane signs the
// create for the cell, the id and the body (CreateHeader); a cell refuses a
// create without it. It returns the cell's answer as it came.
func createIn(ctx context.Context, cfg Config, cellID, projectID string, request any) (int, []byte, error) {
	ctx, span := trace.SpanFromContext(ctx).TracerProvider().Tracer("github.com/zitadel/nextgen/internal/cell").
		Start(ctx, "cell.create "+cellID, trace.WithSpanKind(trace.SpanKindClient),
			trace.WithAttributes(attribute.String("zitadel.cell.target", cellID), attribute.String("zitadel.project_id", projectID)))
	defer span.End()
	payload, err := json.Marshal(request)
	if err != nil {
		return 0, nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.CellBase(cellID)+apiPrefix+"/projects", bytes.NewReader(payload))
	if err != nil {
		return 0, nil, err
	}
	propagator.Inject(ctx, propagation.HeaderCarrier(req.Header))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	create, err := cfg.SignCreate(cellID, projectID, time.Now(), payload)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set(CreateHeader, create)
	return send(req, cfg, span)
}

// hopIn sends a request about a project the control plane makes for person
// on to the project's cell: a hop for that one request, so the cell's Check
// decides as it would for the person's own request. The control plane
// answers a project's own record (its GET and PATCH) itself, with the owner
// it keeps, from what the cell holds: its settings (password hashing among
// them), name and origins.
func hopIn(ctx context.Context, cfg Config, cellID, projectID string, person Person, method string, request any) (int, []byte, error) {
	ctx, span := trace.SpanFromContext(ctx).TracerProvider().Tracer("github.com/zitadel/nextgen/internal/cell").
		Start(ctx, "cell."+strings.ToLower(method)+" "+cellID, trace.WithSpanKind(trace.SpanKindClient),
			trace.WithAttributes(attribute.String("zitadel.cell.target", cellID), attribute.String("zitadel.project_id", projectID)))
	defer span.End()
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
	var body io.Reader
	if payload != nil {
		body = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, cfg.CellBase(cellID)+path, body)
	if err != nil {
		return 0, nil, err
	}
	propagator.Inject(ctx, propagation.HeaderCarrier(req.Header))
	req.Header.Set("Authorization", "Bearer "+hop)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	return send(req, cfg, span)
}

// send sends a request the control plane made for a cell, past the
// deployment's protection, and reads the answer.
func send(req *http.Request, cfg Config, span trace.Span) (int, []byte, error) {
	if cfg.Bypass != "" {
		req.Header.Set(bypassHeader, cfg.Bypass)
	}
	resp, err := client.Do(req)
	if err != nil {
		span.RecordError(err)
		return 0, nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	return resp.StatusCode, b, err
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

// The API's own codes for the two things a caller can do something about:
// wait (domain.ErrUnavailable's) and sign in again (domain's unauthorized).
const (
	publicUnavailable  = "unavailable"
	publicUnauthorized = "auth.unauthorized"
)

var publicErrors = map[string]PublicErrorBody{
	// The servers could not reach or believe each other. Nothing in it is
	// the caller's to fix, and nothing in it names how regions are wired.
	"cell.hop_unavailable":       {publicUnavailable, "The service could not complete the request right now. Try again shortly."},
	"cell.directory_unavailable": {publicUnavailable, "The service could not find the project's region right now. Try again shortly."},
	"cell.session_unavailable":   {publicUnavailable, "The session could not be checked right now. Try again shortly."},
	"cell.platform_elsewhere":    {publicUnavailable, "The service could not complete the request right now. Try again shortly."},
	"cell.platform_unavailable":  {publicUnavailable, "The service is starting. Try again shortly."},
	"cell.platform_loop":         {publicUnavailable, "The service could not complete the request right now. Try again shortly."},
	"cell.forward_failed":        {publicUnavailable, "The project's region did not answer. Try again shortly."},
	"cell.not_provisioned":       {publicUnavailable, "This region is not available in this deployment."},
	// The credential no longer signs anyone in.
	"cell.session":         {publicUnauthorized, "The session is no longer valid. Sign in again."},
	"cell.unauthenticated": {publicUnauthorized, "The session or token is no longer valid. Sign in again."},
}

// PublicError is what a caller reads for one of this package's codes: ok is
// false for a code that goes out as it is (a refusal between servers, which
// no caller of the API meets).
func PublicError(code string) (PublicErrorBody, bool) {
	pub, ok := publicErrors[code]
	return pub, ok
}

// PublicErrorJSON is the error body for one of this package's codes, for a
// server that answers before this package's handler is built (the launcher,
// the control plane beside a cell while it starts).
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
// Vercel's VERCEL_REGION.
func servingRegion() string {
	if r := strings.TrimSpace(os.Getenv("NEXTGEN_REGION")); r != "" {
		return r
	}
	return os.Getenv("VERCEL_REGION")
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

// bearerOf is the request's bearer token, read as the API's generated server
// reads it (the scheme in any case), and "" without one or with more than one
// Authorization header, which a cell refuses.
func bearerOf(r *http.Request) string {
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
