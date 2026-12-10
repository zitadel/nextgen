package api

import (
	"context"
	"crypto/rand"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zitadel/oidc/v3/pkg/op"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
)

// fakePlatformData is a cell's platform reader with a fixed source, an
// unlimited rate and a negative cache of its own.
type fakePlatformData struct {
	src        cell.PlatformSource
	neg        map[string]bool
	epoch      time.Time
	epochErr   error
	overBudget bool
}

func (f *fakePlatformData) Source(context.Context) cell.PlatformSource { return f.src }
func (f *fakePlatformData) Confirm(_ cell.ConfirmKind, _, key string) cell.ConfirmVerdict {
	switch {
	case f.neg[key]:
		return cell.ConfirmKnownNegative
	case f.overBudget:
		return cell.ConfirmOverBudget
	}
	return cell.ConfirmAsk
}
func (f *fakePlatformData) ConfirmedNegative(key string)               { f.neg[key] = true }
func (f *fakePlatformData) EpochAt(context.Context) (time.Time, error) { return f.epoch, f.epochErr }

// A credential the copy refuses is looked at once more on the primary; the
// primary's answer wins, its refusal is remembered, and a primary that cannot
// answer makes it 503, never 401. A copy that cannot be read is skipped.
// Past the fail-closed line no side is asked.
func TestCellPlatformConfirmsARefusalOnThePrimary(t *testing.T) {
	ctx := context.Background()
	pf := &fakePlatformData{neg: map[string]bool{}}
	cp := &CellPlatform{platform: pf, platformProjectID: "proj_platform"}
	var asked []string
	verify := func(replica, primary error) func(context.Context, CellPlatformSide) (string, error) {
		return func(_ context.Context, side CellPlatformSide) (string, error) {
			if side.Tokens == nil {
				asked = append(asked, "replica")
				return "replica", replica
			}
			asked = append(asked, "primary")
			return "primary", primary
		}
	}
	cp.primary = CellPlatformSide{Tokens: cellPlatformTokens{}}

	got, err := cellPlatformCheck(ctx, cp, "fresh", verify(domain.ErrInvalidToken(), nil))
	assert.NoError(t, err, "a session made a moment ago is found on the primary")
	assert.Equal(t, "primary", got)
	assert.Equal(t, []string{"replica", "primary"}, asked)

	asked = nil
	_, err = cellPlatformCheck(ctx, cp, "gone", verify(domain.ErrTokenRevoked(), domain.ErrTokenRevoked()))
	assert.True(t, isRejectedToken(err))
	_, err = cellPlatformCheck(ctx, cp, "gone", verify(domain.ErrTokenRevoked(), nil))
	assert.True(t, isRejectedToken(err), "the primary's no is remembered")
	assert.Equal(t, []string{"replica", "primary", "replica"}, asked)

	asked = nil
	_, err = cellPlatformCheck(ctx, cp, "moving", verify(domain.ErrInvalidToken(), errors.New("primary unreachable")))
	assert.False(t, isRejectedToken(err), "a refusal the primary could not confirm is no refusal (a false 401 signs the console out)")
	assert.True(t, errors.Is(err, domain.ErrUnavailable()), "it answers 503, which clients retry")

	asked = nil
	got, err = cellPlatformCheck(ctx, cp, "restarting", verify(domain.ErrUnavailable(), nil))
	assert.NoError(t, err, "a copy that cannot be read is read on the primary")
	assert.Equal(t, "primary", got)
	assert.Equal(t, []string{"replica", "primary"}, asked)

	pf.overBudget = true
	asked = nil
	_, err = cellPlatformCheck(ctx, cp, "flooded", verify(domain.ErrInvalidToken(), nil))
	assert.True(t, errors.Is(err, domain.ErrUnavailable()), "past the rate of second looks a refusal is 503, never a false 401")
	assert.Equal(t, []string{"replica"}, asked)
	asked = nil
	_, err = cellPlatformCheck(ctx, cp, "restarting", verify(domain.ErrUnavailable(), nil))
	assert.True(t, errors.Is(err, domain.ErrUnavailable()), "a copy that cannot be read spends the same budget")
	assert.Equal(t, []string{"replica"}, asked)
	pf.overBudget = false

	pf.src = cell.PlatformSource{PrimaryDown: true}
	asked = nil
	_, err = cellPlatformCheck(ctx, cp, "down", verify(domain.ErrInvalidToken(), nil))
	assert.True(t, errors.Is(err, domain.ErrUnavailable()), "a primary the probe found down is not asked")
	assert.Equal(t, []string{"replica"}, asked)
	pf.src = cell.PlatformSource{}

	pf.src = cell.PlatformSource{FailClosed: true}
	asked = nil
	_, err = cellPlatformCheck(ctx, cp, "any", verify(nil, nil))
	assert.True(t, errors.Is(err, domain.ErrUnavailable()))
	assert.Empty(t, asked)

	pf.src = cell.PlatformSource{Primary: true}
	asked = nil
	_, err = cellPlatformCheck(ctx, cp, "stale", verify(nil, domain.ErrInvalidToken()))
	assert.True(t, isRejectedToken(err))
	assert.Equal(t, []string{"primary"}, asked, "a stale copy is not read at all")
}

