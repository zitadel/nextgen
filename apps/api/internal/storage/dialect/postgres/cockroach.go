package postgres

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/region"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/authz"
)

// cockroach is set when the connected database is CockroachDB (POC). The
// dialect stays the Postgres one; the few statements that rely on
// Postgres-only features pick a CockroachDB variant when it is set. A process
// talks to one database, so a package-level flag is enough for the POC.
var cockroach atomic.Bool

// detectCockroach reads the crdb_version parameter CockroachDB reports at
// connection startup, so detection costs Postgres no round trip and keeps
// Connect lazy. On CockroachDB it turns generic plans off and looks for
// [uniqueClaimsTable] until it finds it. It then runs next.
func detectCockroach(next func(context.Context, *pgx.Conn) error) func(context.Context, *pgx.Conn) error {
	return func(ctx context.Context, conn *pgx.Conn) error {
		if conn.PgConn().ParameterStatus("crdb_version") != "" {
			cockroach.Store(true)
			// A generic plan is made without the placeholder values, so it
			// cannot compute the home region from an id and reads every
			// region, at the round trip to the farthest one. Under the
			// default (auto) a statement switches to it after five runs.
			// A transaction left open (a function frozen mid-request) keeps
			// its schema lease and stalls every schema change on its tables;
			// the timeout ends it.
			// New tables are schema-locked by default, and every later change
			// to one has to unlock it first. On the Cloud cluster that unlock
			// waited over half an hour for every SQL node to take the new table
			// version. The lock only speeds up changefeeds, which nextgen does
			// not use. This covers the baseline and goose migrations, which
			// run on this pool.
			for _, set := range []string{
				"SET plan_cache_mode = force_custom_plan",
				"SET idle_in_transaction_session_timeout = '30s'",
				"SET create_table_with_schema_locked = off",
			} {
				if _, err := conn.Exec(ctx, set); err != nil {
					return err
				}
			}
			// The gateway region names, on every query span of this
			// connection, where its latency starts from: a Vercel region
			// can be served by a gateway in another cloud region.
			var gateway string
			if err := conn.QueryRow(ctx, "SELECT gateway_region()").Scan(&gateway); err != nil {
				return err
			}
			conn.PgConn().CustomData()[gatewayRegionKey] = gateway
			if cluster := cockroachClusterName(conn.Config().Host); cluster != "" {
				conn.PgConn().CustomData()[dbClusterKey] = cluster
			}
			if !uniqueClaims.Load() {
				var exists bool
				if err := conn.QueryRow(ctx, "SELECT to_regclass($1) IS NOT NULL", uniqueClaimsTable).Scan(&exists); err != nil {
					return err
				}
				uniqueClaims.Store(exists)
			}
		}
		return next(ctx, conn)
	}
}

// uniqueClaimsTable holds every unique attribute value, hashed, with its
// user (CockroachDB POC, migration/cockroach/place_ids.py). It is GLOBAL:
// every region reads it locally, so finding a user by a unique value needs
// no search across regions, and its primary key enforces uniqueness in place
// of the regional unique index on user_attributes. A trigger keeps it.
const uniqueClaimsTable = "zitadel_nextgen.unique_attribute_claims"

// uniqueClaims is set once a connection saw [uniqueClaimsTable]. Only a
// found table is remembered: a database migrated later is checked again.
var uniqueClaims atomic.Bool

// uniqueLookupTable is where a lookup by unique attribute value reads: the
// claims table where there is one, else user_attributes. Both have the
// columns project_id, user_id, key, value_hash and unique_team_id.
func uniqueLookupTable() string {
	if uniqueClaims.Load() {
		return uniqueClaimsTable
	}
	return userAttributesTable
}

// CockroachGateway returns the CockroachDB region that p's connections are
// served by, and the region code new IDs carry. Both are empty off
// CockroachDB.
func CockroachGateway(ctx context.Context, p database.Pool) (gateway, idCode string, err error) {
	pp, ok := p.(*Pool)
	if !ok || !cockroach.Load() {
		return "", "", nil
	}
	if err := pp.pool.QueryRow(ctx, "SELECT gateway_region()").Scan(&gateway); err != nil {
		return "", "", err
	}
	return gateway, managedIDs.Region(), nil
}

