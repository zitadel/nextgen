package server

// CockroachDB POC: a latency probe for the sign-in path, run inside the
// function that serves the request, so each Vercel region measures its own
// way to the database. Mounted only with ZITADEL_CRDB_PROBE set; on a preview
// the deployment protection keeps it private.

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/trace"

	"github.com/zitadel/nextgen/internal/api"
	"github.com/zitadel/nextgen/internal/api/middleware"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/region"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	v2postgres "github.com/zitadel/nextgen/internal/storage/dialect/postgres"
	"github.com/zitadel/nextgen/internal/storage/session"
)

const (
	crdbProbePath   = "/api/__crdb_probe"
	crdbProbeSchema = "https://example.com/schemas/crdb-probe"
)

// crdbProbeProject is the probe's project homed in the region of code: its
// id carries the code where a ULID's region character sits, so its users and
// sessions are placed there (package region).
func crdbProbeProject(code string) string {
	if code == "" {
		code = "E"
	}
	return "proj_CRDBPROBE0" + code + "000000000000000"
}

// crdbProbeCodes are the regions whose probe project's home user each probe
// reads, to show what a user pays who signs in far from home: every region
// of the database.
func crdbProbeCodes() []string {
	var codes []string
	for _, r := range region.List() {
		codes = append(codes, r.Code)
	}
	if len(codes) == 0 {
		codes = []string{"E"}
	}
	return codes
}

type crdbProbeOp struct {
	P50 float64 `json:"p50_ms"`
	P95 float64 `json:"p95_ms"`
	Max float64 `json:"max_ms"`
}

type crdbProbeResult struct {
	FunctionRegion string                            `json:"function_region"`
	DBGateway      string                            `json:"db_gateway_region"`
	IDRegionCode   string                            `json:"id_region_code"`
	Rounds         int                               `json:"rounds"`
	Untraced       bool                              `json:"untraced,omitempty"`
	Local          map[string]crdbProbeOp            `json:"local"`
	HomeUsers      map[string]map[string]crdbProbeOp `json:"home_users_by_region"`
	// FollowerReads shows, per home region, whether a token read there
	// takes the follower read path and the regions EXPLAIN ANALYZE names.
	FollowerReads map[string]crdbProbeFollowerRead `json:"follower_reads,omitempty"`
	// Placement is the tokens zone configuration and replica placement.
	Placement []string `json:"placement,omitempty"`
	Errors    []string `json:"errors,omitempty"`
}

type crdbProbeFollowerRead struct {
	Applies bool     `json:"applies"`
	Plan    []string `json:"plan,omitempty"`
	Error   string   `json:"error,omitempty"`
}

