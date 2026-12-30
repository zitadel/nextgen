package idp

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/zitadel/oidc/v3/pkg/client/rp"
	"github.com/zitadel/oidc/v3/pkg/oidc"
	"golang.org/x/oauth2"

	"github.com/zitadel/nextgen/internal/domain"
)

// iatTolerance accepts an iat up to one minute in the future, in case the
// provider's clock runs ahead. The oidc verifier uses one offset for both
// time claims, so an exp less than one minute away is also rejected.
const iatTolerance = time.Minute

// maxErrorDescription bounds the provider's error_description in the log;
// oauth2 reads up to a mebibyte of it.
const maxErrorDescription = 256

// CallbackRequest carries what the callback route hands the engine for one
// attempt.
type CallbackRequest struct {
	// Code is the authorization code from the provider's redirect.
	Code string
	// Nonce, PKCEVerifier, RedirectURI, and RevisionID are what the state
	// record stored at authorize. PKCEVerifier is empty when the
	// connection disables PKCE. The client must be built from the same
	// redirect URI and revision, so the exchange is pinned to the
	// authorize request the provider saw.
	Nonce        string
	PKCEVerifier domain.Secret
	RedirectURI  string
	RevisionID   string
	// ClientSecret is the resolved value of the connection's reference,
	// for this call only.
	ClientSecret domain.Secret
}

// ExternalIdentity is what a completed callback yields: the resolved
// external identity the attempt carries on to identity resolution. It holds
// no provider token; those live only inside Callback.
type ExternalIdentity struct {
	// Subject is the provider's stable identifier as a string; a JSON
	// number arrives as its exact digits.
	Subject string
	// Claims are the provider claims keyed by the user-schema property
	// claim_mapping names, with the raw decoded values: a null stays a
	// nil, a number is a json.Number. A property whose claim the provider
	// did not send is left out.
	Claims map[string]any
	// Verified is the verified_claims outcome per user-schema property.
	// True means the provider vouched for the value in Claims, so a
	// property with no value or a null is never verified.
	Verified map[string]bool
	// RevisionID is the connection revision the attempt pinned.
	RevisionID string
	// AuthTime is the id_token's auth_time, zero when the provider sent none.
	AuthTime time.Time
}

// Callback completes the ceremony for one attempt: exchanges the code,
// verifies the id_token, extracts claims, coerces the subject, and evaluates
// verification. The provider's tokens are dropped
// when it returns.
func (c *OIDCClient) Callback(ctx context.Context, req CallbackRequest) (ExternalIdentity, error) {
	if req.Code == "" {
		return ExternalIdentity{}, domain.ErrInternal(errors.New("callback: code is empty"))
	}
	if req.RedirectURI != c.redirectURI {
		return ExternalIdentity{}, domain.ErrInternal(errors.New("callback: client redirect uri differs from the one in the authorize request"))
	}
	if req.RevisionID != c.conn.RevisionID {
		return ExternalIdentity{}, domain.ErrInternal(errors.New("callback: client revision differs from the one in the authorize request"))
	}
	token, err := c.exchange(ctx, req.Code, req.PKCEVerifier, req.ClientSecret)
	if err != nil {
		return ExternalIdentity{}, err
	}
	idToken, err := c.verifyIDToken(ctx, token, req.Nonce)
	if err != nil {
		return ExternalIdentity{}, err
	}
	claims, err := c.extractClaims(ctx, token, idToken)
	if err != nil {
		return ExternalIdentity{}, err
	}
	// The subject comes from the verified id_token or the userinfo checked
	// against it.
	subject, err := coerceSubject(c.conn.SubjectClaim, claims)
	if err != nil {
		return ExternalIdentity{}, err
	}
	authTime := idToken.GetAuthTime().UTC()
	// JSON cannot hold a year outside 0 to 9999, which a provider that sends
	// milliseconds produces. Such a value is stored as not sent.
	if year := authTime.Year(); year < 0 || year > 9999 {
		authTime = time.Time{}
	}
	return ExternalIdentity{
		Subject:    subject,
		Claims:     mapClaims(c.conn.ClaimMapping, claims),
		Verified:   evaluateVerified(c.conn, claims),
		RevisionID: c.conn.RevisionID,
		AuthTime:   authTime,
	}, nil
}

