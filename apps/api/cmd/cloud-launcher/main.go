// Command launcher starts the nextgen server as a Vercel Function on the
// container runtime.
//
// The image (Dockerfile) holds this one binary and no shell, so the binary
// itself turns the environment a Vercel deployment receives into what the
// server accepts:
//
//   - The database (database.go). CLOUD_DATABASE_URL (pooled, through
//     PgBouncer) and CLOUD_MIGRATOR_DATABASE_URL (direct) name PlanetScale
//     Postgres; a preview gets a database of its own on the preview cluster,
//     created by its build. The server serves from the pooled URL with a small
//     pgx pool, because a burst starts new instances and every instance holds
//     its own pool, shared by the requests the instance has in flight.
//   - The master key. server.master_keys can only come from a config file
//     (the server ignores NEXTGEN_SERVER_MASTER_KEYS_*), so
//     MASTER_KEY_PEM_B64 and MASTER_KEY_ID become <data_dir>/nextgen.yaml.
//     During a rotation MASTER_KEY_PREVIOUS_PEM_B64 and MASTER_KEY_PREVIOUS_ID
//     add the key the data is still wrapped with, marked for decryption only;
//     the server re-wraps every project key to the current one at startup.
//   - The optional bootstrap admin document, BOOTSTRAP_ADMIN_USER_JSON_B64,
//     becomes a --user-file of the seeding.
//   - The background work: the audit event purge and the jobs. Vercel stops
//     an idle container, so the serving containers leave both to Vercel Cron
//     Jobs (repo-root vercel.json), which call the server's triggers with
//     CRON_SECRET as their bearer token. It becomes the trigger secrets in
//     <data_dir>/nextgen.yaml.
//   - The deployment's shape. The listen address follows PORT, the data dir
//     is the container's /tmp, the console is a service of its own
//     (repo-root vercel.json), and the server keeps idle connections open
//     for Vercel's proxy, its only client. The platform project is bootstrapped, logs are
//     JSON and the public base is the deployment's URL unless a NEXTGEN_*
//     variable says otherwise. The URLs Vercel serves the deployment at are
//     added to NEXTGEN_SERVER_CONSOLE_ORIGINS, whatever it already names.
//   - The OAuth authorization server is on, so an MCP client signs a person
//     in, and its platform issuer fetches client documents from the hosts of
//     the MCP clients that publish one (clientDocumentHosts) and from no
//     other, unless a NEXTGEN_OAUTH_* variable says otherwise.
//
// A deployment migrates and seeds at deploy time, never at startup. The build
// of vercel.json's `database` service runs `launcher migrate`, which creates a preview's
// database when it is missing and runs the server's migrate command against
// the direct URL. The next runs `launcher seed`: the server's seed command,
// with the server's own configuration and through the pooled URL it serves
// from, creates the platform project, deploys the configuration the server
// ships for it, imports the bootstrap admin and reconciles the platform
// operators. The serving invocation refuses --migrate and starts the server
// with --seed=false, so a container writes nothing by starting, and a seeding
// that fails fails the build instead of every cold start. The build also
// parses everything the server needs to start (parseServing), so a
// deployment whose server could not start fails its build and never
// replaces the deployment that serves. A local run (`pnpm run cloud`,
// scripts/run-cloud.mjs) has no build step, so it seeds when it starts, and
// without CLOUD_DATABASE_URL migrates its own database first.
//
// Off Vercel, NEXTGEN_ENV (preview or production) names the deployment
// instead of VERCEL_ENV, and the launcher runs in a long-lived container
// (Cloud Run): that image's start script runs `launcher migrate` and
// `launcher seed` before the server, the server embeds the console at
// /console, and without CRON_SECRET the server purges and drains its jobs
// itself while the container runs. Any NEXTGEN_ENV other than preview gets
// production's rules. Such a deployment names its own URL
// (NEXTGEN_SERVER_PUBLIC_BASE, NEXTGEN_SERVER_CONSOLE_ORIGINS).
//
// `launcher daemon` is the server as an always-on Vercel Daemon (vercel.json's
// `jobs`, built from the same Dockerfile). It is never stopped for being
// idle, so it takes no trigger secret: the server polls for due jobs and
// purges expired events on its own timers. The cron jobs keep calling the
// serving containers as the fallback; a job is leased by whoever takes it first, and
// a purge that finds nothing left deletes nothing. A daemon gets no traffic:
// the server listens on loopback, for the liveness probe alone.
//
// `launcher cell <id>` before any of these runs them for one cell of a project
// that serves several (ADR 104), from the variables that carry its name
// (enterCell).
//
// `launcher drop-preview` removes preview databases from the preview cluster:
// a closed pull request's branch's, or every one no deployment stamped for a
// while (.github/workflows/preview-cleanup.yml).
package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/KimMachineGun/automemlimit/memlimit"
	"github.com/ogen-go/ogen/otelogen"
	"gopkg.in/yaml.v3"

	"github.com/zitadel/nextgen/cmd/server"
	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/bootstrap/users"
	"github.com/zitadel/nextgen/internal/build"
	"github.com/zitadel/nextgen/internal/crypto"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/instrumentation/metrics"
)

const (
	defaultDataDir = "/tmp/nextgen-data"
	defaultPort    = "8080"

	// daemonAddress is where the daemon answers its liveness probe, which
	// Vercel sends from inside the instance. vercel.json names the port.
	daemonAddress = "127.0.0.1:8080"

	// daemonMemory is what vercel.json gives the daemon's instance (1Gi).
	daemonMemory = 1 << 30

	// consolePath is where vercel.json mounts the console service and the
	// base its build is made for (CONSOLE_BASE_PATH), not the self-hosted
	// server's /ui/console. The server derives the console's URLs (claim,
	// dashboard) from it, so the three must agree; a test holds them together.
	consolePath = "/console"
)

// clientDocumentHosts are the hosts of the client ID metadata documents the
// MCP clients publish (ADR 092 §8), as their client IDs spell them: Claude
// and Claude Code, ChatGPT and Codex, VS Code, Zed, goose and Antigravity. A
// client whose document lives elsewhere is refused before anything is fetched.
var clientDocumentHosts = []string{"claude.ai", "chatgpt.com", "vscode.dev", "zed.dev", "goose-docs.ai", "antigravity.google"}

// servingParams size the pgx pool of one function instance and keep pgx off
// named prepared statements, so nothing depends on the pooler tracking them
// across its server connections. A parameter the URL already carries wins.
var servingParams = []struct{ key, value string }{
	{"pool_max_conns", "4"},
	{"default_query_exec_mode", "cache_describe"},
}

var keyIDPattern = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