// CockroachRowRegion returns the region a regional table placed the row
// with this id in (CockroachDB POC probe). Only users and sessions.
func CockroachRowRegion(ctx context.Context, p database.Pool, table, id string) (string, error) {
	pp, ok := p.(*Pool)
	if !ok || !cockroach.Load() {
		return "", errors.New("not CockroachDB")
	}
	if table != "users" && table != "sessions" {
		return "", fmt.Errorf("no region read for %s", table)
	}
	var region string
	err := pp.pool.QueryRow(ctx, "SELECT home_region::STRING FROM zitadel_nextgen."+table+" WHERE id = $1", id).Scan(&region)
	return region, err
}

// IsCockroach reports whether the connected database is CockroachDB.
func IsCockroach() bool { return cockroach.Load() }

// pick returns the CockroachDB variant of a statement when connected to it.
func pick(postgres, cockroachStmt string) string {
	if cockroach.Load() {
		return cockroachStmt
	}
	return postgres
}

// cockroachMaxAttempts bounds how often a transaction is re-run after a
// serialization failure.
const cockroachMaxAttempts = 10

// retryCockroach re-runs fn while it fails with SQLSTATE 40001. CockroachDB
// runs every transaction SERIALIZABLE and, where Postgres would make the later
// writer wait and then see the winner's row, aborts one of them and expects
// the client to retry. Callbacks are already re-runnable for Spanner aborts.
func retryCockroach(ctx context.Context, fn func() error) error {
	for attempt := 1; ; attempt++ {
		err := fn()
		if err == nil || attempt == cockroachMaxAttempts || !isSerializationFailure(err) {
			return err
		}
		backoff := time.Duration(attempt*attempt)*5*time.Millisecond + time.Duration(rand.Int64N(int64(5*time.Millisecond)))
		select {
		case <-ctx.Done():
			return errors.Join(err, ctx.Err())
		case <-time.After(backoff):
		}
	}
}

func isSerializationFailure(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "40001"
}

// followerRead says whether a read of the rows homed with ids may be served
// from the nearest replica, up to about 4 s stale, instead of from each
// row's home region (CockroachDB POC, see the design's consistency
// pattern). It may when the database is regional, the read is not part of
// a transaction (AS OF SYSTEM TIME cannot run in one), and one of ids is
// homed in another region than the one serving the request: a row homed
// here is read current at no extra cost. Callers read current again when a
// stale read finds nothing or denies, so only a revocation or a removal
// shows late.
func followerRead(client queryExecutor, ids ...string) bool {
	if !uniqueClaims.Load() || !region.Enabled() {
		return false
	}
	if _, ok := untraced(client).(*pgxpool.Pool); !ok {
		return false
	}
	here := managedIDs.Region()
	if here == "" {
		return false
	}
	var hereName string
	for _, r := range region.List() {
		if r.Code == here {
			hereName = r.Name
		}
	}
	if hereName == "" {
		return false
	}
	for _, id := range ids {
		if id == "" {
			continue
		}
		if home, ok := region.OfID(id); ok && home.Name != hereName {
			return true
		}
	}
	return false
}

// remoteHome returns the name of the region the row with id is homed in,
// when the database is regional, the read is not part of a transaction and
// that region is not the one serving the request: a read that would take
// several round trips there may be split into statements read at once.
func remoteHome(client queryExecutor, id string) (string, bool) {
	if !followerRead(client, id) {
		return "", false
	}
	home, ok := region.OfID(id)
	if !ok {
		return "", false
	}
	return home.Name, true
}

// staleConfigRead says whether a read of a project's configuration
// (deployments, their origins, releases) on ctx may take the follower path:
// the caller marked ctx with the project (database.WithFollowerRead), and
// the project is homed in another region than this one. Such a read finds
// a deploy or a revocation up to about 5 s late; a miss reads current.
func staleConfigRead(ctx context.Context, client queryExecutor) bool {
	fr := database.FollowerReadFrom(ctx)
	return fr != nil && followerRead(client, fr.IDs...)
}