// fixedAccessTokens answers every access token with err.
type fixedAccessTokens struct {
	err   error
	asked *int
}

func (f fixedAccessTokens) Verify(context.Context, string) (*service.AccessToken, error) {
	*f.asked++
	return nil, f.err
}

// An access token the copy refuses is looked at on the primary only when the
// copy may not know enough: the key it names, or its grant or session. A
// signature, issuer or expiry that fails on a key the copy has fails on the
// primary too, so a made-up token on a known key spends no second look.
func TestCellPlatformLooksAgainOnlyAtAnAccessTokenTheCopyMayNotKnow(t *testing.T) {
	const token = "eyJhbGciOiJFZERTQSIsImtpZCI6ImsxIiwidHlwIjoiYXQrand0In0.e30.AAAA"
	for _, tt := range []struct {
		name        string
		copyErr     error
		wantPrimary int
	}{
		{name: "a bad signature on a key the copy has", copyErr: domain.ErrInvalidToken()},
		{name: "a key the copy does not have", copyErr: domain.ErrInvalidToken().WithParent(service.ErrUnknownSigningKey), wantPrimary: 1},
		{name: "a grant the copy does not have", copyErr: domain.ErrTokenRevoked(), wantPrimary: 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var copyAsked, primaryAsked int
			cp := &CellPlatform{
				platform:          &fakePlatformData{neg: map[string]bool{}},
				platformProjectID: "proj_platform",
				reader:            CellPlatformSide{AccessTokens: fixedAccessTokens{err: tt.copyErr, asked: &copyAsked}},
				primary:           CellPlatformSide{AccessTokens: fixedAccessTokens{err: domain.ErrInvalidToken(), asked: &primaryAsked}},
			}
			_, err := cellPlatformAccessTokens{cp: cp}.Verify(t.Context(), token)
			assert.True(t, isRejectedToken(err))
			assert.Equal(t, 1, copyAsked)
			assert.Equal(t, tt.wantPrimary, primaryAsked)
		})
	}
}

