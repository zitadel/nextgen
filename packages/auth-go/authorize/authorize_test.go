package authorize_test

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.zitadel.com/auth/authorize"
	"go.zitadel.com/auth/failure"
)

func request() authorize.ZitadelAuthorizeRequest {
	return authorize.ZitadelAuthorizeRequest{Params: url.Values{}}
}

func TestGivesTheChallengeOfTheRFC(t *testing.T) {
	t.Parallel()
	const verifier = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	if got := authorize.Challenge(verifier); got != "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM" {
		t.Fatal(got)
	}
	raw, err := base64.RawURLEncoding.DecodeString(verifier)
	if err != nil {
		t.Fatal(err)
	}
	r, err := authorize.NewPKCEStep(bytes.NewReader(raw)).Prepare(t.Context(), request())
	if err != nil || r.Verifier != verifier || r.Params.Get("code_challenge") != "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM" {
		t.Fatal(r, err)
	}
}

func TestStateStep(t *testing.T) {
	t.Parallel()
	step := authorize.NewStateStep(rand.Reader)
	r, err := step.Prepare(t.Context(), request())
	if err != nil || r.State == "" || r.Nonce == "" || r.State == r.Nonce {
		t.Fatal(r, err)
	}
}

func TestAcceptsTheStateOfTheAttempt(t *testing.T) {
	t.Parallel()
	step := authorize.NewStateStep(rand.Reader)
	answer := authorize.ZitadelAuthorizeAnswer{State: "s", Params: url.Values{"state": {"s"}}}
	if _, err := step.Accept(t.Context(), answer); err != nil {
		t.Error(err)
	}
}

func TestRefusesTheAnswer(t *testing.T) {
	t.Parallel()
	step := authorize.NewStateStep(rand.Reader)
	for _, params := range []url.Values{{}, {"state": {""}}, {"state": {"x"}}} {
		_, err := step.Accept(t.Context(), authorize.ZitadelAuthorizeAnswer{State: "s", Params: params})
		if !errors.Is(err, failure.CodeCallbackInvalid) {
			t.Error(params, err)
		}
	}
}

func TestFailsWithoutRandomBytes(t *testing.T) {
	t.Parallel()
	if _, err := authorize.NewStateStep(strings.NewReader("")).Prepare(t.Context(), request()); err == nil {
		t.Error("no random")
	}
	if _, err := authorize.NewPKCEStep(strings.NewReader("")).Prepare(t.Context(), request()); err == nil {
		t.Error("no random")
	}
}

func TestSendsTheS256ChallengeAndNeverTheVerifier(t *testing.T) {
	t.Parallel()
	r, err := authorize.NewPKCEStep(rand.Reader).Prepare(t.Context(), request())
	if err != nil || r.Verifier == "" {
		t.Fatal(r, err)
	}
	if r.Params.Get("code_challenge_method") != "S256" || r.Params.Get("code_challenge") != authorize.Challenge(r.Verifier) {
		t.Fatal(r.Params)
	}
	if strings.Contains(r.Params.Encode(), r.Verifier) {
		t.Fatal("the verifier was sent")
	}
}

func TestRefusesAnAnswerWithoutAVerifier(t *testing.T) {
	t.Parallel()
	if _, err := authorize.NewPKCEStep(rand.Reader).Accept(t.Context(), authorize.ZitadelAuthorizeAnswer{}); !errors.Is(err, failure.CodeCallbackInvalid) {
		t.Error(err)
	}
}

func TestAcceptsTheRightIssuerOrNoneIfNotAnnounced(t *testing.T) {
	t.Parallel()
	step := authorize.NewIssuerStep()
	answer := authorize.ZitadelAuthorizeAnswer{Issuer: "https://a.example"}
	answer.Params = url.Values{"iss": {"https://a.example"}}
	if _, err := step.Accept(t.Context(), answer); err != nil {
		t.Error(err)
	}
	answer.Params = url.Values{}
	if _, err := step.Accept(t.Context(), answer); err != nil {
		t.Error(err)
	}
}

func TestRefusesAnotherOrAMissingAnnouncedIssuer(t *testing.T) {
	t.Parallel()
	step := authorize.NewIssuerStep()
	answer := authorize.ZitadelAuthorizeAnswer{Issuer: "https://a.example"}
	answer.Params = url.Values{"iss": {"https://a.example/"}}
	if _, err := step.Accept(t.Context(), answer); !errors.Is(err, failure.CodeIssuerMismatch) {
		t.Error(err)
	}
	answer.Params = url.Values{}
	answer.IssuerRequired = true
	if _, err := step.Accept(t.Context(), answer); !errors.Is(err, failure.CodeIssuerMismatch) {
		t.Error(err)
	}
}

