package proof

import (
	"cmp"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	gojose "github.com/go-jose/go-jose/v4"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/internal/fail"
	"go.zitadel.com/auth/jose"
)

const (
	dpopHeader = "DPoP"
	dpopNonce  = "DPoP-Nonce"
	dpopType   = "dpop+jwt"
	dpopScheme = "DPoP"
	// maxDPoPWindow is the most the MCP DPoP profile allows.
	maxDPoPWindow = 5 * time.Minute
	// maxDPoPProof bounds a proof. One with an RSA key of 4096 bits fits.
	maxDPoPProof = 4 << 10
	noncePurpose = "dpop-nonce"
	// The error names of RFC 9449.
	dpopInvalidProof = "invalid_dpop_proof"
	dpopInvalidToken = "invalid_token"
	dpopUseNonce     = "use_dpop_nonce"
)

// ZitadelDPoPSender signs a DPoP proof for each request (RFC 9449).
type ZitadelDPoPSender struct {
	signer jose.ZitadelSigner
	jwk    json.RawMessage
	print  jose.ZitadelThumbprint
	clock  func() time.Time
}

// NewDPoPSender needs an ES256 or EdDSA key, which the tokens are bound to. A
// nil clock is the clock of the system.
func NewDPoPSender(signer jose.ZitadelSigner, clock func() time.Time) (*ZitadelDPoPSender, error) {
	invalid := fail.ConfigInvalid("dpop")
	if signer == nil {
		return nil, invalid
	}
	public := signer.PublicKey()
	if public.Algorithm != jose.ES256 && public.Algorithm != jose.EdDSA {
		return nil, invalid
	}
	key := gojose.JSONWebKey{Key: public.Key}
	if !key.Valid() || !key.IsPublic() {
		return nil, invalid
	}
	jwk, err := key.MarshalJSON()
	if err != nil {
		return nil, invalid
	}
	print, err := jose.Thumbprint(public)
	if err != nil {
		return nil, err
	}
	if clock == nil {
		clock = time.Now
	}
	return &ZitadelDPoPSender{signer: signer, jwk: jwk, print: print, clock: clock}, nil
}

// Thumbprint is the fingerprint of the key, which bound tokens carry as
// cnf.jkt.
func (s *ZitadelDPoPSender) Thumbprint() jose.ZitadelThumbprint { return s.print }

// Algorithm is the signature algorithm of the proofs.
func (s *ZitadelDPoPSender) Algorithm() string { return s.signer.PublicKey().Algorithm }

// Prove returns a copy of the request with a DPoP header, and with a token also
// the Authorization header of the DPoP scheme. A token request has no token.
func (s *ZitadelDPoPSender) Prove(request *http.Request, token *credential.ZitadelAccessToken, nonce string) (*http.Request, error) {
	address := *request.URL
	if request.Host != "" {
		address.Host = request.Host
	}
	claims := map[string]any{
		"htm": cmp.Or(request.Method, http.MethodGet), "htu": canonicalTarget(&address),
		"iat": s.clock().Unix(), "jti": rand.Text(),
	}
	if nonce != "" {
		claims["nonce"] = nonce
	}
	if token != nil {
		claims["ath"] = tokenHash(token.Reveal())
	}
	signed, err := jose.Sign(request.Context(), s.signer, map[string]any{"typ": dpopType, "jwk": s.jwk}, claims)
	if err != nil {
		return nil, err
	}
	out := request.Clone(request.Context())
	out.Header.Set(dpopHeader, signed)
	if token != nil {
		out.Header.Set("Authorization", dpopScheme+" "+token.Reveal())
	}
	return out, nil
}

func tokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// canonicalTarget is an address as two addresses of one resource compare equal
// (RFC 3986 6.2.2 and 6.2.3): scheme and host in lower case, no default port,
// "/" for an empty path, and one way to escape each segment, so that an escaped
// slash stays apart from a slash. Query and fragment go (RFC 9449 4.3).
func canonicalTarget(u *url.URL) string {
	scheme, host := strings.ToLower(u.Scheme), strings.ToLower(u.Host)
	switch scheme {
	case "https":
		host = strings.TrimSuffix(host, ":443")
	case "http":
		host = strings.TrimSuffix(host, ":80")
	}
	segments := strings.Split(u.EscapedPath(), "/")
	for i, segment := range segments {
		if decoded, err := url.PathUnescape(segment); err == nil {
			segments[i] = url.PathEscape(decoded)
		}
	}
	return scheme + "://" + host + cmp.Or(strings.Join(segments, "/"), "/")
}