func mountCRDBProbe(pool database.Pool, db *service.DB, publicBase string) muxMount {
	return func(mux *http.ServeMux, _, observe func(http.Handler) http.Handler, servers api.Servers) error {
		forward := middleware.WithRegionForward(regionForwardConfig(otel.GetTracerProvider(), otel.GetTextMapPropagator(), publicBase, servers))
		mux.Handle(crdbProbePath, observe(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if label := r.URL.Query().Get("ddl_hang"); label != "" {
				// Runs past the caller's timeout; results via ddl_hang_results.
				hold, _ := strconv.Atoi(r.URL.Query().Get("hold"))
				if hold < 0 || hold > 120 {
					hold = 0
				}
				ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 280*time.Second)
				defer cancel()
				v2postgres.CockroachDDLProbe(ctx, pool, label, time.Duration(hold)*time.Second)
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Cache-Control", "no-store")
				_ = json.NewEncoder(w).Encode(map[string]string{"done": label})
				return
			}
			if r.URL.Query().Get("ddl_hang_results") != "" {
				ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
				defer cancel()
				res, err := v2postgres.CockroachDDLProbeResults(ctx, pool)
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Cache-Control", "no-store")
				if err != nil {
					_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
					return
				}
				_ = json.NewEncoder(w).Encode(res)
				return
			}
			if home, ok := r.URL.Query()["create_project_in"]; ok {
				ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
				defer cancel()
				res := createCRDBProbeProject(ctx, mux, pool, db.Statements(), r, home[0])
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Cache-Control", "no-store")
				_ = json.NewEncoder(w).Encode(res)
				return
			}
			if homes := r.URL.Query().Get("exchange"); homes != "" {
				ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
				defer cancel()
				res := map[string]map[string]any{}
				for _, home := range strings.Split(homes, ",") {
					res[home] = probeCRDBExchange(ctx, forward(mux), db.Statements(), r, home, 3)
				}
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Cache-Control", "no-store")
				_ = json.NewEncoder(w).Encode(res)
				return
			}
			if home := r.URL.Query().Get("gateway"); home != "" {
				ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
				defer cancel()
				res := map[string][]string{}
				var err error
				r, ok := region.ByName(home)
				if !ok {
					err = errors.New("unknown region " + home)
				}
				project := crdbProbeProject(r.Code)
				var session *domain.Session
				if err == nil {
					session, err = domain.NewSession(project, nil)
				}
				if err == nil {
					err = db.Statements().CreateSession(ctx, session)
				}
				if err != nil {
					res["error"] = []string{err.Error()}
				} else {
					res = v2postgres.CockroachGatewayProbe(ctx, pool, home, project, session.ID, 5)
				}
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Cache-Control", "no-store")
				_ = json.NewEncoder(w).Encode(res)
				return
			}
			if project := r.URL.Query().Get("authz_check"); project != "" {
				ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
				defer cancel()
				q := r.URL.Query()
				or := func(key, fallback string) string {
					if v := q.Get(key); v != "" {
						return v
					}
					return fallback
				}
				res := v2postgres.CockroachAuthzCheckProbe(ctx, pool, domain.AuthzCheckParams{
					CatalogID:              or("catalog", "cat_sys_1"),
					ProjectID:              project,
					PrincipalHomeProjectID: or("home", "proj_platform"),
					PrincipalType:          domain.AuthzPrincipalTypeUser,
					PrincipalID:            or("user", "user_platformadmin"),
					ObjectType:             or("object", "project"),
					Relation:               or("relation", "viewer"),
				}, 5)
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Cache-Control", "no-store")
				_ = json.NewEncoder(w).Encode(res)
				return
			}
			if code := r.URL.Query().Get("global_plan"); code != "" {
				ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
				defer cancel()
				res := v2postgres.CockroachGlobalReadPlan(ctx, pool, crdbProbeProject(code))
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Cache-Control", "no-store")
				_ = json.NewEncoder(w).Encode(res)
				return
			}
			if home := r.URL.Query().Get("remote_read"); home != "" {
				ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
				defer cancel()
				res := map[string][]string{}
				project := crdbProbeProject(home)
				session, err := domain.NewSession(project, nil)
				if err == nil {
					err = db.Statements().CreateSession(ctx, session)
				}
				if err != nil {
					res["error"] = []string{err.Error()}
				} else {
					res = v2postgres.CockroachRemoteReadProbe(ctx, pool, project, session.ID, 5)
				}
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Cache-Control", "no-store")
				_ = json.NewEncoder(w).Encode(res)
				return
			}
			rounds, _ := strconv.Atoi(r.URL.Query().Get("rounds"))
			if rounds <= 0 || rounds > 50 {
				rounds = 10
			}
			ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
			defer cancel()
			if r.URL.Query().Get("untraced") == "1" {
				ctx = untracedCRDBProbe(ctx)
			}
			res := runCRDBProbe(ctx, pool, db.Statements(), rounds)
			res.Untraced = r.URL.Query().Get("untraced") == "1"
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			_ = json.NewEncoder(w).Encode(res)
		})))
		return nil
	}
}