// logStaleConfigMiss notes a follower read of a project's configuration
// that the caller then reads current: a miss (a row newer than the follower
// timestamp) is expected and only debug, any other error a warning.
func logStaleConfigMiss(ctx context.Context, what string, err error) {
	if errors.Is(err, pgx.ErrNoRows) {
		slog.DebugContext(ctx, "follower read missed, reading current", "what", what)
		return
	}
	slog.WarnContext(ctx, "follower read failed, reading current", "what", what, "error", err)
}

// followerReadClause makes the statement it follows the table name of a
// follower read; see [asOfFollowerRead] for one that wraps a statement.
const followerReadClause = " AS OF SYSTEM TIME follower_read_timestamp()"

// asOfFollowerRead runs a read-only statement as a follower read: the
// nearest replica answers, as of follower_read_timestamp(). The statement
// is wrapped, so it may have no FROM clause of its own or start with WITH;
// its columns and placeholders stay as they are.
func asOfFollowerRead(stmt string) string {
	return "SELECT * FROM (" + stmt + ") AS follower_read AS OF SYSTEM TIME follower_read_timestamp()"
}

// CockroachFollowerReadPlan says whether a read of the token row with this
// id takes the follower read path here, and returns EXPLAIN ANALYZE of that
// read, which names the regions that served it (CockroachDB POC probe).
func CockroachFollowerReadPlan(ctx context.Context, p database.Pool, projectID, tokenID string) (applies bool, plan []string, err error) {
	pp, ok := p.(*Pool)
	if !ok || !cockroach.Load() {
		return false, nil, errors.New("not CockroachDB")
	}
	applies = followerRead(traced(pp.pool), tokenID)
	// EXPLAIN takes no placeholders; ids are letters, digits and
	// underscores, anything else is refused.
	for _, id := range []string{projectID, tokenID} {
		if strings.Trim(id, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_") != "" {
			return applies, nil, fmt.Errorf("id %q is not plain", id)
		}
	}
	rows, err := pp.pool.Query(ctx, "EXPLAIN ANALYZE "+asOfFollowerRead(
		"SELECT token_id FROM zitadel_nextgen.tokens WHERE project_id = '"+projectID+"' AND token_id = '"+tokenID+"'"))
	if err != nil {
		return applies, nil, err
	}
	plan, err = pgx.CollectRows(rows, pgx.RowTo[string])
	return applies, plan, err
}

// CockroachPlacement returns the zone configuration the tokens partitions
// carry and where the replicas of each tokens range are, as SHOW ZONE
// CONFIGURATION and SHOW RANGES report them (CockroachDB POC probe). It
// shows whether the non-voting replicas the migration asks for exist.
func CockroachPlacement(ctx context.Context, p database.Pool) []string {
	pp, ok := p.(*Pool)
	if !ok || !cockroach.Load() {
		return []string{"not CockroachDB"}
	}
	var out []string
	run := func(label, stmt string) {
		rows, err := pp.pool.Query(ctx, stmt)
		if err != nil {
			out = append(out, label+": "+err.Error())
			return
		}
		defer rows.Close()
		names := []string{}
		for _, f := range rows.FieldDescriptions() {
			names = append(names, f.Name)
		}
		for rows.Next() {
			vals, err := rows.Values()
			if err != nil {
				out = append(out, label+": "+err.Error())
				return
			}
			parts := make([]string, len(vals))
			for i, v := range vals {
				parts[i] = fmt.Sprintf("%s=%v", names[i], v)
			}
			out = append(out, label+": "+strings.Join(parts, " "))
		}
		if err := rows.Err(); err != nil {
			out = append(out, label+": "+err.Error())
		}
	}
	for _, r := range region.List() {
		run("zone "+r.Name, `SELECT raw_config_sql FROM [SHOW ZONE CONFIGURATION FROM PARTITION "`+r.Name+`" OF INDEX zitadel_nextgen.tokens@tokens_pkey]`)
	}
	run("zone GLOBAL", `SELECT raw_config_sql FROM [SHOW ZONE CONFIGURATION FROM TABLE `+uniqueClaimsTable+`]`)
	run("ranges", `SELECT range_id, replica_localities, voting_replicas, non_voting_replicas, lease_holder FROM [SHOW RANGES FROM INDEX zitadel_nextgen.tokens@tokens_pkey WITH DETAILS] LIMIT 20`)
	return out
}

