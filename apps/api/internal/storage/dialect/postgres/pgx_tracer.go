package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	semconv "go.opentelemetry.io/otel/semconv/v1.39.0"
	"go.opentelemetry.io/otel/trace"

	"github.com/zitadel/nextgen/internal/storage/database"
)

var tracer = otel.Tracer("github.com/zitadel/nextgen/internal/storage/dialect/postgres")

// pgxTracer adds a span for every pgx query and for a pool acquire that had
// to wait. The spans carry no SQL, arguments or error message: they can hold
// user values. Of a query they name the verb and, as db.query.summary, the
// statement method or transaction it ran for ("SELECT
// tokenStatements.GetTokenByID", "COMMIT tx TokenService.Create"). They
// carry the database host and name, and on CockroachDB the SQL gateway's
// region, which tell clusters and gateways apart in a latency query.
type pgxTracer struct {
	// namespace is db.namespace, the database the pool connects to. Datadog
	// infers the database a service calls from it, as the datastore
	// peer.db.name:<database>; the Software Catalog's datastore entry has
	// that name. Empty when the connection string names no database.
	namespace attribute.KeyValue
}

// newPGXTracer returns the tracer for a pool connected to database.
func newPGXTracer(database string) pgxTracer {
	if database == "" {
		return pgxTracer{}
	}
	return pgxTracer{namespace: semconv.DBNamespace(database)}
}

var (
	_ pgx.QueryTracer       = pgxTracer{}
	_ pgxpool.AcquireTracer = pgxTracer{}
)

// TraceQueryStart implements [pgx.QueryTracer].
func (t pgxTracer) TraceQueryStart(ctx context.Context, conn *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	if !trace.SpanFromContext(ctx).IsRecording() {
		return ctx
	}
	attrs := make([]attribute.KeyValue, 0, 8)
	system := dbSystemAttr
	if conn != nil {
		// CockroachDB reports its version at connection startup, so even
		// the statements detectCockroach runs before it reads the gateway
		// region are named as CockroachDB ones.
		if conn.PgConn().ParameterStatus("crdb_version") != "" {
			system = cockroachSystemAttr
		}
	}
	attrs = append(attrs, system)
	if t.namespace.Valid() {
		attrs = append(attrs, t.namespace)
	}
	name := "pgx.query"
	operation := operationName(data.SQL)
	if operation != "" {
		attrs = append(attrs, semconv.DBOperationName(operation))
	}
	if summary := database.StatementSummary(ctx); summary != "" {
		attrs = append(attrs, semconv.DBQuerySummary(summary))
		name = summary
		if operation != "" {
			name = operation + " " + summary
		}
	}
	if conn != nil {
		config := conn.Config()
		attrs = append(attrs, semconv.ServerAddress(config.Host))
		if gateway, _ := conn.PgConn().CustomData()[gatewayRegionKey].(string); gateway != "" {
			attrs = append(attrs, attrGatewayRegion.String(gateway))
		}
		if cluster, _ := conn.PgConn().CustomData()[dbClusterKey].(string); cluster != "" {
			attrs = append(attrs, attrDBCluster.String(cluster))
		}
	}
	ctx, _ = tracer.Start(ctx, name, trace.WithSpanKind(trace.SpanKindClient), trace.WithAttributes(attrs...))
	return ctx
}

// TraceQueryEnd implements [pgx.QueryTracer].
func (pgxTracer) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryEndData) {
	span := trace.SpanFromContext(ctx)
	// Same check as the start: when no span was started, this is the caller's.
	if !span.IsRecording() {
		return
	}
	setPGXError(span, data.Err)
	span.End()
}

// acquireSpanThreshold is how long a pool acquire takes before it gets a
// span. Taking an idle connection is a lock and a slice pop, 2 to 3 µs, and
// the span of each, five to a request, said nothing. An acquire that takes a
// millisecond did more: it waited for a connection to come back to a full
// pool, for a new one to be dialled, or for the ping pgx sends a connection
// that sat idle for over a second. A millisecond is some 300 times the idle
// case, so a busy scheduler does not reach it, and no longer than the
// shortest of those waits, a round trip to the database.
const acquireSpanThreshold = time.Millisecond

type acquireStartKey struct{}

// TraceAcquireStart implements [pgxpool.AcquireTracer]. It only notes the
// time: a started span cannot be dropped, and whether this acquire is worth
// one shows at the end.
func (pgxTracer) TraceAcquireStart(ctx context.Context, _ *pgxpool.Pool, _ pgxpool.TraceAcquireStartData) context.Context {
	if !trace.SpanFromContext(ctx).IsRecording() {
		return ctx
	}
	return context.WithValue(ctx, acquireStartKey{}, time.Now())
}

