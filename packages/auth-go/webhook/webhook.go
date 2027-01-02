// Package webhook checks that a call comes from ZITADEL Actions.
package webhook

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/internal/fail"
	"go.zitadel.com/auth/jose"
	"go.zitadel.com/auth/port"
	"go.zitadel.com/auth/proof"
)

// SignatureHeader is the header of ZITADEL Actions.
const SignatureHeader = "ZITADEL-Signature"

const defaultLimit = 1 << 20

// ZitadelWebhookVerifier checks the signature and the age of a call.
type ZitadelWebhookVerifier struct {
	key       credential.ZitadelSecret
	clock     func() time.Time
	tolerance time.Duration
	limit     int64
	replay    *proof.ZitadelReplayGuard
	decrypter jose.ZitadelDecrypter
	keys      func(context.Context) (*jose.ZitadelKeySet, error)
}

// ZitadelWebhookOption changes a verifier.
type ZitadelWebhookOption func(*ZitadelWebhookVerifier)

// WithTolerance sets how old a call can be. The default is five minutes.
func WithTolerance(d time.Duration) ZitadelWebhookOption {
	return func(v *ZitadelWebhookVerifier) { v.tolerance = d }
}

// WithBodyLimit sets the largest body. The default is 1 MiB.
func WithBodyLimit(bytes int64) ZitadelWebhookOption {
	return func(v *ZitadelWebhookVerifier) { v.limit = bytes }
}

// WithReplayGuard replaces the cache that refuses a second delivery of the same
// signed call, which is in memory by default.
func WithReplayGuard(g proof.ZitadelReplayGuard) ZitadelWebhookOption {
	return func(v *ZitadelWebhookVerifier) { v.replay = &g }
}

// WithoutReplayGuard accepts a second delivery of the same signed call.
func WithoutReplayGuard() ZitadelWebhookOption {
	return func(v *ZitadelWebhookVerifier) { v.replay = nil }
}

// WithDecrypter opens encrypted bodies, and refuses a body that is not
// encrypted. It needs WithIssuerKeys.
func WithDecrypter(d jose.ZitadelDecrypter) ZitadelWebhookOption {
	return func(v *ZitadelWebhookVerifier) { v.decrypter = d }
}

// WithIssuerKeys sets the keys that check the signed token inside an encrypted
// body.
func WithIssuerKeys(keys func(context.Context) (*jose.ZitadelKeySet, error)) ZitadelWebhookOption {
	return func(v *ZitadelWebhookVerifier) { v.keys = keys }
}

// NewVerifier needs the signing key of the Actions target and the clock.
func NewVerifier(signingKey credential.ZitadelSecret, clock func() time.Time, opts ...ZitadelWebhookOption) (*ZitadelWebhookVerifier, error) {
	guard := proof.NewReplayGuard(port.NewMemoryCache(clock, 0))
	v := &ZitadelWebhookVerifier{key: signingKey, clock: clock, tolerance: 5 * time.Minute, limit: defaultLimit, replay: &guard}
	for _, o := range opts {
		o(v)
	}
	switch {
	case signingKey.IsZero():
		return nil, fail.ConfigInvalid("signingKey")
	case clock == nil:
		return nil, fail.ConfigInvalid("clock")
	case v.tolerance <= 0:
		return nil, fail.ConfigInvalid("tolerance")
	case v.limit <= 0:
		return nil, fail.ConfigInvalid("bodyLimit")
	case (v.decrypter == nil) != (v.keys == nil):
		return nil, fail.ConfigInvalid("decrypter")
	}
	return v, nil
}

func invalid() error { return failure.New(failure.CodeWebhookInvalid) }

// Verify returns the checked body and leaves a readable body on the request.
func (v *ZitadelWebhookVerifier) Verify(r *http.Request) ([]byte, error) {
	if r.Body == nil {
		return nil, invalid()
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, v.limit+1))
	_ = r.Body.Close()
	if err != nil || int64(len(body)) > v.limit {
		return nil, invalid()
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	header := r.Header.Get(SignatureHeader)
	var stamp string
	var signatures []string
	for part := range strings.SplitSeq(header, ",") {
		name, value, _ := strings.Cut(strings.TrimSpace(part), "=")
		switch name {
		case "t":
			stamp = value
		case "v1":
			signatures = append(signatures, value)
		}
	}
	seconds, err := strconv.ParseInt(stamp, 10, 64)
	if err != nil {
		return nil, invalid()
	}
	mac := hmac.New(sha256.New, []byte(v.key.Reveal()))
	mac.Write([]byte(stamp + "."))
	mac.Write(body)
	want := mac.Sum(nil)
	if !slices.ContainsFunc(signatures, func(s string) bool {
		got, err := hex.DecodeString(s)
		return err == nil && hmac.Equal(got, want)
	}) {
		return nil, invalid()
	}
	if age := v.clock().Sub(time.Unix(seconds, 0)); age > v.tolerance || age < -v.tolerance {
		return nil, invalid()
	}
	if v.replay != nil {
		// The header is not signed, so the key is made of the signed data.
		sum := sha256.Sum256(append([]byte(stamp+"."), body...))
		first, err := v.replay.First(r.Context(), "webhook", base64.RawURLEncoding.EncodeToString(sum[:]), 2*v.tolerance+time.Second)
		if err != nil {
			return nil, err
		}
		if !first {
			return nil, invalid()
		}
	}
	if v.decrypter != nil {
		return v.open(r.Context(), body)
	}
	if !json.Valid(body) {
		return nil, invalid()
	}
	return body, nil
}

// open decrypts the body and checks the signed token inside. The reason of a
// failure is not told to the caller.
func (v *ZitadelWebhookVerifier) open(ctx context.Context, body []byte) ([]byte, error) {
	if bytes.ContainsAny(body, " \t\r\n") {
		return nil, invalid()
	}
	inner, err := v.decrypter.Decrypt(ctx, body)
	if err != nil {
		return nil, refusal(err)
	}
	token, err := jose.Parse(string(inner))
	if err != nil || token.CheckHeader(jose.StandardAlgorithms()) != nil {
		return nil, invalid()
	}
	keys, err := v.keys(ctx)
	if err != nil {
		return nil, refusal(err)
	}
	found, err := keys.Keys(ctx, identifier.ZitadelKeyID(token.Header.String("kid")), token.Header.String("alg"))
	if err != nil {
		return nil, refusal(err)
	}
	if !slices.ContainsFunc(found, func(k jose.ZitadelPublicKey) bool { return token.Verify(k, jose.StandardAlgorithms()) == nil }) {
		return nil, invalid()
	}
	if err := token.Claims.CheckOptionalTime(v.clock(), time.Minute); err != nil {
		return nil, invalid()
	}
	out, err := json.Marshal(token.Claims)
	if err != nil {
		return nil, invalid()
	}
	return out, nil
}

// refusal hides why a body was refused, but not that the check can work later.
func refusal(err error) error {
	if failure.CodeOf(err).Temporary() {
		return err
	}
	return invalid()
}