// exchange trades the authorization code for the provider's tokens.
func (c *OIDCClient) exchange(ctx context.Context, code string, pkceVerifier, clientSecret domain.Secret) (*oauth2.Token, error) {
	if clientSecret.IsZero() {
		return nil, domain.ErrInternal(errors.New("callback: client secret is empty"))
	}
	// The secret is set either in the Authorization header or the request
	// body, based on the token_endpoint_auth_method set in the connection:
	// the Authorization header for client_secret_basic, the form body for
	// client_secret_post. Left unset, oauth2 probes the endpoint: header
	// first and, if that is refused, body.
	var style oauth2.AuthStyle
	switch c.conn.OIDC.TokenEndpointAuthMethod {
	case ClientSecretBasic:
		style = oauth2.AuthStyleInHeader
	case ClientSecretPost:
		style = oauth2.AuthStyleInParams
	default:
		return nil, domain.ErrInternal(fmt.Errorf("unknown token endpoint auth method %q", c.conn.OIDC.TokenEndpointAuthMethod))
	}
	var opts []oauth2.AuthCodeOption
	if c.conn.OIDC.PKCEEnabled {
		// The state record holds the verifier from the authorize request.
		if pkceVerifier.IsZero() {
			return nil, domain.ErrInternal(errors.New("callback: pkce verifier is empty"))
		}
		opts = append(opts, oauth2.SetAuthURLParam("code_verifier", pkceVerifier.Reveal()))
	}
	// Built here rather than taken from the relying party, which has no
	// client secret.
	config := oauth2.Config{
		ClientID:     c.conn.OIDC.ClientID,
		ClientSecret: clientSecret.Reveal(),
		RedirectURL:  c.redirectURI,
		Endpoint:     oauth2.Endpoint{TokenURL: c.party.OAuthConfig().Endpoint.TokenURL, AuthStyle: style},
	}
	// oauth2 reads the http client from the context; this is the egress
	// client the relying party was built with.
	ctx = context.WithValue(ctx, oauth2.HTTPClient, c.party.HttpClient())
	token, err := config.Exchange(ctx, code, opts...)
	if err != nil {
		// The provider wrote the error description, the error URI, and a
		// non-JSON body, and the code, verifier and secret it was just sent
		// could be echoed there. The log keeps the status, the error code
		// when it is a plain token, and the description when it echoes none
		// of these. A partial echo, such as a prefix, is not caught. The
		// secrets are revealed here only to look for them, never to print.
		if re, ok := errors.AsType[*oauth2.RetrieveError](err); ok {
			errorCode := re.ErrorCode
			if !oauthErrorCode.MatchString(errorCode) {
				errorCode = ""
			}
			cause := fmt.Sprintf("token endpoint: status %d, error %q", re.Response.StatusCode, errorCode)
			description := re.ErrorDescription
			if description != "" && !echoesRequest(description, c.conn.OIDC.ClientID, clientSecret.Reveal(), code, pkceVerifier.Reveal()) {
				cause += fmt.Sprintf(", description %q", description[:min(len(description), maxErrorDescription)])
			}
			return nil, domain.ErrIDPExchangeFailed(errors.New(cause))
		}
		return nil, domain.ErrIDPExchangeFailed(transportCause(err))
	}
	return token, nil
}

// oauthErrorCode is the shape of an RFC 6749 error code the log may carry.
var oauthErrorCode = regexp.MustCompile(`^[a-z_]+$`)

// echoesRequest reports whether the provider's error description contains
// the code, the verifier or the secret in a form the token request carried
// them: raw, form-encoded, and under client_secret_basic the secret inside
// the Basic credential.
func echoesRequest(description, clientID, clientSecret, code, pkceVerifier string) bool {
	credential := base64.StdEncoding.EncodeToString([]byte(url.QueryEscape(clientID) + ":" + url.QueryEscape(clientSecret)))
	sent := []string{clientSecret, url.QueryEscape(clientSecret), credential, code, url.QueryEscape(code), pkceVerifier, url.QueryEscape(pkceVerifier)}
	return slices.ContainsFunc(sent, func(v string) bool { return v != "" && strings.Contains(description, v) })
}

// transportCause strips the URL from a request error: the http client
// wraps every failure in one, and the URL may carry the endpoint's query
// string. What remains names the dial or the deadline, not the address.
func transportCause(err error) error {
	if ue, ok := errors.AsType[*url.Error](err); ok {
		return ue.Err
	}
	return err
}

// verifyIDToken checks the id_token from the token response against the
// attempt and returns its claims.
func (c *OIDCClient) verifyIDToken(ctx context.Context, token *oauth2.Token, nonce string) (*oidc.IDTokenClaims, error) {
	if nonce == "" {
		return nil, domain.ErrInternal(errors.New("callback: nonce is empty"))
	}
	raw, ok := token.Extra("id_token").(string)
	if !ok || raw == "" {
		return nil, domain.ErrIDPIDTokenInvalid(rp.ErrMissingIDToken)
	}
	// A copy of the client's verifier, so the nonce is per attempt while
	// the key set is the one the client was built with. The client lives
	// for one attempt, so nothing is cached across attempts.
	verifier := c.IDTokenVerifier()
	verifier.Nonce = func(context.Context) string { return nonce }
	verifier.Offset = iatTolerance
	// Checks the signature, iss, aud with azp, exp and iat, nonce, and
	// at_hash when present.
	claims, err := rp.VerifyTokens[*oidc.IDTokenClaims](ctx, token.AccessToken, raw, &verifier)
	if err != nil {
		// The library writes the compared values into these errors. The
		// log needs the rule that failed, not the nonces, the azp, or the
		// timestamps. The issuer keeps its text: that value is
		// configuration, and the log is where an operator sees what the
		// provider sent instead.
		for _, sentinel := range []error{oidc.ErrNonceInvalid, oidc.ErrAzpInvalid, oidc.ErrIatInFuture} {
			if errors.Is(err, sentinel) {
				err = sentinel
			}
		}
		return nil, domain.ErrIDPIDTokenInvalid(err)
	}
	return claims, nil
}

