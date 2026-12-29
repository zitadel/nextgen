package login

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/url"
	"time"

	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/grant"
	"go.zitadel.com/auth/internal/fail"
)

// ZitadelLoopbackLogin logs in a command-line tool through the browser of the
// same computer (RFC 8252).
type ZitadelLoopbackLogin struct{ login *ZitadelLogin }

// NewLoopbackLogin needs the login.
func NewLoopbackLogin(l *ZitadelLogin) *ZitadelLoopbackLogin { return &ZitadelLoopbackLogin{login: l} }

type loopback struct {
	options ZitadelLoginStartOptions
	timeout time.Duration
}

// ZitadelLoopbackOption changes one loopback login.
type ZitadelLoopbackOption func(*loopback)

// WithRequest sets the options of the login.
func WithRequest(o ZitadelLoginStartOptions) ZitadelLoopbackOption {
	return func(l *loopback) { l.options = o }
}

// WithTimeout sets how long the tool waits for the browser.
func WithTimeout(d time.Duration) ZitadelLoopbackOption {
	return func(l *loopback) { l.timeout = d }
}

// Login opens the browser with open and waits for the answer on a port of the
// loopback address.
func (l *ZitadelLoopbackLogin) Login(ctx context.Context, open func(string) error, opts ...ZitadelLoopbackOption) (grant.ZitadelTokenSet, error) {
	o := loopback{timeout: 5 * time.Minute}
	for _, opt := range opts {
		opt(&o)
	}
	var none grant.ZitadelTokenSet
	ctx, cancel := context.WithTimeout(ctx, o.timeout)
	defer cancel()
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		return none, fail.ConfigInvalid("loopback", failure.Cause(err))
	}
	redirect := "http://" + listener.Addr().String() + "/callback"
	address, attempt, err := l.login.prepare(ctx, o.options, redirect)
	if err != nil {
		_ = listener.Close()
		return none, err
	}
	answers := make(chan url.Values, 1)
	server := &http.Server{ReadHeaderTimeout: 10 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Other requests to the port do not end the login.
		if r.URL.Path != "/callback" || r.URL.Query().Get("state") != attempt.State {
			http.NotFound(w, r)
			return
		}
		select {
		case answers <- r.URL.Query():
		default:
		}
		_, _ = io.WriteString(w, "You can close this window and return to the terminal.\n")
	})}
	go func() { _ = server.Serve(listener) }()
	defer func() {
		shutdown, stop := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer stop()
		_ = server.Shutdown(shutdown)
	}()
	if err := open(address.String()); err != nil {
		return none, failure.New(failure.CodeLoginRefused, failure.Cause(err))
	}
	select {
	case params := <-answers:
		set, _, err := l.login.accept(ctx, params, attempt, redirect)
		return set, err
	case <-ctx.Done():
		return none, failure.New(failure.CodeTryAgain, failure.Cause(ctx.Err()))
	}
}
