package cell

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"github.com/zitadel/nextgen/internal/domain"
)

// AuthzCheckPath is where the control plane answers a cell's grant questions
// (the authz service a cell asks): which people and teams may do what on a
// project lives in the control plane, the project's data in the cell. It is
// shaped like an OpenFGA Check: a principal, a relation, an object, the
// context a Check of ours needs besides, and a consistency token (the
// revision) in the answer. Cells only (CheckPrefix bearer).
const AuthzCheckPath = "/.well-known/zitadel/authz/check"

// AuthzRevisionHeader carries an authz revision: the control plane's clock,
// in Unix milliseconds, when it answered. On a control-plane answer to a
// write it is when that write had committed; on a request to a cell it asks
// the cell not to use a cached Check older than that (a zookie). A console
// that granted or revoked something sends what the write answered, so its own
// change counts at once, whatever the cell has cached.
const AuthzRevisionHeader = "X-Zitadel-Authz-Revision"

// CheckPrefix starts the bearer a cell asks the control plane's Check with.
const CheckPrefix = "cellauthz."

const (
	// authzCacheTTL is how long a cell keeps an allowed Check: a revoked
	// grant still counts on that cell at most this long, unless the request
	// carries a newer revision.
	authzCacheTTL = 30 * time.Second
	// authzDenyTTL is how long a cell keeps a denial. Keeping one fails
	// closed: it only makes a new grant wait this long, unless the request
	// carries the revision of that grant. Most requests ask one (a person is
	// no platform operator), so not keeping it would cost every request the
	// round trip to the control plane.
	authzDenyTTL  = 10 * time.Second
	authzCacheMax = 10000
	authzTimeout  = 3 * time.Second
	// revisionSlack is how far ahead of the cell's clock a revision may be;
	// one further ahead is held to it, so a made-up revision cannot turn
	// every Check into a control-plane call for good.
	revisionSlack = 5 * time.Second
)

// CheckQuestion is a cell's question, as it goes over the wire: the shape a
// project's own authz API would ask in too (OpenFGA's Check), so the two can
// stay one contract.
type CheckQuestion struct {
	// Kind is "check", "batch_check" (the tuple across ProjectIDs, the
	// object being each project), "platform_operator" or "grant_scopes"
	// (where the user holds the relation on objects of the type in the
	// project: OpenFGA's ListObjects, answered as scopes, so the cell lists
	// its own resources by them).
	Kind     string        `json:"kind"`
	TupleKey CheckTupleKey `json:"tuple_key"`
	Context  CheckContext  `json:"context"`
	// ProjectIDs are a batch_check's projects.
	ProjectIDs []string `json:"project_ids,omitempty"`
}

// CheckTupleKey is who, what and on which object: "<type>:<id>" each, as
// OpenFGA spells them ("user:usr_1", "project#viewer" is relation "viewer"
// on "project:proj_1").
type CheckTupleKey struct {
	User     string `json:"user"`
	Relation string `json:"relation"`
	Object   string `json:"object"`
}

// CheckContext is what a Check of ours needs besides the tuple.
type CheckContext struct {
	// ProjectID is the project the object is in.
	ProjectID string `json:"project_id,omitempty"`
	// ProjectWide says the object is the project itself (a create, a list, a
	// project operation), not a resource found by id.
	ProjectWide       bool   `json:"project_wide,omitempty"`
	HomeProjectID     string `json:"home_project_id,omitempty"`
	ResourceTeamID    string `json:"resource_team_id,omitempty"`
	ConstraintTeamID  string `json:"constraint_team_id,omitempty"`
	PlatformProjectID string `json:"platform_project_id,omitempty"`
}