// projectHomeConjunct returns, on the regional schema, the predicate that
// keeps a read of a project's rows to the project's region. Every regional
// table computes home_region from project_id, so CockroachDB derives the
// region from a project_id equality by itself; naming it as well keeps the
// plan to one region when the filter's shape hides that equality.
// qualifier names the table's alias, "" for none. It returns nothing when
// filter does not name one project.
func projectHomeConjunct[F ~uint8](filter database.Filter[F], projectField F, qualifier string) []string {
	if !uniqueClaims.Load() || filter == nil {
		return nil
	}
	projectID, ok := equalString(filter, database.Col(projectField))
	if !ok || projectID == "" {
		return nil
	}
	home, ok := region.OfID(projectID)
	if !ok {
		return nil
	}
	if qualifier != "" {
		qualifier += "."
	}
	// Region names come from the deployment's list, which refuses quotes.
	return []string{qualifier + "home_region = '" + home.Name + "'"}
}

// equalString finds column = value among the conjuncts of filter.
func equalString[F ~uint8](filter database.Filter[F], column database.Column[F]) (string, bool) {
	switch f := filter.(type) {
	case database.AndFilter[F]:
		for _, sub := range f.Filters {
			if v, ok := equalString(sub, column); ok {
				return v, true
			}
		}
	case *database.AndFilter[F]:
		return equalString(*f, column)
	case *database.CompareFilter[F]:
		if f.Op == database.OpEqual && !f.Keyset && len(f.Terms) == 1 && f.Terms[0].Column == column {
			v, ok := f.Terms[0].Value.(string)
			return v, ok
		}
	}
	return "", false
}

// CockroachRemoteReadProbe measures, inside a transaction as the session
// exchange runs, the session read with its user agent and checks for a
// session homed in another region (CockroachDB POC probe). It compares the
// default plan, where the gateway here does each lookup with its own round
// trip to the home region, with distsql = always, which may run the lookups
// next to the data and send back only the result. For each it returns the
// median time over rounds and the EXPLAIN ANALYZE summary of the last run.
func CockroachRemoteReadProbe(ctx context.Context, p database.Pool, projectID, sessionID string, rounds int) map[string][]string {
	pp, ok := p.(*Pool)
	if !ok || !cockroach.Load() {
		return map[string][]string{"error": {"not CockroachDB"}}
	}
	query := sessionQuerySelect + sessionQueryInner + ` WHERE s.project_id = $1 AND s.id = $2` + sessionQueryJoins
	out := map[string][]string{}
	for _, mode := range []string{"auto", "always"} {
		var times []time.Duration
		var plan []string
		err := func() error {
			tx, err := pp.pool.Begin(ctx)
			if err != nil {
				return err
			}
			defer func() { _ = tx.Rollback(ctx) }()
			if _, err := tx.Exec(ctx, "SET LOCAL distsql = "+mode); err != nil {
				return err
			}
			for range rounds {
				start := time.Now()
				rows, err := tx.Query(ctx, query, projectID, sessionID)
				if err != nil {
					return err
				}
				for rows.Next() {
				}
				rows.Close()
				if err := rows.Err(); err != nil {
					return err
				}
				times = append(times, time.Since(start))
			}
			lit := func(v string) string { return "'" + strings.ReplaceAll(v, "'", "''") + "'" }
			explain := strings.NewReplacer("$1", lit(projectID), "$2", lit(sessionID)).Replace(query)
			rows, err := tx.Query(ctx, "EXPLAIN ANALYZE "+explain)
			if err != nil {
				plan = append(plan, "explain: "+err.Error())
				return nil
			}
			defer rows.Close()
			for rows.Next() {
				var line string
				if err := rows.Scan(&line); err != nil {
					return err
				}
				if t := strings.TrimSpace(line); strings.HasPrefix(t, "distribution") || strings.HasPrefix(t, "regions") ||
					strings.HasPrefix(t, "execution time") || strings.HasPrefix(t, "sql nodes") || strings.HasPrefix(t, "kv nodes") ||
					strings.HasPrefix(t, "•") || strings.HasPrefix(t, "KV time") {
					plan = append(plan, t)
				}
			}
			return rows.Err()
		}()
		if err != nil {
			out[mode] = []string{"error: " + err.Error()}
			continue
		}
		slices.Sort(times)
		if len(times) > 0 {
			out[mode] = append([]string{fmt.Sprintf("median %.1f ms over %d", float64(times[len(times)/2].Microseconds())/1000, len(times))}, plan...)
		}
	}
	return out
}

