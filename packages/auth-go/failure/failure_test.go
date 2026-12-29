package failure_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.zitadel.com/auth/failure"
)

func TestIsRecognizedByCode(t *testing.T) {
	t.Parallel()
	err := fmt.Errorf("wrapped: %w", failure.New(failure.CodeServerUnavailable, failure.Cause(context.Canceled)))
	if !errors.Is(err, failure.CodeServerUnavailable) || !errors.Is(err, context.Canceled) {
		t.Fatalf("no match: %v", err)
	}
	if errors.Is(err, failure.CodeTryAgain) {
		t.Fatal("matched another code")
	}
}

func TestNeverPutsTheServerDescriptionIntoTheMessage(t *testing.T) {
	t.Parallel()
	err := failure.New(failure.CodeServerRefused, failure.Server("invalid_grant", "code abc123"))
	if strings.Contains(err.Error(), "abc123") {
		t.Fatalf("leaked: %v", err)
	}
}

func TestGivesTheStatus(t *testing.T) {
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
		failure.CodeProofLimitReached: {429, true},
	} {
		if code.HTTPStatus() != want.status || failure.New(code).Temporary != want.temporary {
			t.Errorf("%s: %d %v", code, code.HTTPStatus(), code.Temporary())
		}
	}
}

func TestReadsTheCodeOfAnErrorOfThisLibraryOnly(t *testing.T) {
	t.Parallel()
	if got := failure.CodeOf(failure.LoginRefused("blocked")); got != failure.CodeLoginRefused {
		t.Fatalf("got %q", got)
	}
	if got := failure.CodeOf(errors.New("x")); got != "" {
		t.Fatalf("got %q", got)
	}
}


func TestWritesAProblemResponse(t *testing.T) {
	t.Parallel()
	w := httptest.NewRecorder()
	failure.ZitadelProblem{Title: "Closed", Status: http.StatusConflict}.Write(w)
	if w.Code != 409 || w.Header().Get("Content-Type") != "application/problem+json" {
		t.Fatal(w.Code, w.Header())
	}
	if got := w.Body.String(); got != `{"status":409,"title":"Closed"}` {
		t.Fatal(got)
	}
}

func TestWritesTheExtensionsWhichCannotReplaceAMember(t *testing.T) {
	t.Parallel()
	w := httptest.NewRecorder()
	failure.ZitadelProblem{Title: "Closed", Status: http.StatusConflict, Extensions: map[string]any{"status": 200, "order": "1"}}.Write(w)
	if got := w.Body.String(); got != `{"order":"1","status":409,"title":"Closed"}` {
		t.Fatal(got)
	}
}

func TestReadsEveryMemberThatItWrites(t *testing.T) {
	t.Parallel()
	age := 300
	in := failure.ZitadelChallenge{Error: "insufficient_user_authentication", ErrorDescription: `say "hi"`, Scope: []string{"a", "b"}, ACRValues: []string{"mfa"}, MaxAgeSeconds: &age, ResourceMetadata: "https://x/.well-known/oauth-protected-resource"}
	out, ok := failure.ParseChallenge([]string{"Basic x", in.String()})
	if !ok || out.Error != in.Error || out.ErrorDescription != in.ErrorDescription || !slices.Equal(out.Scope, in.Scope) || *out.MaxAgeSeconds != 300 || out.ResourceMetadata != in.ResourceMetadata {
		t.Fatalf("%#v", out)
	}
}

func TestCannotAddAHeaderLineThroughTheRealm(t *testing.T) {
	t.Parallel()
	got := failure.ZitadelChallenge{Realm: "a\r\nX: y"}.String()
	if strings.ContainsAny(got, "\r\n") {
		t.Fatal(got)
	}
}


func TestReadsOnlyABearerOrDPoPChallenge(t *testing.T) {
	t.Parallel()
	if got, ok := failure.ParseChallenge([]string{"DPoP max_age=60"}); !ok || got.MaxAgeSeconds == nil || *got.MaxAgeSeconds != 60 {
		t.Fatal(got, ok)
	}
	if got, ok := failure.ParseChallenge([]string{"Basic x", "Bearer"}); !ok || got.String() != "Bearer" {
		t.Fatal(got, ok)
	}
	if _, ok := failure.ParseChallenge([]string{`Basic realm="x"`}); ok {
		t.Fatal("parsed")
	}
}