func main() {
	// Vercel hands an image build none of its own Git variables, so the image's
	// binary has no commit stamped in; the running container has them.
	build.StampCommit(os.Getenv("VERCEL_GIT_COMMIT_SHA"))
	if len(os.Args) > 1 && os.Args[1] == "cell" {
		if len(os.Args) < 3 {
			fmt.Fprintln(os.Stderr, "launcher: usage: launcher cell <id> [migrate|seed|daemon]")
			os.Exit(64)
		}
		if err := enterCell(os.Args[2]); err != nil {
			fmt.Fprintln(os.Stderr, "launcher:", err)
			os.Exit(64)
		}
		os.Args = append(os.Args[:1:1], os.Args[3:]...)
	}
	if len(os.Args) > 1 && os.Args[1] == "migrate" {
		if err := runMigrate(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "launcher:", err)
			if errors.Is(err, errPrepareFailed) {
				os.Exit(64)
			}
			os.Exit(1)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "seed" {
		if err := runSeed(); err != nil {
			fmt.Fprintln(os.Stderr, "launcher:", err)
			if errors.Is(err, errPrepareFailed) {
				os.Exit(64)
			}
			os.Exit(1)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "drop-preview" {
		if err := runDropPreview(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "launcher:", err)
			os.Exit(1)
		}
		return
	}
	prepare, extra := prepareServer, os.Args[1:]
	if len(extra) > 0 && extra[0] == "daemon" {
		prepare, extra = prepareDaemon, extra[1:]
	}
	args, err := prepare(extra)
	if err != nil {
		fmt.Fprintln(os.Stderr, "launcher:", err)
		os.Exit(64)
	}
	if err := executeServer(args); err != nil {
		fmt.Fprintln(os.Stderr, "launcher:", err)
		os.Exit(1)
	}
}

// errPrepareFailed marks a prepareMigration/prepareSeed/prepareServer failure
// (exit 64) rather than a migrate/seed/server execution failure (exit 1).
var errPrepareFailed = errors.New("prepare failed")

// executeServer runs the nextgen server command with args. Tests replace it.
var executeServer = func(args []string) error {
	cmd := server.NewCommand()
	cmd.SetArgs(args)
	return cmd.Execute()
}

// runMigrate prepares and runs deploy-time migrations. On a preview, when the
// sticky branch database cannot remigrate after a version renumber (goose
// out-of-order, ADD COLUMN colliding with columns left under the old version
// number, or CREATE TABLE colliding with tables left under the old version
// number), drop the preview database once, recreate it, and remigrate from
// empty. Production is never dropped.
func runMigrate(extra []string) error {
	args, err := prepareMigration(extra)
	if err != nil {
		return fmt.Errorf("%w: %v", errPrepareFailed, err)
	}
	if err := executeServer(args); err == nil {
		return nil
	} else if deploymentEnv() != "preview" || !shouldRecreatePreviewOnMigrateError(err) {
		return err
	}

	ref := gitRef()
	name, nameErr := previewDatabaseName(ref)
	if nameErr != nil {
		return err
	}
	baseDSN := os.Getenv(migratorDatabaseURLVar)
	fmt.Fprintf(os.Stderr, "launcher: preview migrate hit a poisoned sticky schema; recreating %s\n", name)
	if dropErr := dropDatabase(context.Background(), baseDSN, time.Time{}, name); dropErr != nil {
		return fmt.Errorf("%v (also failed to drop preview database: %w)", err, dropErr)
	}
	args, err = prepareMigration(extra)
	if err != nil {
		return fmt.Errorf("%w: %v", errPrepareFailed, err)
	}
	return executeServer(args)
}

// runSeed is the deploy-time seeding, the build step after runMigrate. One
// seeding runs per database at a time (withSeedLock): two builds of a branch
// would otherwise each store the platform's schema and deploy a release of
// their own. A local run has no build step and seeds when it starts.
func runSeed() error {
	env := deploymentEnv()
	if !deployed(env) {
		fmt.Fprintln(os.Stderr, "launcher: not a deployment, nothing to seed here: a local run seeds its database when it starts")
		return nil
	}
	if isCell() {
		fmt.Fprintln(os.Stderr, "launcher: a cell holds no platform project, nothing to seed")
		return nil
	}
	lockDSN, _, err := deploymentDatabase(env)
	if err != nil {
		return fmt.Errorf("%w: %v", errPrepareFailed, err)
	}
	args, cleanup, err := prepareSeed()
	if err != nil {
		return fmt.Errorf("%w: %v", errPrepareFailed, err)
	}
	defer cleanup()
	return withSeedLock(context.Background(), lockDSN, func() error { return executeServer(args) })
}

// deploymentDatabase is the direct URL of the database a deployment's build
// migrates and seeds: the migrator URL, with a preview's own database swapped
// in, whose name comes back too. Production is only ever changed from its
// production branch, so a production build of any other branch (a promoted
// preview, which Vercel rebuilds with production variables, or a CLI deploy)
// fails instead.
func deploymentDatabase(env string) (dsn, preview string, err error) {
	ref := gitRef()
	if env == "production" {
		if branch := productionBranch(); ref != branch {
			return "", "", fmt.Errorf("refusing to change production from %q: production deploys from %q (CLOUD_PRODUCTION_BRANCH)", ref, branch)
		}
	}
	base := os.Getenv(migratorDatabaseURLVar)
	if base == "" {
		return "", "", fmt.Errorf("%s must be set for a %s deployment", migratorDatabaseURLVar, env)
	}
	if env != "preview" {
		return base, "", nil
	}
	if preview, err = previewDatabaseName(ref); err != nil {
		return "", "", err
	}
	if dsn, err = withDatabase(base, preview); err != nil {
		return "", "", err
	}
	return dsn, preview, nil
}

// prepareSeed renders the function's configuration for the server's seed
// command and returns its arguments, and what removes the files again: they
// hold the master key and the admin's password hash, and the build machine
// has no use for them once it has seeded. The seeding exports no telemetry:
// it runs on a build machine, whose log has every line it prints, and like the
// migration it sends a backend nothing under the server's name.
func prepareSeed() (args []string, cleanup func(), err error) {
	cleanup = func() {
		dataDir := os.Getenv("NEXTGEN_SERVER_DATA_DIR")
		if dataDir == "" {
			return
		}
		_ = os.Remove(filepath.Join(dataDir, configFile))
		_ = os.Remove(filepath.Join(dataDir, adminFile))
	}
	r, err := render(false)
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	admin, err := r.adminArgs()
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	// The seeding makes the public base the platform project's one primary
	// origin, where the console signs operators in. Without the URL Vercel
	// serves the deployment at, it would be the server's built-in default.
	base := os.Getenv("NEXTGEN_SERVER_PUBLIC_BASE")
	if base == "" {
		cleanup()
		return nil, nil, errors.New("the build does not know the deployment's URL: set NEXTGEN_SERVER_PUBLIC_BASE, or enable access to System Environment Variables on the Vercel project (VERCEL_PROJECT_PRODUCTION_URL, VERCEL_BRANCH_URL, VERCEL_URL)")
	}
	fmt.Fprintf(os.Stderr, "launcher: seeding the %s database%s for %s\n", describeEnv(r.env), r.database, base)
	return append([]string{"seed", "--config", r.configPath}, admin...), cleanup, nil
}

const dropPreviewUsage = "usage: launcher drop-preview [--dry-run] (--idle-days <n> [--open-branches <file> --closed-idle-days <m>] | [--] <branch>...)"

// runDropPreview drops preview databases for
// .github/workflows/preview-cleanup.yml: each named branch's, once its pull
// request has closed, or with --idle-days every one whose stamp is older than
// that. With --open-branches, a file naming the head branch of every open
// pull request one per line, a database whose branch is not named there
// goes after --closed-idle-days instead: its pull request closed, or it never
// had one. It connects through the URL a preview build migrates through and
// computes a branch's name as the build does, so the two never disagree. It
// only ever drops a preview_* database, which the production cluster has
// none of. --dry-run lists what it would drop instead.
func runDropPreview(args []string) error {
	flags := flag.NewFlagSet("drop-preview", flag.ContinueOnError)
	idleDays := flags.Int("idle-days", 0, "drop every preview database no deployment stamped for this many days")
	openBranchesFile := flags.String("open-branches", "", "file naming the head branch of each open pull request, one per line")
	closedIdleDays := flags.Int("closed-idle-days", 0, "with --open-branches: drop a database of a branch not named there after this many days")
	dryRun := flags.Bool("dry-run", false, "list what would be dropped and drop nothing")
	if err := flags.Parse(args); err != nil {
		return fmt.Errorf("%w; %s", err, dropPreviewUsage)
	}
	refs := flags.Args()
	if *idleDays < 0 || (*idleDays > 0) == (len(refs) > 0) {
		return errors.New(dropPreviewUsage)
	}
	if (*openBranchesFile != "") != (*closedIdleDays != 0) || *closedIdleDays < 0 || *closedIdleDays > *idleDays {
		return fmt.Errorf("--open-branches and --closed-idle-days go together, with an idle sweep, and closed branches wait no longer than open ones; %s", dropPreviewUsage)
	}
	var openBranches map[string]bool
	if *openBranchesFile != "" {
		var err error
		if openBranches, err = readOpenBranches(*openBranchesFile); err != nil {
			return err
		}
	}
	dsn := os.Getenv(migratorDatabaseURLVar)
	if dsn == "" {
		return fmt.Errorf("%s must name the preview cluster's base database", migratorDatabaseURLVar)
	}

	if len(refs) > 0 {
		var names []string
		for _, ref := range refs {
			name, err := previewDatabaseName(ref)
			if err != nil {
				return err
			}
			names = append(names, name)
		}
		if *dryRun {
			reportWouldDrop(names)
			return nil
		}
		// Zero cutoff: a closed branch's database goes whatever its stamp says.
		return dropDatabase(context.Background(), dsn, time.Time{}, names...)
	}

	databases, err := listDatabases(context.Background(), dsn)
	if err != nil {
		return err
	}
	now := time.Now()
	idleBefore := now.Add(-time.Duration(*idleDays) * 24 * time.Hour)
	// Each group is dropped against its own cutoff: the drop reads every
	// stamp again under the lock a deployment holds while it stamps, and
	// keeps one stamped after this cutoff.
	type group struct {
		cutoff time.Time
		names  []string
	}
	groups := []*group{{cutoff: idleBefore}}
	open, closed := databases, []previewDatabase(nil)
	if openBranches != nil {
		open, closed = splitByOpenBranch(databases, openBranches)
		groups = append(groups, &group{cutoff: now.Add(-time.Duration(*closedIdleDays) * 24 * time.Hour)})
	}
	report := func(databases []previewDatabase, g *group, what string, days int) {
		idle, undated := idlePreviewDatabases(databases, g.cutoff)
		for _, name := range undated {
			fmt.Fprintf(os.Stderr, "launcher: keeping preview database %s: its stamp says no deployment time\n", name)
		}
		for _, db := range idle {
			fmt.Fprintf(os.Stderr, "launcher: preview database %s of %s last deployed %s\n",
				db.name, db.branch, db.deployedAt.Format(time.RFC3339))
			g.names = append(g.names, db.name)
		}
		fmt.Fprintf(os.Stderr, "launcher: %d of %d preview databases %sidle for over %d days\n", len(idle), len(databases), what, days)
	}
	if openBranches == nil {
		report(open, groups[0], "", *idleDays)
	} else {
		report(open, groups[0], "of open pull requests ", *idleDays)
		report(closed, groups[1], "without an open pull request ", *closedIdleDays)
	}
	if *dryRun {
		for _, g := range groups {
			reportWouldDrop(g.names)
		}
		return nil
	}
	var errs []error
	for _, g := range groups {
		if len(g.names) > 0 {
			errs = append(errs, dropDatabase(context.Background(), dsn, g.cutoff, g.names...))
		}
	}
	return errors.Join(errs...)
}

func reportWouldDrop(names []string) {
	for _, name := range names {
		fmt.Fprintf(os.Stderr, "launcher: would drop preview database %s\n", name)
	}
}

// readOpenBranches reads the file --open-branches names. It refuses an empty
// one: a listing that failed quietly would otherwise count every branch as
// closed, and the sweep would drop every database after the short wait.
func readOpenBranches(path string) (map[string]bool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read open branches: %w", err)
	}
	branches := map[string]bool{}
	for line := range strings.SplitSeq(string(data), "\n") {
		if branch := strings.TrimSpace(line); branch != "" {
			branches[branch] = true
		}
	}
	if len(branches) == 0 {
		return nil, fmt.Errorf("%s names no open pull request's branch; refusing to treat every preview database as closed", path)
	}
	return branches, nil
}

// splitByOpenBranch splits databases by whether the branch their stamp names
// heads an open pull request. One without a readable stamp counts as open:
// it is never dropped by age anyway.
func splitByOpenBranch(databases []previewDatabase, openBranches map[string]bool) (open, closed []previewDatabase) {
	for _, db := range databases {
		if branch, _, ok := parseStamp(db.stamp); ok && !openBranches[branch] {
			closed = append(closed, db)
			continue
		}
		open = append(open, db)
	}
	return open, closed
}

// idlePreview is a preview database whose last deployment is older than a
// cutoff.
type idlePreview struct {
	name, branch string
	deployedAt   time.Time
}

// idlePreviewDatabases picks the databases whose stamp is older than cutoff,
// oldest first. One without a stamp's deployment time, which a failed stamp
// leaves, cannot be dated and is never picked; it comes back as undated.
func idlePreviewDatabases(databases []previewDatabase, cutoff time.Time) (idle []idlePreview, undated []string) {
	for _, db := range databases {
		branch, deployedAt, ok := parseStamp(db.stamp)
		if !ok {
			undated = append(undated, db.name)
			continue
		}
		if deployedAt.Before(cutoff) {
			idle = append(idle, idlePreview{name: db.name, branch: branch, deployedAt: deployedAt})
		}
	}
	slices.SortFunc(idle, func(a, b idlePreview) int { return a.deployedAt.Compare(b.deployedAt) })
	return idle, undated
}

// shouldRecreatePreviewOnMigrateError reports migrate failures that a fresh
// empty preview database would clear after a migration renumber on the branch:
// goose out-of-order versions, Postgres duplicate_column (42701), or
// duplicate_table (42P07) when the sticky DB still has objects from the
// migration under its previous number.
func shouldRecreatePreviewOnMigrateError(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "missing (out-of-order) migration") ||
		strings.Contains(msg, "SQLSTATE 42701") ||
		strings.Contains(msg, "SQLSTATE 42P07")
}

