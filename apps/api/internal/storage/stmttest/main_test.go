//go:build postgres_integration || sqlite_integration

package stmttest

import (
	"context"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/dbtest"
	"github.com/zitadel/nextgen/internal/storage/dialect/schematest"
)

type dialectOpener struct {
	name                   string
	open                   func(ctx context.Context) (dbtest.Pool, func(), error)
	seed                   func(ctx context.Context, pool dbtest.Pool, ids []string, createdAt time.Time) error
	hardDeleteTeam         func(ctx context.Context, pool dbtest.Pool, projectID, teamID string) error
	insertJSONSchemaAt     func(ctx context.Context, pool dbtest.Pool, projectID, url string, objectType *string, createdAt time.Time) error
	insertFlowDefinitionAt func(ctx context.Context, pool dbtest.Pool, projectID, id, name string, createdAt time.Time) error
	insertBrandingAt       func(ctx context.Context, pool dbtest.Pool, projectID, id string, createdAt time.Time) error
	insertUserPasswordAt   func(ctx context.Context, pool dbtest.Pool, projectID, id, userID, encodedHash string, createdAt time.Time) error
	reactivateUser         func(ctx context.Context, pool dbtest.Pool, projectID, userID string) error
	setCatalogStatus       func(ctx context.Context, pool dbtest.Pool, catalogID string, status domain.AuthzCatalogStatus) error
	getJob                 func(ctx context.Context, pool dbtest.Pool, id string) (*domain.Job, error)
	schemaNullability      []schematest.ColumnNullability
	liveNullability        func(ctx context.Context, pool dbtest.Pool) (map[string]map[string]bool, error)
}

// dialectOpeners is filled by build-tagged register files (postgres and/or sqlite).
var dialectOpeners []dialectOpener

func registerDialect(
	name string,
	open func(ctx context.Context) (dbtest.Pool, func(), error),
	seed func(ctx context.Context, pool dbtest.Pool, ids []string, createdAt time.Time) error,
	hardDeleteTeam func(ctx context.Context, pool dbtest.Pool, projectID, teamID string) error,
	insertJSONSchemaAt func(ctx context.Context, pool dbtest.Pool, projectID, url string, objectType *string, createdAt time.Time) error,
	insertFlowDefinitionAt func(ctx context.Context, pool dbtest.Pool, projectID, id, name string, createdAt time.Time) error,
	insertBrandingAt func(ctx context.Context, pool dbtest.Pool, projectID, id string, createdAt time.Time) error,
	insertUserPasswordAt func(ctx context.Context, pool dbtest.Pool, projectID, id, userID, encodedHash string, createdAt time.Time) error,
	reactivateUser func(ctx context.Context, pool dbtest.Pool, projectID, userID string) error,
	setCatalogStatus func(ctx context.Context, pool dbtest.Pool, catalogID string, status domain.AuthzCatalogStatus) error,
	getJob func(ctx context.Context, pool dbtest.Pool, id string) (*domain.Job, error),
	schemaNullability []schematest.ColumnNullability,
	liveNullability func(ctx context.Context, pool dbtest.Pool) (map[string]map[string]bool, error),
) {
	dialectOpeners = append(dialectOpeners, dialectOpener{
		name: name, open: open, seed: seed, hardDeleteTeam: hardDeleteTeam,
		insertJSONSchemaAt:     insertJSONSchemaAt,
		insertFlowDefinitionAt: insertFlowDefinitionAt,
		insertBrandingAt:       insertBrandingAt,
		insertUserPasswordAt:   insertUserPasswordAt,
		reactivateUser:         reactivateUser,
		setCatalogStatus:       setCatalogStatus,
		getJob:                 getJob,
		schemaNullability:      schemaNullability, liveNullability: liveNullability,
	})
}

type dialect struct {
	name  string
	stmts service.AllStatements
	// pool opens real transactions, for tests that need to hold locks while
	// a competing statement runs (e.g. the contended-deploy stamp contract).
	pool             service.Pool
	seedTiedProjects func(ctx context.Context, ids []string, createdAt time.Time) error
	hardDeleteTeam   func(ctx context.Context, projectID, teamID string) error
	// insertJSONSchemaAt writes a json_schema_revisions row at an exact created_at, which
	// CreateJSONSchema never accepts from a caller: Postgres and Spanner default
	// the column in the database, SQLite stamps it in Go.
	insertJSONSchemaAt func(ctx context.Context, projectID, url string, objectType *string, createdAt time.Time) error
	// insertFlowDefinitionAt is the flow_definition_revisions equivalent, for the same
	// reason: tied created_at collisions can only be staged with a raw write.
	insertFlowDefinitionAt func(ctx context.Context, projectID, id, name string, createdAt time.Time) error
	// insertBrandingAt is the branding_revisions equivalent.
	insertBrandingAt func(ctx context.Context, projectID, id string, createdAt time.Time) error
	// insertUserPasswordAt writes a user_passwords row at an exact created_at,
	// which SetUserPassword never accepts from a caller: it stages a newest
	// password the clock has not reached yet.
	insertUserPasswordAt func(ctx context.Context, projectID, id, userID, encodedHash string, createdAt time.Time) error
	// reactivateUser sets a deactivated user back to active, which no product
	// statement does yet.
	reactivateUser func(ctx context.Context, projectID, userID string) error
	// setCatalogStatus sets an authz catalog's status, which lets a test
	// stage a database with no active system catalog.
	setCatalogStatus func(ctx context.Context, catalogID string, status domain.AuthzCatalogStatus) error
	// getJob reads a jobs row in any status: no product statement reads a
	// settled job back.
	getJob            func(ctx context.Context, id string) (*domain.Job, error)
	schemaNullability []schematest.ColumnNullability
	liveNullability   func(ctx context.Context) (map[string]map[string]bool, error)
}