// TraceAcquireEnd implements [pgxpool.AcquireTracer].
func (pgxTracer) TraceAcquireEnd(ctx context.Context, _ *pgxpool.Pool, data pgxpool.TraceAcquireEndData) {
	if start, ok := ctx.Value(acquireStartKey{}).(time.Time); ok {
		recordAcquire(ctx, start, time.Now(), data.Err)
	}
}

// recordAcquire adds the pgx.acquire span of an acquire that ran from start
// to end, when it took [acquireSpanThreshold] or failed.
func recordAcquire(ctx context.Context, start, end time.Time, err error) {
	if err == nil && end.Sub(start) < acquireSpanThreshold {
		return
	}
	_, span := tracer.Start(ctx, "pgx.acquire",
		trace.WithSpanKind(trace.SpanKindInternal),
		trace.WithTimestamp(start),
		trace.WithAttributes(dbSystemAttr),
	)
	setPGXError(span, err)
	span.End(trace.WithTimestamp(end))
}

// attrGatewayRegion is the CockroachDB region of the SQL gateway a
// connection talks to: the region whose latency a statement starts from.
var attrGatewayRegion = attribute.Key("zitadel.db.gateway_region")

// gatewayRegionKey holds a connection's gateway region in its CustomData,
// read once when the connection is made (see [detectCockroach]).
const gatewayRegionKey = "zitadel.gateway_region"

var dbSystemAttr = semconv.DBSystemNameKey.String(string(dbSystem))

// cockroachSystemAttr is db.system.name on the query spans of a CockroachDB
// connection, the semantic conventions' value for it: Datadog names the
// span operation after it (cockroachdb.query), apart from PostgreSQL's.
var cockroachSystemAttr = semconv.DBSystemNameCockroachDB

// attrDBCluster is the CockroachDB cluster a connection talks to, the value
// of the cluster tag on the cluster's metrics (see [cockroachClusterName]).
var attrDBCluster = attribute.Key("zitadel.db.cluster")

// dbClusterKey holds a connection's cluster name in its CustomData.
const dbClusterKey = "zitadel.db_cluster"

func setPGXError(span trace.Span, err error) {
	if err != nil {
		span.SetStatus(codes.Error, "")
		span.SetAttributes(semconv.ErrorTypeKey.String(fmt.Sprintf("%T", err)))
	}
}

// operationNames are the words a PostgreSQL command starts with, each mapped
// to itself.
var operationNames = func() map[string]string {
	names := map[string]string{}
	for _, name := range []string{
		"ABORT", "ALTER", "ANALYZE", "BEGIN", "CALL", "CHECKPOINT", "CLOSE", "CLUSTER", "COMMENT", "COMMIT", "COPY",
		"CREATE", "DEALLOCATE", "DECLARE", "DELETE", "DISCARD", "DO", "DROP", "END", "EXECUTE", "EXPLAIN", "FETCH",
		"GRANT", "IMPORT", "INSERT", "LISTEN", "LOAD", "LOCK", "MERGE", "MOVE", "NOTIFY", "PREPARE", "REASSIGN",
		"REFRESH", "REINDEX", "RELEASE", "RESET", "REVOKE", "ROLLBACK", "SAVEPOINT", "SECURITY", "SELECT", "SET",
		"SHOW", "START", "TABLE", "TRUNCATE", "UNLISTEN", "UPDATE", "VACUUM", "VALUES", "WITH",
	} {
		names[name] = name
	}
	return names
}()

// operationName returns the db.operation.name of a statement: the word it
// starts with, in upper case, as in SELECT, INSERT, WITH or BEGIN. pgx sends
// its own statements in lower case ("begin", "rollback to savepoint sp_1"),
// so the case is folded. The result is one of [operationNames] or empty,
// which is what keeps every other part of a statement out of the span.
func operationName(sql string) string {
	// What may stand before the word: white space, and the parenthesis of
	// "(SELECT ...) UNION ...".
	start := 0
	for start < len(sql) && (sql[start] == ' ' || sql[start] == '\t' || sql[start] == '\n' || sql[start] == '\r' || sql[start] == '(') {
		start++
	}
	var word [len("DEALLOCATE")]byte
	n := 0
	for ; start+n < len(sql); n++ {
		c := sql[start+n]
		if c >= 'a' && c <= 'z' {
			c -= 'a' - 'A'
		}
		if c < 'A' || c > 'Z' {
			break
		}
		if n == len(word) {
			return ""
		}
		word[n] = c
	}
	return operationNames[string(word[:n])]
}