// productionBranch is the branch production deploys from: main, unless
// CLOUD_PRODUCTION_BRANCH names the pull request branch that is being tested
// as production before it merges. Vercel does not tell a build which branch
// the project tracks for production, hence the variable.
func productionBranch() string {
	if branch := os.Getenv("CLOUD_PRODUCTION_BRANCH"); branch != "" {
		return branch
	}
	return "main"
}

// offVercelEnvVar names the deployment of a launcher that runs off Vercel, in
// a long-lived container (Cloud Run).
const offVercelEnvVar = "NEXTGEN_ENV"

// deploymentEnv is the deployment the process runs in: "production",
// "preview", or "" for a local run. Off Vercel NEXTGEN_ENV names it, and
// any value but preview means production: a typo must not turn production's
// guards off. On Vercel it is VERCEL_ENV.
func deploymentEnv() string {
	if env := os.Getenv(offVercelEnvVar); env != "" {
		if env == "preview" {
			return env
		}
		return "production"
	}
	return os.Getenv("VERCEL_ENV")
}

// cellVarPrefix starts the variables of one cell in a project that runs
// several: CELL_US1_CLOUD_DATABASE_URL is us1's CLOUD_DATABASE_URL.
const cellVarPrefix = "CELL_"

// enterCell makes the process the server of one cell of a Vercel project that
// runs several (deploy/cloud/cells-vercel), whose services all receive every
// variable of the project. It gives the cell's own variables their usual
// names and removes every other cell's, so the server holds only its own
// database login and master key.
func enterCell(id string) error {
	if !domain.ValidCellID(id) {
		return fmt.Errorf("%q is not a cell id", id)
	}
	own := cellVarPrefix + strings.ToUpper(id) + "_"
	found := false
	for _, entry := range os.Environ() {
		key, value, _ := strings.Cut(entry, "=")
		if !strings.HasPrefix(key, cellVarPrefix) {
			continue
		}
		if err := os.Unsetenv(key); err != nil {
			return err
		}
		if name, ok := strings.CutPrefix(key, own); ok && name != "" {
			found = true
			if err := os.Setenv(name, value); err != nil {
				return err
			}
		}
	}
	if !found {
		return fmt.Errorf("no variable of the cell %s is set (%s…)", id, own)
	}
	return os.Setenv("NEXTGEN_CELL_ID", id)
}