// A platform credential issued before the platform epoch was last raised is
// refused; a project's own and one without a creation time are not. While
// no epoch can be read, a platform credential is answered 503.
func TestCellPlatformEpochRefusesOlderPlatformCredentials(t *testing.T) {
	ctx := context.Background()
	epoch := time.Now().Add(-time.Minute)
	pf := &fakePlatformData{epoch: epoch}
	cp := &CellPlatform{platform: pf, platformProjectID: "proj_platform"}
	refused := func(t *domain.Token) bool {
		_, err := cp.epoch().check(ctx, t, nil)
		return errors.Is(err, domain.ErrTokenRevoked())
	}
	assert.True(t, refused(&domain.Token{ProjectID: "proj_platform", CreatedAt: epoch.Add(-time.Second)}))
	assert.False(t, refused(&domain.Token{ProjectID: "proj_platform", CreatedAt: epoch.Add(time.Second)}))
	assert.False(t, refused(&domain.Token{ProjectID: "proj_other", CreatedAt: epoch.Add(-time.Second)}))
	assert.False(t, refused(&domain.Token{ProjectID: "proj_platform"}))
	pf.epoch = time.Unix(0, 0)
	assert.False(t, refused(&domain.Token{ProjectID: "proj_platform", CreatedAt: epoch}), "an epoch never raised refuses nothing")

	pf.epochErr = cell.ErrPlatformUnavailable()
	_, err := cp.epoch().check(ctx, &domain.Token{ProjectID: "proj_platform", CreatedAt: epoch}, nil)
	assert.ErrorIs(t, err, domain.ErrUnavailable(), "no epoch read: 503, never the credential")
	_, err = cp.epoch().check(ctx, &domain.Token{ProjectID: "proj_other", CreatedAt: epoch}, nil)
	assert.NoError(t, err, "a project's own credential needs no epoch")
}

// recordingTokens is a token service that names itself on every token it is
// asked about.
type recordingTokens struct {
	service.TokenService
	name  string
	asked *[]string
}

func (r recordingTokens) IntrospectToken(_ context.Context, token string) (*domain.Token, error) {
	*r.asked = append(*r.asked, r.name)
	return &domain.Token{ProjectID: domain.SessionTokenProject(token), Type: domain.TokenTypeSessionToken}, nil
}

// A cell checks a platform session token by its record in the control
// plane's database, its own projects' session tokens in its own, and refuses
// a token sealed with a key of the control plane's without reading anything:
// it holds none of them (D95).
func TestCellPlatformTokensRouteByWhoseTokenItIs(t *testing.T) {
	t.Parallel()
	secret, _, err := domain.NewSessionTokenSecret()
	require.NoError(t, err)

	var asked []string
	keys := servicemocks.NewMockKeyService(gomock.NewController(t))
	keys.EXPECT().GetCrypter(gomock.Any(), "enc_key_platform", gomock.Any()).Return(nil, domain.ErrEncryptionKeyNotFound()).Times(2)
	cp := &CellPlatform{
		platform:          &fakePlatformData{neg: map[string]bool{}},
		platformProjectID: "proj_platform",
		reader:            CellPlatformSide{Tokens: recordingTokens{name: "control plane copy", asked: &asked}},
		primary:           CellPlatformSide{Tokens: recordingTokens{name: "control plane primary", asked: &asked}},
		localKeys:         keys,
	}
	tokens := cellPlatformTokens{TokenService: recordingTokens{name: "cell", asked: &asked}, cp: cp}

	_, err = tokens.IntrospectToken(t.Context(), domain.SessionTokenString("proj_platform", "tkn_1", secret))
	require.NoError(t, err)
	_, err = tokens.IntrospectToken(t.Context(), domain.SessionTokenString("proj_customer", "tkn_2", secret))
	require.NoError(t, err)
	assert.Equal(t, []string{"control plane copy", "cell"}, asked)

	var raw [32]byte
	_, err = rand.Read(raw[:])
	require.NoError(t, err)
	sealed, err := (&domain.Token{ProjectID: "proj_platform", TokenID: "tkn_3", Type: domain.TokenTypeProjectToken}).
		JWE(op.NewAES256GCMCrypto(raw, "enc_key_platform"))
	require.NoError(t, err)
	for range 2 { // a key id a caller names is looked up, never remembered
		_, err = tokens.IntrospectToken(t.Context(), sealed)
		require.ErrorIs(t, err, domain.ErrInvalidToken())
	}
	assert.Equal(t, []string{"control plane copy", "cell"}, asked, "nothing was read for the sealed token")
}