// Params is the question as the resolver's storage asks it (no catalog: the
// control plane uses its own active one).
func (q CheckQuestion) Params() (domain.AuthzCheckParams, error) {
	pt, pid, ok := strings.Cut(q.TupleKey.User, ":")
	if !ok || pt == "" || pid == "" {
		return domain.AuthzCheckParams{}, errors.New("tuple_key.user is <type>:<id>")
	}
	ot, oid, ok := strings.Cut(q.TupleKey.Object, ":")
	if !ok || ot == "" {
		return domain.AuthzCheckParams{}, errors.New("tuple_key.object is <type>:<id>")
	}
	p := domain.AuthzCheckParams{
		ProjectID: q.Context.ProjectID, PrincipalHomeProjectID: q.Context.HomeProjectID,
		PrincipalType: domain.AuthzPrincipalType(pt), PrincipalID: pid,
		ObjectType: ot, Relation: q.TupleKey.Relation,
		ResourceTeamID: q.Context.ResourceTeamID, ConstraintTeamID: q.Context.ConstraintTeamID,
		PlatformProjectID: q.Context.PlatformProjectID,
	}
	if !q.Context.ProjectWide {
		p.ResourceID = oid
	}
	return p, nil
}

// CheckAnswer is the control plane's answer.
type CheckAnswer struct {
	Allowed  bool                      `json:"allowed"`
	Foothold bool                      `json:"foothold"`
	Results  []domain.AuthzCheckResult `json:"results,omitempty"`
	// Scopes answer "grant_scopes".
	Scopes *domain.AuthzGrantScopes `json:"scopes,omitempty"`
	// Revision is the control plane's clock when it started to answer: the
	// answer saw every write that committed before it.
	Revision int64 `json:"revision"`
}

// Answerer answers a CheckQuestion with the control plane's own grants.
type Answerer func(ctx context.Context, q CheckQuestion) (CheckAnswer, error)

var (
	answererMu sync.RWMutex
	answerer   Answerer
)

// SetAnswerer installs the control plane's Check (the server wires the
// resolver's statements in; this package holds no database of grants).
func SetAnswerer(a Answerer) {
	answererMu.Lock()
	answerer = a
	answererMu.Unlock()
}

func currentAnswerer() Answerer {
	answererMu.RLock()
	defer answererMu.RUnlock()
	return answerer
}

// checkBearerTTL is how long a Check bearer is good for: it is signed for
// one question (its body's hash), so a replay can only ask that again.
const checkBearerTTL = 30 * time.Second

// SignCheck returns the bearer this cell asks the control plane's Check with,
// for the question body.
func (c Config) SignCheck(now time.Time, question []byte) (string, error) {
	return c.signAsk("cell-authz:", now, question)
}

// signAsk signs a cell's question to the control plane for one purpose, so a
// bearer for one kind of question is no bearer for another.
func (c Config) signAsk(purpose string, now time.Time, question []byte) (string, error) {
	if !c.IsCell() || len(c.Secret) == 0 && len(c.HopKey) == 0 {
		return "", errors.New("cell: no hop key to sign the request with")
	}
	body := c.Self + "." + strconv.FormatInt(now.Unix(), 10)
	return CheckPrefix + body + "." + sign(c.hopKey(c.Self), purpose+body+"."+bodyHash(question)), nil
}

func bodyHash(b []byte) string {
	h := sha256.Sum256(b)
	return base64.RawURLEncoding.EncodeToString(h[:])
}

// VerifyCheck returns the cell a Check bearer for question was signed by.
func (c Config) VerifyCheck(bearer string, now time.Time, question []byte) (string, error) {
	return c.verifyAsk("cell-authz:", bearer, now, question)
}

func (c Config) verifyAsk(purpose, bearer string, now time.Time, question []byte) (string, error) {
	rest, ok := strings.CutPrefix(bearer, CheckPrefix)
	if !ok || len(c.Secret) == 0 {
		return "", errors.New("cell: not a check bearer")
	}
	cellID, rest, ok := strings.Cut(rest, ".")
	if !ok || !c.Knows(cellID) {
		return "", errors.New("cell: check bearer names no known cell")
	}
	ts, sig, ok := strings.Cut(rest, ".")
	if !ok {
		return "", errors.New("cell: malformed check bearer")
	}
	unix, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return "", errors.New("cell: malformed check bearer")
	}
	if d := now.Sub(time.Unix(unix, 0)); d > checkBearerTTL || d < -checkBearerTTL {
		return "", errors.New("cell: check bearer expired")
	}
	if !hmac.Equal([]byte(sig), []byte(sign(c.hopKey(cellID), purpose+cellID+"."+ts+"."+bodyHash(question)))) {
		return "", errors.New("cell: check signature does not hold")
	}
	for _, known := range c.Cells {
		if known == cellID {
			return known, nil
		}
	}
	return "", errors.New("cell: check bearer names no known cell")
}