// isCell reports whether the server is a remote cell (ADR 104 §1): it serves
// its projects from its own database and asks the platform about the
// platform's people. It holds no platform project, so nothing seeds it.
func isCell() bool {
	return os.Getenv("NEXTGEN_ROLE") == string(server.RoleCell)
}

// offVercel reports whether the launcher runs in a long-lived container off
// Vercel (NEXTGEN_ENV is set) rather than on Vercel or in a local run.
func offVercel() bool {
	return os.Getenv(offVercelEnvVar) != ""
}

// deployed reports whether the process runs in a deployment, where a
// missing database URL is a misconfiguration and not a local run that may
// fall back to the server's SQLite default.
func deployed(env string) bool {
	return env == "production" || env == "preview"
}

// systemMemory is the memory of the machine the server runs on; a variable,
// so tests can stand in for it.
var systemMemory = memlimit.FromSystem

// vercelDefaults sets what a Vercel deployment's server runs with by default.
// An explicit value keeps winning.
//
// A Vercel function runs in a VM sized to the function's memory, with no
// cgroup memory controller the server could read a limit from: the server
// would then run without a Go memory limit, fall back to a fixed password
// hashing budget, and warn about both on every start. The VM's memory is the
// function's, so the Go memory limit is the share of it the server takes of
// a cgroup limit (automemlimit's default ratio, 0.9). The server runs in
// this process, whose runtime read GOMEMLIMIT when it started, so the limit
// is set on the runtime too; the variable tells the server's own detection
// that the limit is already chosen.
//
// The daemon's memory is what vercel.json asks for, not read from its machine.
func vercelDefaults(daemon bool) error {
	if os.Getenv("GOMEMLIMIT") != "" {
		return nil
	}
	memory := systemMemory
	if daemon {
		memory = func() (uint64, error) { return daemonMemory, nil }
	}
	total, err := memory()
	if err != nil || total == 0 || total/10*9 > math.MaxInt64 {
		return nil
	}
	limit := total / 10 * 9
	debug.SetMemoryLimit(int64(limit))
	return os.Setenv("GOMEMLIMIT", strconv.FormatUint(limit, 10))
}

// prepareMigration is the deploy-time mode: it creates a preview's database
// when it is missing and points the server's migrate command at the direct
// URL of the deployment's database (deploymentDatabase). A local run migrates
// whatever the migrator URL, or else the server's own configuration, names.
func prepareMigration(extra []string) ([]string, error) {
	env := deploymentEnv()
	dsn := os.Getenv(migratorDatabaseURLVar)
	if deployed(env) {
		target, preview, err := deploymentDatabase(env)
		if err != nil {
			return nil, err
		}
		if err := checkServedThroughPooler(os.Getenv(databaseURLVar), dsn); err != nil {
			return nil, err
		}
		// The function's own configuration, parsed here without writing
		// anything: a missing database URL or a garbled master key would
		// otherwise pass the build and fail every cold start of the deployment
		// that then replaces the one that serves.
		if _, err := parseServing(env); err != nil {
			return nil, fmt.Errorf("the serving function would refuse to start: %w", err)
		}
		if preview != "" {
			if err := ensureDatabase(context.Background(), dsn, preview, gitRef(), time.Now()); err != nil {
				return nil, err
			}
		}
		dsn = target
	}
	if dsn != "" {
		if err := os.Setenv("NEXTGEN_DATABASE_POSTGRES", dsn); err != nil {
			return nil, err
		}
	}
	// Every role has the same schema. The server checks a role's settings even
	// to migrate, and a cell's platform URL exists only where it serves.
	if err := os.Unsetenv("NEXTGEN_ROLE"); err != nil {
		return nil, err
	}
	if err := setDefault("NEXTGEN_SERVER_DATA_DIR", defaultDataDir); err != nil {
		return nil, err
	}
	fmt.Fprintf(os.Stderr, "launcher: migrating the %s database%s\n", describeEnv(env), describeDatabase(dsn))
	return append([]string{"migrate"}, extra...), nil
}

