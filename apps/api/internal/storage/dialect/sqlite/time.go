package sqlite

import (
	"database/sql"
	"time"
)

func timeFromUnixNano(n int64) time.Time {
	return time.Unix(0, n).UTC()
}

// nullUnixNano converts an optional *time.Time to nil or Unix nanoseconds.
func nullUnixNano(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UnixNano()
}

// timePtrFromNullUnixNano is the inverse of nullUnixNano.
func timePtrFromNullUnixNano(n sql.NullInt64) *time.Time {
	if !n.Valid {
		return nil
	}
	t := timeFromUnixNano(n.Int64)
	return &t
}

func nowUnixNano() int64 {
	return time.Now().UTC().UnixNano()
}