// serveCheck answers a cell's Check. A cell asks only about projects it
// holds: the directory must place every project the question names there.
func (c *controlPlane) serveCheck(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	raw, err := io.ReadAll(io.LimitReader(r.Body, 64<<10))
	if err != nil {
		writeError(w, http.StatusBadRequest, "cell.check_invalid", "the question could not be read")
		return
	}
	bearer, _ := cutBearer(r.Header.Get("Authorization"))
	cellID, err := c.cfg.VerifyCheck(bearer, time.Now(), raw)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "cell.check_unauthorized", "the authz check is for cells only")
		return
	}
	ans := currentAnswerer()
	if ans == nil || c.dir == nil {
		writeError(w, http.StatusServiceUnavailable, "cell.check_unavailable", "the control plane answers no checks")
		return
	}
	var q CheckQuestion
	if err := json.Unmarshal(raw, &q); err != nil {
		writeError(w, http.StatusBadRequest, "cell.check_invalid", "the question could not be read")
		return
	}
	span := trace.SpanFromContext(r.Context())
	span.SetAttributes(attribute.String("zitadel.cell.route", "authz_check"), attribute.String("zitadel.cell.asking", cellID),
		attribute.String("zitadel.authz.kind", q.Kind))
	projects := q.ProjectIDs
	switch q.Kind {
	case "check":
		projects = []string{q.Context.ProjectID}
	case "grant_scopes":
		if q.Context.ProjectID == "" || !q.Context.ProjectWide {
			writeError(w, http.StatusBadRequest, "cell.check_invalid", "grant_scopes names one project and no object in it")
			return
		}
		projects = []string{q.Context.ProjectID}
	case "batch_check":
		if len(projects) == 0 || len(projects) > 100 || q.Context.ProjectID != "" || !q.Context.ProjectWide {
			writeError(w, http.StatusBadRequest, "cell.check_invalid", "a batch names 1 to 100 projects and no other")
			return
		}
	case "platform_operator":
		projects = nil
	default:
		writeError(w, http.StatusBadRequest, "cell.check_invalid", "kind is check, batch_check, platform_operator or grant_scopes")
		return
	}
	for _, p := range projects {
		home, err := c.dir.Get(r.Context(), p)
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "cell.directory_unavailable", "the cell directory could not be read")
			return
		}
		if home != cellID {
			writeError(w, http.StatusForbidden, "cell.check_project", "a cell asks only about its own projects")
			return
		}
	}
	answer, err := ans(r.Context(), q)
	if err != nil {
		span.RecordError(err)
		slog.ErrorContext(r.Context(), "cell: authz check failed", slog.Any("err", err))
		writeError(w, http.StatusServiceUnavailable, "cell.check_failed", "the check could not be answered")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(answer)
}

// revisionWriter stamps the authz revision on a control-plane answer to a
// write that succeeded, when the answer starts: after the write committed.
type revisionWriter struct {
	http.ResponseWriter
	ctx   context.Context
	dir   *Directory
	wrote bool
}

