// Package authzen asks a policy decision point with the OpenID AuthZEN
// Authorization API 1.0.
package authzen

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/internal/bridge"
	"go.zitadel.com/auth/internal/fail"
	"go.zitadel.com/auth/internal/wire"
	"go.zitadel.com/auth/permission"
	"go.zitadel.com/auth/proof"
	"go.zitadel.com/auth/token"
)

// ZitadelEntity is a subject or a resource.
type ZitadelEntity struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

// ZitadelEvaluation is one question.
type ZitadelEvaluation struct {
	Subject  ZitadelEntity
	Action   string
	Resource ZitadelEntity
	Context  map[string]any
}

// ZitadelIDEncoding says how types and IDs are written.
type ZitadelIDEncoding string

const (
	// IDEncodingNone writes values as they are. ZITADEL takes them this way.
	IDEncodingNone ZitadelIDEncoding = "none"
	// IDEncodingOpenFGA percent-encodes what an OpenFGA server refuses.
	IDEncodingOpenFGA ZitadelIDEncoding = "openfga"
)

// ZitadelAuthZenConfig configures the decider. All fields are optional.
type ZitadelAuthZenConfig struct {
	// Endpoint is the base address of the decision point. The default is found
	// through the issuer.
	Endpoint string
	// TokenSource gives the token for the decision point. The default is the
	// service token of the application.
	TokenSource    token.ZitadelTokenSource
	MaxEvaluations int
	IDEncoding     ZitadelIDEncoding
	Timeout        time.Duration
}

// ZitadelAuthZenDecider asks a policy decision point. It never caches an
// answer.
type ZitadelAuthZenDecider struct {
	client *http.Client
	issuer string
	config ZitadelAuthZenConfig
	// bound sends a DPoP-bound token with its proof, or is nil.
	bound *http.Client

	mu       sync.Mutex
	one, all string
}

var _ permission.ZitadelDecider = (*ZitadelAuthZenDecider)(nil)

const (
	onePath = "/access/v1/evaluation"
	allPath = "/access/v1/evaluations"
)

func secure(address string) bool {
	u, err := url.Parse(address)
	return err == nil && u.User == nil && wire.Secure(u)
}

// New returns a decider. It makes no call until the first question.
func New(a *auth.ZitadelAuth, cfg ZitadelAuthZenConfig) (*ZitadelAuthZenDecider, error) {
	if a == nil {
		return nil, fail.ConfigInvalid("auth")
	}
	if cfg.MaxEvaluations == 0 {
		cfg.MaxEvaluations = 20
	}
	if cfg.MaxEvaluations < 0 {
		return nil, fail.ConfigInvalid("maxEvaluations")
	}
	switch cfg.IDEncoding {
	case "":
		cfg.IDEncoding = IDEncodingNone
	case IDEncodingNone, IDEncodingOpenFGA:
	default:
		return nil, fail.ConfigInvalid("idEncoding")
	}
	services := bridge.Internals(a).Services
	if cfg.Timeout <= 0 {
		cfg.Timeout = services.Timeout
	}
	if cfg.Endpoint != "" && !secure(cfg.Endpoint) {
		return nil, fail.ConfigInvalid("endpoint")
	}
	if cfg.TokenSource == nil {
		source, err := a.Tokens().Service(nil)
		if err != nil {
			return nil, err
		}
		cfg.TokenSource = source
	}
	client := *services.HTTPClient
	// A redirect would send the token to another place.
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	d := &ZitadelAuthZenDecider{client: &client, issuer: string(a.Config().Issuer), config: cfg}
	if s, ok := cfg.TokenSource.(interface {
		ProofSender() proof.ZitadelProofSender
	}); ok {
		if _, dpop := s.ProofSender().(*proof.ZitadelDPoPSender); dpop {
			bound := client
			var options []token.ZitadelClientOption
			if client.Transport != nil {
				options = append(options, token.WithBaseTransport(client.Transport))
			}
			bound.Transport = token.Client(cfg.TokenSource, options...).Transport
			d.bound = &bound
		}
	}
	if cfg.Endpoint != "" {
		base := strings.TrimSuffix(cfg.Endpoint, "/")
		d.one, d.all = base+onePath, base+allPath
	}
	return d, nil
}