// crdbClusterRegions are the cluster's regions as they appear in a regional
// connection host, such as aws-eu-central-1 or gcp-europe-west3
// (CockroachDB POC probe).
func crdbClusterRegions() []string {
	var names []string
	for _, r := range region.List() {
		names = append(names, r.Name)
	}
	return names
}

// CockroachGatewayProbe measures what a transaction on a remote-homed
// project pays per statement through the gateway this function connects to,
// against a gateway in the project's home region (CockroachDB POC probe).
// Through a local gateway every KV lookup a statement makes crosses to the
// home region; through a home gateway only the statement itself does. The
// home gateway is reached by swapping the region in the connection host. For
// each gateway it returns the gateway's region and the median of a session
// read (with user agent and checks), a session update, and a commit.
func CockroachGatewayProbe(ctx context.Context, p database.Pool, home, projectID, sessionID string, rounds int) map[string][]string {
	pp, ok := p.(*Pool)
	if !ok || !cockroach.Load() {
		return map[string][]string{"error": {"not CockroachDB"}}
	}
	out := map[string][]string{}
	cfg := pp.pool.Config()
	host := cfg.ConnConfig.Host
	// A Standard cluster's connection host is global (latency-routed DNS);
	// try the region-specific spellings next to it and keep the first one
	// whose gateway reports the home region.
	labels := strings.Split(host, ".")
	var candidates []string
	for _, r := range crdbClusterRegions() {
		if strings.Contains(host, r) {
			candidates = append(candidates, strings.Replace(host, r, home, 1))
		}
	}
	for i := 1; i < len(labels); i++ {
		c := slices.Clone(labels)
		c = slices.Insert(c, i, home)
		candidates = append(candidates, strings.Join(c, "."))
	}
	mask := func(h string) string {
		l := strings.Split(h, ".")
		if len(l) > 0 && l[0] == labels[0] {
			l[0] = "<cluster>"
		}
		return strings.Join(l, ".")
	}
	var homeCfg *pgxpool.Config
	var tried []string
	for _, cand := range candidates {
		if _, err := net.DefaultResolver.LookupHost(ctx, cand); err != nil {
			tried = append(tried, mask(cand)+": no DNS")
			continue
		}
		c := cfg.Copy()
		c.ConnConfig.Host = cand
		c.ConnConfig.Fallbacks = nil
		if c.ConnConfig.TLSConfig != nil {
			c.ConnConfig.TLSConfig.ServerName = cand
		}
		c.MaxConns = 2
		c.MinConns = 0
		cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		conn, err := pgx.ConnectConfig(cctx, c.ConnConfig)
		if err != nil {
			cancel()
			tried = append(tried, mask(cand)+": "+err.Error())
			continue
		}
		var gw string
		err = conn.QueryRow(cctx, "SELECT gateway_region()").Scan(&gw)
		_ = conn.Close(cctx)
		cancel()
		tried = append(tried, mask(cand)+": gateway "+gw)
		if err == nil && gw == home {
			homeCfg = c
			break
		}
	}
	out["hosts tried"] = tried
	if homeCfg == nil {
		return out
	}
	homePool, err := pgxpool.NewWithConfig(ctx, homeCfg)
	if err != nil {
		return map[string][]string{"error": {"home pool: " + err.Error()}}
	}
	defer homePool.Close()

	read := sessionQuerySelect + sessionQueryInner + ` WHERE s.project_id = $1 AND s.id = $2` + sessionQueryJoins
	update := `UPDATE zitadel_nextgen.sessions SET updated_at = now() WHERE project_id = $1 AND id = $2`
	ms := func(d time.Duration) string { return fmt.Sprintf("%.1f ms", float64(d.Microseconds())/1000) }
	median := func(ds []time.Duration) string {
		slices.Sort(ds)
		if len(ds) == 0 {
			return "-"
		}
		return ms(ds[len(ds)/2])
	}
	for _, gw := range []struct {
		name string
		pool *pgxpool.Pool
	}{{"local gateway", pp.pool}, {"home gateway", homePool}} {
		var gwRegion string
		if err := gw.pool.QueryRow(ctx, "SELECT gateway_region()").Scan(&gwRegion); err != nil {
			out[gw.name] = []string{"error: " + err.Error()}
			continue
		}
		// Warm the connection and the plan cache once.
		if _, err := gw.pool.Exec(ctx, read, projectID, sessionID); err != nil {
			out[gw.name] = []string{"error: " + err.Error()}
			continue
		}
		var reads, updates, commits []time.Duration
		err := func() error {
			for range rounds {
				tx, err := gw.pool.Begin(ctx)
				if err != nil {
					return err
				}
				start := time.Now()
				rows, err := tx.Query(ctx, read, projectID, sessionID)
				if err != nil {
					_ = tx.Rollback(ctx)
					return err
				}
				for rows.Next() {
				}
				rows.Close()
				reads = append(reads, time.Since(start))
				start = time.Now()
				if _, err := tx.Exec(ctx, update, projectID, sessionID); err != nil {
					_ = tx.Rollback(ctx)
					return err
				}
				updates = append(updates, time.Since(start))
				start = time.Now()
				if err := tx.Commit(ctx); err != nil {
					return err
				}
				commits = append(commits, time.Since(start))
			}
			return nil
		}()
		if err != nil {
			out[gw.name] = []string{"error: " + err.Error()}
			continue
		}
		out[gw.name] = []string{
			"gateway region: " + gwRegion,
			"session read: " + median(reads),
			"session update: " + median(updates),
			"commit: " + median(commits),
		}
	}
	return out
}

