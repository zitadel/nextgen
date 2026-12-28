package proof

import (
	"cmp"
	"crypto"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/internal/fail"
	"go.zitadel.com/auth/internal/jwk"
	"go.zitadel.com/auth/jose"
	"go.zitadel.com/auth/port"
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
	// defaultProofsPerUser is the limit of unexpired proofs of one owner.
	defaultProofsPerUser = 5000
	noncePurpose         = "dpop-nonce"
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
	members, ok := jwk.Members(public.Key)
	if !ok {
		return nil, invalid
	}
	header, err := json.Marshal(members)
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
	return &ZitadelDPoPSender{signer: signer, jwk: header, print: print, clock: clock}, nil
}

// Thumbprint is the fingerprint of the key, which bound tokens carry as
// cnf.jkt.
func (s *ZitadelDPoPSender) Thumbprint() jose.ZitadelThumbprint { return s.print }

// Algorithm is the signature algorithm of the proofs.
func (s *ZitadelDPoPSender) Algorithm() string { return s.signer.PublicKey().Algorithm }

// Prove returns a copy of the request with a DPoP header, and with a token also
// the Authorization header of the DPoP scheme. Token, introspection and
// revocation requests pass no token.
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
	segments := withoutDots(strings.Split(u.EscapedPath(), "/"))
	for i, segment := range segments {
		if decoded, err := url.PathUnescape(segment); err == nil {
			segments[i] = url.PathEscape(decoded)
		}
	}
	return scheme + "://" + host + cmp.Or(strings.Join(segments, "/"), "/")
}

// withoutDots resolves the "." and ".." segments of a path, also escaped ones
// (RFC 3986 5.2.4).
func withoutDots(segments []string) []string {
	out := make([]string, 0, len(segments))
	for i, segment := range segments {
		switch strings.ReplaceAll(strings.ToLower(segment), "%2e", ".") {
		case ".":
		case "..":
			if len(out) > 1 {
				out = out[:len(out)-1]
			}
		default:
			out = append(out, segment)
			continue
		}
		if i == len(segments)-1 {
			out = append(out, "")
		}
	}
	return out
}

// parseTarget reads an address as a browser does: without the white space
// around it and with a backslash as a slash.
func parseTarget(address string) (*url.URL, error) {
	trimmed := strings.TrimFunc(address, func(r rune) bool { return r <= ' ' })
	return url.Parse(strings.NewReplacer("\t", "", "\r", "", "\n", "", `\`, "/").Replace(trimmed))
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
	maxProofs   int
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

// WithMaxProofsPerUser sets the most unexpired proofs that one user and client
// can hold, by the iss, sub and client_id of the token. A token without sub counts
// against its key. The default is 5000, and the least is 1.
func WithMaxProofsPerUser(n int) ZitadelDPoPOption {
	return func(c *ZitadelDPoPChecker) { c.maxProofs = n }
}

// NewDPoPChecker needs a replay guard, which several servers must share, and
// the clock.
func NewDPoPChecker(replay ZitadelReplayGuard, clock func() time.Time, opts ...ZitadelDPoPOption) (*ZitadelDPoPChecker, error) {
	if replay.cache == nil || clock == nil {
		return nil, fail.ConfigInvalid("replayGuard")
	}
	c := &ZitadelDPoPChecker{replay: replay, clock: clock, window: maxDPoPWindow, maxProofs: defaultProofsPerUser,
		algorithms: []string{jose.RS256, jose.PS256, jose.ES256, jose.ES384, jose.EdDSA}}
	for _, o := range opts {
		o(c)
	}
	if c.window <= 0 || c.window > maxDPoPWindow {
		return nil, fail.ConfigInvalid("window")
	}
	if c.maxProofs < 1 {
		return nil, fail.ConfigInvalid("maxProofsPerUser")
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

// MaxProofsPerUser is the most unexpired proofs that one user and client can
// hold.
func (c *ZitadelDPoPChecker) MaxProofsPerUser() int { return c.maxProofs }

// proofOwner is the owner of a proof: one user and client, as compact JSON. A
// token without sub counts against its key, so that such tokens do not share
// one limit.
func proofOwner(claims jose.ZitadelClaims, thumbprint string) string {
	kind, user := "sub", ""
	if sub, _ := claims["sub"].(string); sub != "" {
		user = sub
	} else {
		kind, user = "jkt", thumbprint
	}
	var out strings.Builder
	out.WriteString("[")
	writeJSONString(&out, kind)
	out.WriteString(",")
	if issuer, ok := claims["iss"].(string); ok {
		writeJSONString(&out, issuer)
	} else {
		out.WriteString("null")
	}
	out.WriteString(",")
	writeJSONString(&out, user)
	out.WriteString(",")
	if client, ok := claims["client_id"].(string); ok {
		writeJSONString(&out, client)
	} else {
		out.WriteString("null")
	}
	out.WriteString("]")
	return out.String()
}

// writeJSONString writes a string as JSON.stringify does. encoding/json also
// escapes U+2028 and U+2029, so the owner would differ between the libraries.
func writeJSONString(out *strings.Builder, value string) {
	out.WriteByte('"')
	for _, r := range value {
		switch r {
		case '"':
			out.WriteString(`\"`)
		case '\\':
			out.WriteString(`\\`)
		case '\b':
			out.WriteString(`\b`)
		case '\f':
			out.WriteString(`\f`)
		case '\n':
			out.WriteString(`\n`)
		case '\r':
			out.WriteString(`\r`)
		case '\t':
			out.WriteString(`\t`)
		default:
			if r < 0x20 {
				fmt.Fprintf(out, `\u%04x`, r)
				continue
			}
			out.WriteRune(r)
		}
	}
	out.WriteByte('"')
}