// serving is what the function needs to start, read from the environment
// and nothing else. prepareServer writes it to disk; prepareMigration only
// parses it, so the build refuses what the function would refuse.
type serving struct {
	keyID string
	pem   string
	// previousID and previousPEM are the key being rotated out, configured
	// for decryption only so the server can re-wrap what it wrapped. Empty
	// outside a rotation.
	previousID  string
	previousPEM string
	// dsn is the URL the function serves from: the pooled URL with a
	// preview's own database swapped in and the pool parameters added. Empty
	// in a local run without CLOUD_DATABASE_URL, which keeps the server's
	// own configuration.
	dsn string
	// database names dsn's host and database for the log, no credentials.
	database string
	// admin is the bootstrap admin document, nil when none is configured.
	admin []byte
	// adminID is the user id admin names, the deployment's root account
	// unless NEXTGEN_PLATFORM_ROOT_USER_ID says otherwise (ADR 098).
	adminID string
	// cronSecret is what the cron job that runs the audit event purge sends
	// as its bearer token. Empty in a local run, which keeps the server's own
	// purge loop.
	cronSecret string
}

func parseServing(env string) (*serving, error) {
	s := &serving{}
	keyB64 := os.Getenv("MASTER_KEY_PEM_B64")
	if keyB64 == "" {
		return nil, errors.New("MASTER_KEY_PEM_B64 must be set (base64 of the master key: an AES-256 JSON Web Key, or a legacy RSA PEM)")
	}
	s.keyID = os.Getenv("MASTER_KEY_ID")
	if !keyIDPattern.MatchString(s.keyID) {
		return nil, fmt.Errorf("MASTER_KEY_ID must be set and match %s, got %q", keyIDPattern, s.keyID)
	}
	pem, err := decodeMasterKey("MASTER_KEY_PEM_B64", keyB64)
	if err != nil {
		return nil, err
	}
	s.pem = pem

	previousB64, previousID := os.Getenv("MASTER_KEY_PREVIOUS_PEM_B64"), os.Getenv("MASTER_KEY_PREVIOUS_ID")
	if previousB64 != "" || previousID != "" {
		if previousB64 == "" || previousID == "" {
			return nil, errors.New("MASTER_KEY_PREVIOUS_PEM_B64 and MASTER_KEY_PREVIOUS_ID go together: the key being rotated out and its id")
		}
		if !keyIDPattern.MatchString(previousID) {
			return nil, fmt.Errorf("MASTER_KEY_PREVIOUS_ID must match %s, got %q", keyIDPattern, previousID)
		}
		if previousID == s.keyID {
			return nil, fmt.Errorf("MASTER_KEY_PREVIOUS_ID %q is the current key's id; the previous key is the one being rotated out", previousID)
		}
		if s.previousPEM, err = decodeMasterKey("MASTER_KEY_PREVIOUS_PEM_B64", previousB64); err != nil {
			return nil, err
		}
		s.previousID = previousID
	}

	dsn := os.Getenv(databaseURLVar)
	if dsn == "" && deployed(env) {
		return nil, fmt.Errorf("%s must be set for a %s deployment", databaseURLVar, env)
	}
	if dsn != "" && env == "preview" {
		name, err := previewDatabaseName(gitRef())
		if err != nil {
			return nil, err
		}
		if dsn, err = withDatabase(dsn, name); err != nil {
			return nil, err
		}
	}
	if dsn != "" {
		s.database = describeDatabase(dsn)
		if s.dsn, err = withParams(dsn, servingParams); err != nil {
			return nil, err
		}
	}

	if adminB64 := os.Getenv("BOOTSTRAP_ADMIN_USER_JSON_B64"); adminB64 != "" {
		doc, err := base64.StdEncoding.DecodeString(adminB64)
		if err != nil {
			return nil, fmt.Errorf("BOOTSTRAP_ADMIN_USER_JSON_B64 is not base64: %w", err)
		}
		if !strings.Contains(string(doc), `"header"`) || !strings.Contains(string(doc), `"authenticators"`) {
			return nil, errors.New("BOOTSTRAP_ADMIN_USER_JSON_B64 does not decode to a bootstrap user document")
		}
		var admin users.Document
		if err := json.Unmarshal(doc, &admin); err != nil {
			return nil, fmt.Errorf("BOOTSTRAP_ADMIN_USER_JSON_B64 does not decode to a bootstrap user document: %w", err)
		}
		// The server's import refuses a document without one too; refusing it
		// here keeps the cloud from starting without its platform admin.
		if admin.Header.ID == "" {
			return nil, errors.New("BOOTSTRAP_ADMIN_USER_JSON_B64 names no user id (header.id)")
		}
		s.admin = doc
		s.adminID = admin.Header.ID
	}

	// Without it a deployment would never purge or drain jobs: the cron jobs
	// are the only callers, and the server refuses a call without the secret.
	// Off Vercel the container runs all the time, so without the secret its
	// server purges and drains jobs itself.
	s.cronSecret = os.Getenv("CRON_SECRET")
	if s.cronSecret == "" && deployed(env) && !offVercel() {
		return nil, fmt.Errorf("CRON_SECRET must be set for a %s deployment: the cron jobs that purge expired audit events and drain due background jobs authenticate with it", env)
	}
	if s.cronSecret != "" {
		if err := audit.CheckTriggerSecret(s.cronSecret); err != nil {
			return nil, fmt.Errorf("CRON_SECRET %w", err)
		}
	}
	return s, nil
}

// What render writes into the data dir.
const (
	configFile = "nextgen.yaml"
	adminFile  = "admin-user.json"
)

// rendered is the function's configuration once it is in the config file and
// in the environment the server's commands read.
type rendered struct {
	*serving
	env        string
	dataDir    string
	configPath string
	port       string
}