func TestListsTheTwentyCodesOfTheContract(t *testing.T) {
	t.Parallel()
	type codeCase struct {
		Code       failure.ZitadelErrorCode
		Temporary  bool
		HTTPStatus int
	}
	count := 0
	for i, c := range []codeCase{
		{
			Code:       "assurance_required",
			Temporary:  false,
			HTTPStatus: 401,
		},
		{
			Code:       "callback_invalid",
			Temporary:  false,
			HTTPStatus: 400,
		},
		{
			Code:       "config_invalid",
			Temporary:  false,
			HTTPStatus: 500,
		},
		{
			Code:       "credential_failed",
			Temporary:  true,
			HTTPStatus: 503,
		},
		{
			Code:       "issuer_mismatch",
			Temporary:  false,
			HTTPStatus: 400,
		},
		{
			Code:       "issuer_not_allowed",
			Temporary:  false,
			HTTPStatus: 500,
		},
		{
			Code:       "login_refused",
			Temporary:  false,
			HTTPStatus: 403,
		},
		{
			Code:       "login_required",
			Temporary:  false,
			HTTPStatus: 401,
		},
		{
			Code:       "permission_missing",
			Temporary:  false,
			HTTPStatus: 403,
		},
		{
			Code:       "proof_invalid",
			Temporary:  false,
			HTTPStatus: 401,
		},
		{
			Code:       "proof_limit_reached",
			Temporary:  true,
			HTTPStatus: 429,
		},
		{
			Code:       "proof_repeated",
			Temporary:  false,
			HTTPStatus: 401,
		},
		{
			Code:       "renewal_refused",
			Temporary:  false,
			HTTPStatus: 500,
		},
		{
			Code:       "server_refused",
			Temporary:  false,
			HTTPStatus: 502,
		},
		{
			Code:       "server_unavailable",
			Temporary:  true,
			HTTPStatus: 503,
		},
		{
			Code:       "session_too_large",
			Temporary:  false,
			HTTPStatus: 500,
		},
		{
			Code:       "store_unavailable",
			Temporary:  true,
			HTTPStatus: 503,
		},
		{
			Code:       "token_expired",
			Temporary:  false,
			HTTPStatus: 401,
		},
		{
			Code:       "token_invalid",
			Temporary:  false,
			HTTPStatus: 401,
		},
		{
			Code:       "try_again",
			Temporary:  true,
			HTTPStatus: 503,
		},
		{
			Code:       "webhook_invalid",
			Temporary:  false,
			HTTPStatus: 401,
		},
	} {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			count++
			if c.Code.Temporary() != c.Temporary || c.Code.HTTPStatus() != c.HTTPStatus {
				t.Error(c.Code, c.Code.Temporary(), c.Code.HTTPStatus())
			}
		})
	}
	if count != 21 {
		t.Fatal(count)
	}
}

func TestBuildsHeader(t *testing.T) {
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
	for i, c := range []built{
		{
			Challenge: challenge{},
			Header:    new("Bearer"),
		},
		{
			Challenge: challenge{
				Error: "insufficient_scope",
				Scope: []string{
					"a",
					"b",
				},
				ResourceMetadata: "https://api.example.com/.well-known/oauth-protected-resource",
			},
			Header: new("Bearer error=\"insufficient_scope\", scope=\"a b\", resource_metadata=\"https://api.example.com/.well-known/oauth-protected-resource\""),
		},
		{
			Challenge: challenge{
				Error: "insufficient_user_authentication",
				ACRValues: []string{
					"mfa",
				},
				MaxAgeSeconds: new(300),
			},
			Header: new("Bearer error=\"insufficient_user_authentication\", acr_values=\"mfa\", max_age=300"),
		},
	} {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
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
	}
}

func TestReadsHeaders(t *testing.T) {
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
	type read struct {
		Headers   []string
		Found     bool
		Challenge challenge
	}
	for i, c := range []read{
		{
			Headers: []string{
				"Bearer",
			},
			Found:     true,
			Challenge: challenge{},
		},
		{
			Headers: []string{
				"Basic realm=\"x\"",
			},
			Found: false,
		},
		{
			Headers: []string{
				"bearer error=\"invalid_token\", error_description=\"a \\\"quoted\\\", text\"",
			},
			Found: true,
			Challenge: challenge{
				Error:            "invalid_token",
				ErrorDescription: "a \"quoted\", text",
			},
		},
		{
			Headers: []string{
				"Basic x",
				"Bearer scope=\"a b\", resource_metadata=\"https://m.example.com/x\", max_age=\"0\"",
			},
			Found: true,
			Challenge: challenge{
				Scope: []string{
					"a",
					"b",
				},
				ResourceMetadata: "https://m.example.com/x",
				MaxAgeSeconds:    new(0),
			},
		},
		{
			Headers: []string{
				"DPoP error=\"use_dpop_nonce\"",
			},
			Found: true,
			Challenge: challenge{
				Error: "use_dpop_nonce",
			},
		},
	} {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			got, ok := failure.ParseChallenge(c.Headers)
			if ok != c.Found || ok && !same(got, c.Challenge) {
				t.Error(c.Headers, ok, got)
			}
		})
	}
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

