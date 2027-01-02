// Package binding decides how a token was sent and whether that fits the key
// that it is bound to. The resource guard, the API guards and the MCP endpoint
// share it.
package binding

import (
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/jose"
	"go.zitadel.com/auth/proof"
)

// The schemes of the Authorization header.
const (
	Bearer = "Bearer"
	DPoP   = "DPoP"
)

// Token reads the access token and its scheme. An empty scheme means no token.
// Two headers, or a token in the query, are an error.
func Token(r *http.Request) (token, scheme string, err error) {
	invalid := failure.New(failure.CodeTokenInvalid, failure.Server("invalid_request", ""))
	if r.URL.Query().Has("access_token") {
		return "", Bearer, invalid
	}
	values := r.Header.Values("Authorization")
	if len(values) == 0 {
		return "", "", nil
	}
	if len(values) > 1 {
		return "", Bearer, invalid
	}
	name, value, _ := strings.Cut(values[0], " ")
	switch {
	case strings.EqualFold(name, Bearer):
		scheme = Bearer
	case strings.EqualFold(name, DPoP):
		scheme = DPoP
	default:
		return "", "", nil
	}
	value = strings.TrimSpace(value)
	if value == "" || strings.ContainsAny(value, " ,") {
		return "", scheme, invalid
	}
	return value, scheme, nil
}

// Carries reports whether the request names a token scheme. Such a request is
// decided by its token alone, also when the token is malformed.
func Carries(r *http.Request) bool {
	return slices.ContainsFunc(r.Header.Values("Authorization"), func(value string) bool {
		name, _, _ := strings.Cut(strings.TrimSpace(value), " ")
		return strings.EqualFold(name, Bearer) || strings.EqualFold(name, DPoP)
	})
}

// SchemeChecker is a checker of proofs that come with the DPoP scheme.
type SchemeChecker interface {
	proof.ZitadelBindingChecker
	Algorithms() []string
	AllowBearer() bool
}

// Scheme returns the first DPoP checker.
func Scheme(checkers []proof.ZitadelProofChecker) (SchemeChecker, bool) {
	for _, c := range checkers {
		if s, ok := c.(SchemeChecker); ok && s.ChecksBinding() {
			return s, true
		}
	}
	return nil, false
}

// AllowsBearer reports whether a token can come with Bearer at all.
func AllowsBearer(checkers []proof.ZitadelProofChecker) bool {
	return !slices.ContainsFunc(checkers, func(c proof.ZitadelProofChecker) bool {
		s, ok := c.(SchemeChecker)
		return ok && !s.AllowBearer()
	})
}

// Refusal is why a token was not accepted.
type Refusal struct {
	// Status is 401, 503 when the check could not be done, or 429 when the
	// caller holds too many unexpired proofs.
	Status int
	// Name is the error of the challenge.
	Name  string
	Code  failure.ZitadelErrorCode
	Cause error
}

// Public returns the request as sent to the public address of the API, so that
// no checker reads it from the Host header.
func Public(r *http.Request, address *url.URL) *http.Request {
	out := r.WithContext(r.Context())
	u := *r.URL
	u.Scheme, u.Host = address.Scheme, address.Host
	out.URL = &u
	// A client names no default port in the Host header that it signs.
	out.Host = address.Host
	switch address.Scheme {
	case "https":
		out.Host = strings.TrimSuffix(out.Host, ":443")
	case "http":
		out.Host = strings.TrimSuffix(out.Host, ":80")
	}
	return out
}

// Check checks the proofs of a verified token that came with the scheme. The
// header is added to the answer, also after a refusal.
func Check(r *http.Request, scheme string, claims jose.ZitadelClaims, checkers []proof.ZitadelProofChecker) (http.Header, *Refusal) {
	header := http.Header{}
	refuse := func(name string) (http.Header, *Refusal) {
		return header, &Refusal{Status: http.StatusUnauthorized, Name: name, Code: failure.CodeProofInvalid}
	}
	_, hasScheme := Scheme(checkers)
	cnf, confirmed := claims["cnf"]
	switch {
	case scheme == DPoP:
		members, _ := cnf.(map[string]any)
		if jkt, _ := members["jkt"].(string); !hasScheme || jkt == "" {
			return refuse("invalid_token")
		}
	// A token that is bound to a key is worthless without a check of that key.
	case confirmed && (hasScheme || !slices.ContainsFunc(checkers, binds)):
		return refuse("invalid_token")
	case hasScheme && !AllowsBearer(checkers):
		return refuse("invalid_token")
	}
	for _, checker := range checkers {
		if _, ok := checker.(SchemeChecker); ok && scheme != DPoP {
			continue
		}
		added, err := checker.Check(r, claims)
		for name, values := range added {
			header[name] = append(header[name], values...)
		}
		if err != nil {
			return header, refusal(scheme, err)
		}
	}
	return header, nil
}

func refusal(scheme string, err error) *Refusal {
	code := failure.CodeOf(err)
	if code == "" {
		code = failure.CodeProofInvalid
	}
	out := &Refusal{Status: http.StatusUnauthorized, Name: "invalid_token", Code: code, Cause: err}
	switch code {
	case failure.CodeProofLimitReached:
		out.Status = http.StatusTooManyRequests
	case failure.CodeStoreUnavailable, failure.CodeServerUnavailable:
		out.Status = http.StatusServiceUnavailable
	}
	if e, ok := errors.AsType[*failure.ZitadelAuthError](err); ok && scheme == DPoP && e.ServerError != "" {
		out.Name = e.ServerError
	}
	return out
}

func binds(c proof.ZitadelProofChecker) bool {
	b, ok := c.(proof.ZitadelBindingChecker)
	return ok && b.ChecksBinding()
}

// Challenges are the challenges of an API with these checkers. The one of the
// scheme that was used comes first and carries the error. An API that needs
// DPoP has no Bearer challenge.
func Challenges(c failure.ZitadelChallenge, scheme string, checkers []proof.ZitadelProofChecker) []failure.ZitadelChallenge {
	s, ok := Scheme(checkers)
	if !ok {
		c.Scheme = Bearer
		return []failure.ZitadelChallenge{c}
	}
	dpop := c
	dpop.Scheme, dpop.Algs = DPoP, s.Algorithms()
	if !AllowsBearer(checkers) {
		return []failure.ZitadelChallenge{dpop}
	}
	bearer := c
	bearer.Scheme = Bearer
	if scheme == DPoP {
		bearer.Error, bearer.ErrorDescription = "", ""
		return []failure.ZitadelChallenge{dpop, bearer}
	}
	dpop.Error, dpop.ErrorDescription = "", ""
	return []failure.ZitadelChallenge{bearer, dpop}
}