// configurationURL puts the well-known part between the host and the path of
// the identifier of the decision point (AuthZEN 1.0, section 9.2).
func configurationURL(identifier string) (string, error) {
	u, err := url.Parse(identifier)
	if err != nil {
		return "", err
	}
	u.Path = "/.well-known/authzen-configuration" + strings.TrimSuffix(u.Path, "/")
	u.RawPath = ""
	return u.String(), nil
}

// endpoints reads the metadata of the decision point once.
func (d *ZitadelAuthZenDecider) endpoints(ctx context.Context) (string, string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.one != "" {
		return d.one, d.all, nil
	}
	var doc struct {
		One string `json:"access_evaluation_endpoint"`
		All string `json:"access_evaluations_endpoint"`
		PDP string `json:"policy_decision_point"`
	}
	address, err := configurationURL(d.issuer)
	if err != nil {
		return "", "", fail.ConfigInvalid("issuer", failure.Cause(err))
	}
	status, err := d.call(ctx, http.MethodGet, address, "", nil, &doc)
	if err != nil {
		return "", "", fmt.Errorf("authzen: %w", err)
	}
	if status != http.StatusOK {
		return "", "", fmt.Errorf("authzen: no configuration of the decision point (status %d)", status)
	}
	if strings.TrimSuffix(doc.PDP, "/") != strings.TrimSuffix(d.issuer, "/") {
		return "", "", fail.ConfigInvalid("policy_decision_point")
	}
	if !secure(doc.One) || (doc.All != "" && !secure(doc.All)) {
		return "", "", fail.ConfigInvalid("authzen configuration")
	}
	d.one, d.all = doc.One, doc.All
	return d.one, d.all, nil
}

const answerLimit = 1 << 20

