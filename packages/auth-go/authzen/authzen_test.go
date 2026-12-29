package authzen_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/authzen"
	"go.zitadel.com/auth/config"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/jose"
	"go.zitadel.com/auth/permission"
	"go.zitadel.com/auth/proof"
	"go.zitadel.com/auth/testkit"
)

type pdp struct {
	url      string
	mu       sync.Mutex
	paths    []string
	bodies   []string
	status   int
	noBatch  bool
	response string
}

func newPDP(t *testing.T) *pdp {
	p := &pdp{status: 200}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		p.mu.Lock()
		defer p.mu.Unlock()
		p.paths = append(p.paths, r.URL.Path)
		p.bodies = append(p.bodies, string(body))
		if p.noBatch && strings.HasSuffix(r.URL.Path, "evaluations") {
			w.WriteHeader(404)
			return
		}
		w.WriteHeader(p.status)
		if p.response != "" {
			_, _ = io.WriteString(w, p.response)
			return
		}
		var in struct{ Evaluations []any }
		_ = json.Unmarshal(body, &in)
		if len(in.Evaluations) > 0 {
			_, _ = io.WriteString(w, `{"evaluations":[{"decision":true},{"decision":false}]}`)
			return
		}
		_, _ = io.WriteString(w, `{"decision":true}`)
	}))
	t.Cleanup(s.Close)
	p.url = s.URL
	return p
}

