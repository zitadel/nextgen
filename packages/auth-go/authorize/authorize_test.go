package authorize_test

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/url"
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

func TestPKCEVectorOfRFC7636(t *testing.T) {
	t.Parallel()
	if got := authorize.Challenge("dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"); got != "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM" {
		t.Fatal(got)
	}
}

func TestStateStep(t *testing.T) {
	t.Parallel()
	step := authorize.NewStateStep(rand.Reader)
	r, err := step.Prepare(t.Context(), request())
	if err != nil || r.State == "" || r.Nonce == "" || r.State == r.Nonce {
		t.Fatal(r, err)
	}
	for got, ok := range map[string]bool{r.State: true, "other": false, "": false} {
		_, err := step.Accept(t.Context(), authorize.ZitadelAuthorizeAnswer{State: r.State, Params: url.Values{"state": {got}}})
		if (err == nil) != ok {
			t.Error(got, err)
		}
	}
	if _, err := authorize.NewStateStep(strings.NewReader("")).Prepare(t.Context(), request()); err == nil {
		t.Error("no random")
	}
}

func TestPKCEStep(t *testing.T) {
	t.Parallel()
	step := authorize.NewPKCEStep(rand.Reader)
	r, err := step.Prepare(t.Context(), request())
	if err != nil || r.Params.Get("code_challenge") != authorize.Challenge(r.Verifier) || r.Params.Get("code_challenge_method") != "S256" {
		t.Fatal(r, err)
	}
	if _, err := step.Accept(t.Context(), authorize.ZitadelAuthorizeAnswer{}); !errors.Is(err, failure.CodeCallbackInvalid) {
		t.Error(err)
	}
}

func TestIssuerStep(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		iss      []string
		required bool
		ok       bool
	}{
		"equal":            {[]string{"i"}, true, true},
		"absent, optional": {nil, false, true},
		"absent, required": {nil, true, false},
		"other":            {[]string{"j"}, false, false},
	} {
		params := url.Values{}
		if c.iss != nil {
			params["iss"] = c.iss
		}
		_, err := authorize.NewIssuerStep().Accept(t.Context(), authorize.ZitadelAuthorizeAnswer{Issuer: "i", IssuerRequired: c.required, Params: params})
		if (err == nil) != c.ok || (!c.ok && !errors.Is(err, failure.CodeIssuerMismatch)) {
			t.Error(name, err)
		}
	}
}

func TestResourceAndAssuranceSteps(t *testing.T) {
	t.Parallel()
	r, _ := authorize.NewResourceStep("https://a", "https://b").Prepare(t.Context(), request())
	if len(r.Params["resource"]) != 2 {
		t.Fatal(r.Params)
	}
	r, _ = authorize.NewAssuranceStep(authorize.ZitadelAssurance{MFA: true, MaxAge: time.Hour}, []string{"mfa"}).Prepare(t.Context(), request())
	if r.Params.Get("max_age") != "3600" || r.Params.Get("acr_values") != "mfa" {
		t.Fatal(r.Params)
	}
}

func TestAssuranceMet(t *testing.T) {
	t.Parallel()
	now := time.Unix(10_000, 0)
	a := authorize.ZitadelAssurance{MFA: true, MaxAge: time.Minute}
	mfa := []string{"mfa"}
	if !a.Met("mfa", nil, now, mfa, now, 0) || !a.Met("", []string{"mfa"}, now, mfa, now, 0) {
		t.Error("should pass")
	}
	if a.Met("pwd", nil, now, mfa, now, 0) || a.Met("mfa", nil, now.Add(-time.Hour), mfa, now, 0) || a.Met("mfa", nil, time.Time{}, mfa, now, 0) {
		t.Error("should fail")
	}
	if (authorize.ZitadelAssurance{ACRValues: []string{"x"}}).Met("y", nil, now, mfa, now, 0) {
		t.Error("acr")
	}
}

func TestAssuranceHasOneJSONForm(t *testing.T) {
	t.Parallel()
	raw, err := json.Marshal(authorize.ZitadelAssurance{MFA: true, MaxAge: 5 * time.Minute, ACRValues: []string{"a"}})
	if err != nil || string(raw) != `{"mfa":true,"maxAgeSeconds":300,"acrValues":["a"]}` {
		t.Fatal(string(raw), err)
	}
	var back authorize.ZitadelAssurance
	if err := json.Unmarshal(raw, &back); err != nil || back.MaxAge != 5*time.Minute {
		t.Fatal(back, err)
	}
}

func TestPKCEVectors(t *testing.T) {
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
			if got := authorize.Challenge(c.Verifier); got != c.Challenge {
				t.Error(c.Verifier, got)
			}
		})
	}
}

func TestPKCEStepNeverSendsTheVerifier(t *testing.T) {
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

func TestAssuranceMetDecidesEachRule(t *testing.T) {
	t.Parallel()
	now := time.Unix(100, 0)
	mfa := []string{"mfa"}
	for _, c := range []struct {
		name      string
		assurance authorize.ZitadelAssurance
		acr       string
		amr       []string
		authTime  time.Time
		want      bool
	}{
		{"mfa by amr", authorize.ZitadelAssurance{MFA: true}, "", []string{"mfa"}, time.Time{}, true},
		{"mfa by acr", authorize.ZitadelAssurance{MFA: true}, "mfa", nil, time.Time{}, true},
		{"mfa refused by pwd", authorize.ZitadelAssurance{MFA: true}, "", []string{"pwd"}, time.Time{}, false},
		{"acr listed", authorize.ZitadelAssurance{ACRValues: []string{"gold"}}, "gold", nil, time.Time{}, true},
		{"acr missing", authorize.ZitadelAssurance{ACRValues: []string{"gold"}}, "", nil, time.Time{}, false},
		{"age within limit", authorize.ZitadelAssurance{MaxAge: time.Minute}, "", nil, now.Add(-50 * time.Second), true},
		{"age over limit", authorize.ZitadelAssurance{MaxAge: 10 * time.Second}, "", nil, now.Add(-50 * time.Second), false},
		{"age without auth time", authorize.ZitadelAssurance{MaxAge: 10 * time.Second}, "", nil, time.Time{}, false},
	} {
		if got := c.assurance.Met(c.acr, c.amr, c.authTime, mfa, now, 0); got != c.want {
			t.Error(c.name, got)
		}
	}
}