// extractClaims returns the claim set the connection maps from: the
// id_token payload when id_token_mapping is set, otherwise the userinfo
// response. Numbers stay json.Number so a subject like 9007199254740993
// keeps its exact digits.
func (c *OIDCClient) extractClaims(ctx context.Context, token *oauth2.Token, idToken *oidc.IDTokenClaims) (map[string]any, error) {
	if c.conn.OIDC.IDTokenMapping {
		// verifyIDToken accepted the token, so it has three segments.
		raw, _ := token.Extra("id_token").(string)
		payload, err := base64.RawURLEncoding.DecodeString(strings.Split(raw, ".")[1])
		if err != nil {
			return nil, domain.ErrIDPIDTokenInvalid(err)
		}
		claims, err := decodeClaims(bytes.NewReader(payload))
		if err != nil {
			return nil, domain.ErrIDPIDTokenInvalid(err)
		}
		return claims, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.userinfo, nil)
	if err != nil {
		return nil, domain.ErrInternal(err)
	}
	req.Header.Set("Authorization", token.Type()+" "+token.AccessToken)
	req.Header.Set("Accept", "application/json")
	resp, err := c.party.HttpClient().Do(req)
	if err != nil {
		return nil, domain.ErrIDPUserinfoFailed(transportCause(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, domain.ErrIDPUserinfoFailed(fmt.Errorf("userinfo: unexpected status %d", resp.StatusCode))
	}
	claims, err := decodeClaims(resp.Body)
	if err != nil {
		return nil, domain.ErrIDPUserinfoFailed(err)
	}
	// OIDC Core 5.3.2: without this, a provider mixup could attach another
	// subject's claims to this attempt.
	if claims["sub"] != idToken.Subject {
		return nil, domain.ErrIDPUserinfoFailed(rp.ErrUserInfoSubNotMatching)
	}
	return claims, nil
}

// mapClaims keys the provider claims by user-schema property. A property
// whose claim is absent is left out.
func mapClaims(claimMapping map[string]string, claims map[string]any) map[string]any {
	mapped := make(map[string]any, len(claimMapping))
	for property, claim := range claimMapping {
		if value, ok := claims[claim]; ok {
			mapped[property] = value
		}
	}
	return mapped
}

// evaluateVerified applies each verified_claims entry.
func evaluateVerified(conn Connection, claims map[string]any) map[string]bool {
	verified := make(map[string]bool, len(conn.VerifiedClaims))
	for property, source := range conn.VerifiedClaims {
		// Verification is about a value. Without one there is nothing
		// for the provider to vouch for, whatever the source says.
		claim := conn.ClaimMapping[property]
		if value, ok := claims[claim]; !ok || value == nil {
			verified[property] = false
			continue
		}
		switch source.Kind {
		case VerifyByTrust:
			// Trust covers the value as it stands.
			verified[property] = true
		case VerifyByClaim:
			// The boolean true or the string "true"; anything else,
			// including an absent claim, is unverified.
			verified[property] = claims[source.Claim] == true || claims[source.Claim] == "true"
		}
	}
	return verified
}

// coerceSubject reads the subject claim as a string. A JSON number becomes
// its exact decimal text; every other shape is refused, since the stored
// subject keys the identity and must be a string. The cause names the
// shape, never the value.
func coerceSubject(claim string, claims map[string]any) (string, error) {
	value, ok := claims[claim]
	if !ok {
		return "", domain.ErrIDPSubjectInvalid(fmt.Errorf("subject claim %s is absent", claim))
	}
	switch v := value.(type) {
	case string:
		if v == "" {
			return "", domain.ErrIDPSubjectInvalid(fmt.Errorf("subject claim %s is empty", claim))
		}
		return v, nil
	case json.Number:
		return v.String(), nil
	default:
		return "", domain.ErrIDPSubjectInvalid(fmt.Errorf("subject claim %s is %T", claim, value))
	}
}

// decodeClaims decodes one JSON object with numbers kept as json.Number.
func decodeClaims(r io.Reader) (map[string]any, error) {
	dec := json.NewDecoder(r)
	dec.UseNumber()
	var claims map[string]any
	if err := dec.Decode(&claims); err != nil {
		return nil, err
	}
	return claims, nil
}