// untracedCRDBProbe parents the probe's statements on a span that is not
// sampled, so no statement span records. It measures what tracing itself
// costs. A SQLCommenter traceparent on every traced statement once made
// pgx's describe cache miss, a second round trip per statement; that
// comment is gone, and traced and untraced times should now match.
func untracedCRDBProbe(ctx context.Context) context.Context {
	var tid trace.TraceID
	var sid trace.SpanID
	_, _ = rand.Read(tid[:])
	_, _ = rand.Read(sid[:])
	return trace.ContextWithSpanContext(ctx, trace.NewSpanContext(trace.SpanContextConfig{TraceID: tid, SpanID: sid}))
}

func runCRDBProbe(ctx context.Context, pool database.Pool, stmts service.AllStatements, rounds int) crdbProbeResult {
	region := os.Getenv("VERCEL_REGION")
	if region == "" {
		region = "local"
	}
	res := crdbProbeResult{FunctionRegion: region, Rounds: rounds, Local: map[string]crdbProbeOp{}, HomeUsers: map[string]map[string]crdbProbeOp{}}
	fail := func(what string, err error) {
		res.Errors = append(res.Errors, what+": "+err.Error())
	}
	var err error
	if res.DBGateway, res.IDRegionCode, err = v2postgres.CockroachGateway(ctx, pool); err != nil {
		fail("gateway", err)
	}
	res.Placement = v2postgres.CockroachPlacement(ctx, pool)
	// The project homed where this function runs, as an app would choose.
	project := crdbProbeProject(res.IDRegionCode)
	for _, code := range crdbProbeCodes() {
		if err := ensureCRDBProbeProject(ctx, stmts, crdbProbeProject(code)); err != nil {
			fail("project", err)
			return res
		}
	}
	// The user who lives in this project, for probes in the other regions to read.
	if _, err := findCRDBProbeUser(ctx, stmts, project, crdbProbeHomeEmail); err != nil {
		if err := stmts.CreateUser(ctx, newCRDBProbeUser(project, crdbProbeHomeEmail)); err != nil {
			fail("home user", err)
		}
	}

	timings := map[string][]time.Duration{}
	measure := func(into map[string][]time.Duration, op string, fn func() error) bool {
		start := time.Now()
		if err := fn(); err != nil {
			fail(op, err)
			return false
		}
		into[op] = append(into[op], time.Since(start))
		return true
	}
	run := rand.Text()[:8]
	for i := range rounds {
		email := fmt.Sprintf("probe-%s-%s-%d@example.com", region, run, i)
		user := newCRDBProbeUser(project, email)
		// One round trip from this function to its SQL gateway, to tell the
		// network hop apart from the work of each statement.
		measure(timings, "ping", func() error { return pool.Ping(ctx) })
		if !measure(timings, "create user", func() error { return stmts.CreateUser(ctx, user) }) {
			break
		}
		measure(timings, "find by email", func() error {
			_, err := findCRDBProbeUser(ctx, stmts, project, email)
			return err
		})
		measure(timings, "get user", func() error {
			_, err := getCRDBProbeUser(ctx, stmts, project, user.ID)
			return err
		})
		session, err := domain.NewSession(project, nil)
		if err != nil {
			fail("new session", err)
			break
		}
		measure(timings, "create session", func() error { return stmts.CreateSession(ctx, session) })
		measure(timings, "get session", func() error {
			_, err := stmts.GetSessionByID(ctx, project, session.ID)
			return err
		})
		measure(timings, "get project", func() error {
			_, err := stmts.GetProjectByID(ctx, project)
			return err
		})
	}
	res.Local = summarizeCRDBProbe(timings)

	all := ctx
	for _, code := range crdbProbeCodes() {
		// Each region gets its own share of the time, so a slow region
		// before it cannot leave the last one (W) without any.
		ctx, cancel := context.WithTimeout(all, 6*time.Second)
		defer cancel()
		home := crdbProbeProject(code)
		user, err := findCRDBProbeUser(ctx, stmts, home, crdbProbeHomeEmail)
		if err != nil {
			// No probe ran in that region yet: make its home user from
			// here, homed with its project all the same.
			if err := stmts.CreateUser(ctx, newCRDBProbeUser(home, crdbProbeHomeEmail)); err != nil {
				fail("home user in "+code, err)
				continue
			}
			if user, err = findCRDBProbeUser(ctx, stmts, home, crdbProbeHomeEmail); err != nil {
				fail("home user in "+code, err)
				continue
			}
		}
		homeTimings := map[string][]time.Duration{}
		for range rounds {
			measure(homeTimings, "find by email", func() error {
				_, err := findCRDBProbeUser(ctx, stmts, home, crdbProbeHomeEmail)
				return err
			})
			measure(homeTimings, "get user", func() error {
				_, err := getCRDBProbeUser(ctx, stmts, home, user.ID)
				return err
			})
		}
		probeCRDBTokenCheck(ctx, &res, pool, stmts, home, user.ID, rounds, homeTimings, measure, fail)
		res.HomeUsers["project homed in "+code] = summarizeCRDBProbe(homeTimings)
	}
	if len(res.Errors) > 0 {
		slog.Warn("crdb probe", slog.Any("errors", res.Errors))
	}
	return res
}

