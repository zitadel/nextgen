package postgres

import (
	"context"
	"encoding/binary"
	"sort"
	"strings"
	"sync/atomic"

	"github.com/jackc/pgx/v5"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

// withTraceComment appends a SQLCommenter traceparent, and tracestate when
// the active span carries one. CockroachDB stores them as
// querytag-traceparent and querytag-tracestate once
// sql.sqlcommenter.enabled is on. Cloud SQL Query Insights records the same
// comment. The comment names the statement span that is current here, the
// parent of the pgx.query client span. Neither database parents its own
// spans on that text.
//
// The comment is different for every span. A query with arguments, or with
// only a result-format option, uses [pgx.QueryExecModeCacheDescribe]. pgx
// describes that SQL, then runs it with ExecParams: Parse, Bind, and
// Execute in one flush, with the parameter and result OIDs from the
// description. Those OIDs are what make a []byte argument follow the
// column type. Without them pgx encodes []byte as bytea, and a jsonb column
// rejects the hex text. Exec mode has no OIDs, which is why project creation
// and the sign-in flow failed on the traced preview. The execution flush
// does not use the unnamed statement the describe prepared, so a transaction
// pooler may switch backends between the two exchanges. The description is
// cached under the full SQL, and the comment makes every span a miss, so the
// statement cache is never used. A query with no arguments uses
// [pgx.QueryExecModeSimpleProtocol]: only Exec would have switched to that
// on its own, and Query and QueryRow would cache the comment. A caller that
// already set a mode keeps it. When the description cache is disabled, pgx
// rejects cache-describe before it touches the server; the traced executor
// retries that call without the comment. A query that already carries a
// comment is left as it is: the SQLCommenter spec says not to mutate one,
// and these databases read only the last comment.
func withTraceComment(ctx context.Context, sql string, args []any) (string, []any) {
	if hasSQLComment(sql) {
		return sql, args
	}
	comment := traceComment(ctx)
	if comment == "" {
		return sql, args
	}
	sql = appendSQLComment(sql, comment)
	if mode, ok := traceCommentExecMode(args); ok {
		args = append([]any{mode}, args...)
	}
	return sql, args
}

// sqlCommentBound is the trace-id bound below which a recording trace gets
// the comment, in the scale of [sqlCommentSampled]. It starts at "every
// trace", so the package keeps its behaviour until a server picks a share.
var sqlCommentBound atomic.Uint64

func init() { sqlCommentBound.Store(1 << 63) }

// SetSQLCommentFraction sets the share of recorded traces whose statements
// carry the SQLCommenter comment. The comment costs every statement with
// arguments a second round trip (see [withTraceComment]), so a server
// usually comments a small share, or none, while it keeps tracing all
// requests. The choice is made on the trace id, like the OpenTelemetry
// ratio sampler, so a trace is commented on every statement or on none.
func SetSQLCommentFraction(fraction float64) {
	switch {
	case fraction >= 1:
		sqlCommentBound.Store(1 << 63)
	case fraction <= 0:
		sqlCommentBound.Store(0)
	default:
		sqlCommentBound.Store(uint64(fraction * (1 << 63)))
	}
}

func sqlCommentSampled(id trace.TraceID) bool {
	return binary.BigEndian.Uint64(id[8:16])>>1 < sqlCommentBound.Load()
}

// traceComment is the SQLCommenter block for the span in ctx, or empty when
// that span is not recording. A valid context that was not sampled still
// injects a traceparent, and StartStatement does not open a statement span
// for it, so commenting would name the request and take a
// parameterized query off the statement cache for a trace that was dropped.
// Keys are sorted, and both keys and values are percent-encoded, so a
// tracestate that contains '=' or ',' stays one pair. CockroachDB splits
// the comment on those characters before it decodes, and one broken pair
// drops the whole comment.
func traceComment(ctx context.Context) string {
	span := trace.SpanFromContext(ctx)
	if !span.IsRecording() || !sqlCommentSampled(span.SpanContext().TraceID()) {
		return ""
	}
	carrier := propagation.MapCarrier{}
	propagation.TraceContext{}.Inject(ctx, carrier)
	traceparent := carrier.Get("traceparent")
	if traceparent == "" {
		return ""
	}
	tags := [][2]string{{"traceparent", traceparent}}
	if tracestate := carrier.Get("tracestate"); tracestate != "" {
		tags = append(tags, [2]string{"tracestate", tracestate})
	}
	sort.Slice(tags, func(i, j int) bool { return tags[i][0] < tags[j][0] })

	var b strings.Builder
	b.WriteString("/*")
	for i, tag := range tags {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(sqlCommentEscape(tag[0]))
		b.WriteString("='")
		b.WriteString(sqlCommentEscape(tag[1]))
		b.WriteByte('\'')
	}
	b.WriteString("*/")
	return b.String()
}

// traceCommentExecMode is the mode for a tagged query, or false when the
// caller already chose one. No arguments use the simple protocol. Query and
// QueryRow do not switch to it themselves, so the mode has to be passed.
// Anything else uses cache-describe, including a result-format option with
// no query argument: the simple protocol would ignore that option, and
// cache-describe applies it. The parameter OIDs from the description keep
// []byte arguments on the column type instead of bytea.
func traceCommentExecMode(args []any) (pgx.QueryExecMode, bool) {
	for _, arg := range args {
		if _, ok := arg.(pgx.QueryExecMode); ok {
			return 0, false
		}
	}
	if len(args) > 0 {
		return pgx.QueryExecModeCacheDescribe, true
	}
	return pgx.QueryExecModeSimpleProtocol, true
}

// appendSQLComment affixes comment to the final statement. A trailing
// semicolon stays after the comment, which is where CockroachDB attaches
// the comment to that statement.
func appendSQLComment(sql, comment string) string {
	end := len(sql)
	for end > 0 {
		switch sql[end-1] {
		case ' ', '\t', '\n', '\r':
			end--
			continue
		}
		break
	}
	if end > 0 && sql[end-1] == ';' {
		return sql[:end-1] + " " + comment + ";" + sql[end:]
	}
	return sql[:end] + " " + comment + sql[end:]
}

// sqlCommentEscape percent-encodes every byte that is not unreserved
// (RFC 3986). url.PathEscape leaves '=' alone, and CockroachDB splits a
// pair on '=' before it decodes, so a tracestate value has to encode it.
func sqlCommentEscape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if sqlCommentUnreserved(c) {
			b.WriteByte(c)
			continue
		}
		const hex = "0123456789ABCDEF"
		b.WriteByte('%')
		b.WriteByte(hex[c>>4])
		b.WriteByte(hex[c&0x0F])
	}
	return b.String()
}

func sqlCommentUnreserved(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.' || c == '~'
}

// hasSQLComment reports whether sql already contains a -- or /* comment
// outside a quoted string. A quote inside a string is not a comment.
func hasSQLComment(sql string) bool {
	inSingle, inDouble := false, false
	for i := 0; i < len(sql); i++ {
		c := sql[i]
		switch {
		case inSingle:
			if c == '\'' {
				if i+1 < len(sql) && sql[i+1] == '\'' {
					i++
					continue
				}
				inSingle = false
			}
		case inDouble:
			if c == '"' {
				if i+1 < len(sql) && sql[i+1] == '"' {
					i++
					continue
				}
				inDouble = false
			}
		case c == '\'':
			inSingle = true
		case c == '"':
			inDouble = true
		case c == '-' && i+1 < len(sql) && sql[i+1] == '-':
			return true
		case c == '/' && i+1 < len(sql) && sql[i+1] == '*':
			return true
		}
	}
	return false
}