// dialects is populated by TestMain for every registered opener.
var dialects []dialect

func TestMain(m *testing.M) {
	os.Exit(run(m))
}

func run(m *testing.M) int {
	ctx := context.Background()
	if len(dialectOpeners) == 0 {
		slog.Error("no dialects registered; build with postgres_integration and/or sqlite_integration")
		return 1
	}

	var stops []func()
	defer func() {
		for i := len(stops) - 1; i >= 0; i-- {
			stops[i]()
		}
	}()

	for _, opener := range dialectOpeners {
		pool, stop, err := opener.open(ctx)
		if err != nil {
			slog.Error("failed to start test database", "dialect", opener.name, "error", err)
			if stop != nil {
				stop()
			}
			return 1
		}
		stops = append(stops, stop)
		stops = append(stops, func() { _ = pool.Close(ctx) })

		seed := opener.seed
		hardDeleteTeam := opener.hardDeleteTeam
		insertJSONSchemaAt := opener.insertJSONSchemaAt
		insertFlowDefinitionAt := opener.insertFlowDefinitionAt
		insertBrandingAt := opener.insertBrandingAt
		insertUserPasswordAt := opener.insertUserPasswordAt
		reactivateUser := opener.reactivateUser
		setCatalogStatus := opener.setCatalogStatus
		getJob := opener.getJob
		liveNullability := opener.liveNullability
		dialects = append(dialects, dialect{
			name:  opener.name,
			stmts: pool.Statements(),
			pool:  pool,
			seedTiedProjects: func(ctx context.Context, ids []string, createdAt time.Time) error {
				return seed(ctx, pool, ids, createdAt)
			},
			hardDeleteTeam: func(ctx context.Context, projectID, teamID string) error {
				return hardDeleteTeam(ctx, pool, projectID, teamID)
			},
			insertJSONSchemaAt: func(ctx context.Context, projectID, url string, objectType *string, createdAt time.Time) error {
				return insertJSONSchemaAt(ctx, pool, projectID, url, objectType, createdAt)
			},
			insertFlowDefinitionAt: func(ctx context.Context, projectID, id, name string, createdAt time.Time) error {
				return insertFlowDefinitionAt(ctx, pool, projectID, id, name, createdAt)
			},
			insertBrandingAt: func(ctx context.Context, projectID, id string, createdAt time.Time) error {
				return insertBrandingAt(ctx, pool, projectID, id, createdAt)
			},
			insertUserPasswordAt: func(ctx context.Context, projectID, id, userID, encodedHash string, createdAt time.Time) error {
				return insertUserPasswordAt(ctx, pool, projectID, id, userID, encodedHash, createdAt)
			},
			reactivateUser: func(ctx context.Context, projectID, userID string) error {
				return reactivateUser(ctx, pool, projectID, userID)
			},
			setCatalogStatus: func(ctx context.Context, catalogID string, status domain.AuthzCatalogStatus) error {
				return setCatalogStatus(ctx, pool, catalogID, status)
			},
			getJob: func(ctx context.Context, id string) (*domain.Job, error) {
				return getJob(ctx, pool, id)
			},
			schemaNullability: opener.schemaNullability,
			liveNullability: func(ctx context.Context) (map[string]map[string]bool, error) {
				return liveNullability(ctx, pool)
			},
		})
	}

	return m.Run()
}

// unfilteredListCtx is for storage-layer list tests that are not HTTP
// management lists. Production compileList requires AuthzListFilter, a
// one-shot Allow skip, or WithAuthzListUnrestricted (#838 / #837).
func unfilteredListCtx(t *testing.T) context.Context {
	t.Helper()
	return service.WithAuthzListUnrestricted(t.Context())
}

// oneAtATime makes every test run alone. A dialect sets it when its database
// cannot take the tests side by side.
var oneAtATime bool

// forEachDialect runs fn once per brought-up dialect as a subtest named after
// the dialect, beside the other tests: every test in the package shares one
// database, so fn reads and writes only rows of its own project. A test that
// reaches further (a statement with no project in its key, a count over a
// whole table) calls [forEachDialectAlone].
func forEachDialect(t *testing.T, fn func(t *testing.T, d dialect)) {
	t.Helper()
	if !oneAtATime {
		t.Parallel()
	}
	forEachDialectAlone(t, fn)
}

// forEachDialectAlone is [forEachDialect] for a test no other test may run
// beside. Go runs these one after another before it resumes the tests that
// asked to run in parallel.
func forEachDialectAlone(t *testing.T, fn func(t *testing.T, d dialect)) {
	t.Helper()
	require.NotEmpty(t, dialects)
	for _, d := range dialects {
		t.Run(d.name, func(t *testing.T) {
			fn(t, d)
		})
	}
}