// crdbProbeTokenAge is how old a probe token must be for its reads to
// measure the steady state: younger, a follower read in another region may
// miss it and read it again from its home region.
const crdbProbeTokenAge = 10 * time.Second

// probeCRDBTokenCheck measures what every authenticated request reads for
// the home user of a project: the token record (the revocation check) and
// whether the token's session is the user's. Each is measured as the
// request path reads it, outside a transaction, where a row homed in
// another region is a follower read, and current, inside a transaction.
// It needs a session token older than crdbProbeTokenAge; the first run
// makes one and measures from the next run on.
func probeCRDBTokenCheck(ctx context.Context, res *crdbProbeResult, pool database.Pool, stmts service.AllStatements, project, userID string, rounds int,
	into map[string][]time.Duration, measure func(map[string][]time.Duration, string, func() error) bool, fail func(string, error),
) {
	list, err := stmts.ListTokens(ctx, &database.ListOptions[domain.TokenField]{
		Filter: database.And(
			database.Equal(database.Col(domain.TokenFieldProjectID), project),
			database.Equal(database.Col(domain.TokenFieldUserID), userID),
			database.Equal(database.Col(domain.TokenFieldType), domain.TokenTypeSessionToken.String()),
		),
		Pagination: database.Page[domain.TokenField]{Limit: 20},
	})
	if err != nil {
		fail("list probe tokens", err)
		return
	}
	var token *domain.Token
	for _, t := range list.Items {
		if t.SessionID != nil && time.Since(t.CreatedAt) > crdbProbeTokenAge {
			token = t
			break
		}
	}
	if token == nil {
		if len(list.Items) > 0 {
			return // made by an earlier run moments ago
		}
		session, err := domain.NewSession(project, nil)
		if err != nil {
			fail("new probe session", err)
			return
		}
		if err := stmts.CreateSession(ctx, session); err != nil {
			fail("probe session", err)
			return
		}
		if err := bindCRDBProbeSession(ctx, stmts, project, session.ID, userID); err != nil {
			fail("probe session user", err)
			return
		}
		expires := time.Now().Add(365 * 24 * time.Hour)
		if err := stmts.CreateToken(ctx, &domain.Token{
			ProjectID: project, UserID: userID, Type: domain.TokenTypeSessionToken,
			SessionID: &session.ID, ExpiresAt: &expires,
		}); err != nil {
			fail("probe token", err)
		}
		return
	}
	check := domain.AuthzSessionUserParams{ProjectID: project, SessionID: *token.SessionID, UserID: userID}
	if res != nil {
		fr := crdbProbeFollowerRead{}
		var err error
		fr.Applies, fr.Plan, err = v2postgres.CockroachFollowerReadPlan(ctx, pool, project, token.TokenID)
		if err != nil {
			fr.Error = err.Error()
		}
		if res.FollowerReads == nil {
			res.FollowerReads = map[string]crdbProbeFollowerRead{}
		}
		res.FollowerReads[project] = fr
	}
	txPool, canTx := pool.(service.Pool)
	// A fixture made before sessions were given their user gets it now and
	// is measured from the next run on.
	if canTx {
		var bound bool
		if err := txPool.Transaction(ctx, func(ctx context.Context, tx service.Statementer[service.AllStatements]) error {
			var err error
			bound, err = tx.Statements().CheckSessionUser(ctx, check)
			return err
		}); err != nil {
			fail("probe session user", err)
			return
		}
		if !bound {
			if err := bindCRDBProbeSession(ctx, stmts, project, check.SessionID, userID); err != nil {
				fail("probe session user", err)
			}
			return
		}
	}
	for range rounds {
		measure(into, "token check", func() error {
			_, err := stmts.GetTokenByID(ctx, project, token.TokenID)
			return err
		})
		measure(into, "session user check", func() error {
			ok, err := stmts.CheckSessionUser(ctx, check)
			if err == nil && !ok {
				err = errors.New("session user check denied")
			}
			return err
		})
		if !canTx {
			continue
		}
		measure(into, "token check current", func() error {
			return txPool.Transaction(ctx, func(ctx context.Context, tx service.Statementer[service.AllStatements]) error {
				_, err := tx.Statements().GetTokenByID(ctx, project, token.TokenID)
				return err
			})
		})
		measure(into, "session user check current", func() error {
			return txPool.Transaction(ctx, func(ctx context.Context, tx service.Statementer[service.AllStatements]) error {
				_, err := tx.Statements().CheckSessionUser(ctx, check)
				return err
			})
		})
	}
}

