package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	semconv "go.opentelemetry.io/otel/semconv/v1.39.0"
	"go.opentelemetry.io/otel/trace"

	"github.com/zitadel/nextgen/internal/instrumentation/metrics"
)

const pkgPath = "github.com/zitadel/nextgen/internal/storage/database"

var tracer = otel.Tracer(pkgPath)

// StartStatement traces and times one statement call for the calling
// statement method, e.g. "tokenStatements.GetTokenByID". system is the
// db.system.name value. Call the returned func with the statement's error:
// it ends the span and records the duration on db.client.operation.duration
// with the method as db.query.summary. A missing row is not an error.
//
// The span carries no SQL, arguments or error message: driver messages hold
// user values. The span is started only when the parent span is recording,
// and the duration recorded only when a meter provider collects it; when
// neither is the case nothing is named or allocated.
func StartStatement(ctx context.Context, system metrics.DBSystem) (context.Context, func(err error)) {
	tracing := trace.SpanFromContext(ctx).IsRecording()
	metering := metrics.StatementEnabled(ctx)
	if !tracing && !metering {
		return ctx, func(error) {}
	}
	name := statementName()
	var span trace.Span
	if tracing {
		ctx, span = tracer.Start(ctx, name, trace.WithAttributes(semconv.DBSystemNameKey.String(string(system))))
		ctx = context.WithValue(ctx, summaryKey{}, name)
	}
	start := time.Now()
	return ctx, func(err error) {
		if span != nil {
			if err != nil && !errors.Is(err, sql.ErrNoRows) && !errors.Is(err, new(NoRowFoundError)) {
				span.SetStatus(codes.Error, "")
				span.SetAttributes(semconv.ErrorTypeKey.String(fmt.Sprintf("%T", err)))
			}
			span.End()
		}
		if metering {
			metrics.RecordStatement(ctx, system, name, time.Since(start))
		}
	}
}

type summaryKey struct{}

// StatementSummary returns the name of the statement method or transaction
// a database call runs under, as [StartStatement] and [StartTransaction] put
// it in ctx: "tokenStatements.GetTokenByID" or "tx TokenService.Create".
// It is empty when neither traced the call. The driver's tracer names its
// query spans with it, so a span of a generic "SELECT" says which statement
// it ran and a COMMIT which transaction it ended.
func StatementSummary(ctx context.Context) string {
	summary, _ := ctx.Value(summaryKey{}).(string)
	return summary
}

// attrTxAttempts counts how often a transaction ran: above one, CockroachDB
// aborted it with a serialization failure and it was re-run.
var attrTxAttempts = attribute.Key("zitadel.db.tx.attempts")

// StartTransaction traces one transaction, with every attempt of it, for
// the method that opened it, e.g. "tx TokenService.Create". Call the
// returned func with the number of attempts and the transaction's error.
// Statements inside get their own spans under it; BEGIN and COMMIT carry
// its name as their db.query.summary. Nothing is started when the parent
// span is not recording.
func StartTransaction(ctx context.Context, system metrics.DBSystem) (context.Context, func(attempts int, err error)) {
	if !trace.SpanFromContext(ctx).IsRecording() {
		return ctx, func(int, error) {}
	}
	name := "tx " + transactionName()
	ctx, span := tracer.Start(ctx, name, trace.WithAttributes(semconv.DBSystemNameKey.String(string(system))))
	ctx = context.WithValue(ctx, summaryKey{}, name)
	return ctx, func(attempts int, err error) {
		span.SetAttributes(attrTxAttempts.Int(attempts))
		if err != nil && !errors.Is(err, sql.ErrNoRows) && !errors.Is(err, new(NoRowFoundError)) {
			span.SetStatus(codes.Error, "")
			span.SetAttributes(semconv.ErrorTypeKey.String(fmt.Sprintf("%T", err)))
		}
		span.End()
	}
}

// storagePath prefixes the storage packages: a transaction is named after
// the first function of this module outside them.
const (
	modulePath  = "github.com/zitadel/nextgen/"
	storagePath = modulePath + "internal/storage/"
)

// transactionName returns the first function of this module outside the
// storage packages that opened the transaction: "T.M" for a method (see
// [statementName]), "pkg.F" for a function of no type. Frames of other
// modules, such as net/http's, are skipped.
func transactionName() string {
	var pcs [12]uintptr
	n := runtime.Callers(3, pcs[:]) // skip Callers, transactionName, StartTransaction
	frames := runtime.CallersFrames(pcs[:n])
	for {
		frame, more := frames.Next()
		inStorage := strings.HasPrefix(frame.Function, storagePath) && !isTestPackage(frame.Function)
		if strings.HasPrefix(frame.Function, modulePath) && !inStorage {
			name := methodName(frame.Function)
			if !strings.Contains(name, ".") {
				// A function of no type keeps its package: "server.runProbe".
				pkg := frame.Function[strings.LastIndexByte(frame.Function, '/')+1:]
				name = pkg[:strings.IndexByte(pkg, '.')] + "." + name
			}
			return name
		}
		if !more {
			return "transaction"
		}
	}
}

// isTestPackage reports whether function is in an external test package,
// which stands for a caller outside the storage packages in their tests.
func isTestPackage(function string) bool {
	slash := strings.LastIndexByte(function, '/')
	dot := strings.IndexByte(function[slash+1:], '.')
	return dot >= 0 && strings.HasSuffix(function[:slash+1+dot], "_test")
}

var receiverReplacer = strings.NewReplacer("(*", "", ")", "")

// statementName returns the first method that called the dialect's
// tracedExecutor, without its package path and closure suffix:
// "pkg.(*T).M.func1" becomes "T.M". Frames with no receiver are skipped, so a
// helper such as withTransaction or execAffected names its calling method.
func statementName() string {
	var pcs [8]uintptr
	n := runtime.Callers(3, pcs[:]) // skip Callers, statementName, StartStatement
	frames := runtime.CallersFrames(pcs[:n])
	for {
		frame, more := frames.Next()
		if !strings.HasPrefix(frame.Function, pkgPath+".") {
			name := methodName(frame.Function)
			if strings.Contains(name, ".") && !strings.HasPrefix(name, "tracedExecutor.") {
				return name
			}
		}
		if !more {
			return "statement"
		}
	}
}

// methodName strips a function's package path and closure suffix:
// "pkg.(*T).M.func1" becomes "T.M", and a plain function keeps no dot.
func methodName(function string) string {
	name := function[strings.LastIndexByte(function, '/')+1:]
	name = receiverReplacer.Replace(name[strings.IndexByte(name, '.')+1:])
	if i := strings.Index(name, ".func"); i >= 0 {
		name = name[:i]
		// A closure in an inlined method also carries the name of the
		// function it was inlined into ("Caller.T.M.func1"): keep "T.M".
		if j := strings.LastIndexByte(name, '.'); j >= 0 {
			name = name[strings.LastIndexByte(name[:j], '.')+1:]
		}
	}
	return name
}