func decider(t *testing.T, cfg authzen.ZitadelAuthZenConfig) *authzen.ZitadelAuthZenDecider {
	t.Helper()
	a, err := auth.New(testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now())).Config())
	if err != nil {
		t.Fatal(err)
	}
	d, err := authzen.New(a, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func question(id string) authzen.ZitadelEvaluation {
	return authzen.ZitadelEvaluation{Subject: authzen.ZitadelEntity{Type: "identity", ID: "ada"}, Action: "read", Resource: authzen.ZitadelEntity{Type: "doc", ID: id}}
}

// The white space that is encoded is that of ECMAScript in every library.
func openFGASpace(t *testing.T) {
	t.Helper()
	p := newPDP(t)
	d := decider(t, authzen.ZitadelAuthZenConfig{Endpoint: p.url, IDEncoding: authzen.IDEncodingOpenFGA})
	if _, err := d.Evaluate(t.Context(), []authzen.ZitadelEvaluation{question("a\ufeffb\u0085c")}); err != nil ||
		!strings.Contains(p.bodies[0], "a%EF%BB%BFb\u0085c") {
		t.Fatal(err, p.bodies)
	}
}

func TestAsksOneQuestionAndReadsTheDecision(t *testing.T) {
	t.Parallel()
	p := newPDP(t)
	d := decider(t, authzen.ZitadelAuthZenConfig{Endpoint: p.url})
	got, err := d.Evaluate(t.Context(), []authzen.ZitadelEvaluation{question("a")})
	if err != nil || !got[0].Allowed || p.paths[0] != "/access/v1/evaluation" {
		t.Fatal(got, err, p.paths)
	}
}

func TestAsksSeveralQuestionsInOneCall(t *testing.T) {
	t.Parallel()
	p := newPDP(t)
	d := decider(t, authzen.ZitadelAuthZenConfig{Endpoint: p.url})
	two, err := d.Evaluate(t.Context(), []authzen.ZitadelEvaluation{question("a"), question("b")})
	if err != nil || !two[0].Allowed || two[1].Allowed || p.paths[0] != "/access/v1/evaluations" {
		t.Fatal(two, err, p.paths)
	}
}

func TestEncodesIDsForOpenFGA(t *testing.T) {
	t.Parallel()
	t.Run("white space", openFGASpace)
	p := newPDP(t)
	d := decider(t, authzen.ZitadelAuthZenConfig{Endpoint: p.url, IDEncoding: authzen.IDEncodingOpenFGA})
	subject := authzen.ZitadelEvaluation{Subject: authzen.ZitadelEntity{Type: "identity", ID: "u:1"}, Action: "read", Resource: authzen.ZitadelEntity{Type: "doc", ID: "1"}}
	if _, err := d.Evaluate(t.Context(), []authzen.ZitadelEvaluation{subject}); err != nil {
		t.Fatal(err)
	}
	var in struct {
		Subject struct {
			Type string `json:"type"`
			ID   string `json:"id"`
		} `json:"subject"`
	}
	if err := json.Unmarshal([]byte(p.bodies[0]), &in); err != nil || in.Subject.Type != "identity" || in.Subject.ID != "u%3A1" {
		t.Fatal(in, err, p.bodies)
	}
	one, err := d.Evaluate(t.Context(), []authzen.ZitadelEvaluation{question("a:b c")})
	if err != nil || !one[0].Allowed || !strings.Contains(p.bodies[1], `"id":"a%3Ab%20c"`) {
		t.Fatal(one, err, p.bodies)
	}
}

func TestAsksOneByOneWhereTheServerHasNoPluralAddress(t *testing.T) {
	t.Parallel()
	p := newPDP(t)
	p.noBatch = true
	d := decider(t, authzen.ZitadelAuthZenConfig{Endpoint: p.url})
	two, err := d.Evaluate(t.Context(), []authzen.ZitadelEvaluation{question("a"), question("b")})
	if err != nil || !two[0].Allowed || !two[1].Allowed || len(p.paths) != 3 {
		t.Fatal(two, err, p.paths)
	}
}

func TestReadsAYesAndThenANoAsARefusalOfTheRest(t *testing.T) {
	t.Parallel()
	p := newPDP(t)
	p.response = `{"evaluations":[{"decision":true},{"decision":false}]}`
	d := decider(t, authzen.ZitadelAuthZenConfig{Endpoint: p.url})
	got, err := d.Evaluate(t.Context(), []authzen.ZitadelEvaluation{question("a"), question("b"), question("c")})
	if err != nil || !got[0].Allowed || got[1].Allowed || got[2].Allowed {
		t.Fatal(got, err)
	}
}

func TestFailsOnAnythingButABooleanDecision(t *testing.T) {
	t.Parallel()
	p := newPDP(t)
	p.response = `{"evaluations":[{"decision":"true"},{"decision":true}]}`
	d := decider(t, authzen.ZitadelAuthZenConfig{Endpoint: p.url})
	got, err := d.Evaluate(t.Context(), []authzen.ZitadelEvaluation{question("a"), question("b")})
	if err == nil || got[0].Allowed || got[1].Allowed {
		t.Fatal(got, err)
	}
}

func TestFailsOnTheAnswer(t *testing.T) {
	t.Parallel()
	for name, response := range map[string]string{
		"an empty list": `{"evaluations":[]}`,
		"a text":        `x`,
	} {
		p := newPDP(t)
		p.response = response
		d := decider(t, authzen.ZitadelAuthZenConfig{Endpoint: p.url})
		got, err := d.Evaluate(t.Context(), []authzen.ZitadelEvaluation{question("a"), question("b")})
		if err == nil || got[0].Allowed || got[1].Allowed {
			t.Error(name, got, err)
		}
	}
}

func TestLimitsTheNumberOfQuestionsAndRequiresHTTPS(t *testing.T) {
	t.Parallel()
	p := newPDP(t)
	d := decider(t, authzen.ZitadelAuthZenConfig{Endpoint: p.url, MaxEvaluations: 1})
	if _, err := d.Evaluate(t.Context(), []authzen.ZitadelEvaluation{question("a"), question("b")}); !errors.Is(err, failure.CodeConfigInvalid) {
		t.Error("too many", err)
	}
	a, err := auth.New(testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now())).Config())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := authzen.New(a, authzen.ZitadelAuthZenConfig{Endpoint: "http://pdp.example"}); !errors.Is(err, failure.CodeConfigInvalid) {
		t.Error("plain http", err)
	}
}

func TestRefusesTheLongerAnswer(t *testing.T) {
	t.Parallel()
	for name, response := range map[string]string{
		"true, true, false": `{"evaluations":[{"decision":true},{"decision":true},{"decision":false}]}`,
		"true, true, true":  `{"evaluations":[{"decision":true},{"decision":true},{"decision":true}]}`,
	} {
		p := newPDP(t)
		p.response = response
		d := decider(t, authzen.ZitadelAuthZenConfig{Endpoint: p.url})
		got, err := d.Evaluate(t.Context(), []authzen.ZitadelEvaluation{question("a"), question("b")})
		if err == nil || got[0].Allowed || got[1].Allowed {
			t.Error(name, got, err)
		}
	}
}

