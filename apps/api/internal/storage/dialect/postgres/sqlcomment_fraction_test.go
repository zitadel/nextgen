package postgres

import (
	"encoding/binary"
	"testing"

	"go.opentelemetry.io/otel/trace"
)

func TestSQLCommentFraction(t *testing.T) {
	t.Cleanup(func() { SetSQLCommentFraction(1) })

	low, high := trace.TraceID{}, trace.TraceID{}
	binary.BigEndian.PutUint64(low[8:16], 1<<20)
	binary.BigEndian.PutUint64(high[8:16], ^uint64(0))

	SetSQLCommentFraction(0)
	if sqlCommentSampled(low) || sqlCommentSampled(high) {
		t.Fatal("fraction 0 commented a trace")
	}
	SetSQLCommentFraction(0.5)
	if !sqlCommentSampled(low) || sqlCommentSampled(high) {
		t.Fatal("fraction 0.5 must comment the low trace id only")
	}
	SetSQLCommentFraction(1)
	if !sqlCommentSampled(low) || !sqlCommentSampled(high) {
		t.Fatal("fraction 1 must comment every trace")
	}
}