// render writes the config file and sets the environment the server reads,
// from what parseServing finds. The server and the deploy-time seeding both
// start from it, so the seeding seeds what the function serves. Secrets leave
// the environment once they are on disk or parsed, so the server process does
// not carry them. For the daemon it leaves the trigger secret out, so the
// server runs its background work itself.
func render(daemon bool) (*rendered, error) {
	env := deploymentEnv()
	s, err := parseServing(env)
	if err != nil {
		return nil, err
	}
	if daemon {
		s.cronSecret = ""
	}
	if s.dsn != "" {
		if err := os.Setenv("NEXTGEN_DATABASE_POSTGRES", s.dsn); err != nil {
			return nil, err
		}
	}

	if err := setDefault("NEXTGEN_SERVER_DATA_DIR", defaultDataDir); err != nil {
		return nil, err
	}
	dataDir := os.Getenv("NEXTGEN_SERVER_DATA_DIR")
	// Never write under <data_dir>/master-keys/: anything there is adopted as a key.
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, err
	}
	configPath := filepath.Join(dataDir, configFile)
	config, err := renderConfig(s)
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(configPath, config, 0o600); err != nil {
		return nil, err
	}
	for _, secret := range []string{"MASTER_KEY_PEM_B64", "MASTER_KEY_PREVIOUS_PEM_B64", "CRON_SECRET", "BOOTSTRAP_ADMIN_USER_JSON_B64"} {
		_ = os.Unsetenv(secret)
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = defaultPort
	}
	// Set, not defaulted: these follow from how Vercel runs the container and
	// how vercel.json routes, so a leftover variable must not move them. The
	// request ID is Vercel's, the one its dashboard shows for the request:
	// Vercel sets x-vercel-id on every request and replaces the ID a client
	// sends. The server's only client is Vercel's proxy, which reuses its
	// connections, so the server never closes an idle one: a POST the proxy
	// sends on a connection the server is closing would be a 502.
	shape := map[string]string{
		"NEXTGEN_SERVER_ADDRESS":           ":" + port,
		"NEXTGEN_SERVER_CONSOLE_ENABLED":   "false",
		"NEXTGEN_SERVER_CONSOLE_PATH":      consolePath,
		"NEXTGEN_SERVER_REQUEST_ID_HEADER": "x-vercel-id",
		"NEXTGEN_SERVER_IDLE_TIMEOUT":      "0",
	}
	// Off Vercel the container serves the console it embeds, at the path the cloud's
	// console build is made for, and keeps the server's own request IDs and
	// idle timeout: no Vercel proxy sits in front of it.
	if offVercel() {
		shape = map[string]string{
			"NEXTGEN_SERVER_ADDRESS":         ":" + port,
			"NEXTGEN_SERVER_CONSOLE_ENABLED": "true",
			"NEXTGEN_SERVER_CONSOLE_PATH":    consolePath,
		}
	}
	if daemon {
		shape["NEXTGEN_SERVER_ADDRESS"] = daemonAddress
	}
	for key, value := range shape {
		if err := os.Setenv(key, value); err != nil {
			return nil, err
		}
	}
	// Defaults: what makes this deployment a hosted cloud rather than a
	// self-hosted standalone server. The console signs into the platform
	// project instead of whichever project was created first.
	// Cloud Logging reads a container's JSON lines by its own field names:
	// gcp writes severity and message, and the trace and span a line was
	// logged in, so a log line links to its trace. Vercel's log view reads
	// plain JSON.
	logFormat := "json"
	if offVercel() {
		logFormat = "gcp"
	}
	defaults := map[string]string{
		"NEXTGEN_PLATFORM_BOOTSTRAP_PROJECT": "true",
		"NEXTGEN_INSTRUMENTATION_LOG_FORMAT": logFormat,
		"NEXTGEN_SERVER_PUBLIC_BASE":         publicBase(env),
		// The bootstrap admin is the root account: the last-resort platform
		// admin, which configuration alone manages (ADR 098 §2).
		"NEXTGEN_PLATFORM_ROOT_USER_ID": s.adminID,
		// The OAuth authorization server (ADR 082), whose paths vercel.json
		// sends here: the platform project's issuer signs a person in for an
		// MCP client (ADR 092), and a project's issuer answers once its
		// release turns OAuth on. "false" turns it off again.
		"NEXTGEN_OAUTH_ENABLED": "true",
		// The only hosts the platform project's issuer fetches a client
		// document from: an issuer that admits any host fetches whatever URL
		// a caller names, on the cloud's own egress.
		"NEXTGEN_OAUTH_CLIENT_DOCUMENT_HOSTS": strings.Join(clientDocumentHosts, ","),
		// A remembered consent skips no step (ADR 082, amendment of
		// 2026-12-02): the step is still shown, with the person's last answer
		// ticked. The Console revokes a consent, so turning the skip on is a
		// choice about how often people are asked.
		"NEXTGEN_OAUTH_CONSENT_SKIP": "false",
	}
	if isCell() {
		// The server refuses a cell that names them: the platform has both.
		delete(defaults, "NEXTGEN_PLATFORM_BOOTSTRAP_PROJECT")
		delete(defaults, "NEXTGEN_PLATFORM_ROOT_USER_ID")
	}
	for key, value := range defaults {
		if err := setDefault(key, value); err != nil {
			return nil, err
		}
	}
	// Added to, not defaulted: a deployment names its custom domains there, and
	// the URLs Vercel serves it at must stay console origins beside them.
	if err := os.Setenv("NEXTGEN_SERVER_CONSOLE_ORIGINS", consoleOrigins(env, os.Getenv("NEXTGEN_SERVER_CONSOLE_ORIGINS"))); err != nil {
		return nil, err
	}
	return &rendered{serving: s, env: env, dataDir: dataDir, configPath: configPath, port: port}, nil
}

// adminArgs writes the bootstrap admin document where a seeding reads it and
// returns the arguments that name it: none without a document. Only what
// seeds calls it, so a function that does not seed gets no copy on its disk.
func (r *rendered) adminArgs() ([]string, error) {
	if r.admin == nil {
		return nil, nil
	}
	path := filepath.Join(r.dataDir, adminFile)
	if err := os.WriteFile(path, r.admin, 0o600); err != nil {
		return nil, err
	}
	return []string{"--user-file", path}, nil
}

// prepareServer renders the function's configuration and returns the
// arguments the server serves with.
func prepareServer(extra []string) ([]string, error) {
	return prepareServing(extra, false)
}

// prepareDaemon is prepareServer for the always-on daemon. Outside a
// deployment it refuses to start: without VERCEL_ENV the launcher would take
// itself for a local run and serve an empty SQLite database, and the daemon
// would look healthy while it runs nobody's jobs.
func prepareDaemon(extra []string) ([]string, error) {
	if !deployed(deploymentEnv()) {
		return nil, errors.New("the daemon runs in a deployment only: VERCEL_ENV must be production or preview (enable access to System Environment Variables on the Vercel project)")
	}
	return prepareServing(extra, true)
}

