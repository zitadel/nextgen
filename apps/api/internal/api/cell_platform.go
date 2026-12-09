package api

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"log/slog"
	"time"

	"github.com/go-jose/go-jose/v4/jwt"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/zitadel/nextgen/internal/api/middleware"
	"github.com/zitadel/nextgen/internal/authz/resolver"
	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// CellPlatformSide is the platform's credential checks over one way into the
// control plane's database: the platform reader (the region's copy, or the
// primary while the copy is behind) or the primary alone.
type CellPlatformSide struct {
	Tokens               service.TokenService
	PersonalAccessTokens PersonalAccessTokenVerifier
	AccessTokens         service.AccessTokenVerifier
}

// CellPlatform is how a cell authenticates a platform person itself
// (cell.Platform): their session cookie, personal access token or access
// token, checked by the control plane's own code over the cell's copy of the control plane's database. A credential the copy
// refuses is checked once more on the primary, since the copy cannot tell
// "not here yet" from "gone" and a false 401 signs the console out.
type CellPlatform struct {
	platform          platformData
	platformProjectID string
	reader, primary   CellPlatformSide
	// localKeys are the cell's own keys: a session token sealed with one of
	// them is a project's end user's, which the cell checks as before.
	localKeys service.KeyService
}

// platformData is what CellPlatform asks the cell's platform reader
// (cell.Platform): where to read, whether a refusal may be looked at again on
// the primary, and the platform epoch.
type platformData interface {
	Source(ctx context.Context) cell.PlatformSource
	Confirm(kind cell.ConfirmKind, key string) cell.ConfirmVerdict
	ConfirmedNegative(key string)
	EpochAt(ctx context.Context) time.Time
}

// NewCellPlatform is the cell's CellPlatform, nil off a cell (or a cell that
// names no platform databases).
func NewCellPlatform(rt *cell.Runtime, platformProjectID string, localKeys service.KeyService, reader, primary CellPlatformSide) *CellPlatform {
	pf := rt.Platform()
	if pf == nil {
		return nil
	}
	return &CellPlatform{platform: pf, platformProjectID: platformProjectID, reader: reader, primary: primary, localKeys: localKeys}
}

// WithCellPlatform makes the handler of a cell authenticate platform people itself and answer their Checks from the
// copy of the control plane's database. A nil cp changes nothing.
func (s *SecurityHandler) WithCellPlatform(cp *CellPlatform) *SecurityHandler {
	if cp == nil {
		return s
	}
	s.cellPlatform = cp
	s.tokenService = cellPlatformTokens{TokenService: s.tokenService, cp: cp}
	if cp.reader.PersonalAccessTokens != nil && cp.primary.PersonalAccessTokens != nil {
		s.personalAccessTokens = cellPlatformPATs{cp: cp}
	}
	if cp.reader.AccessTokens != nil && cp.primary.AccessTokens != nil {
		s.accessTokens = cellPlatformAccessTokens{cp: cp}
	}
	return s
}

// withCellPlatformRemote makes the Checks of a platform person on a cell
// answer from the copy of the control plane's
// grants (cell.PlatformRemote). A project's own end users keep the cell's
// grants.
func (s SecurityHandler) withCellPlatformRemote(ctx context.Context, scope ScopeContext) context.Context {
	if s.cellPlatform == nil || scope.PrincipalType != domain.AuthzPrincipalTypeUser || scope.ProjectID == "" ||
		scope.ProjectID != s.cellPlatform.platformProjectID {
		return ctx
	}
	remote := s.cell.PlatformRemote()
	if remote == nil {
		return ctx
	}
	return resolver.WithRemote(ctx, remote)
}