// ZitadelDPoPChecker checks DPoP proofs (RFC 9449 4.3).
type ZitadelDPoPChecker struct {
	replay      ZitadelReplayGuard
	clock       func() time.Time
	algorithms  []string
	accepted    jose.ZitadelStandardAlgorithms
	window      time.Duration
	nonce       *credential.ZitadelSealer
	allowBearer bool
}

// ZitadelDPoPOption changes a DPoP checker.
type ZitadelDPoPOption func(*ZitadelDPoPChecker)

// WithDPoPAlgorithms sets the accepted algorithms of proofs. The default is
// RS256, PS256, ES256, ES384 and EdDSA.
func WithDPoPAlgorithms(names ...string) ZitadelDPoPOption {
	return func(c *ZitadelDPoPChecker) { c.algorithms = slices.Clone(names) }
}

// WithWindow sets how far iat can be from now. The default, and the most, is
// five minutes.
func WithWindow(d time.Duration) ZitadelDPoPOption {
	return func(c *ZitadelDPoPChecker) { c.window = d }
}

// WithNonce needs a nonce of this server in each proof. The sealer makes it, so
// servers need no shared state for it.
func WithNonce(sealer credential.ZitadelSealer) ZitadelDPoPOption {
	return func(c *ZitadelDPoPChecker) { c.nonce = &sealer }
}

// WithAllowBearer also accepts tokens that are bound to no key, sent with
// Bearer. A bound token is never accepted with Bearer.
func WithAllowBearer() ZitadelDPoPOption {
	return func(c *ZitadelDPoPChecker) { c.allowBearer = true }
}

// NewDPoPChecker needs a replay guard, which several servers must share, and
// the clock.
func NewDPoPChecker(replay ZitadelReplayGuard, clock func() time.Time, opts ...ZitadelDPoPOption) (*ZitadelDPoPChecker, error) {
	if replay.cache == nil || clock == nil {
		return nil, fail.ConfigInvalid("replayGuard")
	}
	c := &ZitadelDPoPChecker{replay: replay, clock: clock, window: maxDPoPWindow,
		algorithms: []string{jose.RS256, jose.PS256, jose.ES256, jose.ES384, jose.EdDSA}}
	for _, o := range opts {
		o(c)
	}
	if c.window <= 0 || c.window > maxDPoPWindow {
		return nil, fail.ConfigInvalid("window")
	}
	if c.nonce != nil && c.nonce.IsZero() {
		return nil, fail.ConfigInvalid("nonce")
	}
	if len(c.algorithms) == 0 {
		return nil, fail.ConfigInvalid("algorithms")
	}
	standard := jose.StandardAlgorithms()
	for _, name := range c.algorithms {
		a, ok := standard.Find(name)
		if !ok {
			return nil, fail.ConfigInvalid("algorithms")
		}
		c.accepted = append(c.accepted, a)
	}
	return c, nil
}

// ChecksBinding reports that Check compares the cnf claim with the key.
func (c *ZitadelDPoPChecker) ChecksBinding() bool { return true }

// Algorithms are the accepted algorithms of proofs.
func (c *ZitadelDPoPChecker) Algorithms() []string { return slices.Clone(c.algorithms) }

// AllowBearer reports that tokens bound to no key pass with Bearer.
func (c *ZitadelDPoPChecker) AllowBearer() bool { return c.allowBearer }

// refuseDPoP is a refusal with the error name that the challenge tells.
func refuseDPoP(code failure.ZitadelErrorCode, name string) error {
	return failure.New(code, failure.Server(name, ""), failure.Standard("RFC 9449"))
}

// publicKey reads the jwk header, which must be a public key only.
func publicKey(header any) (gojose.JSONWebKey, bool) {
	var key gojose.JSONWebKey
	members, ok := header.(map[string]any)
	if !ok {
		return key, false
	}
	for _, private := range []string{"d", "p", "q", "dp", "dq", "qi", "oth", "k"} {
		if _, found := members[private]; found {
			return key, false
		}
	}
	raw, err := json.Marshal(members)
	if err != nil || key.UnmarshalJSON(raw) != nil {
		return key, false
	}
	return key, key.Valid() && key.IsPublic()
}

