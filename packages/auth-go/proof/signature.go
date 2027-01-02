// Package proof proves that the sender of a request holds a key, and checks
// such proofs.
package proof

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/internal/fail"
	"go.zitadel.com/auth/jose"
	"go.zitadel.com/auth/port"
)

// ZitadelProofSender adds a proof to a request. The nonce is the one that the
// server asked for, or empty.
type ZitadelProofSender interface {
	Prove(request *http.Request, token *credential.ZitadelAccessToken, nonce string) (*http.Request, error)
}

// ZitadelProofChecker checks the proof of a request. The headers are added to
// the answer, also when the check fails.
type ZitadelProofChecker interface {
	Check(request *http.Request, claims jose.ZitadelClaims) (http.Header, error)
}

// ZitadelBindingChecker is a checker that refuses a token whose cnf claim names
// another key than the one of the proof. A token with a cnf claim is accepted
// only when such a checker is in place.
type ZitadelBindingChecker interface {
	ZitadelProofChecker
	ChecksBinding() bool
}

const (
	maxBody  = 1 << 20
	label    = "sig1"
	sigError = "RFC 9421"
	// The names and the size of the signed data are limited, because an
	// attacker writes the list and the data is built before the signature is
	// checked.
	maxComponents = 32
	maxBase       = 64 << 10
)

func invalid() error {
	return failure.New(failure.CodeProofInvalid, failure.Standard(sigError))
}

// ZitadelHTTPSignatureSender signs requests with HTTP message signatures
// (RFC 9421) and a content digest (RFC 9530).
type ZitadelHTTPSignatureSender struct {
	signer jose.ZitadelSigner
	tag    string
	clock  func() time.Time
}

// ZitadelSignatureOption changes a sender.
type ZitadelSignatureOption func(*ZitadelHTTPSignatureSender)

// WithTag names the purpose of the signatures.
func WithTag(tag string) ZitadelSignatureOption {
	return func(s *ZitadelHTTPSignatureSender) { s.tag = tag }
}

// WithSenderClock sets the clock of the created parameter.
func WithSenderClock(clock func() time.Time) ZitadelSignatureOption {
	return func(s *ZitadelHTTPSignatureSender) { s.clock = clock }
}

var httpAlgorithms = map[string]string{
	jose.RS256: "rsa-v1_5-sha256",
	jose.ES256: "ecdsa-p256-sha256", jose.ES384: "ecdsa-p384-sha384", jose.EdDSA: "ed25519",
}

// NewHTTPSignatureSender needs a key with an algorithm that RFC 9421 names.
func NewHTTPSignatureSender(signer jose.ZitadelSigner, opts ...ZitadelSignatureOption) (*ZitadelHTTPSignatureSender, error) {
	if signer == nil || httpAlgorithms[signer.PublicKey().Algorithm] == "" {
		return nil, fail.ConfigInvalid("signer")
	}
	s := &ZitadelHTTPSignatureSender{signer: signer, clock: time.Now}
	for _, o := range opts {
		o(s)
	}
	return s, nil
}

// body reads the body and leaves it readable.
func body(r *http.Request) ([]byte, error) {
	if r.Body == nil || r.Body == http.NoBody {
		return nil, nil
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
	_ = r.Body.Close()
	if err != nil || len(data) > maxBody {
		return nil, invalid()
	}
	r.Body = io.NopCloser(bytes.NewReader(data))
	r.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(data)), nil }
	return data, nil
}

// hasBody reports the methods whose body is signed also when it is empty.
func hasBody(method string) bool {
	return method == http.MethodPost || method == http.MethodPut || method == http.MethodPatch
}

func digest(data []byte) string {
	sum := sha256.Sum256(data)
	return "sha-256=:" + base64.StdEncoding.EncodeToString(sum[:]) + ":"
}

// target is the full address of a request, on the client or the server side.
func target(r *http.Request) (authority, path, query string) {
	authority = r.Host
	if authority == "" {
		authority = r.URL.Host
	}
	path = r.URL.EscapedPath()
	if path == "" {
		path = "/"
	}
	return strings.ToLower(authority), path, "?" + r.URL.RawQuery
}

func component(r *http.Request, name string) (string, bool) {
	authority, path, query := target(r)
	switch name {
	case "@method":
		return r.Method, true
	case "@authority":
		return authority, true
	case "@path":
		return path, true
	case "@query":
		return query, true
	}
	if strings.HasPrefix(name, "@") {
		return "", false
	}
	values := r.Header.Values(name)
	if len(values) == 0 {
		return "", false
	}
	size := 0
	trimmed := make([]string, len(values))
	for i, v := range values {
		trimmed[i] = strings.TrimSpace(v)
		if size += len(trimmed[i]) + 2; size > maxBase {
			return "", false
		}
	}
	values = trimmed
	return strings.Join(values, ", "), true
}