// refuseDPoP is a refusal with the error name that the challenge tells.
func refuseDPoP(code failure.ZitadelErrorCode, name string) error {
	return failure.New(code, failure.Server(name, ""), failure.Standard("RFC 9449"))
}

// publicKey reads the jwk header, which must be a public key only.
func publicKey(header any) (crypto.PublicKey, bool) {
	members, ok := header.(map[string]any)
	if !ok {
		return nil, false
	}
	return jwk.Parse(members)
}

// givenThumbprint is the fingerprint of the members as the proof writes them,
// so that a number with leading zeros keeps its own.
func givenThumbprint(key crypto.PublicKey, header any) (string, error) {
	members, ok := jwk.Members(key)
	given, isObject := header.(map[string]any)
	if !ok || !isObject {
		return "", refuseDPoP(failure.CodeProofInvalid, dpopInvalidProof)
	}
	for name := range members {
		members[name] = given[name]
	}
	return jwk.Thumbprint(members)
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
	if !ok || parsed.Verify(jose.ZitadelPublicKey{Key: key}, c.accepted) != nil {
		return nil, badProof
	}

	// The request that it was made for.
	htu, err := parseTarget(parsed.Claims.String("htu"))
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
	thumbprint, err := givenThumbprint(key, parsed.Header["jwk"])
	if err != nil {
		return nil, badProof
	}
	cnf, _ := claims["cnf"].(map[string]any)
	if want, _ := cnf["jkt"].(string); want == "" || want != thumbprint {
		return nil, refuseDPoP(failure.CodeProofInvalid, dpopInvalidToken)
	}

	header, err := c.checkNonce(parsed.Claims.String("nonce"), now)
	if err != nil {
		return header, err
	}

	// Last, so that only a proof that holds is used up. The entry must outlive
	// the last moment at which the proof is fresh.
	ttl := time.Duration((iat-seconds)*float64(time.Second)) + c.window + time.Second
	first, err := c.replay.First(r.Context(), "dpop", thumbprint+"."+id, ttl,
		port.ZitadelQuota{Owner: proofOwner(claims, thumbprint), Limit: c.maxProofs})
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