func prepareServing(extra []string, daemon bool) ([]string, error) {
	for _, arg := range extra {
		if arg == "--migrate" || strings.HasPrefix(arg, "--migrate=") {
			return nil, errors.New("refusing --migrate; migrations run in the build step (launcher migrate), never in the serving function")
		}
	}
	r, err := render(daemon)
	if err != nil {
		return nil, err
	}
	// Only the build steps migrate, seed and drop databases, so the server
	// does not carry the login that can.
	_ = os.Unsetenv(migratorDatabaseURLVar)
	if r.dsn != "" {
		fmt.Fprintf(os.Stderr, "launcher: serving the %s database%s, commit %s\n", describeEnv(r.env), r.database, buildCommit())
	}
	if r.previousID != "" {
		fmt.Fprintf(os.Stderr, "launcher: master key %s, re-wrapping what %s wrapped; delete MASTER_KEY_PREVIOUS_PEM_B64 and MASTER_KEY_PREVIOUS_ID only after the runbook's re-wrap check (docs/runbooks/cloud.md, \"Rotating the master key\")\n", r.keyID, r.previousID)
	}

	args := []string{"server", "--config", r.configPath}
	// A deployment's build migrated and seeded its database (runMigrate,
	// runSeed), so its function does neither by starting. A local run has no
	// build step: the server seeds when it starts, and migrates first when it
	// serves its own database (SQLite unless a NEXTGEN_DATABASE_* variable
	// names another).
	if deployed(r.env) {
		args = append(args, "--seed=false")
		if offVercel() {
			// Something migrated before this container serves: the start
			// script on a preview, the release job on staging and
			// production. A server on a database without its migrations
			// fails its start, and Cloud Run keeps the previous revision
			// serving. A Vercel function skips the check: its build
			// migrated, and a cold start pays for every round trip.
			args = append(args, "--require-schema")
		} else {
			if err := vercelDefaults(daemon); err != nil {
				return nil, err
			}
		}
	} else {
		if r.dsn == "" {
			args = append(args, "--migrate")
		}
		admin, err := r.adminArgs()
		if err != nil {
			return nil, err
		}
		args = append(args, admin...)
	}

	// An OTLP endpoint on the environment makes that backend the telemetry
	// sink, for spans, metrics and logs. The OTLP SDK reads it and
	// OTEL_EXPORTER_OTLP_HEADERS, the backend's credentials, itself, so the
	// exporters' own endpoint stays unset; an environment without it exports
	// nothing rather than retry localhost:4318.
	//
	// Vercel sends SIGTERM 30 seconds before it stops an idle container, and
	// the server then flushes its exporters. The cadence is short for the
	// container that ends without one, a crash or an out-of-memory kill.
	// Metric temporality is OpenTelemetry's default (cumulative) unless the
	// environment names the one its backend wants
	// (OTEL_EXPORTER_OTLP_METRICS_TEMPORALITY_PREFERENCE).
	// A signal exports when the generic endpoint or its own is set; one with
	// neither stays off, and an exporter type set explicitly wins. Spans with
	// neither go to the trace collector Vercel runs in the instance.
	generic := os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT") != ""
	exporting := false
	collecting, err := useVercelCollector(r.env, daemon)
	if err != nil {
		return nil, err
	}
	for _, signal := range []struct{ name, otel, batch string }{
		{"TRACE", "TRACES", "1s"},
		{"METRIC", "METRICS", "10s"},
		{"LOG", "LOGS", "1s"},
	} {
		own := os.Getenv("OTEL_EXPORTER_OTLP_"+signal.otel+"_ENDPOINT") != "" ||
			signal.name == "TRACE" && collecting
		if !generic && !own {
			continue
		}
		// On Vercel the project's log drain already carries what the
		// server writes to stderr, which is every log record, as JSON,
		// together with the lines only Vercel sees (its request reports,
		// the launcher's own errors) and without the loss of an export an
		// instance pauses in. Exporting the records over OTLP as well would
		// send each one twice, so there only a logs endpoint of its own
		// turns the log exporter on.
		if signal.name == "LOG" && deployed(r.env) && !own {
			continue
		}
		exporting = true
		prefix := "NEXTGEN_INSTRUMENTATION_" + signal.name + "_EXPORTER_"
		if err := setDefault(prefix+"TYPE", "http"); err != nil {
			return nil, err
		}
		if err := setDefault(prefix+"BATCH_DURATION", signal.batch); err != nil {
			return nil, err
		}
	}
	if exporting {
		for key, value := range map[string]string{
			"NEXTGEN_INSTRUMENTATION_SERVICE_NAME": "zitadel.server",
		} {
			if err := setDefault(key, value); err != nil {
				return nil, err
			}
		}
		// A release spans many deployments, so the version telemetry carries
		// is the commit each was built from: the backend tells deployments
		// apart by it and compares one with the one before. The resource
		// names the full commit besides.
		if commit := buildCommit(); build.Stamped(commit) {
			if err := setDefault("NEXTGEN_INSTRUMENTATION_SERVICE_VERSION", shortCommit(commit)); err != nil {
				return nil, err
			}
		}
		// The request and statement duration histograms are dropped while
		// spans export: their tags are the route and the statement method,
		// about 16 billed series each per tag set on a backend that bills per
		// series, and the backend derives the same latency from the request
		// and statement spans. Without spans there is nothing to replace
		// them. The variable set, even empty, wins: empty keeps both.
		if _, set := os.LookupEnv("NEXTGEN_INSTRUMENTATION_METRIC_DROP"); !set && exportsSpans() {
			if err := os.Setenv("NEXTGEN_INSTRUMENTATION_METRIC_DROP", strings.Join(droppedWithSpans, ",")); err != nil {
				return nil, err
			}
		}
		// Preview and production share the service name; the environment
		// (deployment.environment.name) tells them apart.
		if deployed(r.env) {
			// Every request reaches the server through Vercel's edge, which
			// hands the function the traceparent of the trace a Trace Drain
			// forwards. Continuing it nests the server's spans under
			// Vercel's (ADR 080). The edge itself continues a client's
			// traceparent, so a client can choose the trace ID, as it can
			// for Vercel's own spans; the sampled flag it could force costs
			// nothing extra while the server samples every request
			// (instrumentation.trace.fraction 1).
			if err := setDefault("NEXTGEN_INSTRUMENTATION_TRACE_TRUST_REMOTE_SPANS", "true"); err != nil {
				return nil, err
			}
			attrs := os.Getenv("OTEL_RESOURCE_ATTRIBUTES")
			if !strings.Contains(attrs, "deployment.environment") {
				attrs = strings.Trim(attrs+",deployment.environment.name="+r.env+",deployment.environment="+r.env, ",")
			}
			// Each region runs its own instances, so a slow or failing
			// region shows on its own: VERCEL_REGION is the function's
			// region (iad1, fra1, ...) on every signal, metrics included.
			if region := os.Getenv("VERCEL_REGION"); region != "" && !strings.Contains(attrs, "cloud.region") {
				attrs = strings.Trim(attrs+",cloud.region="+region, ",")
			}
			// The daemon shares the service name; this tells its signals from
			// the functions'.
			if daemon {
				attrs = strings.Trim(attrs+",zitadel.process=daemon", ",")
			}
			if err := os.Setenv("OTEL_RESOURCE_ATTRIBUTES", attrs); err != nil {
				return nil, err
			}
		}
	}
	// An error line carries the stack where its error was raised, so the
	// backend groups errors by code location and links each frame to the
	// commit on GitHub. On Vercel the log drain carries the lines whatever the
	// server exports, so this holds without an exporter too. Only Error lines
	// print it, a 5xx or a panic; the capture is one debug.Stack() per
	// constructed error (ADR 030).
	if deployed(r.env) {
		if err := setDefault("NEXTGEN_INSTRUMENTATION_LOG_ERRORS_STACK_TRACE", "true"); err != nil {
			return nil, err
		}
	}
	return append(args, extra...), nil
}

// collectorAddress is where Vercel's trace collector listens in a container
// that serves requests. Vercel documents a collector for its daemons only; the
// containers' was found by trying (ADR 100, amendment of 2026-12-23).
const collectorAddress = "localhost:4318"