func (w *revisionWriter) WriteHeader(code int) {
	if !w.wrote {
		w.wrote = true
		if code < 400 {
			w.Header().Set(AuthzRevisionHeader, strconv.FormatInt(w.dir.Revision(w.ctx), 10))
		}
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *revisionWriter) Write(b []byte) (int, error) {
	if !w.wrote {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(b)
}

func (w *revisionWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *revisionWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

type minRevisionKey struct{}

// WithMinRevision records the revision a request asked its Checks to be at
// least as fresh as.
func WithMinRevision(ctx context.Context, rev int64) context.Context {
	return context.WithValue(ctx, minRevisionKey{}, rev)
}

func minRevision(ctx context.Context) int64 {
	v, _ := ctx.Value(minRevisionKey{}).(int64)
	return v
}

// requestRevision is the revision a request carries, held to the clock.
func requestRevision(r *http.Request, now time.Time) int64 {
	v, err := strconv.ParseInt(strings.TrimSpace(r.Header.Get(AuthzRevisionHeader)), 10, 64)
	if err != nil || v <= 0 {
		return 0
	}
	if limit := now.Add(revisionSlack).UnixMilli(); v > limit {
		return limit
	}
	return v
}

// Remote is a cell's way to the control plane's Check, with a short cache of
// its answers. It satisfies resolver.Remote.
type Remote struct {
	cfg  Config
	http *http.Client
	// shared is the cell's shared cache (DefaultStore), the second level
	// behind cache: every instance of the cell reads what one of them asked.
	// Nil keeps answers in memory only.
	shared Store

	mu    sync.Mutex
	cache map[string]cachedCheck
}

// authzCacheKind names the Check answers in the shared cache, with the
// answer's format version: a deployment that changes CheckAnswer bumps it,
// so two versions never read each other's rows.
const authzCacheKind = "authz_check/v1"

type cachedCheck struct {
	answer CheckAnswer
	until  time.Time
}

var (
	remoteOnce sync.Once
	remote     *Remote
)

// DefaultRemote is this cell's Remote, nil on anything that is not a cell.
func DefaultRemote() *Remote {
	remoteOnce.Do(func() {
		cfg := Load()
		if cfg.IsCell() && cfg.ControlPlaneBase() != "" && (len(cfg.Secret) > 0 || len(cfg.HopKey) > 0) {
			remote = &Remote{cfg: cfg, http: client, shared: DefaultStore(), cache: map[string]cachedCheck{}}
		}
	})
	return remote
}

// CheckAuthz asks one Check.
func (rm *Remote) CheckAuthz(ctx context.Context, p domain.AuthzCheckParams) (bool, bool, error) {
	q := question("check", p)
	a, err := rm.ask(ctx, q, func(a CheckAnswer) bool { return a.Allowed })
	return a.Allowed, a.Foothold, err
}

// CheckAuthzProjects asks one Check across projects.
func (rm *Remote) CheckAuthzProjects(ctx context.Context, p domain.AuthzCheckParams, projectIDs []string) ([]domain.AuthzCheckResult, error) {
	q := question("batch_check", p)
	q.TupleKey.Object, q.Context.ProjectID, q.Context.ProjectWide = p.ObjectType+":*", "", true
	q.ProjectIDs = projectIDs
	a, err := rm.ask(ctx, q, func(a CheckAnswer) bool {
		for _, r := range a.Results {
			if !r.Allowed {
				return false
			}
		}
		return len(a.Results) == len(projectIDs)
	})
	if err != nil {
		return nil, err
	}
	if len(a.Results) != len(projectIDs) {
		return nil, fmt.Errorf("cell: the control plane answered %d of %d projects", len(a.Results), len(projectIDs))
	}
	return a.Results, nil
}

// CheckPlatformOperator asks whether a person is a platform operator.
func (rm *Remote) CheckPlatformOperator(ctx context.Context, p domain.AuthzPlatformCheckParams) (bool, error) {
	q := CheckQuestion{
		Kind:     "platform_operator",
		TupleKey: CheckTupleKey{User: string(domain.AuthzPrincipalTypeUser) + ":" + p.UserID, Relation: p.Relation, Object: p.ObjectType + ":*"},
		Context:  CheckContext{ProjectWide: true, HomeProjectID: p.PlatformProjectID, PlatformProjectID: p.PlatformProjectID},
	}
	a, err := rm.ask(ctx, q, func(a CheckAnswer) bool { return a.Allowed })
	return a.Allowed, err
}

// GrantScopes asks where the person holds the relation in the project.
func (rm *Remote) GrantScopes(ctx context.Context, p domain.AuthzCheckParams) (domain.AuthzGrantScopes, error) {
	p.ResourceID, p.ResourceTeamID = "", ""
	q := question("grant_scopes", p)
	a, err := rm.ask(ctx, q, func(a CheckAnswer) bool {
		return a.Scopes != nil && (a.Scopes.Project || len(a.Scopes.TeamIDs) > 0 || len(a.Scopes.ResourceIDs) > 0)
	})
	if err != nil {
		return domain.AuthzGrantScopes{}, err
	}
	if a.Scopes == nil {
		return domain.AuthzGrantScopes{}, errors.New("cell authz: the control plane answered no scopes")
	}
	return *a.Scopes, nil
}

func question(kind string, p domain.AuthzCheckParams) CheckQuestion {
	object := p.ObjectType + ":" + p.ResourceID
	if p.ResourceID == "" {
		object = p.ObjectType + ":" + p.ProjectID
	}
	return CheckQuestion{
		Kind:     kind,
		TupleKey: CheckTupleKey{User: string(p.PrincipalType) + ":" + p.PrincipalID, Relation: p.Relation, Object: object},
		Context: CheckContext{
			ProjectID: p.ProjectID, ProjectWide: p.ResourceID == "", HomeProjectID: p.PrincipalHomeProjectID,
			ResourceTeamID: p.ResourceTeamID, ConstraintTeamID: p.ConstraintTeamID, PlatformProjectID: p.PlatformProjectID,
		},
	}
}

// ask answers q from the cache when an answer is there, young enough and at
// least as fresh as the request's revision, else from the control plane. It
// keeps what allowed (keep) for authzCacheTTL, anything else for authzDenyTTL.
func (rm *Remote) ask(ctx context.Context, q CheckQuestion, keep func(CheckAnswer) bool) (CheckAnswer, error) {
	raw, err := json.Marshal(q)
	if err != nil {
		return CheckAnswer{}, err
	}
	key := string(raw)
	now := time.Now()
	minRev := minRevision(ctx)
	span := trace.SpanFromContext(ctx)
	rm.mu.Lock()
	if e, ok := rm.cache[key]; ok {
		if now.Before(e.until) && e.answer.Revision >= minRev {
			rm.mu.Unlock()
			span.AddEvent("cell.authz_check", trace.WithAttributes(attribute.String("zitadel.authz.cache", "hit"), attribute.String("zitadel.authz.kind", q.Kind)))
			return e.answer, nil
		}
		delete(rm.cache, key)
	}
	rm.mu.Unlock()

	ttlFor := func(a CheckAnswer) time.Duration {
		if keep(a) {
			return authzCacheTTL
		}
		return authzDenyTTL
	}
	if a, until, ok := rm.sharedGet(ctx, key, now, minRev, ttlFor); ok {
		span.AddEvent("cell.authz_check", trace.WithAttributes(attribute.String("zitadel.authz.cache", "hit_shared"), attribute.String("zitadel.authz.kind", q.Kind)))
		rm.remember(key, a, until)
		return a, nil
	}

	a, err := rm.call(ctx, raw)
	if err != nil {
		return CheckAnswer{}, err
	}
	reason := "miss"
	if minRev > 0 {
		reason = "miss_revision"
	}
	span.AddEvent("cell.authz_check", trace.WithAttributes(attribute.String("zitadel.authz.cache", reason), attribute.String("zitadel.authz.kind", q.Kind),
		attribute.Bool("zitadel.authz.allowed", keep(a))))
	ttl := ttlFor(a)
	rm.remember(key, a, now.Add(ttl))
	rm.sharedPut(ctx, key, a, ttl)
	return a, nil
}

// remember puts a in the instance's memory until until, unless a newer
// answer is there: a slower, older answer never replaces a newer one.
func (rm *Remote) remember(key string, a CheckAnswer, until time.Time) {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	if len(rm.cache) >= authzCacheMax {
		rm.cache = map[string]cachedCheck{}
	}
	if e, ok := rm.cache[key]; !ok || e.answer.Revision <= a.Revision {
		rm.cache[key] = cachedCheck{answer: a, until: until}
	}
}

// sharedGet reads key from the shared cache: an answer at least as fresh as
// minRev. However long the store says the entry lives, it is used no longer
// than its own TTL counted from the revision (the control plane's clock when
// it answered), so a row cannot outlive the answer it holds. A shared cache
// that fails, is slow or holds something odd counts as a miss: the control
// plane still answers.
func (rm *Remote) sharedGet(ctx context.Context, key string, now time.Time, minRev int64, ttlFor func(CheckAnswer) time.Duration) (CheckAnswer, time.Time, bool) {
	if rm.shared == nil {
		return CheckAnswer{}, time.Time{}, false
	}
	ctx, cancel := context.WithTimeout(ctx, cacheTimeout)
	defer cancel()
	e, ok, err := rm.shared.Get(ctx, authzCacheKind, key)
	if err != nil {
		slog.WarnContext(ctx, "cell: shared cache read failed", slog.Any("err", err))
		return CheckAnswer{}, time.Time{}, false
	}
	if !ok || e.Revision < minRev {
		return CheckAnswer{}, time.Time{}, false
	}
	var a CheckAnswer
	if err := json.Unmarshal(e.Value, &a); err != nil || a.Revision != e.Revision {
		return CheckAnswer{}, time.Time{}, false
	}
	ttl := ttlFor(a)
	answered := time.UnixMilli(a.Revision)
	if answered.After(now.Add(revisionSlack)) {
		return CheckAnswer{}, time.Time{}, false
	}
	until := now.Add(min(e.Remaining, ttl))
	if bound := answered.Add(ttl + revisionSlack); until.After(bound) {
		until = bound
	}
	if !until.After(now) {
		return CheckAnswer{}, time.Time{}, false
	}
	return a, until, true
}

// sharedPut writes a to the shared cache for ttl. A failed write only costs
// the other instances a control-plane round trip.
func (rm *Remote) sharedPut(ctx context.Context, key string, a CheckAnswer, ttl time.Duration) {
	if rm.shared == nil {
		return
	}
	raw, err := json.Marshal(a)
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cacheTimeout)
	defer cancel()
	if err := rm.shared.Put(ctx, authzCacheKind, key, raw, a.Revision, ttl); err != nil {
		slog.WarnContext(ctx, "cell: shared cache write failed", slog.Any("err", err))
	}
}

func (rm *Remote) call(ctx context.Context, body []byte) (CheckAnswer, error) {
	ctx, cancel := context.WithTimeout(ctx, authzTimeout)
	defer cancel()
	ctx, span := trace.SpanFromContext(ctx).TracerProvider().Tracer("github.com/zitadel/nextgen/internal/cell").
		Start(ctx, "cell.authz_check", trace.WithSpanKind(trace.SpanKindClient))
	defer span.End()
	bearer, err := rm.cfg.SignCheck(time.Now(), body)
	if err != nil {
		return CheckAnswer{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, rm.cfg.ControlPlaneBase()+AuthzCheckPath, bytes.NewReader(body))
	if err != nil {
		return CheckAnswer{}, err
	}
	req.Header.Set("Authorization", "Bearer "+bearer)
	req.Header.Set("Content-Type", "application/json")
	if rm.cfg.Bypass != "" {
		req.Header.Set(bypassHeader, rm.cfg.Bypass)
	}
	propagator.Inject(ctx, propagation.HeaderCarrier(req.Header))
	resp, err := rm.http.Do(req)
	if err != nil {
		span.RecordError(err)
		return CheckAnswer{}, fmt.Errorf("cell: authz check: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return CheckAnswer{}, fmt.Errorf("cell: authz check answered %d", resp.StatusCode)
	}
	var a CheckAnswer
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&a); err != nil {
		return CheckAnswer{}, fmt.Errorf("cell: authz check answer: %w", err)
	}
	return a, nil
}