func TestAddTheirParameters(t *testing.T) {
	t.Parallel()
	r, err := authorize.NewResourceStep("https://a/1", "https://a/2").Prepare(t.Context(), request())
	if err != nil || len(r.Params["resource"]) != 2 {
		t.Fatal(r.Params, err)
	}
	r, err = authorize.NewAssuranceStep(authorize.ZitadelAssurance{MFA: true, MaxAge: time.Minute}, []string{"mfa"}).Prepare(t.Context(), request())
	if err != nil || r.Params.Get("max_age") != "60" || r.Params.Get("acr_values") != "mfa" {
		t.Fatal(r.Params, err)
	}
}

func TestWithGives(t *testing.T) {
	t.Parallel()
	now := time.Unix(100_000, 0)
	mfa := []string{"mfa"}
	for _, c := range []struct {
		assurance authorize.ZitadelAssurance
		acr       string
		amr       []string
		authTime  time.Time
		want      bool
	}{
		{authorize.ZitadelAssurance{MFA: true}, "", []string{"mfa"}, time.Time{}, true},
		{authorize.ZitadelAssurance{MFA: true}, "mfa", nil, time.Time{}, true},
		{authorize.ZitadelAssurance{MFA: true}, "", []string{"pwd"}, time.Time{}, false},
		{authorize.ZitadelAssurance{MFA: true}, "pwd", nil, now, false},
		{authorize.ZitadelAssurance{ACRValues: []string{"gold"}}, "gold", nil, time.Time{}, true},
		{authorize.ZitadelAssurance{ACRValues: []string{"gold"}}, "", nil, time.Time{}, false},
		{authorize.ZitadelAssurance{MaxAge: time.Minute}, "", nil, now.Add(-50 * time.Second), true},
		{authorize.ZitadelAssurance{MaxAge: 10 * time.Second}, "", nil, now.Add(-50 * time.Second), false},
		{authorize.ZitadelAssurance{MaxAge: 10 * time.Second}, "", nil, time.Time{}, false},
		{authorize.ZitadelAssurance{ACRValues: []string{"x"}}, "y", nil, time.Time{}, false},
		{authorize.ZitadelAssurance{MFA: true, MaxAge: time.Minute}, "mfa", nil, now.Add(-time.Hour), false},
		{authorize.ZitadelAssurance{MFA: true, MaxAge: time.Minute}, "mfa", nil, time.Time{}, false},
	} {
		if got := c.assurance.Met(c.acr, c.amr, c.authTime, mfa, now, 0); got != c.want {
			t.Error(c.assurance, got)
		}
	}
}

func TestWritesTheSharedNames(t *testing.T) {
	t.Parallel()
	raw, err := json.Marshal(authorize.ZitadelAssurance{MFA: true, MaxAge: 5 * time.Minute, ACRValues: []string{"a"}})
	if err != nil || string(raw) != `{"mfa":true,"maxAgeSeconds":300,"acrValues":["a"]}` {
		t.Fatal(string(raw), err)
	}
}

func TestReadsWhatItWrote(t *testing.T) {
	t.Parallel()
	raw, err := json.Marshal(authorize.ZitadelAssurance{MFA: true, MaxAge: 5 * time.Minute, ACRValues: []string{"a"}})
	if err != nil {
		t.Fatal(err)
	}
	var back authorize.ZitadelAssurance
	if err := json.Unmarshal(raw, &back); err != nil || !back.MFA || back.MaxAge != 5*time.Minute || !slices.Equal(back.ACRValues, []string{"a"}) {
		t.Fatal(back, err)
	}
}

func TestGivesTheChallengeOf(t *testing.T) {
	t.Parallel()
	for i, c := range []struct{ Verifier, Challenge string }{
		{
			Verifier:  "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk",
			Challenge: "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM",
		},
		{
			Verifier:  "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			Challenge: "ZtNPunH49FD35FWYhT5Tv8I7vRKQJ8uxMaL0_9eHjNA",
		},
		{
			Verifier:  "0123456789-._~ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefgh",
			Challenge: "i_caBufRJjOkDKFmp-Kjis2bTbI-Qv4ZqkKLiIwoPp8",
		},
	} {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			raw, err := base64.RawURLEncoding.DecodeString(c.Verifier)
			if err != nil || base64.RawURLEncoding.EncodeToString(raw) != c.Verifier {
				if got := authorize.Challenge(c.Verifier); got != c.Challenge {
					t.Error(c.Verifier, got)
				}
				return
			}
			r, err := authorize.NewPKCEStep(bytes.NewReader(raw)).Prepare(t.Context(), request())
			if err != nil || r.Params.Get("code_challenge") != c.Challenge {
				t.Error(c.Verifier, r.Params, err)
			}
		})
	}
}

func TestPKCEStep(t *testing.T) {
	t.Parallel()
	r, err := authorize.NewPKCEStep(rand.Reader).Prepare(t.Context(), request())
	if err != nil || r.Params.Get("code_challenge") != authorize.Challenge(r.Verifier) || r.Params.Get("code_challenge_method") != "S256" {
		t.Fatal(r, err)
	}
}