// Bearers that can never be valid (a wrong checksum, not a token at all) are
// refused without a second look on the primary, so a flood of them does not
// spend the instance's confirmations that a credential newer than the copy
// needs.
func TestCellPlatformRefusesAMalformedCredentialWithoutConfirming(t *testing.T) {
	pf := &fakePlatformData{neg: map[string]bool{}, overBudget: true}
	side := CellPlatformSide{
		Tokens:               service.NewTokenService(nil, nil),
		PersonalAccessTokens: service.NewPersonalAccessTokenService(nil, "proj_platform", nil),
		AccessTokens:         service.NewAccessTokenVerifier(nil, nil, "proj_platform", "https://issuer"),
	}
	cp := &CellPlatform{platform: pf, platformProjectID: "proj_platform", reader: side, primary: side}

	_, err := cellPlatformTokens{cp: cp}.IntrospectToken(t.Context(), "zst_proj_platform.01ABC_notbase62-and-no-checksum")
	assert.ErrorIs(t, err, domain.ErrInvalidToken())
	_, err = cellPlatformPATs{cp: cp}.Verify(t.Context(), "zpat_garbage")
	assert.ErrorIs(t, err, domain.ErrInvalidToken())
	_, err = cellPlatformAccessTokens{cp: cp}.Verify(t.Context(), "a.b.c")
	assert.ErrorIs(t, err, domain.ErrInvalidToken())
}

type createdTokens struct {
	service.TokenService
	created time.Time
}

func (c createdTokens) IntrospectToken(_ context.Context, token string) (*domain.Token, error) {
	return &domain.Token{ProjectID: domain.SessionTokenProject(token), Type: domain.TokenTypeSessionToken, CreatedAt: c.created}, nil
}

type createdPATs time.Time

func (c createdPATs) Verify(context.Context, string) (*domain.Token, error) {
	return &domain.Token{ProjectID: "proj_platform", CreatedAt: time.Time(c)}, nil
}

// A control plane and its read side in a region refuse a platform session
// token or personal access token issued before the platform epoch, as a
// cell does, so neither mints a credential for one; a project's own session
// tokens are not the platform's to refuse, and an epoch that cannot be read
// answers 503, never 401.
func TestTheControlPlaneRefusesPlatformCredentialsBeforeTheEpoch(t *testing.T) {
	epoch := time.Now().Add(-time.Minute)
	var epochErr error
	at := func(context.Context) (time.Time, error) { return epoch, epochErr }
	secret, _, err := domain.NewSessionTokenSecret()
	require.NoError(t, err)
	platformSession := domain.SessionTokenString("proj_platform", "tkn_1", secret)

	for _, created := range []time.Time{epoch.Add(-time.Second), epoch.Add(time.Second)} {
		s := NewSecurityHandler(PlatformEpochTokens(createdTokens{created: created}, "proj_platform", at)).WithPlatformProject("proj_platform").
			WithPersonalAccessTokens(createdPATs(created)).WithPlatformEpoch(at)
		_, err := s.tokenService.IntrospectToken(t.Context(), platformSession)
		_, perr := s.personalAccessTokens.Verify(t.Context(), "zpat_x")
		if created.Before(epoch) {
			assert.ErrorIs(t, err, domain.ErrTokenRevoked())
			assert.ErrorIs(t, perr, domain.ErrTokenRevoked())
		} else {
			assert.NoError(t, err)
			assert.NoError(t, perr)
		}
		_, err = s.tokenService.IntrospectToken(t.Context(), domain.SessionTokenString("proj_customer", "tkn_2", secret))
		assert.NoError(t, err, "a project's own session token")
	}

	epochErr = assert.AnError
	_, err = PlatformEpochTokens(createdTokens{created: epoch.Add(time.Second)}, "proj_platform", at).IntrospectToken(t.Context(), platformSession)
	assert.ErrorIs(t, err, domain.ErrUnavailable())
	assert.False(t, isRejectedToken(err))

	_, err = PlatformEpochTokens(createdTokens{created: epoch.Add(-time.Second)}, "proj_platform", nil).IntrospectToken(t.Context(), platformSession)
	assert.NoError(t, err, "a server without cells has no epoch")
}
