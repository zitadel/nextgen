// Package authorize builds the login request and reads the answer. Each
// standard is one step.
package authorize

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/internal/fail"
)

// ZitadelAssurance says how strong and how recent a login must be.
type ZitadelAssurance struct {
	// MFA asks for two factors.
	MFA bool
	// MaxAge is the longest time since the login. Zero means no limit.
	MaxAge time.Duration
	// ACRValues are the classes of login that are asked for.
	ACRValues []string
}

type wireAssurance struct {
	MFA           bool     `json:"mfa,omitempty"`
	MaxAgeSeconds int64    `json:"maxAgeSeconds,omitempty"`
	ACRValues     []string `json:"acrValues,omitempty"`
}

// MarshalJSON writes the form that all libraries share, with whole seconds.
func (a ZitadelAssurance) MarshalJSON() ([]byte, error) {
	return json.Marshal(wireAssurance{MFA: a.MFA, MaxAgeSeconds: int64(a.MaxAge / time.Second), ACRValues: a.ACRValues})
}

// UnmarshalJSON reads the shared form.
func (a *ZitadelAssurance) UnmarshalJSON(data []byte) error {
	var w wireAssurance
	if err := json.Unmarshal(data, &w); err != nil {
		return err
	}
	a.MFA, a.MaxAge, a.ACRValues = w.MFA, time.Duration(w.MaxAgeSeconds)*time.Second, w.ACRValues
	return nil
}

// IsZero reports whether nothing is required.
func (a ZitadelAssurance) IsZero() bool { return !a.MFA && a.MaxAge == 0 && len(a.ACRValues) == 0 }

// Met checks the login of a session or token.
func (a ZitadelAssurance) Met(acr string, amr []string, authTime time.Time, mfaValues []string, now time.Time, leeway time.Duration) bool {
	if a.MFA && !slices.Contains(mfaValues, acr) && !slices.Contains(amr, "mfa") {
		return false
	}
	if len(a.ACRValues) > 0 && !slices.Contains(a.ACRValues, acr) {
		return false
	}
	return a.MaxAge <= 0 || !authTime.IsZero() && now.Sub(authTime) <= a.MaxAge+leeway
}

// ZitadelAuthorizeRequest is the request to the login page. State, Nonce and
// Verifier are kept in the login attempt and never leave the browser cookie in
// clear.
type ZitadelAuthorizeRequest struct {
	Params   url.Values
	State    string
	Nonce    string
	Verifier string
}

// ZitadelAuthorizeAnswer is the answer in the callback, with the values of the
// login attempt that it must match.
type ZitadelAuthorizeAnswer struct {
	Params   url.Values
	State    string
	Nonce    string
	Verifier string
	Issuer   identifier.ZitadelIssuer
	// IssuerRequired is true when the server says that it sends iss.
	IssuerRequired bool
}

// ZitadelAuthorizeStep changes the request or checks the answer.
type ZitadelAuthorizeStep interface {
	Prepare(ctx context.Context, request ZitadelAuthorizeRequest) (ZitadelAuthorizeRequest, error)
	Accept(ctx context.Context, answer ZitadelAuthorizeAnswer) (ZitadelAuthorizeAnswer, error)
}

func random(r io.Reader) (string, error) {
	var b [32]byte
	if _, err := io.ReadFull(r, b[:]); err != nil {
		return "", fail.ConfigInvalid("random", failure.Cause(err))
	}
	return base64.RawURLEncoding.EncodeToString(b[:]), nil
}

// ZitadelStateStep adds and checks the state and the nonce.
type ZitadelStateStep struct{ random io.Reader }

// NewStateStep needs a crypto-safe random source.
func NewStateStep(r io.Reader) ZitadelStateStep { return ZitadelStateStep{random: r} }

// Prepare sets state and nonce.
func (s ZitadelStateStep) Prepare(_ context.Context, r ZitadelAuthorizeRequest) (ZitadelAuthorizeRequest, error) {
	var err error
	if r.State, err = random(s.random); err != nil {
		return r, err
	}
	if r.Nonce, err = random(s.random); err != nil {
		return r, err
	}
	r.Params.Set("state", r.State)
	r.Params.Set("nonce", r.Nonce)
	return r, nil
}

// Accept compares the state in constant time.
func (ZitadelStateStep) Accept(_ context.Context, a ZitadelAuthorizeAnswer) (ZitadelAuthorizeAnswer, error) {
	got := a.Params.Get("state")
	if a.State == "" || subtle.ConstantTimeCompare([]byte(got), []byte(a.State)) != 1 {
		return a, failure.New(failure.CodeCallbackInvalid)
	}
	return a, nil
}