// CockroachGlobalReadPlan returns EXPLAIN ANALYZE of the two GLOBAL table
// reads GetProjectByID makes for this project, and where the replicas of
// the projects row are (CockroachDB POC probe). It shows whether a GLOBAL
// read is served by a replica in this region or by the leaseholder.
func CockroachGlobalReadPlan(ctx context.Context, p database.Pool, projectID string) map[string][]string {
	out := map[string][]string{}
	pp, ok := p.(*Pool)
	if !ok || !cockroach.Load() {
		out["error"] = []string{"not CockroachDB"}
		return out
	}
	// EXPLAIN takes no placeholders; ids are letters, digits and
	// underscores, anything else is refused.
	if strings.Trim(projectID, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_") != "" {
		out["error"] = []string{fmt.Sprintf("id %q is not plain", projectID)}
		return out
	}
	run := func(label, stmt string) {
		rows, err := pp.pool.Query(ctx, stmt)
		if err != nil {
			out[label] = []string{err.Error()}
			return
		}
		defer rows.Close()
		for rows.Next() {
			vals, err := rows.Values()
			if err != nil {
				out[label] = append(out[label], err.Error())
				return
			}
			parts := make([]string, len(vals))
			for i, v := range vals {
				parts[i] = fmt.Sprintf("%v", v)
			}
			out[label] = append(out[label], strings.Join(parts, " "))
		}
		if err := rows.Err(); err != nil {
			out[label] = append(out[label], err.Error())
		}
	}
	run("project", "EXPLAIN ANALYZE "+projectQuery+" WHERE id = '"+projectID+"'")
	run("origins", "EXPLAIN ANALYZE "+originQuery+" WHERE project_id = '"+projectID+"'")
	run("project range", "SELECT lease_holder_locality, replica_localities, voting_replicas, non_voting_replicas FROM [SHOW RANGE FROM TABLE zitadel_nextgen.projects FOR ROW ('"+projectID+"')]")
	run("origins ranges", "SELECT range_id, lease_holder, replicas, voting_replicas, non_voting_replicas FROM [SHOW RANGES FROM TABLE zitadel_nextgen.project_origins WITH DETAILS]")
	run("gateway", "SELECT gateway_region(), crdb_internal.node_id()")
	run("zone", "SHOW ZONE CONFIGURATION FOR TABLE zitadel_nextgen.projects")
	// A slightly stale read: if a local non-voter serves this in ~1 ms,
	// only present-time GLOBAL reads skip it; if it still goes abroad, it
	// is replica routing.
	run("project stale", "EXPLAIN ANALYZE "+strings.Replace(projectQuery, "zitadel_nextgen.projects", "zitadel_nextgen.projects AS OF SYSTEM TIME follower_read_timestamp()", 1)+" WHERE id = '"+projectID+"'")
	out["project trace"] = cockroachTraceProjectRead(ctx, pp, projectID)
	return out
}

