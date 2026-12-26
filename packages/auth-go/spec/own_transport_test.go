package authspec_test

import (
	"errors"
	"net/http"
	"sync/atomic"
	"testing"

	"go.zitadel.com/auth"
)

type counting struct {
	calls *atomic.Int32
}

func (c counting) RoundTrip(r *http.Request) (*http.Response, error) {
	c.calls.Add(1)
	return http.DefaultTransport.RoundTrip(r)
}

func TestEveryCallUsesTheTransportOfTheApplication(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	a := newApp(t, "zitadel", auth.WithHTTPClient(&http.Client{Transport: counting{&calls}}))
	if err := a.auth.Ready(t.Context()); err != nil || calls.Load() == 0 {
		t.Fatal(calls.Load(), err)
	}
}

func TestACallThatTheTransportCannotMakeFails(t *testing.T) {
	t.Parallel()
	f := &faults{}
	f.down.Store(true)
	a := newApp(t, "zitadel", f.option())
	if err := a.auth.Ready(t.Context()); !errors.Is(err, auth.ErrServerUnavailable) {
		t.Fatal(err)
	}
}