func TestCarriesTheCodeTheDetailsAndTheCause(t *testing.T) {
	t.Parallel()
	cause := errors.New("x")
	err := failure.New(failure.CodeConfigInvalid, failure.Field("issuer"), failure.Cause(cause))
	if err.Field != "issuer" || !errors.Is(err, cause) || err.Temporary {
		t.Fatalf("%#v", err)
	}
	if got := err.Error(); got != "zitadel: config_invalid: issuer" {
		t.Fatal(got)
	}
}

func TestHasTheSameCodes(t *testing.T) {
	t.Parallel()
	for code, want := range map[failure.ZitadelErrorCode]string{
		failure.CodeAssuranceRequired: "assurance_required",
		failure.CodeCallbackInvalid:   "callback_invalid",
		failure.CodeConfigInvalid:     "config_invalid",
		failure.CodeCredentialFailed:  "credential_failed",
		failure.CodeIssuerMismatch:    "issuer_mismatch",
		failure.CodeIssuerNotAllowed:  "issuer_not_allowed",
		failure.CodeLoginRefused:      "login_refused",
		failure.CodeLoginRequired:     "login_required",
		failure.CodePermissionMissing: "permission_missing",
		failure.CodeProofInvalid:      "proof_invalid",
		failure.CodeProofLimitReached: "proof_limit_reached",
		failure.CodeProofRepeated:     "proof_repeated",
		failure.CodeRenewalRefused:    "renewal_refused",
		failure.CodeServerRefused:     "server_refused",
		failure.CodeServerUnavailable: "server_unavailable",
		failure.CodeSessionTooLarge:   "session_too_large",
		failure.CodeStoreUnavailable:  "store_unavailable",
		failure.CodeTokenExpired:      "token_expired",
		failure.CodeTokenInvalid:      "token_invalid",
		failure.CodeTryAgain:          "try_again",
		failure.CodeWebhookInvalid:    "webhook_invalid",
	} {
		if string(code) != want {
			t.Errorf("%q, want %q", code, want)
		}
	}
}

func TestReadsWhatItWrites(t *testing.T) {
	t.Parallel()
	in := failure.ZitadelChallenge{Error: "insufficient_scope", Scope: []string{"a"}, Realm: `x "y"`}
	out, ok := failure.ParseChallenge([]string{in.String()})
	if !ok || out.Realm != in.Realm || out.Error != in.Error || !slices.Equal(out.Scope, in.Scope) {
		t.Fatalf("%#v", out)
	}
}

func TestCannotAddAHeaderLine(t *testing.T) {
	t.Parallel()
	in := failure.ZitadelChallenge{Error: "a\r\nb"}
	if got := in.String(); got != `Bearer error="ab"` {
		t.Fatal(got)
	}
}

func TestReadsQuickly(t *testing.T) {
	t.Parallel()
	for name, header := range map[string]string{
		"a run of dashes":              "Bearer " + strings.Repeat("-", 200_000),
		"quoted values that never end": "Bearer " + strings.Repeat(`a="\`, 50_000),
	} {
		t.Run(name, func(t *testing.T) {
			start := time.Now()
			got, ok := failure.ParseChallenge([]string{header})
			if !ok || got.Error != "" {
				t.Fatal(ok, got)
			}
			if elapsed := time.Since(start); elapsed >= time.Second {
				t.Fatal(elapsed)
			}
		})
	}
}

func TestWritesThemAfterTheAddressOfTheMetadataAndReadsThemBack(t *testing.T) {
	t.Parallel()
	c := failure.ZitadelChallenge{Scheme: "DPoP", ResourceMetadata: "https://a.example/m", Algs: []string{"ES256", "EdDSA"}}
	want := `DPoP resource_metadata="https://a.example/m", algs="ES256 EdDSA"`
	if got := c.String(); got != want {
		t.Fatal(got)
	}
	if got, ok := failure.ParseChallenge([]string{want}); !ok || !slices.Equal(got.Algs, c.Algs) {
		t.Fatal(got)
	}
}

func TestMarksAsTemporary(t *testing.T) {
	t.Parallel()
	for _, code := range []failure.ZitadelErrorCode{failure.CodeCredentialFailed, failure.CodeServerUnavailable, failure.CodeStoreUnavailable, failure.CodeTryAgain} {
		if !failure.New(code).Temporary {
			t.Error(code)
		}
	}
}