// cockroachTraceProjectRead traces one present-time projects read in a
// single session and keeps the lines that say which replicas the
// DistSender tried and why (CockroachDB POC probe).
func cockroachTraceProjectRead(ctx context.Context, pp *Pool, projectID string) []string {
	pc, err := pp.pool.Acquire(ctx)
	if err != nil {
		return []string{err.Error()}
	}
	// The session had tracing on; take it out of the pool and close it.
	conn := pc.Hijack()
	defer conn.Close(context.Background()) //nolint:errcheck
	if _, err := conn.Exec(ctx, "SET tracing = on"); err != nil {
		return []string{"tracing: " + err.Error()}
	}
	rows, err := conn.Query(ctx, projectQuery+" WHERE id = '"+projectID+"'")
	if err == nil {
		for rows.Next() {
		}
		rows.Close()
	}
	if _, err := conn.Exec(ctx, "SET tracing = off"); err != nil {
		return []string{"tracing off: " + err.Error()}
	}
	var lines []string
	tr, err := conn.Query(ctx, `SELECT age::STRING, message FROM [SHOW TRACE FOR SESSION]
WHERE message ~* '(replica|r[0-9]+:|sending|follower|leaseholder|lease holder|NotLeaseHolder|closed|routing|retry|error|node n?[0-9]+|batch)'
LIMIT 80`)
	if err != nil {
		return []string{"show trace: " + err.Error()}
	}
	defer tr.Close()
	for tr.Next() {
		var age, msg string
		if err := tr.Scan(&age, &msg); err != nil {
			return append(lines, err.Error())
		}
		if len(msg) > 400 {
			msg = msg[:400]
		}
		lines = append(lines, age+" "+msg)
	}
	return lines
}

// dbClusterEnv names the CockroachDB cluster on query spans, as the
// cluster tag of the cluster's own metrics does (crdb_cloud.*), so traces
// and cluster metrics share one key. Unset, the name is read off a
// CockroachDB Cloud host ("cloud-preview-37356.j77.cockroachlabs.cloud"
// is cluster "cloud-preview").
const dbClusterEnv = "ZITADEL_DB_CLUSTER"

