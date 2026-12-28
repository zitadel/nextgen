package failure_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/internal/vectors"
)

func TestErrorMatchesCodeAndCause(t *testing.T) {
	t.Parallel()
	err := fmt.Errorf("wrapped: %w", failure.New(failure.CodeServerUnavailable, failure.Cause(context.Canceled)))
	if !errors.Is(err, failure.CodeServerUnavailable) || !errors.Is(err, context.Canceled) {
		t.Fatalf("no match: %v", err)
	}
	if errors.Is(err, failure.CodeTryAgain) {
		t.Fatal("matched another code")
	}
}

func TestErrorMessageHidesServerDescription(t *testing.T) {
	t.Parallel()
	err := failure.New(failure.CodeServerRefused, failure.Server("invalid_grant", "code abc123"))
	if strings.Contains(err.Error(), "abc123") {
		t.Fatalf("leaked: %v", err)
	}
}

func TestCodes(t *testing.T) {
	t.Parallel()
	for code, want := range map[failure.ZitadelErrorCode]struct {
		status    int
		temporary bool
	}{
		failure.CodeCallbackInvalid:   {400, false},
		failure.CodeTokenExpired:      {401, false},
		failure.CodePermissionMissing: {403, false},
		failure.CodeConfigInvalid:     {500, false},
		failure.CodeServerRefused:     {502, false},
		failure.CodeTryAgain:          {503, true},
		failure.CodeStoreUnavailable:  {503, true},
	} {
		if code.HTTPStatus() != want.status || failure.New(code).Temporary != want.temporary {
			t.Errorf("%s: %d %v", code, code.HTTPStatus(), code.Temporary())
		}
	}
}

func TestCodeOf(t *testing.T) {
	t.Parallel()
	if got := failure.CodeOf(failure.LoginRefused("blocked")); got != failure.CodeLoginRefused {
		t.Fatalf("got %q", got)
	}
	if got := failure.CodeOf(errors.New("x")); got != "" {
		t.Fatalf("got %q", got)
	}
}

func TestProblemWrite(t *testing.T) {
	t.Parallel()
	w := httptest.NewRecorder()
	failure.ZitadelProblem{Title: "Closed", Status: http.StatusConflict, Extensions: map[string]any{"status": 200, "order": "1"}}.Write(w)
	if w.Code != 409 || w.Header().Get("Content-Type") != "application/problem+json" {
		t.Fatal(w.Code, w.Header())
	}
	if got := w.Body.String(); got != `{"order":"1","status":409,"title":"Closed"}` {
		t.Fatal(got)
	}
}

func TestChallengeRoundTrip(t *testing.T) {
	t.Parallel()
	age := 300
	in := failure.ZitadelChallenge{Error: "insufficient_user_authentication", ErrorDescription: `say "hi"`, Scope: []string{"a", "b"}, ACRValues: []string{"mfa"}, MaxAgeSeconds: &age, ResourceMetadata: "https://x/.well-known/oauth-protected-resource"}
	out, ok := failure.ParseChallenge([]string{"Basic x", in.String()})
	if !ok || out.Error != in.Error || out.ErrorDescription != in.ErrorDescription || !slices.Equal(out.Scope, in.Scope) || *out.MaxAgeSeconds != 300 || out.ResourceMetadata != in.ResourceMetadata {
		t.Fatalf("%#v", out)
	}
}

func TestChallengeCannotInjectHeaderLines(t *testing.T) {
	t.Parallel()
	got := failure.ZitadelChallenge{Realm: "a\r\nX: y"}.String()
	if strings.ContainsAny(got, "\r\n") {
		t.Fatal(got)
	}
}

func TestParseChallengeWithoutBearer(t *testing.T) {
	t.Parallel()
	if _, ok := failure.ParseChallenge([]string{`Basic realm="x"`}); ok {
		t.Fatal("parsed")
	}
}

func TestErrorVectors(t *testing.T) {
	t.Parallel()
	type codeCase struct {
		Code       failure.ZitadelErrorCode
		Temporary  bool
		HTTPStatus int
	}
	count := 0
	vectors.Each(t, "errors.json", "codes", func(t *testing.T, c codeCase) {
		count++
		if c.Code.Temporary() != c.Temporary || c.Code.HTTPStatus() != c.HTTPStatus {
			t.Error(c.Code, c.Code.Temporary(), c.Code.HTTPStatus())
		}
	})
	if count != 20 {
		t.Fatal(count)
	}
}

func TestChallengeVectors(t *testing.T) {
	t.Parallel()
	type challenge struct {
		Realm, Error, ErrorDescription, ResourceMetadata string
		Scope, ACRValues                                 []string
		MaxAgeSeconds                                    *int
	}
	same := func(a failure.ZitadelChallenge, b challenge) bool {
		age := func(p *int) int {
			if p == nil {
				return -1
			}
			return *p
		}
		return a.Realm == b.Realm && a.Error == b.Error && a.ErrorDescription == b.ErrorDescription &&
			a.ResourceMetadata == b.ResourceMetadata && slices.Equal(a.Scope, b.Scope) &&
			slices.Equal(a.ACRValues, b.ACRValues) && age(a.MaxAgeSeconds) == age(b.MaxAgeSeconds)
	}
	type built struct {
		Challenge challenge
		Header    *string
	}
	type read struct {
		Headers   []string
		Found     bool
		Challenge challenge
	}
	vectors.Each(t, "challenge.json", "build", func(t *testing.T, c built) {
		in := c.Challenge
		header := failure.ZitadelChallenge{Realm: in.Realm, Error: in.Error, ErrorDescription: in.ErrorDescription,
			Scope: in.Scope, ACRValues: in.ACRValues, MaxAgeSeconds: in.MaxAgeSeconds, ResourceMetadata: in.ResourceMetadata}.String()
		if c.Header == nil || header != *c.Header {
			t.Error(header)
		}
		back, ok := failure.ParseChallenge([]string{header})
		if !ok || !same(back, in) {
			t.Error(header, back)
		}
	})
	vectors.Each(t, "challenge.json", "read", func(t *testing.T, c read) {
		got, ok := failure.ParseChallenge(c.Headers)
		if ok != c.Found || ok && !same(got, c.Challenge) {
			t.Error(c.Headers, ok, got)
		}
	})
}

func TestADPoPChallengeNamesTheAlgorithms(t *testing.T) {
	t.Parallel()
	c := failure.ZitadelChallenge{Scheme: "DPoP", Error: "use_dpop_nonce", Algs: []string{"ES256", "EdDSA"}}
	want := `DPoP error="use_dpop_nonce", algs="ES256 EdDSA"`
	if got := c.String(); got != want {
		t.Fatal(got)
	}
	if got, ok := failure.ParseChallenge([]string{want}); !ok || got.String() != want {
		t.Fatal(got)
	}
}
