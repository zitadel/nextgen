package api

import (
	"testing"

	"github.com/ogen-go/ogen/ogenerrors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service/mocks"
)

const (
	sortPlatform = "proj_platform"
	sortProject  = "proj_local_01JAAAAAAAAAAAAAAAAAAAAAAA"
	sortOther    = "proj_local_01JBBBBBBBBBBBBBBBBBBBBBBB"
	sortUS1      = "proj_us1_01JCCCCCCCCCCCCCCCCCCCCCCC"
)

// TestClassifyCredential pins ADR 104 §5's table, row by row: what a
// credential is, from its shape and its unauthenticated header alone.
func TestClassifyCredential(t *testing.T) {
	t.Parallel()

	sorter := credentialSorter{platformProjectID: sortPlatform, platformIssuer: testPlatformIssuer}
	refused := ogenerrors.ErrSecurityRequirementIsNotSatisfied

	for _, tc := range []struct {
		name        string
		sorter      *credentialSorter
		raw         string
		pathProject string
		want        credentialKind
		wantErr     error
	}{
		// zpat_…: the platform's.
		{name: "personal access token", raw: domain.PersonalAccessTokenPrefix + "01JD3B7K2M9P4R6T8V0X2Z4C6E_secret", pathProject: sortProject, want: credentialPlatformPAT},
		{name: "personal access token on a path naming no project", raw: domain.PersonalAccessTokenPrefix + "x", want: credentialPlatformPAT},

		// A signed token: routed by its iss, read unverified.
		{name: "signed token of the platform's issuer", raw: signedFixture(testPlatformIssuer), pathProject: sortProject, want: credentialPlatformAccessToken},
		{name: "signed token of another issuer", raw: signedFixture("https://zitadel.example/oauth/" + sortProject), pathProject: sortProject, wantErr: refused},
		{name: "signed token naming no issuer", raw: signedFixture(""), wantErr: refused},
		{name: "signed token whose claims do not decode", raw: "header.claims.signature", wantErr: refused},
		{name: "signed token whose claims are no JSON object", raw: segment("a") + "." + segment([]string{"iss"}) + ".sig", wantErr: refused},
		{name: "signed token on a server that takes none", sorter: &credentialSorter{platformProjectID: sortPlatform}, raw: signedFixture(testPlatformIssuer), wantErr: refused},

		// A sealed token: routed by the project its protected header names.
		{name: "sealed token naming the platform", raw: sealedFixture(sortPlatform), pathProject: sortProject, want: credentialPlatformSealed},
		{name: "sealed token naming the platform on its own path", raw: sealedFixture(sortPlatform), pathProject: sortPlatform, want: credentialPlatformSealed},
		{name: "sealed token naming another project", raw: sealedFixture(sortOther), pathProject: sortProject, wantErr: domain.ErrAuthProjectMismatch()},
		{name: "sealed token of a project on the platform's path", raw: sealedFixture(sortProject), pathProject: sortPlatform, wantErr: domain.ErrAuthProjectMismatch()},
		{name: "sealed token naming the path's project", raw: sealedFixture(sortProject), pathProject: sortProject, want: credentialProjectSealed},
		{name: "sealed token on a path naming no project", raw: sealedFixture(sortProject), want: credentialProjectSealed},
		{name: "sealed token without the header", raw: sealedFixture(""), pathProject: sortProject, wantErr: refused},
		{name: "sealed token without the header on a path naming no project", raw: sealedFixture(""), wantErr: refused},
		{name: "sealed token without the header on the path of a project created before cells", raw: sealedFixture(""), pathProject: "proj_01JAAAAAAAAAAAAAAAAAAAAAAA", want: credentialProjectSealed},
		{name: "sealed token whose header does not decode", raw: "not-base64!.key.iv.ciphertext.tag", wantErr: refused},
		{name: "sealed token whose header is no JSON object", raw: segment("proj") + ".key.iv.ciphertext.tag", wantErr: refused},
		{
			name:   "sealed token naming the platform on a server without one",
			sorter: &credentialSorter{}, raw: sealedFixture(sortPlatform), pathProject: sortProject,
			wantErr: domain.ErrAuthProjectMismatch(),
		},

		// A project secret of a cell's project: zs_<cell>_ before the
		// sealed token, which must name that cell's project (ADR 104 §8).
		{name: "prefixed secret of its cell's project", raw: "zs_us1_" + sealedFixture(sortUS1), pathProject: sortUS1, want: credentialProjectSealed},
		{name: "prefixed secret on a path naming no project", raw: "zs_us1_" + sealedFixture(sortUS1), want: credentialProjectSealed},
		{name: "unprefixed secret of a cell's project", raw: sealedFixture(sortUS1), pathProject: sortUS1, want: credentialProjectSealed},
		{name: "prefix naming another cell", raw: "zs_eu1_" + sealedFixture(sortUS1), pathProject: sortUS1, wantErr: refused},
		{name: "prefix on a project of no cell", raw: "zs_us1_" + sealedFixture(sortPlatform), pathProject: sortPlatform, wantErr: refused},
		{name: "prefix with a malformed cell", raw: "zs_US1_" + sealedFixture(sortUS1), pathProject: sortUS1, wantErr: refused},
		{name: "prefix on a secret sealed before tokens named their project", raw: "zs_local_" + sealedFixture(""), pathProject: "proj_01JAAAAAAAAAAAAAAAAAAAAAAA", wantErr: refused},
		{name: "prefix with nothing after it", raw: "zs_us1_", wantErr: refused},
		{name: "prefix before a signed token", raw: "zs_us1_" + signedFixture(testPlatformIssuer), wantErr: refused},

		// Any other shape is no credential of this server.
		{name: "one part", raw: "opaque", wantErr: refused},
		{name: "two parts", raw: "a.b", wantErr: refused},
		{name: "four parts", raw: "a.b.c.d", wantErr: refused},
		{name: "six parts", raw: sealedFixture(sortProject) + ".extra", wantErr: refused},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s := sorter
			if tc.sorter != nil {
				s = *tc.sorter
			}
			got, err := s.classifyCredential(tc.raw, tc.pathProject)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				assert.Equal(t, credentialRefused, got)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestCredentialKind(t *testing.T) {
	t.Parallel()
	for kind, want := range map[credentialKind]struct{ platform, sealed bool }{
		credentialRefused:             {},
		credentialPlatformPAT:         {platform: true},
		credentialPlatformAccessToken: {platform: true},
		credentialPlatformSealed:      {platform: true, sealed: true},
		credentialProjectSealed:       {sealed: true},
	} {
		assert.Equal(t, want.platform, kind.platform(), "platform() of %d", kind)
		assert.Equal(t, want.sealed, kind.sealed(), "sealed() of %d", kind)
	}
}

// A bearer is sorted before it is introspected: one of another project, or
// one naming none, is refused by what it claims, and one of the path's
// project or of the platform does.
func TestHandleOAuth2SortsTheBearerFirst(t *testing.T) {
	t.Parallel()

	onPath := withPathProject(t.Context(), sortProject)

	t.Run("a secret of another project is refused whether or not it opens", func(t *testing.T) {
		t.Parallel()
		tokens := mocks.NewMockTokenService(gomock.NewController(t))
		// Opened only to name its project on the request's event.
		tokens.EXPECT().IntrospectToken(gomock.Any(), sealedFixture(sortOther)).Return(nil, domain.ErrInvalidToken())
		_, err := NewSecurityHandler(tokens).WithPlatformProject(sortPlatform).
			HandleOAuth2(onPath, api.GetProjectOperation, api.OAuth2{Token: sealedFixture(sortOther)})
		require.ErrorIs(t, err, domain.ErrAuthProjectMismatch())
	})

	t.Run("a sealed token naming no project is refused before it is decrypted", func(t *testing.T) {
		t.Parallel()
		tokens := mocks.NewMockTokenService(gomock.NewController(t)) // no call expected
		_, err := NewSecurityHandler(tokens).WithPlatformProject(sortPlatform).
			HandleOAuth2(onPath, api.GetProjectOperation, api.OAuth2{Token: sealedFixture("")})
		require.ErrorIs(t, err, ogenerrors.ErrSecurityRequirementIsNotSatisfied)
	})

	t.Run("a signed token of another issuer is refused before it is verified", func(t *testing.T) {
		t.Parallel()
		verifier := &stubAccessTokens{token: personToken(testAPIAudience, "project.read")}
		_, err := accessTokenHandler(verifier).
			HandleOAuth2(onPath, api.GetProjectOperation, api.OAuth2{Token: signedFixture("https://elsewhere.example")})
		require.ErrorIs(t, err, ogenerrors.ErrSecurityRequirementIsNotSatisfied)
		assert.Zero(t, verifier.calls)
	})

	t.Run("a secret of the path's project is decrypted and checked", func(t *testing.T) {
		t.Parallel()
		raw := sealedFixture(sortProject)
		tokens := mocks.NewMockTokenService(gomock.NewController(t))
		tokens.EXPECT().IntrospectToken(gomock.Any(), raw).Return(&domain.Token{
			ProjectID: sortProject, TokenID: "tkn_1", Type: domain.TokenTypeProjectToken, Scope: []string{"project.read"},
		}, nil)
		ctx, err := NewSecurityHandler(tokens).WithPlatformProject(sortPlatform).
			HandleOAuth2(onPath, api.GetProjectOperation, api.OAuth2{Token: raw})
		require.NoError(t, err)
		scope, ok := GetScopeContext(ctx)
		require.True(t, ok)
		assert.Equal(t, sortProject, scope.ProjectID)
	})

	t.Run("a secret of the platform project is decrypted, and held to the path after", func(t *testing.T) {
		t.Parallel()
		raw := sealedFixture(sortPlatform)
		tokens := mocks.NewMockTokenService(gomock.NewController(t))
		tokens.EXPECT().IntrospectToken(gomock.Any(), raw).Return(&domain.Token{
			ProjectID: sortPlatform, TokenID: "tkn_1", Type: domain.TokenTypeProjectToken, Scope: []string{"project.read"},
		}, nil)
		_, err := NewSecurityHandler(tokens).WithPlatformProject(sortPlatform).
			HandleOAuth2(onPath, api.GetProjectOperation, api.OAuth2{Token: raw})
		require.ErrorIs(t, err, domain.ErrAuthProjectMismatch(), "a secret acts on its own project only, as before")
	})

	t.Run("a secret on a person's own read is passed over unsorted", func(t *testing.T) {
		t.Parallel()
		tokens := mocks.NewMockTokenService(gomock.NewController(t)) // no call expected
		for _, raw := range []string{sealedFixture(sortOther), sealedFixture("")} {
			_, err := NewSecurityHandler(tokens).WithPlatformProject(sortPlatform).
				HandleOAuth2(onPath, api.GetMyUserOperation, api.OAuth2{Token: raw})
			require.ErrorIs(t, err, ogenerrors.ErrSkipServerSecurity)
		}
	})

	t.Run("a credential of another project is no credential to the MCP endpoint", func(t *testing.T) {
		t.Parallel()
		tokens := mocks.NewMockTokenService(gomock.NewController(t)) // no call expected
		_, ok, err := NewSecurityHandler(tokens).WithPlatformProject(sortPlatform).
			CredentialOfBearer(onPath, sealedFixture(sortOther))
		require.NoError(t, err, "a refusal is no server fault")
		assert.False(t, ok)
	})
}

// A session cookie is sorted before it is introspected too. One of another
// project is refused with auth.project_mismatch, except on a person's own
// operations, which read it and answer sess.project_mismatch themselves.
func TestHandleSessionCookieSortsTheCookieFirst(t *testing.T) {
	t.Parallel()

	onPath := withPathProject(safeRequestContext(t), sortProject)
	sessionOf := func(project string) *domain.Token {
		return &domain.Token{
			ProjectID: project, TokenID: "tkn_1", UserID: "user_1",
			Type: domain.TokenTypeSessionToken, SessionID: new("sess_1"),
		}
	}

	t.Run("a session of another project is refused before it is decrypted", func(t *testing.T) {
		t.Parallel()
		tokens := mocks.NewMockTokenService(gomock.NewController(t)) // no call expected
		_, err := NewSecurityHandler(tokens).WithPlatformProject(sortPlatform).
			HandleSessionCookie(onPath, api.QueryUsersOperation, api.SessionCookie{APIKey: sealedFixture(sortOther)})
		require.ErrorIs(t, err, domain.ErrAuthProjectMismatch())
	})

	t.Run("a cookie naming no project, or of another shape, is refused before it is decrypted", func(t *testing.T) {
		t.Parallel()
		tokens := mocks.NewMockTokenService(gomock.NewController(t)) // no call expected
		for _, raw := range []string{sealedFixture(""), "opaque", signedFixture(testPlatformIssuer), domain.PersonalAccessTokenPrefix + "x"} {
			_, err := NewSecurityHandler(tokens).WithPlatformProject(sortPlatform).
				HandleSessionCookie(onPath, api.QueryUsersOperation, api.SessionCookie{APIKey: raw})
			require.ErrorIs(t, err, ogenerrors.ErrSecurityRequirementIsNotSatisfied, raw)
		}
	})

	for _, project := range []string{sortProject, sortPlatform} {
		t.Run("a session of "+project+" is decrypted and checked", func(t *testing.T) {
			t.Parallel()
			raw := sealedFixture(project)
			tokens := mocks.NewMockTokenService(gomock.NewController(t))
			tokens.EXPECT().IntrospectToken(gomock.Any(), raw).Return(sessionOf(project), nil)
			ctx, err := NewSecurityHandler(tokens).WithPlatformProject(sortPlatform).
				HandleSessionCookie(onPath, api.QueryUsersOperation, api.SessionCookie{APIKey: raw})
			require.NoError(t, err)
			scope, ok := GetScopeContext(ctx)
			require.True(t, ok)
			assert.Equal(t, project, scope.ProjectID)
		})
	}

	t.Run("a person's own operation reads a session of another project", func(t *testing.T) {
		t.Parallel()
		raw := sealedFixture(sortOther)
		tokens := mocks.NewMockTokenService(gomock.NewController(t))
		tokens.EXPECT().IntrospectToken(gomock.Any(), raw).Return(sessionOf(sortOther), nil)
		ctx, err := NewSecurityHandler(tokens).WithPlatformProject(sortPlatform).
			HandleSessionCookie(onPath, api.GetMySessionOperation, api.SessionCookie{APIKey: raw})
		require.NoError(t, err)
		_, err = requireSelf(ctx, sortProject)
		require.ErrorIs(t, err, domain.ErrSessionProjectMismatch(), "the operation refuses it once read, as before")
	})
}

// The operations that hold a session to their project themselves are the
// ones the spec marks x-zitadel-self.
func TestHoldsSessionToProjectIsTheSelfServiceClass(t *testing.T) {
	t.Parallel()
	for name, spec := range bundledOperations(t) {
		assert.Equal(t, spec.self, holdsSessionToProject(api.OperationName(name)), name)
	}
}