// check runs verify on the reader, then once on the primary when the reader
// refused the credential and the primary may be asked (cell.Platform's
// negative cache and rate). A refusal the primary repeats is remembered.
// A credential that can never be valid (not well formed, a wrong checksum)
// is refused before, by its caller: it spends no second look.
//
// Only an answer refuses. A copy that could not be read is read on the
// primary instead; a refusal the primary could not confirm (it failed, the
// writer moving in a switchover) answers 503, which clients retry, never 401:
// a false 401 signs the console out.
func cellPlatformCheck[T any](ctx context.Context, cp *CellPlatform, credential string, verify func(context.Context, CellPlatformSide) (T, error)) (T, error) {
	src := cp.platform.Source(ctx)
	span := serverSpanOf(ctx)
	src.Annotate(span)
	var zero T
	if src.FailClosed {
		return zero, cell.ErrPlatformUnavailable()
	}
	if src.Primary {
		return verify(ctx, cp.primary)
	}
	got, err := verify(ctx, cp.reader)
	if err == nil {
		return got, nil
	}
	pctx, cancel := context.WithTimeout(ctx, cell.PlatformReadTimeout)
	defer cancel()
	if !isRejectedToken(err) {
		// The copy could not say (it is restarting, say): the primary can.
		span.SetAttributes(attribute.Bool(cell.AttrPlatformConfirmed, true))
		return verify(pctx, cp.primary)
	}
	key := "credential:" + credentialKey(credential)
	switch cp.platform.Confirm(cell.ConfirmCredential, key) {
	case cell.ConfirmKnownNegative:
		// The primary refused it a moment ago: the copy's refusal stands.
		return got, err
	case cell.ConfirmOverBudget:
		// Past the instance's rate of second looks (a flood of made-up
		// credentials): nobody can tell whether this one is new, so 503,
		// which clients retry, never a false 401.
		span.SetAttributes(attribute.Bool(cell.AttrPlatformUnconfirmed, true))
		return zero, cell.ErrPlatformUnavailable()
	}
	span.SetAttributes(attribute.Bool(cell.AttrPlatformConfirmed, true))
	confirmed, cerr := verify(pctx, cp.primary)
	switch {
	case cerr == nil:
		return confirmed, nil
	case isRejectedToken(cerr):
		cp.platform.ConfirmedNegative(key)
		return confirmed, cerr
	default:
		// The primary could not say: neither can we.
		span.SetAttributes(attribute.Bool(cell.AttrPlatformUnconfirmed, true))
		slog.WarnContext(ctx, "cell: a platform credential the copy refused could not be confirmed on the primary", slog.Any("err", cerr))
		return zero, cell.ErrPlatformUnavailable()
	}
}

// negativeKeySecret keys the negative cache's entries: an entry names a
// credential without holding it, and only this process can tell which.
var negativeKeySecret = func() []byte {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return b
}()

