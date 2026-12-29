package testkit_test

import (
	"errors"
	"io"
	"net/http"
	"slices"
	"testing"
	"time"

	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/guard"
	"go.zitadel.com/auth/jose"
	"go.zitadel.com/auth/session"
	"go.zitadel.com/auth/testkit"
)

func TestFixedClockMovesOnlyOnAdvance(t *testing.T) {
	t.Parallel()
	c := testkit.NewFixedClock(time.Unix(10, 0))
	first := c.Now()
	c.Advance(time.Minute)
	if first.Unix() != 10 || c.Now().Unix() != 70 {
		t.Fatal(first, c.Now())
	}
}

func TestFixedRandomRepeats(t *testing.T) {
	t.Parallel()
	got := make([]byte, 5)
	if _, err := io.ReadFull(testkit.NewFixedRandom([]byte("ab")), got); err != nil || string(got) != "ababa" {
		t.Fatal(string(got), err)
	}
}

func TestScriptedTransportFailsAsAsked(t *testing.T) {
	t.Parallel()
	transport := testkit.NewScriptedTransport(t)
	transport.FailNext(1)
	res, err := transport.Client().Get("https://id.example.com/")
	if err == nil && res.StatusCode < http.StatusInternalServerError {
		t.Fatal(res.StatusCode)
	}
	if errors.Is(err, io.EOF) {
		t.Fatal(err)
	}
}

func TestFakeUserIsInTheContextOfItsRequest(t *testing.T) {
	t.Parallel()
	user := testkit.NewFakeUser("ada", testkit.WithTeam("acme"), testkit.WithMFA())
	s, ok := session.From(user.Request(http.MethodGet, "/").Context())
	if !ok || s.UserID != "ada" || s.Team != "acme" || s.ACR != "mfa" {
		t.Fatal(ok, s.UserID, s.Team, s.ACR)
	}
}

func TestAServiceIsAPrincipalWithoutASession(t *testing.T) {
	t.Parallel()
	service := testkit.NewFakeUser("robot", testkit.AsService(), testkit.WithRole("admin"), testkit.WithScope("orders:read"))
	ctx := service.Request(http.MethodGet, "/").Context()
	if _, ok := session.From(ctx); ok {
		t.Fatal("a service has a session")
	}
	p, ok := guard.PrincipalFrom(ctx)
	if !ok || p.Kind() != dialect.ServiceKind() || p.ID() != "robot" || !p.HasScope("orders:read") || !p.HasRole("admin", "team-1") {
		t.Fatal(ok, p.Kind(), p.ID())
	}
}

func TestClockAndRandom(t *testing.T) {
	t.Parallel()
	c := testkit.NewFixedClock(time.Unix(10, 0))
	c.Advance(time.Second)
	if c.Now().Unix() != 11 {
		t.Fatal(c.Now())
	}
	got := make([]byte, 3)
	if _, err := io.ReadFull(testkit.NewFixedRandom([]byte("ab")), got); err != nil || string(got) != "aba" {
		t.Fatal(string(got), err)
	}
}

func TestFakeUserRequest(t *testing.T) {
	t.Parallel()
	r := testkit.NewFakeUser("ada", testkit.WithMFA()).Request(http.MethodGet, "/x")
	s, ok := session.From(r.Context())
	if !ok || s.UserID != "ada" || s.ACR != "mfa" {
		t.Fatal(s, ok)
	}
}

func TestAFakeUserTokenCarriesItsScopeAndAudience(t *testing.T) {
	t.Parallel()
	issuer := testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Unix(1000, 0)))
	parsed, err := jose.Parse(issuer.Token(testkit.NewFakeUser("ada", testkit.WithScope("s")), "a"))
	if err != nil || parsed.Claims.String("sub") != "ada" || parsed.Claims.String("scope") != "s" || !slices.Equal(parsed.Claims.Strings("aud"), []string{"a"}) {
		t.Fatal(err, parsed.Claims)
	}
}
