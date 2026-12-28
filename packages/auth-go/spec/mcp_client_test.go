package authspec_test

import (
	"errors"
	"net/http"
	"net/netip"
	"strings"
	"testing"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/client"
)

func TestAnAgentLogsInBeforeItCallsAnMCPServer(t *testing.T) {
	t.Parallel()
	local := auth.WithAllowedPrivateHosts(netip.MustParsePrefix("127.0.0.0/8"), netip.MustParsePrefix("::1/128"))
	a := newApp(t, "zitadel", local)
	address := serveMCP(t, a)
	client, err := client.NewClient(a.auth, client.WithAppClientServers(strings.TrimSuffix(address, "/mcp")))
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.Connect(t.Context(), address, "ada")
	refused, ok := errors.AsType[*auth.ZitadelAuthError](err)
	if !ok || refused.LoginURL == nil {
		t.Fatal(err)
	}
	stop := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	atServer, err := stop.Get(refused.LoginURL.String())
	if err != nil {
		t.Fatal(err)
	}
	_ = atServer.Body.Close()
	callback, err := http.NewRequestWithContext(t.Context(), http.MethodGet, atServer.Header.Get("Location"), nil)
	if err != nil {
		t.Fatal(err)
	}
	connected, err := client.Finish(callback, "ada")
	if err != nil {
		t.Fatal(err)
	}
	if err := call(t, connected, address); err != nil {
		t.Fatal(err)
	}
}

func TestAnAgentDoesNotCallALoginServerOnAPrivateAddress(t *testing.T) {
	t.Parallel()
	a := newApp(t, "zitadel")
	address := serveMCP(t, a)
	client, err := client.NewClient(a.auth, client.WithAppClientServers(strings.TrimSuffix(address, "/mcp")))
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.Connect(t.Context(), address, "ada")
	if refused, ok := errors.AsType[*auth.ZitadelAuthError](err); err == nil || (ok && refused.LoginURL != nil) {
		t.Fatal(err)
	}
}