// bindCRDBProbeSession gives a probe session its user, as signing in does.
func bindCRDBProbeSession(ctx context.Context, stmts service.AllStatements, project, sessionID, userID string) error {
	binder, ok := stmts.(interface {
		UpdateSessionAfterExchange(ctx context.Context, projectID, sessionID string, userID *string, ttl time.Duration) error
	})
	if !ok {
		return errors.New("sessions cannot be bound to a user here")
	}
	return binder.UpdateSessionAfterExchange(ctx, project, sessionID, &userID, 0)
}

// crdbProbeHomeEmail is the user each probe project keeps for the probes in
// the other regions to read.
const crdbProbeHomeEmail = "probe-home@example.com"

func ensureCRDBProbeProject(ctx context.Context, stmts service.AllStatements, project string) error {
	if _, err := stmts.GetProjectByID(ctx, project); err == nil {
		return nil
	}
	if err := stmts.CreateProject(ctx, &domain.Project{ID: project, Name: "CockroachDB probe", Origins: []domain.Origin{}}); err != nil && !isUnique(err) {
		return err
	}
	return ensureCRDBProbeSchema(ctx, stmts, project)
}

func ensureCRDBProbeSchema(ctx context.Context, stmts service.AllStatements, project string) error {
	err := stmts.CreateJSONSchema(ctx, &domain.JSONSchema{ProjectID: project, URL: crdbProbeSchema, Schema: []byte(`{"type":"object"}`)})
	if err != nil && !isUnique(err) {
		return err
	}
	return nil
}

func isUnique(err error) bool {
	var unique *database.UniqueError
	return errors.As(err, &unique) || strings.Contains(err.Error(), "unique")
}

func newCRDBProbeUser(project, email string) *domain.CreateUser {
	emailAttr, _ := domain.NewCreateAttribute("email", email, domain.AttributeUniquenessProject)
	nameAttr, _ := domain.NewCreateAttribute("name", "probe", domain.AttributeUniquenessUnspecified)
	return &domain.CreateUser{
		ProjectID:  project,
		SchemaURL:  crdbProbeSchema,
		Attributes: []domain.CreateAttribute{*emailAttr, *nameAttr},
	}
}