func (d *ZitadelAuthZenDecider) call(ctx context.Context, method, address, bearer string, body []byte, into any) (int, error) {
	r, err := http.NewRequestWithContext(ctx, method, address, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	r.Header.Set("Accept", "application/json")
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	client := d.client
	switch {
	case bearer == "":
	case d.bound != nil:
		client = d.bound
	default:
		r.Header.Set("Authorization", "Bearer "+bearer)
	}
	res, err := client.Do(r)
	if err != nil {
		return 0, err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return res.StatusCode, nil
	}
	// A part of a longer answer is no answer.
	raw, err := io.ReadAll(io.LimitReader(res.Body, answerLimit+1))
	if err != nil {
		return res.StatusCode, err
	}
	if len(raw) > answerLimit {
		return res.StatusCode, errors.New("the answer is too long")
	}
	return res.StatusCode, json.Unmarshal(raw, into)
}

func (d *ZitadelAuthZenDecider) encode(value string) string {
	if d.config.IDEncoding != IDEncodingOpenFGA {
		return value
	}
	var b strings.Builder
	for _, c := range value {
		if c == ':' || c == '#' || c == '@' || c == '%' || space(c) {
			for _, octet := range []byte(string(c)) {
				_, _ = fmt.Fprintf(&b, "%%%02X", octet)
			}
			continue
		}
		b.WriteRune(c)
	}
	return b.String()
}

// space is the white space that all libraries encode: that of ECMAScript.
func space(c rune) bool {
	return c == '\ufeff' || c != '\u0085' && unicode.IsSpace(c)
}

type wireEvaluation struct {
	Subject  ZitadelEntity     `json:"subject"`
	Action   map[string]string `json:"action"`
	Resource ZitadelEntity     `json:"resource"`
	Context  map[string]any    `json:"context,omitempty"`
}

func (d *ZitadelAuthZenDecider) wire(q ZitadelEvaluation) wireEvaluation {
	entity := func(e ZitadelEntity) ZitadelEntity { return ZitadelEntity{Type: d.encode(e.Type), ID: d.encode(e.ID)} }
	return wireEvaluation{Subject: entity(q.Subject), Action: map[string]string{"name": q.Action}, Resource: entity(q.Resource), Context: q.Context}
}

type decision struct {
	Decision *bool `json:"decision"`
}

// Evaluate answers questions that all must be allowed, as the MCP endpoint asks
// them: the decision point can stop at the first no, and the questions after it
// are not allowed. Every error means that no question is allowed.
func (d *ZitadelAuthZenDecider) Evaluate(ctx context.Context, questions []ZitadelEvaluation) ([]permission.ZitadelAnswer, error) {
	return d.evaluate(ctx, "deny_on_first_deny", questions)
}

// EvaluateAll answers every question, also the ones after a no. A list of
// entries needs that.
func (d *ZitadelAuthZenDecider) EvaluateAll(ctx context.Context, questions []ZitadelEvaluation) ([]permission.ZitadelAnswer, error) {
	return d.evaluate(ctx, "execute_all", questions)
}

func (d *ZitadelAuthZenDecider) evaluate(ctx context.Context, semantic string, questions []ZitadelEvaluation) ([]permission.ZitadelAnswer, error) {
	answers := make([]permission.ZitadelAnswer, len(questions))
	if len(questions) == 0 {
		return answers, nil
	}
	if len(questions) > d.config.MaxEvaluations {
		return answers, fail.ConfigInvalid("maxEvaluations")
	}
	ctx, cancel := context.WithTimeout(ctx, d.config.Timeout)
	defer cancel()
	one, all, err := d.endpoints(ctx)
	if err != nil {
		return answers, err
	}
	bearer, err := d.config.TokenSource.Token(ctx)
	if err != nil {
		return answers, err
	}
	ask := func(address string, body, into any) (int, error) {
		raw, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		return d.call(ctx, http.MethodPost, address, bearer.Reveal(), raw, into)
	}
	if len(questions) > 1 && all != "" {
		list := make([]wireEvaluation, len(questions))
		for i, q := range questions {
			list[i] = d.wire(q)
		}
		var out struct {
			Evaluations []decision `json:"evaluations"`
		}
		status, err := ask(all, map[string]any{"evaluations": list, "options": map[string]string{"evaluations_semantic": semantic}}, &out)
		switch {
		case err != nil:
			return answers, err
		case status == http.StatusOK:
			n := len(out.Evaluations)
			stopped := semantic == "deny_on_first_deny" && n > 0 && n < len(questions) &&
				out.Evaluations[n-1].Decision != nil && !*out.Evaluations[n-1].Decision
			if n != len(questions) && !stopped {
				return answers, fmt.Errorf("authzen: %d answers for %d questions", n, len(questions))
			}
			for i, e := range out.Evaluations {
				if e.Decision == nil {
					return make([]permission.ZitadelAnswer, len(questions)), fmt.Errorf("authzen: an answer without a decision")
				}
				answers[i].Allowed = *e.Decision
			}
			return answers, nil
		case status != http.StatusNotFound:
			return answers, fmt.Errorf("authzen: status %d", status)
		}
	}
	for i, q := range questions {
		var out decision
		status, err := ask(one, d.wire(q), &out)
		if err != nil {
			return make([]permission.ZitadelAnswer, len(questions)), fmt.Errorf("authzen: %w", err)
		}
		if status != http.StatusOK || out.Decision == nil {
			return make([]permission.ZitadelAnswer, len(questions)), fmt.Errorf("authzen: no decision (status %d)", status)
		}
		answers[i].Allowed = *out.Decision
	}
	return answers, nil
}

// Decide implements permission.ZitadelDecider for actions on objects.
func (d *ZitadelAuthZenDecider) Decide(ctx context.Context, questions []permission.ZitadelQuestion) ([]permission.ZitadelAnswer, error) {
	list := make([]ZitadelEvaluation, len(questions))
	for i, q := range questions {
		action, ok := q.Subject.(permission.ZitadelAction)
		if !ok || q.Object == nil || q.Principal.IsZero() {
			return make([]permission.ZitadelAnswer, len(questions)), fail.ConfigInvalid("decider")
		}
		list[i] = ZitadelEvaluation{
			Subject:  ZitadelEntity{Type: "identity", ID: string(q.Principal.ID())},
			Action:   string(action),
			Resource: ZitadelEntity{Type: q.Object.Type, ID: q.Object.ID},
		}
		if q.Team != "" {
			list[i].Context = map[string]any{"team": string(q.Team)}
		}
	}
	return d.evaluate(ctx, "execute_all", list)
}