// credentialKey names a refused credential in the negative cache: an HMAC
// under a key of this process, not the credential itself.
func credentialKey(credential string) string {
	mac := hmac.New(sha256.New, negativeKeySecret)
	mac.Write([]byte(credential))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// beforeEpoch reports whether a platform credential was issued before the
// platform epoch was last raised (after an unplanned promotion of a copy),
// which refuses it.
func (cp *CellPlatform) beforeEpoch(ctx context.Context, t *domain.Token) bool {
	return t != nil && t.ProjectID == cp.platformProjectID && issuedBefore(t, cp.platform.EpochAt(ctx))
}

// issuedBefore reports whether t was created before epoch; an epoch never
// raised is before everything.
func issuedBefore(t *domain.Token, epoch time.Time) bool {
	return !t.CreatedAt.IsZero() && epoch.Unix() > 0 && t.CreatedAt.Before(epoch)
}

// WithPlatformEpoch makes a control plane, and its read side in a region,
// refuse a platform session token or personal access token issued before
// the platform epoch was last raised, as a cell does (ADR 098 §4): a
// credential minted here from an older one (a personal access token, a
// handoff) would otherwise carry it past the epoch. epochAt reads the epoch;
// one that cannot be read answers 503, never 401. A nil epochAt changes
// nothing.
func (s *SecurityHandler) WithPlatformEpoch(epochAt func(context.Context) (time.Time, error)) *SecurityHandler {
	if epochAt == nil {
		return s
	}
	e := platformEpoch{platformProjectID: s.platformProjectID, at: epochAt}
	s.tokenService = epochTokens{TokenService: s.tokenService, epoch: e}
	if s.personalAccessTokens != nil {
		s.personalAccessTokens = epochPATs{PersonalAccessTokenVerifier: s.personalAccessTokens, epoch: e}
	}
	return s
}

type platformEpoch struct {
	platformProjectID string
	at                func(context.Context) (time.Time, error)
}

func (e platformEpoch) check(ctx context.Context, t *domain.Token, err error) (*domain.Token, error) {
	if err != nil || t.ProjectID != e.platformProjectID {
		return t, err
	}
	epoch, err := e.at(ctx)
	if err != nil {
		return nil, domain.ErrUnavailable().WithParent(err)
	}
	if issuedBefore(t, epoch) {
		return nil, domain.ErrTokenRevoked()
	}
	return t, nil
}

type epochTokens struct {
	service.TokenService
	epoch platformEpoch
}

func (t epochTokens) IntrospectToken(ctx context.Context, token string) (*domain.Token, error) {
	got, err := t.TokenService.IntrospectToken(ctx, token)
	if !domain.IsSessionTokenString(token) {
		return got, err
	}
	return t.epoch.check(ctx, got, err)
}

type epochPATs struct {
	PersonalAccessTokenVerifier
	epoch platformEpoch
}

func (p epochPATs) Verify(ctx context.Context, bearer string) (*domain.Token, error) {
	got, err := p.PersonalAccessTokenVerifier.Verify(ctx, bearer)
	return p.epoch.check(ctx, got, err)
}

// cellPlatformTokens is a cell's token service in the global control plane
// mode. A platform session token (zst_, the platform project's) is checked by
// its record in the control plane's database, which needs no key (D95); a
// session token of the cell's own projects and every token sealed with one
// of the cell's keys are checked on the cell's own database, as before.
type cellPlatformTokens struct {
	service.TokenService
	cp *CellPlatform
}

func (t cellPlatformTokens) IntrospectToken(ctx context.Context, token string) (*domain.Token, error) {
	if domain.IsSessionTokenString(token) {
		if domain.SessionTokenProject(token) != t.cp.platformProjectID {
			return t.TokenService.IntrospectToken(ctx, token)
		}
		if _, _, _, err := domain.ParseSessionToken(token); err != nil {
			return nil, err
		}
		got, err := cellPlatformCheck(ctx, t.cp, token, func(ctx context.Context, side CellPlatformSide) (*domain.Token, error) {
			return side.Tokens.IntrospectToken(ctx, token)
		})
		if err == nil && t.cp.beforeEpoch(ctx, got) {
			return nil, domain.ErrTokenRevoked()
		}
		return got, err
	}
	if !t.cp.isPlatformToken(ctx, token) {
		return t.TokenService.IntrospectToken(ctx, token)
	}
	// Sealed with a key of the control plane's, which a cell does not hold
	// (D95): it cannot tell such a token from a forged one, and no platform
	// credential a cell takes is one any more.
	return nil, domain.ErrInvalidToken()
}

// isPlatformToken says whether token is sealed with a key the cell does not
// hold: a platform key, since the cell's own projects' keys are all in its
// database. One the cell holds is a project's, checked as before.
func (cp *CellPlatform) isPlatformToken(ctx context.Context, token string) bool {
	secret, _ := domain.SplitCellSecret(token)
	header, err := domain.DecodeStoredKeyJWEHeader(secret.JWE)
	if err != nil {
		return false
	}
	_, err = cp.localKeys.GetCrypter(ctx, header.KeyID, header.EncryptionAlgorithm)
	return errors.Is(err, domain.ErrEncryptionKeyNotFound())
}

// cellPlatformPATs verifies a personal access token on the control plane's
// database: only platform people hold one.
type cellPlatformPATs struct{ cp *CellPlatform }

func (p cellPlatformPATs) Verify(ctx context.Context, bearer string) (*domain.Token, error) {
	if _, _, err := domain.ParsePersonalAccessToken(bearer); err != nil {
		return nil, err
	}
	got, err := cellPlatformCheck(ctx, p.cp, bearer, func(ctx context.Context, side CellPlatformSide) (*domain.Token, error) {
		return side.PersonalAccessTokens.Verify(ctx, bearer)
	})
	if err == nil && p.cp.beforeEpoch(ctx, got) {
		return nil, domain.ErrTokenRevoked()
	}
	return got, err
}

// cellPlatformAccessTokens verifies an access token the platform project's
// issuer signed for a person, on the control plane's database. It is
// short-lived, so the platform epoch does not reach it.
type cellPlatformAccessTokens struct{ cp *CellPlatform }

func (a cellPlatformAccessTokens) Verify(ctx context.Context, token string) (*service.AccessToken, error) {
	if _, err := jwt.ParseSigned(token, service.AccessTokenAlgorithms); err != nil {
		return nil, domain.ErrInvalidToken().WithParent(err)
	}
	return cellPlatformCheck(ctx, a.cp, token, func(ctx context.Context, side CellPlatformSide) (*service.AccessToken, error) {
		return side.AccessTokens.Verify(ctx, token)
	})
}

func init() { cell.RequestSpan = serverSpanOf }

// serverSpanOf is the request's server span, where its attributes are kept
// (only server spans are indexed), else the span of ctx.
func serverSpanOf(ctx context.Context) trace.Span {
	if span, ok := middleware.ServerSpan(ctx); ok {
		return span
	}
	return trace.SpanFromContext(ctx)
}