func findCRDBProbeUser(ctx context.Context, stmts service.AllStatements, project, email string) (*domain.User, error) {
	return stmts.GetUser(ctx, database.And(
		database.Equal(database.Col(domain.UserFieldProjectID), project),
		database.Or(database.Equal(database.Col(domain.UserFieldSchemaURL), crdbProbeSchema)),
	), service.UserQueryOptions{
		Attributes:           []domain.Attribute{{Key: "email", Value: email}},
		UniqueAttributesOnly: true,
	})
}

func getCRDBProbeUser(ctx context.Context, stmts service.AllStatements, project, id string) (*domain.User, error) {
	return stmts.GetUser(ctx, database.And(
		database.Equal(database.Col(domain.UserFieldProjectID), project),
		database.Equal(database.Col(domain.UserFieldID), id),
	), service.UserQueryOptions{})
}

func summarizeCRDBProbe(timings map[string][]time.Duration) map[string]crdbProbeOp {
	out := map[string]crdbProbeOp{}
	for op, d := range timings {
		d = slices.Clone(d)
		slices.Sort(d)
		ms := func(x time.Duration) float64 { return float64(x.Microseconds()) / 1000 }
		out[op] = crdbProbeOp{P50: ms(d[len(d)/2]), P95: ms(d[(len(d)*95)/100]), Max: ms(d[len(d)-1])}
	}
	return out
}

// crdbProbePlacement is what creating a project in a region placed where.
type crdbProbePlacement struct {
	FunctionRegion string            `json:"function_region"`
	Status         int               `json:"create_status"`
	Created        json.RawMessage   `json:"created,omitempty"`
	ProjectID      string            `json:"project_id,omitempty"`
	RowRegions     map[string]string `json:"row_regions,omitempty"`
	Errors         []string          `json:"errors,omitempty"`
}

// createCRDBProbeProject creates a project through the API, as the CLI's
// setup does, with home_region set (empty: none sent), then a user and a
// session in it, and reads back the region the database placed each row in.
func createCRDBProbeProject(ctx context.Context, mux *http.ServeMux, pool database.Pool, stmts service.AllStatements, r *http.Request, home string) crdbProbePlacement {
	res := crdbProbePlacement{FunctionRegion: os.Getenv("VERCEL_REGION"), RowRegions: map[string]string{}}
	fail := func(what string, err error) { res.Errors = append(res.Errors, what+": "+err.Error()) }
	body := map[string]any{"name": "crdb-probe-" + rand.Text()[:6], "seed_defaults": false}
	if home != "" {
		body["home_region"] = home
	}
	raw, _ := json.Marshal(body)
	req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/api/v1/projects", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.Host = r.Host
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	res.Status = rec.Code
	var created struct {
		ID         string `json:"id"`
		HomeRegion string `json:"home_region"`
	}
	answer := rec.Body.Bytes()
	if err := json.Unmarshal(answer, &created); err != nil || created.ID == "" {
		res.Created = json.RawMessage(answer)
		return res
	}
	// Only what tells where it went: the answer also carries the secrets.
	res.Created, _ = json.Marshal(map[string]string{"id": created.ID, "home_region": created.HomeRegion})
	res.ProjectID = created.ID
	if err := ensureCRDBProbeSchema(ctx, stmts, created.ID); err != nil {
		fail("schema", err)
		return res
	}
	user := newCRDBProbeUser(created.ID, "probe-placed@example.com")
	if err := stmts.CreateUser(ctx, user); err != nil {
		fail("user", err)
		return res
	}
	session, err := domain.NewSession(created.ID, nil)
	if err != nil {
		fail("session", err)
		return res
	}
	if err := stmts.CreateSession(ctx, session); err != nil {
		fail("session", err)
		return res
	}
	for table, id := range map[string]string{"users": user.ID, "sessions": session.ID} {
		region, err := v2postgres.CockroachRowRegion(ctx, pool, table, id)
		if err != nil {
			fail(table, err)
			continue
		}
		res.RowRegions[table] = region
	}
	return res
}