// collectorSocketVar names the Unix socket of a daemon's trace collector
// (https://vercel.com/docs/daemons/tracing).
const collectorSocketVar = "VERCEL_OTEL_SOCKET_PATH"

// useVercelCollector points the server's span exporter at the collector Vercel
// runs in every instance, unless the environment names an endpoint for spans.
// Vercel then shows the server's spans in the same trace as its own, and its
// Trace Drain forwards both. It reports whether spans go there.
func useVercelCollector(env string, daemon bool) (bool, error) {
	if !deployed(env) || offVercel() {
		return false, nil
	}
	for _, key := range []string{
		"OTEL_EXPORTER_OTLP_ENDPOINT",
		"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT",
		"NEXTGEN_INSTRUMENTATION_TRACE_EXPORTER_ENDPOINT",
	} {
		if os.Getenv(key) != "" {
			return false, nil
		}
	}
	address := collectorAddress
	if daemon {
		socket := os.Getenv(collectorSocketVar)
		if socket == "" {
			return false, nil
		}
		address = "unix://" + socket
	}
	if err := os.Setenv("NEXTGEN_INSTRUMENTATION_TRACE_EXPORTER_ENDPOINT", address); err != nil {
		return false, err
	}
	return true, os.Setenv("NEXTGEN_INSTRUMENTATION_TRACE_EXPORTER_INSECURE", "true")
}

// buildCommit is the commit the launcher was built from; a variable, so tests
// can stamp one.
var buildCommit = build.Commit

// shortCommit abbreviates a commit to the 12 characters the other builds of
// the server put in their versions.
func shortCommit(commit string) string {
	if len(commit) > 12 {
		return commit[:12]
	}
	return commit
}

// droppedWithSpans are the instruments a deployment that exports spans does
// not record: the spans carry the same latency.
var droppedWithSpans = []string{metrics.DBOperationDuration, otelogen.ServerDuration}

// exportsSpans reports whether the server will export spans, as the exporter
// type the environment ends up with says.
func exportsSpans() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("NEXTGEN_INSTRUMENTATION_TRACE_EXPORTER_TYPE"))) {
	case "", "none", "unspecified":
		return false
	}
	return true
}

// consoleOrigins is configured, comma separated, followed by every host
// Vercel serves this deployment at: a browser can open the console on the
// deployment's own URL as well as on its branch alias and, in production, the
// production domain, and a preview is reviewed on both. An origin already
// listed is not added again, so a second call changes nothing.
func consoleOrigins(env, configured string) string {
	var origins []string
	for origin := range strings.SplitSeq(configured, ",") {
		if origin = strings.TrimSpace(origin); origin != "" {
			origins = append(origins, origin)
		}
	}
	keys := []string{"VERCEL_URL", "VERCEL_BRANCH_URL"}
	if env == "production" {
		keys = append(keys, "VERCEL_PROJECT_PRODUCTION_URL")
	}
	for _, key := range keys {
		if host := os.Getenv(key); host != "" && !slices.Contains(origins, "https://"+host) {
			origins = append(origins, "https://"+host)
		}
	}
	return strings.Join(origins, ",")
}

// withParams adds each parameter the URL does not set yet. The server also
// accepts the key=value form, but nothing here produces it, so anything but a
// postgres:// URL is refused rather than guessed at.
func withParams(dsn string, params []struct{ key, value string }) (string, error) {
	u, err := parsePostgresURL(dsn)
	if err != nil {
		return "", err
	}
	query := u.Query()
	for _, param := range params {
		if !query.Has(param.key) {
			query.Set(param.key, param.value)
		}
	}
	u.RawQuery = query.Encode()
	return u.String(), nil
}

// publicBase is the origin a browser reaches the deployment at: the
// production domain in production, the branch's stable URL in a preview,
// else the deployment's own URL. It only feeds user-facing links; CSRF and
// WebAuthn derive the origin from the request.
func publicBase(env string) string {
	var host string
	switch env {
	case "production":
		host = os.Getenv("VERCEL_PROJECT_PRODUCTION_URL")
	case "preview":
		host = os.Getenv("VERCEL_BRANCH_URL")
	}
	if host == "" {
		host = os.Getenv("VERCEL_URL")
	}
	if host == "" {
		return ""
	}
	return "https://" + host
}

func describeEnv(env string) string {
	if env == "" {
		return "local"
	}
	return env
}

// describeDatabase names the host and database of a URL, never its
// credentials, so the build and runtime logs show which database a
// deployment uses.
func describeDatabase(dsn string) string {
	u, err := url.Parse(dsn)
	if err != nil || u.Host == "" {
		return ""
	}
	return " at " + u.Host + u.Path
}

// setDefault sets a variable only when the environment leaves it unset or
// empty, so an explicit value keeps winning.
func setDefault(key, value string) error {
	if value == "" || os.Getenv(key) != "" {
		return nil
	}
	return os.Setenv(key, value)
}

// decodeMasterKey validates a master key with the server's parser: an
// AES-256 key as a JSON Web Key (the default since keys went post-quantum,
// see docs/operations/encryption-keys.md), or a legacy RSA private key as
// PEM. Pasted PEM is normalized: no carriage returns, blank lines or stray
// indentation. name is the variable the key came from, for the error.
func decodeMasterKey(name, b64 string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
	if err != nil {
		return "", fmt.Errorf("%s is not base64: %w", name, err)
	}
	var normalized string
	if trimmed := strings.TrimSpace(string(raw)); strings.HasPrefix(trimmed, "{") {
		normalized = trimmed
	} else {
		var lines []string
		for line := range strings.SplitSeq(strings.ReplaceAll(string(raw), "\r", ""), "\n") {
			if line = strings.TrimSpace(line); line != "" {
				lines = append(lines, line)
			}
		}
		normalized = strings.Join(lines, "\n") + "\n"
	}
	if _, err := crypto.ParseMasterKey(normalized); err != nil {
		return "", fmt.Errorf("%s is neither an AES-256 JSON Web Key nor an RSA private key: %w", name, err)
	}
	return normalized, nil
}

// renderConfig writes what cannot come from the environment or should not
// stay in it: the master keys as YAML block scalars under their ids, and the
// cron job's secret. The current key encrypts; a previous key, during a
// rotation, only decrypts until the server has re-wrapped everything it
// wrapped. With the secret, the server leaves the purge to the cron job.
func renderConfig(s *serving) ([]byte, error) {
	key := func(pem string, encrypts bool) map[string]any {
		return map[string]any{"private_key": pem, "use_for_encryption": encrypts}
	}
	keys := map[string]any{s.keyID: key(s.pem, true)}
	if s.previousID != "" {
		keys[s.previousID] = key(s.previousPEM, false)
	}
	config := map[string]any{
		"server": map[string]any{"generate_master_key": false, "master_keys": keys},
	}
	if s.cronSecret != "" {
		config["events"] = map[string]any{"retention": map[string]any{"trigger_secret": s.cronSecret}}
		config["jobs"] = map[string]any{"trigger_secret": s.cronSecret}
	}
	return yaml.Marshal(config)
}