// Check checks the proof of a request whose URL is the public address of the
// resource, and whose token was sent with the DPoP scheme. The claims are those
// of the checked token, which must name the key of the proof in cnf.jkt.
func (c *ZitadelDPoPChecker) Check(r *http.Request, claims jose.ZitadelClaims) (http.Header, error) {
	badProof := refuseDPoP(failure.CodeProofInvalid, dpopInvalidProof)
	proofs := r.Header.Values(dpopHeader)
	if len(proofs) != 1 || len(proofs[0]) > maxDPoPProof {
		return nil, badProof
	}
	authorization := r.Header.Values("Authorization")
	if len(authorization) != 1 {
		return nil, badProof
	}
	scheme, token, _ := strings.Cut(authorization[0], " ")
	token = strings.TrimSpace(token)
	if !strings.EqualFold(scheme, dpopScheme) || token == "" {
		return nil, refuseDPoP(failure.CodeProofInvalid, dpopInvalidToken)
	}

	// The key that the proof carries, and the signature made with it.
	parsed, err := jose.Parse(proofs[0])
	if err != nil || parsed.Header.String("typ") != dpopType {
		return nil, badProof
	}
	key, ok := publicKey(parsed.Header["jwk"])
	if !ok || parsed.Verify(jose.ZitadelPublicKey{Key: key.Key}, c.accepted) != nil {
		return nil, badProof
	}

	// The request that it was made for.
	htu, err := url.Parse(parsed.Claims.String("htu"))
	if parsed.Claims.String("htm") != r.Method || err != nil || htu.User != nil || r.URL.Host == "" ||
		canonicalTarget(htu) != canonicalTarget(r.URL) {
		return nil, badProof
	}

	// Its time and its ID.
	now := c.clock()
	iat, ok := parsed.Claims["iat"].(float64)
	seconds := float64(now.UnixNano()) / float64(time.Second)
	if !ok || math.Abs(seconds-iat) > c.window.Seconds() {
		return nil, badProof
	}
	id := parsed.Claims.String("jti")
	if id == "" || parsed.Claims.String("ath") != tokenHash(token) {
		return nil, badProof
	}

	// The binding of the token.
	thumbprint, err := jose.Thumbprint(jose.ZitadelPublicKey{Key: key.Key})
	if err != nil {
		return nil, badProof
	}
	cnf, _ := claims["cnf"].(map[string]any)
	if want, _ := cnf["jkt"].(string); want == "" || want != string(thumbprint) {
		return nil, refuseDPoP(failure.CodeProofInvalid, dpopInvalidToken)
	}

	header, err := c.checkNonce(parsed.Claims.String("nonce"), now)
	if err != nil {
		return header, err
	}

	// Last, so that only a proof that holds is used up. The entry must outlive
	// the last moment at which the proof is fresh.
	ttl := time.Duration((iat-seconds)*float64(time.Second)) + c.window + time.Second
	first, err := c.replay.First(r.Context(), "dpop", string(thumbprint)+"."+id, ttl)
	if err != nil {
		return nil, err
	}
	if !first {
		return nil, refuseDPoP(failure.CodeProofRepeated, dpopInvalidProof)
	}
	return header, nil
}

// checkNonce gives the header with a new nonce when the client needs one.
func (c *ZitadelDPoPChecker) checkNonce(nonce string, now time.Time) (http.Header, error) {
	if c.nonce == nil {
		return nil, nil
	}
	age, valid := time.Duration(0), false
	if raw, err := c.nonce.Open(noncePurpose, nonce); err == nil {
		if at, err := strconv.ParseInt(string(raw), 10, 64); err == nil {
			age = now.Sub(time.Unix(at, 0))
			valid = age <= c.window && age >= -c.window
		}
	}
	if valid && age <= c.window/2 {
		return nil, nil
	}
	fresh, err := c.nonce.Seal(noncePurpose, []byte(strconv.FormatInt(now.Unix(), 10)))
	if err != nil {
		return nil, failure.New(failure.CodeConfigInvalid, failure.Cause(err))
	}
	header := http.Header{}
	header.Set(dpopNonce, fresh)
	if !valid {
		return header, refuseDPoP(failure.CodeProofInvalid, dpopUseNonce)
	}
	return header, nil
}

var (
	_ ZitadelProofSender    = (*ZitadelDPoPSender)(nil)
	_ ZitadelBindingChecker = (*ZitadelDPoPChecker)(nil)
)
