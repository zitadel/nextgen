// Package zsentry turns the server's Error log lines into Sentry issues and
// sends its metric points to Sentry Metrics.
//
// Spans and log records leave the server over OTLP to whatever backend the
// environment names; that path stays vendor-neutral. Sentry builds issues
// (grouped errors with a stack, a first and last seen, an owner) only from
// events its own SDK sends, so this package adds one more sink beside the
// OTLP and stderr handlers: every record at Error level, which is a server
// fault or a panic (ADR 030), becomes one Sentry event. Sentry takes no OTLP
// metrics either, so the package also reads the meter provider and sends
// its points through the SDK (metrics.go). Nothing else is sent: no spans,
// no logs, no request bodies, no user.
//
// The event carries what the log line carries, no more: the error's code and
// message down its cause chain, the stack where it was raised, the line's
// attributes after the same masking the log handlers apply, and the trace and
// span the line was written in, so Sentry links the issue to the trace the
// OTLP exporter sent. The server's logs are PII-free by design, so its events
// are too. Without a DSN the package does nothing.
package zsentry

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/getsentry/sentry-go"
	"github.com/zitadel/sloggcp"
	"go.opentelemetry.io/otel/trace"
)

// Config names the Sentry project errors go to.
type Config struct {
	// DSN is the project's client key URL; empty turns error reporting off.
	DSN string `mapstructure:"dsn"`
	// Environment tells deployments apart in Sentry (`production`,
	// `preview`); empty is Sentry's default.
	Environment string `mapstructure:"environment"`
	// MetricInterval is how often the server's metric points go to Sentry;
	// zero sends none.
	MetricInterval time.Duration `mapstructure:"metric_interval"`
}

// AttributeReplacer rewrites or masks one attribute, as the log handlers'
// ReplaceAttr does; nil changes nothing.
type AttributeReplacer func(groups []string, attr slog.Attr) slog.Attr

// transport replaces the SDK's HTTP transport in tests; nil is the SDK's.
var transport sentry.Transport

// Reporter sends Error records to Sentry.
type Reporter struct {
	client  *sentry.Client
	replace AttributeReplacer
	// meter sends metric points through client.
	meter          sentry.Meter
	metricInterval time.Duration
}

// New returns the reporter cfg names, or nil when cfg names no DSN. Release
// is the version events carry (the commit on a deployment), serverName the
// service, so no event names the host it ran on.
func New(cfg Config, release, serverName string, replace AttributeReplacer) (*Reporter, error) {
	if strings.TrimSpace(cfg.DSN) == "" {
		return nil, nil
	}
	client, err := sentry.NewClient(sentry.ClientOptions{
		Dsn:         cfg.DSN,
		Environment: cfg.Environment,
		Release:     release,
		ServerName:  serverName,
		// No IP address, no request, no user: the SDK adds none of it to
		// the events this package builds, and this keeps it so.
		SendDefaultPII: false,
		// Spans go over OTLP; the SDK samples and sends none of its own.
		EnableTracing: false,
		// The events carry the stack the error was raised with, not the
		// handler's.
		AttachStacktrace: false,
		Transport:        transport,
		Integrations: func(integrations []sentry.Integration) []sentry.Integration {
			// ContextifyFrames reads source files next to the stack's
			// paths, which a deployment does not ship.
			return slices.DeleteFunc(integrations, func(i sentry.Integration) bool {
				return i.Name() == "ContextifyFrames"
			})
		},
	})
	if err != nil {
		return nil, fmt.Errorf("sentry client: %w", err)
	}
	hub := sentry.NewHub(client, sentry.NewScope())
	return &Reporter{
		client:         client,
		replace:        replace,
		meter:          sentry.NewMeter(sentry.SetHubOnContext(context.Background(), hub)),
		metricInterval: cfg.MetricInterval,
	}, nil
}

// Flush sends what the reporter still holds, until ctx is done. A nil
// reporter has nothing to send.
func (r *Reporter) Flush(ctx context.Context) error {
	if r == nil {
		return nil
	}
	if !r.client.FlushWithContext(ctx) {
		return errors.New("sentry: events still queued when the flush ended")
	}
	return nil
}

// Shutdown sends what the reporter still holds and stops it.
func (r *Reporter) Shutdown(ctx context.Context) error {
	if r == nil {
		return nil
	}
	err := r.Flush(ctx)
	r.client.Close()
	return err
}

// Handler is the slog sink that reports Error records. It writes nothing
// itself: put it beside the handlers that do.
func (r *Reporter) Handler() slog.Handler {
	return &handler{reporter: r}
}