// cockroachClusterName is the cluster a connection to host talks to, or "".
func cockroachClusterName(host string) string {
	if name := strings.TrimSpace(os.Getenv(dbClusterEnv)); name != "" {
		return name
	}
	if !strings.HasSuffix(host, ".cockroachlabs.cloud") {
		return ""
	}
	label, _, _ := strings.Cut(host, ".")
	// The first label is the cluster name, a dash and the tenant number.
	if i := strings.LastIndexByte(label, '-'); i > 0 && isDigits(label[i+1:]) {
		return label[:i]
	}
	return label
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// CockroachAuthzCheckProbe runs the access check of params on one
// connection (CockroachDB POC probe): EXPLAIN ANALYZE of it, which reports
// planning and execution time apart, and the time of each of rounds runs,
// first with a custom plan per run as the pool sets it, then with a generic
// plan. It shows where the check's time goes in a region where every row it
// reads is local.
func CockroachAuthzCheckProbe(ctx context.Context, p database.Pool, params domain.AuthzCheckParams, rounds int) map[string][]string {
	out := map[string][]string{}
	pp, ok := p.(*Pool)
	if !ok || !cockroach.Load() {
		out["error"] = []string{"not CockroachDB"}
		return out
	}
	conn, err := pp.pool.Acquire(ctx)
	if err != nil {
		out["error"] = []string{err.Error()}
		return out
	}
	defer conn.Release()
	defer func() { _, _ = conn.Exec(context.WithoutCancel(ctx), "SET plan_cache_mode = force_custom_plan") }()

	joined := postgresAuthzEnv()
	indexed := postgresAuthzEnv()
	indexed.Catalog = newAuthzResolverStatements(pp.pool).catalogIndex(ctx, params.CatalogID)
	probeAuthzCheckForm(ctx, conn, "joined", joined, params, rounds, out)
	if indexed.Catalog == nil {
		out["indexed_error"] = []string{"catalog " + params.CatalogID + " not readable"}
		return out
	}
	probeAuthzCheckForm(ctx, conn, "indexed", indexed, params, rounds, out)
	return out
}

// probeAuthzCheckForm runs one form of the check: EXPLAIN ANALYZE, then
// timed custom-plan and generic-plan runs, under label in out.
func probeAuthzCheckForm(ctx context.Context, conn *pgxpool.Conn, label string, env authz.Env, params domain.AuthzCheckParams, rounds int, out map[string][]string) {
	var c statementCompiler
	authz.WriteCheckAuthz(&c, env, params)
	// EXPLAIN takes no placeholders here, so the values are written in;
	// only plain values are, anything else is refused.
	var inline strings.Builder
	stmt := c.String()
	for i := 0; i < len(stmt); i++ {
		if stmt[i] != '$' {
			inline.WriteByte(stmt[i])
			continue
		}
		j := i + 1
		for j < len(stmt) && stmt[j] >= '0' && stmt[j] <= '9' {
			j++
		}
		n, err := strconv.Atoi(stmt[i+1 : j])
		if err != nil || n < 1 || n > len(c.args) {
			out[label+"_error"] = []string{"bad placeholder"}
			return
		}
		v := fmt.Sprint(c.args[n-1])
		if strings.Trim(v, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_-.:") != "" {
			out[label+"_error"] = []string{fmt.Sprintf("value %q is not plain", v)}
			return
		}
		inline.WriteString("'" + v + "'")
		i = j - 1
	}
	out[label+"_sql"] = []string{inline.String()}
	collect := func(key, q string) {
		rows, err := conn.Query(ctx, q)
		if err != nil {
			out[key] = append(out[key], err.Error())
			return
		}
		lines, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			out[key] = append(out[key], err.Error())
			return
		}
		out[key] = append(out[key], lines...)
	}
	timeRuns := func(key string) {
		for range rounds {
			start := time.Now()
			var allowed, foothold bool
			err := conn.QueryRow(ctx, stmt, c.args...).Scan(&allowed, &foothold)
			ms := float64(time.Since(start).Microseconds()) / 1000
			if err != nil {
				out[key] = append(out[key], err.Error())
				return
			}
			out[key] = append(out[key], fmt.Sprintf("%.1f ms allowed=%v foothold=%v", ms, allowed, foothold))
		}
	}
	if _, err := conn.Exec(ctx, "SET plan_cache_mode = force_custom_plan"); err != nil {
		out[label+"_custom_plan"] = []string{err.Error()}
		return
	}
	collect(label+"_explain_analyze", "EXPLAIN ANALYZE "+inline.String())
	timeRuns(label + "_custom_plan")
	if _, err := conn.Exec(ctx, "SET plan_cache_mode = force_generic_plan"); err != nil {
		out[label+"_generic_plan"] = []string{err.Error()}
		return
	}
	timeRuns(label + "_generic_plan")
}