func TestFailsClosedFor(t *testing.T) {
	t.Parallel()
	for name, set := range map[string]func(*pdp){
		"status 500":             func(p *pdp) { p.status = 500 },
		"a redirect":             func(p *pdp) { p.status = 302 },
		"status 201":             func(p *pdp) { p.status = 201 },
		"no decision":            func(p *pdp) { p.response = `{}` },
		"a text as the decision": func(p *pdp) { p.response = `{"decision":"true"}` },
		"not JSON":               func(p *pdp) { p.response = `yes` },
	} {
		p := newPDP(t)
		set(p)
		got, err := decider(t, authzen.ZitadelAuthZenConfig{Endpoint: p.url}).Evaluate(t.Context(), []authzen.ZitadelEvaluation{question("a")})
		if err == nil || got[0].Allowed {
			t.Error(name, got, err)
		}
	}
}

func TestTakesAShortAnswerThatEndsWithANoOnlyForMCPCalls(t *testing.T) {
	t.Parallel()
	p := newPDP(t)
	p.response = `{"evaluations":[{"decision":false}]}`
	d := decider(t, authzen.ZitadelAuthZenConfig{Endpoint: p.url})
	got, err := d.Evaluate(t.Context(), []authzen.ZitadelEvaluation{question("a"), question("b")})
	if err != nil || got[0].Allowed || got[1].Allowed {
		t.Fatal(got, err)
	}
	var in struct {
		Options map[string]string `json:"options"`
	}
	if err := json.Unmarshal([]byte(p.bodies[0]), &in); err != nil || len(in.Options) != 1 || in.Options["evaluations_semantic"] != "deny_on_first_deny" {
		t.Fatal(in.Options, err)
	}
}

func TestAsksForEveryAnswerOfADecision(t *testing.T) {
	t.Parallel()
	p := newPDP(t)
	d := decider(t, authzen.ZitadelAuthZenConfig{Endpoint: p.url})
	q := permission.ZitadelQuestion{
		Principal: testPrincipal(t), Subject: permission.Action("read"), Object: &permission.ZitadelObjectRef{Type: "doc", ID: "1"},
	}
	got, err := d.Decide(t.Context(), []permission.ZitadelQuestion{q, q})
	if err != nil || !got[0].Allowed || got[1].Allowed {
		t.Fatal(got, err)
	}
	var in struct {
		Options map[string]string `json:"options"`
	}
	if err := json.Unmarshal([]byte(p.bodies[0]), &in); err != nil || len(in.Options) != 1 || in.Options["evaluations_semantic"] != "execute_all" {
		t.Fatal(in.Options, err)
	}
}

func TestRefusesAShortAnswerToADecision(t *testing.T) {
	t.Parallel()
	p := newPDP(t)
	p.response = `{"evaluations":[{"decision":false}]}`
	d := decider(t, authzen.ZitadelAuthZenConfig{Endpoint: p.url})
	q := permission.ZitadelQuestion{
		Principal: testPrincipal(t), Subject: permission.Action("read"), Object: &permission.ZitadelObjectRef{Type: "doc", ID: "1"},
	}
	if _, err := d.Decide(t.Context(), []permission.ZitadelQuestion{q, q}); err == nil {
		t.Fatal("a short answer")
	}
}