type handler struct {
	reporter *Reporter
	// attrs are the logger's own attributes, already qualified by the
	// groups that were open when they were added.
	attrs  []slog.Attr
	groups []string
}

func (h *handler) Enabled(_ context.Context, level slog.Level) bool {
	return level >= slog.LevelError
}

func (h *handler) Handle(ctx context.Context, record slog.Record) error {
	if record.Level < slog.LevelError {
		return nil
	}
	event := h.reporter.event(ctx, record, h.attrs, h.groups)
	h.reporter.client.CaptureEvent(event, nil, nil)
	return nil
}

func (h *handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	next := *h
	next.attrs = slices.Clone(h.attrs)
	for _, attr := range attrs {
		next.attrs = append(next.attrs, qualified(h.groups, attr))
	}
	return &next
}

func (h *handler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	next := *h
	next.groups = append(slices.Clone(h.groups), name)
	return &next
}

// qualified nests attr in groups, so it keeps its place once the logger's
// attributes and the record's are flattened together.
func qualified(groups []string, attr slog.Attr) slog.Attr {
	for _, group := range slices.Backward(groups) {
		attr = slog.Attr{Key: group, Value: slog.GroupValue(attr)}
	}
	return attr
}

// event builds the Sentry event for record.
func (r *Reporter) event(ctx context.Context, record slog.Record, loggerAttrs []slog.Attr, groups []string) *sentry.Event {
	event := sentry.NewEvent()
	event.Level = sentry.LevelError
	if record.Level > slog.LevelError {
		event.Level = sentry.LevelFatal
	}
	event.Logger = "slog"
	event.Message = record.Message
	if !record.Time.IsZero() {
		event.Timestamp = record.Time
	} else {
		event.Timestamp = time.Now()
	}

	// The line's error, wherever a group put it, is the event's exception;
	// every other attribute goes along as it is.
	var reported error
	isError := func(attr slog.Attr) bool {
		if attr.Key != sloggcp.ErrorKey && attr.Key != "err" {
			return false
		}
		err, ok := attr.Value.Any().(error)
		if ok && reported == nil {
			reported = err
		}
		return ok
	}
	extra := map[string]any{}
	for _, attr := range loggerAttrs {
		r.flatten(extra, nil, attr)
	}
	record.Attrs(func(attr slog.Attr) bool {
		if !isError(attr) {
			r.flatten(extra, nil, qualified(groups, attr))
		}
		return true
	})
	if len(extra) > 0 {
		// The line's attributes, shown on the event as one context.
		event.Contexts["log"] = sentry.Context(extra)
	}
	for _, key := range []string{"request_id", "stream"} {
		if value, ok := extra[key].(string); ok {
			event.Tags[key] = value
		}
	}

	if reported != nil {
		event.Exception = exceptions(reported)
		if code := event.Exception[len(event.Exception)-1].Type; code != "" {
			event.Tags["error.code"] = code
		}
	}

	if span := trace.SpanContextFromContext(ctx); span.IsValid() {
		event.Contexts["trace"] = sentry.Context{
			"trace_id": span.TraceID().String(),
			"span_id":  span.SpanID().String(),
		}
	}
	return event
}

// flatten writes attr, masked as the log handlers mask it, into extra under
// its dotted key; a group's members each get their own key.
func (r *Reporter) flatten(extra map[string]any, groups []string, attr slog.Attr) {
	if r.replace != nil && attr.Value.Kind() != slog.KindGroup {
		attr = r.replace(groups, attr)
	}
	value := attr.Value.Resolve()
	if value.Kind() == slog.KindGroup {
		inner := groups
		if attr.Key != "" {
			inner = append(slices.Clone(groups), attr.Key)
		}
		for _, member := range value.Group() {
			r.flatten(extra, inner, member)
		}
		return
	}
	if attr.Key == "" {
		return
	}
	key := strings.Join(append(slices.Clone(groups), attr.Key), ".")
	switch value.Kind() {
	case slog.KindAny:
		if err, ok := value.Any().(error); ok {
			extra[key] = err.Error()
			return
		}
		extra[key] = fmt.Sprint(value.Any())
	default:
		extra[key] = value.String()
	}
}

