package spanner

import (
	"context"
	"os"
	"time"

	"cloud.google.com/go/spanner"

	"github.com/zitadel/nextgen/internal/storage/database"
)

// bufferedWritesEnabled lets a deployment turn buffering off
// (NEXTGEN_SPANNER_BUFFERED_WRITES=0) to compare against one DML round trip
// per statement.
var bufferedWritesEnabled = os.Getenv("NEXTGEN_SPANNER_BUFFERED_WRITES") != "0"

// canBuffer reports whether a write on db may be queued as a mutation: ctx
// carries [database.WithBufferedWrites] and db runs inside a read-write
// transaction. Outside a transaction a mutation would be a commit of its own,
// no cheaper than the DML.
func canBuffer(ctx context.Context, db queryExecutor) bool {
	if !bufferedWritesEnabled || !database.BufferedWrites(ctx) {
		return false
	}
	_, ok := untraced(db).(tx)
	return ok
}

// bufferInsert queues one row as an insert mutation, with created_at (and,
// when withUpdatedAt, updated_at) set from this server's clock, and returns
// that time. The column defaults would give the commit's clock instead; the
// difference is the skew between this server and Spanner.
func bufferInsert(ctx context.Context, db queryExecutor, table string, cols []string, vals []any, withUpdatedAt bool) (time.Time, error) {
	now := time.Now().UTC()
	cols = append(append([]string{}, cols...), "created_at")
	vals = append(append([]any{}, vals...), now)
	if withUpdatedAt {
		cols = append(cols, "updated_at")
		vals = append(vals, now)
	}
	_, err := db.BufferWrite(ctx, []*spanner.Mutation{spanner.Insert(table, cols, vals)})
	return now, err
}