func base(r *http.Request, names []string, params string) ([]byte, bool) {
	var b strings.Builder
	for _, name := range names {
		value, ok := component(r, name)
		if !ok {
			return nil, false
		}
		if b.Len()+len(value) > maxBase {
			return nil, false
		}
		b.WriteString(strconv.Quote(name) + ": " + value + "\n")
	}
	if b.Len()+len(params) > maxBase {
		return nil, false
	}
	b.WriteString(`"@signature-params": ` + params)
	return []byte(b.String()), true
}

// Prove returns a copy of the request with Content-Digest, Signature-Input and
// Signature. It signs the method, the address, the token and the body.
func (s *ZitadelHTTPSignatureSender) Prove(request *http.Request, token *credential.ZitadelAccessToken, nonce string) (*http.Request, error) {
	r := request.Clone(request.Context())
	data, err := body(request)
	if err != nil {
		return nil, err
	}
	if request.GetBody != nil {
		if r.Body, err = request.GetBody(); err != nil {
			return nil, invalid()
		}
	}
	// A checker knows the public address without a default port.
	if r.Host == "" {
		r.Host = r.URL.Host
	}
	switch r.URL.Scheme {
	case "https":
		r.Host = strings.TrimSuffix(r.Host, ":443")
	case "http":
		r.Host = strings.TrimSuffix(r.Host, ":80")
	}
	names := []string{"@method", "@authority", "@path", "@query"}
	if token != nil {
		r.Header.Set("Authorization", "Bearer "+token.Reveal())
		names = append(names, "authorization")
	}
	if data != nil || hasBody(r.Method) {
		r.Header.Set("Content-Digest", digest(data))
		names = append(names, "content-digest")
	}
	quoted := make([]string, len(names))
	for i, n := range names {
		quoted[i] = strconv.Quote(n)
	}
	key := s.signer.PublicKey()
	params := "(" + strings.Join(quoted, " ") + ");created=" + strconv.FormatInt(s.clock().Unix(), 10) +
		";keyid=" + strconv.Quote(string(key.KeyID)) + ";alg=" + strconv.Quote(httpAlgorithms[key.Algorithm])
	if nonce == "" {
		// Two equal requests of the same second are two proofs, not a replay.
		nonce = rand.Text()
	}
	params += ";nonce=" + strconv.Quote(nonce)
	if s.tag != "" {
		params += ";tag=" + strconv.Quote(s.tag)
	}
	signed, ok := base(r, names, params)
	if !ok {
		return nil, failure.New(failure.CodeCredentialFailed, failure.Standard(sigError))
	}
	signature, err := s.signer.Sign(r.Context(), signed)
	if err != nil {
		return nil, failure.New(failure.CodeCredentialFailed, failure.Cause(err))
	}
	r.Header.Set("Signature-Input", label+"="+params)
	r.Header.Set("Signature", label+"=:"+base64.StdEncoding.EncodeToString(signature)+":")
	return r, nil
}

// ZitadelHTTPSignatureChecker checks HTTP message signatures.
type ZitadelHTTPSignatureChecker struct {
	keys       []jose.ZitadelPublicKey
	algorithms jose.ZitadelStandardAlgorithms
	clock      func() time.Time
	maxAge     time.Duration
	replay     *ZitadelReplayGuard
}

// ZitadelCheckerOption changes a checker.
type ZitadelCheckerOption func(*ZitadelHTTPSignatureChecker)

// WithMaxAge sets how old a signature can be. The default is one minute.
func WithMaxAge(d time.Duration) ZitadelCheckerOption {
	return func(c *ZitadelHTTPSignatureChecker) { c.maxAge = d }
}

// WithReplayGuard replaces the cache that refuses a signature that was used
// before, which is in memory by default.
func WithReplayGuard(g ZitadelReplayGuard) ZitadelCheckerOption {
	return func(c *ZitadelHTTPSignatureChecker) { c.replay = &g }
}

// ChecksBinding reports that Check compares the cnf claim with the key.
func (c *ZitadelHTTPSignatureChecker) ChecksBinding() bool { return true }

// bound reports whether the claims allow the key: without a cnf claim every key
// of the checker, with one only the key with that thumbprint.
func bound(claims jose.ZitadelClaims, key jose.ZitadelPublicKey) bool {
	value, ok := claims["cnf"]
	if !ok {
		return true
	}
	cnf, _ := value.(map[string]any)
	want, _ := cnf["jkt"].(string)
	got, err := jose.Thumbprint(key)
	return err == nil && want != "" && want == string(got)
}

// NewHTTPSignatureChecker needs the keys of the accepted senders.
func NewHTTPSignatureChecker(keys []jose.ZitadelPublicKey, clock func() time.Time, opts ...ZitadelCheckerOption) (*ZitadelHTTPSignatureChecker, error) {
	if len(keys) == 0 || clock == nil {
		return nil, fail.ConfigInvalid("keys")
	}
	c := &ZitadelHTTPSignatureChecker{keys: append([]jose.ZitadelPublicKey(nil), keys...),
		algorithms: jose.StandardAlgorithms(), clock: clock, maxAge: time.Minute}
	// Replay protection is on. Several servers need WithReplayGuard with a
	// shared cache.
	guard := NewReplayGuard(port.NewMemoryCache(clock, 0))
	c.replay = &guard
	for _, o := range opts {
		o(c)
	}
	return c, nil
}

