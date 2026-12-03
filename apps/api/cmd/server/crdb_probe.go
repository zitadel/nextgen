package server

// CockroachDB POC: a latency probe for the sign-in path, run inside the
// function that serves the request, so each Vercel region measures its own
// way to the database. Mounted only with ZITADEL_CRDB_PROBE set; on a preview
// the deployment protection keeps it private.

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/zitadel/nextgen/internal/api"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	v2postgres "github.com/zitadel/nextgen/internal/storage/dialect/postgres"
)

const (
	crdbProbePath    = "/api/__crdb_probe"
	crdbProbeProject = "proj_crdbprobe"
	crdbProbeSchema  = "https://example.com/schemas/crdb-probe"
)

// crdbProbeRegions are the Vercel regions whose home users each probe reads,
// to show what a user pays who signs in far from home.
var crdbProbeRegions = []string{"fra1", "iad1", "sin1"}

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
	Local          map[string]crdbProbeOp            `json:"local"`
	HomeUsers      map[string]map[string]crdbProbeOp `json:"home_users_by_region"`
	Errors         []string                          `json:"errors,omitempty"`
}

func mountCRDBProbe(pool database.Pool, db *service.DB) muxMount {
	return func(mux *http.ServeMux, _, observe func(http.Handler) http.Handler, _ api.Servers) error {
		mux.Handle(crdbProbePath, observe(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			rounds, _ := strconv.Atoi(r.URL.Query().Get("rounds"))
			if rounds <= 0 || rounds > 50 {
				rounds = 10
			}
			ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
			defer cancel()
			res := runCRDBProbe(ctx, pool, db.Statements(), rounds)
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			_ = json.NewEncoder(w).Encode(res)
		})))
		return nil
	}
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
	if err := ensureCRDBProbeProject(ctx, stmts); err != nil {
		fail("project", err)
		return res
	}
	// The user who lives here, for probes in the other regions to read.
	if _, err := findCRDBProbeUser(ctx, stmts, crdbProbeHomeEmail(region)); err != nil {
		if err := stmts.CreateUser(ctx, newCRDBProbeUser(crdbProbeHomeEmail(region))); err != nil {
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
		user := newCRDBProbeUser(email)
		if !measure(timings, "create user", func() error { return stmts.CreateUser(ctx, user) }) {
			break
		}
		measure(timings, "find by email", func() error {
			_, err := findCRDBProbeUser(ctx, stmts, email)
			return err
		})
		measure(timings, "get user", func() error {
			_, err := getCRDBProbeUser(ctx, stmts, user.ID)
			return err
		})
		session, err := domain.NewSession(crdbProbeProject, nil)
		if err != nil {
			fail("new session", err)
			break
		}
		measure(timings, "create session", func() error { return stmts.CreateSession(ctx, session) })
		measure(timings, "get session", func() error {
			_, err := stmts.GetSessionByID(ctx, crdbProbeProject, session.ID)
			return err
		})
		measure(timings, "get project", func() error {
			_, err := stmts.GetProjectByID(ctx, crdbProbeProject)
			return err
		})
	}
	res.Local = summarizeCRDBProbe(timings)

	for _, home := range crdbProbeRegions {
		user, err := findCRDBProbeUser(ctx, stmts, crdbProbeHomeEmail(home))
		if err != nil {
			continue // no probe ran there yet
		}
		homeTimings := map[string][]time.Duration{}
		for range rounds {
			measure(homeTimings, "find by email", func() error {
				_, err := findCRDBProbeUser(ctx, stmts, crdbProbeHomeEmail(home))
				return err
			})
			measure(homeTimings, "get user", func() error {
				_, err := getCRDBProbeUser(ctx, stmts, user.ID)
				return err
			})
		}
		res.HomeUsers[home+" ("+user.ID[len(user.ID)-26+10:len(user.ID)-26+11]+")"] = summarizeCRDBProbe(homeTimings)
	}
	if len(res.Errors) > 0 {
		slog.Warn("crdb probe", slog.Any("errors", res.Errors))
	}
	return res
}

func crdbProbeHomeEmail(region string) string { return "probe-home-" + region + "@example.com" }

func ensureCRDBProbeProject(ctx context.Context, stmts service.AllStatements) error {
	if _, err := stmts.GetProjectByID(ctx, crdbProbeProject); err == nil {
		return nil
	}
	if err := stmts.CreateProject(ctx, &domain.Project{ID: crdbProbeProject, Name: "CockroachDB probe", Origins: []domain.Origin{}}); err != nil && !isUnique(err) {
		return err
	}
	err := stmts.CreateJSONSchema(ctx, &domain.JSONSchema{ProjectID: crdbProbeProject, URL: crdbProbeSchema, Schema: []byte(`{"type":"object"}`)})
	if err != nil && !isUnique(err) {
		return err
	}
	return nil
}

func isUnique(err error) bool {
	var unique *database.UniqueError
	return errors.As(err, &unique) || strings.Contains(err.Error(), "unique")
}

func newCRDBProbeUser(email string) *domain.CreateUser {
	emailAttr, _ := domain.NewCreateAttribute("email", email, domain.AttributeUniquenessProject)
	nameAttr, _ := domain.NewCreateAttribute("name", "probe", domain.AttributeUniquenessUnspecified)
	return &domain.CreateUser{
		ProjectID:  crdbProbeProject,
		SchemaURL:  crdbProbeSchema,
		Attributes: []domain.CreateAttribute{*emailAttr, *nameAttr},
	}
}

func findCRDBProbeUser(ctx context.Context, stmts service.AllStatements, email string) (*domain.User, error) {
	return stmts.GetUser(ctx, database.And(
		database.Equal(database.Col(domain.UserFieldProjectID), crdbProbeProject),
		database.Or(database.Equal(database.Col(domain.UserFieldSchemaURL), crdbProbeSchema)),
	), service.UserQueryOptions{
		Attributes:           []domain.Attribute{{Key: "email", Value: email}},
		UniqueAttributesOnly: true,
	})
}

func getCRDBProbeUser(ctx context.Context, stmts service.AllStatements, id string) (*domain.User, error) {
	return stmts.GetUser(ctx, database.And(
		database.Equal(database.Col(domain.UserFieldProjectID), crdbProbeProject),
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