// exceptions is err's cause chain as Sentry exceptions, the root cause
// first and err last, as Sentry orders them. Each is named by its code when
// it logs one (a domain error) and by its Go type otherwise. The last carries
// the stack the chain was raised with.
func exceptions(err error) []sentry.Exception {
	var chain []sentry.Exception
	var stack []byte
	for current := err; current != nil; current = errors.Unwrap(current) {
		code, message := describe(current)
		chain = append(chain, sentry.Exception{Type: code, Value: message})
		if trace, ok := current.(sloggcp.StackTraceError); ok {
			if text, ok := trace.StackTrace(); ok && len(text) > 0 {
				stack = text
			}
		}
		if len(chain) == maxChain {
			break
		}
	}
	slices.Reverse(chain)
	main := &chain[len(chain)-1]
	// A recovered panic is logged as an error whose cause says so
	// (internal/api/recover.go): Sentry shows it as unhandled.
	main.Mechanism = &sentry.Mechanism{Type: "slog", Handled: new(true)}
	if slices.ContainsFunc(chain, func(e sentry.Exception) bool { return strings.HasPrefix(e.Value, "panic: ") }) {
		main.Mechanism = &sentry.Mechanism{Type: "panic", Handled: new(false)}
	}
	if frames := withoutConstructors(Frames(stack)); len(frames) > 0 {
		main.Stacktrace = &sentry.Stacktrace{Frames: frames}
	}
	return chain
}

// constructorPackage holds the domain error constructors every server fault
// is built with.
const constructorPackage = "github.com/zitadel/nextgen/internal/domain"

// withoutConstructors drops the innermost frames that only built the error
// (newError, ErrInternal, Error.WithParent), so the issue's culprit and its
// grouping are the code that raised it, not the constructor every error
// shares.
func withoutConstructors(frames []sentry.Frame) []sentry.Frame {
	for len(frames) > 1 {
		last := frames[len(frames)-1]
		constructor := last.Module == constructorPackage &&
			(last.Function == "newError" || strings.HasPrefix(last.Function, "Err") || strings.HasPrefix(last.Function, "Error."))
		if !constructor {
			break
		}
		frames = frames[:len(frames)-1]
	}
	return frames
}

// maxChain bounds the causes an event lists.
const maxChain = 10

// describe is err's code and message: a domain error logs both, any other
// error is named by its type.
func describe(err error) (code, message string) {
	message = err.Error()
	if valuer, ok := err.(slog.LogValuer); ok {
		value := valuer.LogValue().Resolve()
		if value.Kind() == slog.KindGroup {
			for _, attr := range value.Group() {
				switch attr.Key {
				case "code":
					code = attr.Value.String()
				case "message":
					message = attr.Value.String()
				}
			}
		}
	}
	if code == "" {
		code = fmt.Sprintf("%T", err)
	}
	return code, message
}

// Frames parses a Go traceback, the shape runtime/debug.Stack prints and the
// errors' stacks are written in, into Sentry frames, outermost first as
// Sentry wants them. Frames of the runtime's panic machinery and above it
// are dropped, so a panic's stack starts where it was raised.
func Frames(traceback []byte) []sentry.Frame {
	var frames []runtime.Frame
	var function string
	scanner := bufio.NewScanner(bytes.NewReader(traceback))
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		switch {
		case line == "" || strings.HasPrefix(line, "goroutine "):
			function = ""
		case strings.HasPrefix(line, "\t"):
			if function == "" {
				continue
			}
			file, lineNo := fileLine(strings.TrimPrefix(line, "\t"))
			frames = append(frames, runtime.Frame{Function: function, File: file, Line: lineNo})
			function = ""
		default:
			function = strings.TrimPrefix(line, "created by ")
			if i := strings.LastIndex(function, "("); i > 0 {
				function = function[:i]
			}
			if i := strings.Index(function, " in goroutine "); i > 0 {
				function = function[:i]
			}
		}
	}
	// A recovered panic's stack starts in debug.Stack and the recovering
	// handler; what raised the panic sits below runtime.gopanic.
	for i, frame := range frames {
		if frame.Function == "runtime.gopanic" || frame.Function == "panic" {
			frames = frames[i+1:]
			break
		}
	}
	result := make([]sentry.Frame, 0, len(frames))
	for _, frame := range slices.Backward(frames) {
		result = append(result, sentry.NewFrame(frame))
	}
	return result
}

// fileLine splits `/path/file.go:123 +0x1f` into the path and the line.
func fileLine(location string) (string, int) {
	if i := strings.LastIndex(location, " +0x"); i > 0 {
		location = location[:i]
	}
	i := strings.LastIndex(location, ":")
	if i < 0 {
		return location, 0
	}
	line, err := strconv.Atoi(location[i+1:])
	if err != nil {
		return location, 0
	}
	return location[:i], line
}