// probeCRDBExchange measures the sign-in exchange (POST /sessions/exchange)
// for a project homed in home, as the login UI calls it: it creates the
// project through the API, then per round makes a completed, handed-off
// auth attempt and exchanges its handoff token, timing the API call.
func probeCRDBExchange(ctx context.Context, forwarded http.Handler, stmts service.AllStatements, r *http.Request, home string, rounds int) map[string]any {
	out := map[string]any{"function_region": os.Getenv("VERCEL_REGION")}
	// The exchange goes through region forwarding as a real request would.
	var servedBy []string
	defer func() { out["served by"] = servedBy }()
	if sc := trace.SpanContextFromContext(r.Context()); sc.IsValid() {
		out["trace_id"] = sc.TraceID().String()
	}
	call := func(method, path, bearer string, body any) (int, []byte, time.Duration) {
		raw, _ := json.Marshal(body)
		req := httptest.NewRequestWithContext(ctx, method, path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		req.Host = r.Host
		// The hop to another region goes through the public origin, which
		// a protected preview only lets through with the caller's cookie.
		for _, h := range []string{"Cookie", "X-Forwarded-Host", "X-Forwarded-Proto", "X-Forwarded-For"} {
			if v := r.Header.Get(h); v != "" {
				req.Header.Set(h, v)
			}
		}
		rec := httptest.NewRecorder()
		start := time.Now()
		forwarded.ServeHTTP(rec, req)
		served := rec.Header().Get(middleware.ServedRegionHeader)
		if by := rec.Header().Get("X-Zitadel-Forwarded-By"); by != "" {
			served += " (forwarded by " + by + ")"
		}
		servedBy = append(servedBy, served)
		return rec.Code, rec.Body.Bytes(), time.Since(start)
	}
	status, answer, took := call(http.MethodPost, "/api/v1/projects", "", map[string]any{"name": "crdb-exchange-" + rand.Text()[:6], "seed_defaults": false, "home_region": home})
	out["create project ms"] = float64(took.Microseconds()) / 1000
	var created struct {
		ID            string `json:"id"`
		HomeRegion    string `json:"home_region"`
		ProjectSecret string `json:"project_secret"`
	}
	if err := json.Unmarshal(answer, &created); err != nil || created.ID == "" || created.ProjectSecret == "" {
		out["error"] = fmt.Sprintf("create project: %d", status)
		return out
	}
	out["project_home_region"] = created.HomeRegion
	var prepare, exchange []float64
	for range rounds {
		start := time.Now()
		attempt := &domain.AuthAttempt{ProjectID: created.ID, Checks: []domain.AuthCheck{&domain.AuthFactorPassword{}}}
		if err := stmts.CreateAuthAttempt(ctx, attempt); err != nil {
			out["error"] = "auth attempt: " + err.Error()
			break
		}
		plain := "handoff_" + rand.Text()
		attempt.HandoffToken = &domain.HandoffToken{TokenHash: session.HashHandoffToken(plain)}
		if err := stmts.HandoffAuthAttempt(ctx, attempt); err != nil {
			out["error"] = "handoff: " + err.Error()
			break
		}
		prepare = append(prepare, float64(time.Since(start).Microseconds())/1000)
		status, answer, took := call(http.MethodPost, "/api/v1/sessions/exchange?project_id="+created.ID, created.ProjectSecret, map[string]string{"handoff_token": plain})
		if status != http.StatusOK {
			out["error"] = fmt.Sprintf("exchange: %d %.200s", status, answer)
			break
		}
		exchange = append(exchange, float64(took.Microseconds())/1000)
	}
	out["auth attempt + handoff ms"] = prepare
	out["exchange ms"] = exchange
	return out
}