func testPrincipal(t *testing.T) dialect.ZitadelPrincipal {
	t.Helper()
	p, err := dialect.NewV4().Principal(jose.ZitadelClaims{"sub": "ada"}, credential.ZitadelAccessToken{})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestRefusesADecisionWithoutAnObject(t *testing.T) {
	t.Parallel()
	d := decider(t, authzen.ZitadelAuthZenConfig{Endpoint: newPDP(t).url})
	q := permission.ZitadelQuestion{Principal: testPrincipal(t), Subject: permission.Action("read")}
	if _, err := d.Decide(t.Context(), []permission.ZitadelQuestion{q}); !errors.Is(err, failure.CodeConfigInvalid) {
		t.Fatal(err)
	}
}

func TestFailsWithoutADecisionPoint(t *testing.T) {
	t.Parallel()
	// The fake issuer serves no configuration of a decision point.
	if _, err := decider(t, authzen.ZitadelAuthZenConfig{}).Evaluate(t.Context(), []authzen.ZitadelEvaluation{question("a")}); err == nil {
		t.Fatal("no decision point")
	}
}

func TestFindsTheEndpointsOf(t *testing.T) {
	t.Parallel()
	// The well-known part goes between the host and the path of the issuer
	// (AuthZEN 1.0, section 9.2).
	for _, path := range []string{"", "/", "/tenant1", "/tenant1/"} {
		discovers(t, path)
	}
}

func discovers(t *testing.T, path string) {
	t.Helper()
	engine := newPDP(t)
	var issuer string
	var configHits atomic.Int32
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/authzen-configuration" + strings.TrimSuffix(path, "/"):
			configHits.Add(1)
			_, _ = fmt.Fprintf(w, `{"policy_decision_point":%q,"access_evaluation_endpoint":%q}`, issuer, engine.url+"/access/v1/evaluation")
		case strings.TrimSuffix(path, "/") + "/.well-known/openid-configuration":
			_, _ = fmt.Fprintf(w, `{"issuer":%q,"token_endpoint":%q}`, issuer, strings.TrimSuffix(issuer, "/")+"/token")
		case strings.TrimSuffix(path, "/") + "/token":
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"access_token":"t","token_type":"Bearer","expires_in":60}`)
		}
	}))
	t.Cleanup(web.Close)
	issuer = web.URL + path
	secret, _ := credential.NewSecret("secret")
	a, err := auth.New(config.ZitadelAuthConfig{Issuer: identifier.ZitadelIssuer(issuer), ClientID: "c", ClientSecret: secret})
	if err != nil {
		t.Fatal(err)
	}
	d, err := authzen.New(a, authzen.ZitadelAuthZenConfig{})
	if err != nil {
		t.Fatal(err)
	}
	got, err := d.Evaluate(t.Context(), []authzen.ZitadelEvaluation{question("a")})
	if err != nil || !got[0].Allowed || engine.paths[0] != "/access/v1/evaluation" {
		t.Fatal(got, err, engine.paths)
	}
	if _, err := d.Evaluate(t.Context(), []authzen.ZitadelEvaluation{question("b")}); err != nil {
		t.Fatal(err)
	}
	if configHits.Load() != 1 {
		t.Fatal("the document was read", configHits.Load(), "times")
	}
	two, err := d.Evaluate(t.Context(), []authzen.ZitadelEvaluation{question("a"), question("b")})
	if err != nil || !two[0].Allowed || !two[1].Allowed || engine.paths[len(engine.paths)-1] != "/access/v1/evaluation" {
		t.Fatal(two, err, engine.paths)
	}
}

func TestRefusesTheMetadata(t *testing.T) {
	t.Parallel()
	for name, document := range map[string]func(issuer string) string{
		"other policy decision point": func(string) string {
			return `{"policy_decision_point":"https://other.example","access_evaluation_endpoint":"https://a.example/x"}`
		},
		"no endpoint": func(issuer string) string {
			return fmt.Sprintf(`{"policy_decision_point":%q}`, issuer)
		},
		"plain http endpoint": func(issuer string) string {
			return fmt.Sprintf(`{"policy_decision_point":%q,"access_evaluation_endpoint":"http://pdp.example"}`, issuer)
		},
	} {
		d := discoveryWith(t, document)
		if _, err := d.Evaluate(t.Context(), []authzen.ZitadelEvaluation{question("a")}); !errors.Is(err, failure.CodeConfigInvalid) {
			t.Error(name, err)
		}
	}
}

func TestRefusesTheEndpoint(t *testing.T) {
	t.Parallel()
	a, err := auth.New(testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now())).Config())
	if err != nil {
		t.Fatal(err)
	}
	for _, address := range []string{"http://localhost:x@evil.example.com", "https://a@pdp.example"} {
		if _, err := authzen.New(a, authzen.ZitadelAuthZenConfig{Endpoint: address}); !errors.Is(err, failure.CodeConfigInvalid) {
			t.Error(address, err)
		}
	}
}

func TestRefusesAnAnswerThatIs(t *testing.T) {
	t.Parallel()
	for name, response := range map[string]string{
		"more after the answer": `{"decision":true}{"decision":false}`,
		"too large":             `{"decision":true,"context":"` + strings.Repeat("a", 2<<20) + `"}`,
		"cut off":               `{"decision":true}` + strings.Repeat(" ", 2<<20) + `x`,
	} {
		p := newPDP(t)
		p.response = response
		got, err := decider(t, authzen.ZitadelAuthZenConfig{Endpoint: p.url}).Evaluate(t.Context(), []authzen.ZitadelEvaluation{question("a")})
		if err == nil || got[0].Allowed {
			t.Error(name, got, err)
		}
	}
}

func TestAsksForEveryAnswer(t *testing.T) {
	t.Parallel()
	p := newPDP(t)
	d := decider(t, authzen.ZitadelAuthZenConfig{Endpoint: p.url})
	two := []authzen.ZitadelEvaluation{question("a"), question("b")}
	if got, err := d.EvaluateAll(t.Context(), two); err != nil || !got[0].Allowed || got[1].Allowed || !strings.Contains(p.bodies[0], "execute_all") {
		t.Fatal(got, err, p.bodies)
	}
}

// boundSource is a source of a DPoP-bound token.
type boundSource struct{ sender *proof.ZitadelDPoPSender }

func (boundSource) Token(context.Context) (credential.ZitadelAccessToken, error) {
	return credential.NewAccessToken("at")
}

func (s boundSource) ProofSender() proof.ZitadelProofSender { return s.sender }

func TestSendsTheDPoPSchemeAndAProof(t *testing.T) {
	t.Parallel()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := jose.FromCryptoSigner(key, jose.ES256, "")
	if err != nil {
		t.Fatal(err)
	}
	sender, err := proof.NewDPoPSender(signer, nil)
	if err != nil {
		t.Fatal(err)
	}
	var authorization, signed string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authorization, signed = r.Header.Get("Authorization"), r.Header.Get("DPoP")
		_, _ = io.WriteString(w, `{"decision":true}`)
	}))
	t.Cleanup(s.Close)
	d := decider(t, authzen.ZitadelAuthZenConfig{Endpoint: s.URL, TokenSource: boundSource{sender}})
	got, err := d.Evaluate(t.Context(), []authzen.ZitadelEvaluation{question("a")})
	if err != nil || !got[0].Allowed || authorization != "DPoP at" || signed == "" {
		t.Fatal(got, err, authorization, signed)
	}
}

func TestAnUnreachableDecisionPointAllowsNothing(t *testing.T) {
	t.Parallel()
	d := decider(t, authzen.ZitadelAuthZenConfig{Endpoint: "http://127.0.0.1:1"})
	got, err := d.Evaluate(t.Context(), []authzen.ZitadelEvaluation{question("a")})
	if err == nil || got[0].Allowed {
		t.Fatal(got, err)
	}
}

// discoveryWith serves an application whose decision point publishes the document.
func discoveryWith(t *testing.T, document func(issuer string) string) *authzen.ZitadelAuthZenDecider {
	t.Helper()
	var issuer string
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/authzen-configuration":
			_, _ = io.WriteString(w, document(issuer))
		case "/.well-known/openid-configuration":
			_, _ = fmt.Fprintf(w, `{"issuer":%q,"token_endpoint":%q}`, issuer, issuer+"/token")
		case "/token":
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"access_token":"t","token_type":"Bearer","expires_in":60}`)
		}
	}))
	t.Cleanup(web.Close)
	issuer = web.URL
	secret, _ := credential.NewSecret("secret")
	a, err := auth.New(config.ZitadelAuthConfig{Issuer: identifier.ZitadelIssuer(issuer), ClientID: "c", ClientSecret: secret})
	if err != nil {
		t.Fatal(err)
	}
	d, err := authzen.New(a, authzen.ZitadelAuthZenConfig{})
	if err != nil {
		t.Fatal(err)
	}
	return d
}