// ZitadelPKCEStep is RFC 7636 with S256.
type ZitadelPKCEStep struct{ random io.Reader }

// NewPKCEStep needs a crypto-safe random source.
func NewPKCEStep(r io.Reader) ZitadelPKCEStep { return ZitadelPKCEStep{random: r} }

// Challenge returns the S256 challenge of a verifier.
func Challenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// Prepare creates the verifier and sends its challenge.
func (s ZitadelPKCEStep) Prepare(_ context.Context, r ZitadelAuthorizeRequest) (ZitadelAuthorizeRequest, error) {
	v, err := random(s.random)
	if err != nil {
		return r, err
	}
	r.Verifier = v
	r.Params.Set("code_challenge", Challenge(v))
	r.Params.Set("code_challenge_method", "S256")
	return r, nil
}

// Accept needs the verifier of the attempt.
func (ZitadelPKCEStep) Accept(_ context.Context, a ZitadelAuthorizeAnswer) (ZitadelAuthorizeAnswer, error) {
	if a.Verifier == "" {
		return a, failure.New(failure.CodeCallbackInvalid)
	}
	return a, nil
}

// ZitadelIssuerStep checks which server answered (RFC 9207).
type ZitadelIssuerStep struct{}

// NewIssuerStep builds the step.
func NewIssuerStep() ZitadelIssuerStep { return ZitadelIssuerStep{} }

// Prepare changes nothing.
func (ZitadelIssuerStep) Prepare(_ context.Context, r ZitadelAuthorizeRequest) (ZitadelAuthorizeRequest, error) {
	return r, nil
}

// Accept compares iss character for character.
func (ZitadelIssuerStep) Accept(_ context.Context, a ZitadelAuthorizeAnswer) (ZitadelAuthorizeAnswer, error) {
	if (a.IssuerRequired || a.Params.Has("iss")) && a.Params.Get("iss") != string(a.Issuer) {
		return a, failure.New(failure.CodeIssuerMismatch, failure.Standard("RFC 9207"))
	}
	return a, nil
}

// ZitadelResourceStep names the APIs of the login (RFC 8707).
type ZitadelResourceStep struct {
	resources []identifier.ZitadelResourceURL
}

// NewResourceStep keeps a copy of the resources.
func NewResourceStep(resources ...identifier.ZitadelResourceURL) ZitadelResourceStep {
	return ZitadelResourceStep{resources: append([]identifier.ZitadelResourceURL(nil), resources...)}
}

// Prepare adds one resource parameter for each API.
func (s ZitadelResourceStep) Prepare(_ context.Context, r ZitadelAuthorizeRequest) (ZitadelAuthorizeRequest, error) {
	for _, resource := range s.resources {
		r.Params.Add("resource", string(resource))
	}
	return r, nil
}

// Accept changes nothing.
func (ZitadelResourceStep) Accept(_ context.Context, a ZitadelAuthorizeAnswer) (ZitadelAuthorizeAnswer, error) {
	return a, nil
}

// ZitadelAssuranceStep sends max_age and acr_values.
type ZitadelAssuranceStep struct {
	assurance ZitadelAssurance
	mfaValues []string
}

// NewAssuranceStep asks for the assurance. The MFA values are sent when MFA is
// required and no ACR value is named.
func NewAssuranceStep(a ZitadelAssurance, mfaValues []string) ZitadelAssuranceStep {
	return ZitadelAssuranceStep{assurance: a, mfaValues: append([]string(nil), mfaValues...)}
}

// Prepare adds the parameters. max_age is in whole seconds.
func (s ZitadelAssuranceStep) Prepare(_ context.Context, r ZitadelAuthorizeRequest) (ZitadelAuthorizeRequest, error) {
	if s.assurance.MaxAge > 0 {
		r.Params.Set("max_age", strconv.FormatInt(int64(s.assurance.MaxAge/time.Second), 10))
	}
	values := s.assurance.ACRValues
	if len(values) == 0 && s.assurance.MFA {
		values = s.mfaValues
	}
	if len(values) > 0 {
		r.Params.Set("acr_values", strings.Join(values, " "))
	}
	return r, nil
}

// Accept changes nothing. The ID token is checked by the login.
func (ZitadelAssuranceStep) Accept(_ context.Context, a ZitadelAuthorizeAnswer) (ZitadelAuthorizeAnswer, error) {
	return a, nil
}

var (
	_ ZitadelAuthorizeStep = ZitadelStateStep{}
	_ ZitadelAuthorizeStep = ZitadelPKCEStep{}
	_ ZitadelAuthorizeStep = ZitadelIssuerStep{}
	_ ZitadelAuthorizeStep = ZitadelResourceStep{}
	_ ZitadelAuthorizeStep = ZitadelAssuranceStep{}
)