type input struct {
	raw    string
	names  []string
	params map[string]string
}

func parseInput(value string) (input, bool) {
	raw, ok := strings.CutPrefix(value, label+"=")
	if !ok || !strings.HasPrefix(raw, "(") {
		return input{}, false
	}
	list, rest, ok := strings.Cut(raw[1:], ")")
	if !ok {
		return input{}, false
	}
	in := input{raw: raw, params: map[string]string{}}
	// A header is named without regard to case, so each name is taken once.
	seen := map[string]bool{}
	for item := range strings.FieldsSeq(list) {
		name, err := strconv.Unquote(item)
		if err != nil || len(in.names) == maxComponents || seen[strings.ToLower(name)] {
			return input{}, false
		}
		seen[strings.ToLower(name)] = true
		in.names = append(in.names, name)
	}
	for item := range strings.SplitSeq(strings.TrimPrefix(rest, ";"), ";") {
		name, v, ok := strings.Cut(item, "=")
		if !ok {
			return input{}, false
		}
		if unquoted, err := strconv.Unquote(v); err == nil {
			v = unquoted
		}
		in.params[name] = v
	}
	return in, true
}

// Check verifies the signature. It must cover the method, the address, the
// token and the digest of the body, which POST, PUT and PATCH need also when it
// is empty. A multipart body is refused.
func (c *ZitadelHTTPSignatureChecker) Check(r *http.Request, claims jose.ZitadelClaims) (http.Header, error) {
	in, ok := parseInput(r.Header.Get("Signature-Input"))
	if !ok {
		return nil, failure.New(failure.CodeProofInvalid, failure.Standard(sigError))
	}
	covered := map[string]bool{}
	for _, n := range in.names {
		covered[n] = true
	}
	// The parts of a form are read by others than this check.
	media := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type")))
	if strings.HasPrefix(media, "multipart/") {
		return nil, invalid()
	}
	data, err := body(r)
	if err != nil {
		return nil, err
	}
	required := []string{"@method", "@authority", "@path", "@query"}
	if r.Header.Get("Authorization") != "" {
		required = append(required, "authorization")
	}
	// An empty body counts too, so that nobody can take a signed body away.
	if len(data) > 0 || hasBody(r.Method) || covered["content-digest"] || r.Header.Get("Content-Digest") != "" {
		required = append(required, "content-digest")
		if r.Header.Get("Content-Digest") != digest(data) {
			return nil, invalid()
		}
	}
	for _, n := range required {
		if !covered[n] {
			return nil, invalid()
		}
	}
	// ParseUint takes digits only, without a sign.
	seconds, err := strconv.ParseUint(in.params["created"], 10, 63)
	created := int64(seconds)
	age := c.clock().Sub(time.Unix(created, 0))
	if err != nil || age > c.maxAge || age < -c.maxAge {
		return nil, invalid()
	}
	// The signer can end its signature earlier (RFC 9421 section 2.3).
	if text, found := in.params["expires"]; found {
		expires, err := strconv.ParseInt(text, 10, 64)
		if err != nil || c.clock().After(time.Unix(expires, 0)) {
			return nil, invalid()
		}
	}
	encoded, ok := strings.CutPrefix(r.Header.Get("Signature"), label+"=:")
	// The padding can be left out.
	encoded = strings.TrimSuffix(encoded, ":")
	encoding := base64.StdEncoding
	if len(encoded)%4 != 0 {
		encoding = base64.RawStdEncoding
	}
	signature, err := encoding.DecodeString(encoded)
	if !ok || err != nil {
		return nil, invalid()
	}
	signed, ok := base(r, in.names, in.raw)
	if !ok {
		return nil, invalid()
	}
	for _, key := range c.keys {
		if in.params["keyid"] != "" && string(key.KeyID) != in.params["keyid"] {
			continue
		}
		algorithm, found := c.algorithms.Find(key.Algorithm)
		if !found || algorithm.Verify(key, signed, signature) != nil || !bound(claims, key) {
			continue
		}
		if c.replay != nil {
			// The signed data, not the signature: an ECDSA signature has a second valid form.
			// The entry must outlive the last moment at which the signature is fresh.
			first, err := c.replay.First(r.Context(), "signature", string(signed), 2*c.maxAge+time.Second)
			if err != nil {
				return nil, err
			}
			if !first {
				return nil, failure.New(failure.CodeProofRepeated, failure.Standard(sigError))
			}
		}
		return nil, nil
	}
	return nil, invalid()
}

var (
	_ ZitadelProofSender  = (*ZitadelHTTPSignatureSender)(nil)
	_ ZitadelProofChecker = (*ZitadelHTTPSignatureChecker)(nil)
)
