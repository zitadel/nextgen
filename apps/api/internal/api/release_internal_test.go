package api

import (
	"context"
	"net/http"
	"testing"

	"github.com/go-faster/jx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
)

// Pins the release resource-flavored answers through the resolver gate. The
// pair that matters is the foreign-project one: a write reports the project as
// missing and a read reports the release as missing, so neither confirms that
// the other project exists.
func TestReleaseAccessRow(t *testing.T) {
	stmts := stubAuthzStmts{granted: []string{"proj_a"}}
	operator := WithScopeContext(context.Background(), ScopeContext{
		ProjectID:     "proj_a",
		Scope:         []string{"project.write", "project.read"},
		PrincipalType: domain.AuthzPrincipalTypeSKProj,
		PrincipalID:   "proj_a",
	})
	preview := WithScopeContext(context.Background(), ScopeContext{
		ProjectID:     "proj_a",
		Scope:         []string{"project.read"},
		PrincipalType: domain.AuthzPrincipalTypeSKProj,
		PrincipalID:   "proj_a",
	})

	require.NoError(t, requireProjectAccess(operator, stmts, "proj_a", releaseAccess, opWrite),
		"own-project write with the project secret should pass")
	require.NoError(t, requireProjectAccess(operator, stmts, "proj_a", releaseAccess, opRead),
		"own-project read with the project secret should pass")

	assertDomainCode(t, requireProjectAccess(operator, stmts, "proj_b", releaseAccess, opWrite),
		domain.ErrReleaseProjectNotFound().Code)
	assertDomainCode(t, requireProjectAccess(operator, stmts, "proj_b", releaseAccess, opRead),
		domain.ErrReleaseNotFound().Code)

	// Releases are management-plane, so a browser credential is denied rather
	// than served a read: project.read alone never reaches the resolver.
	assertDomainCode(t, requireProjectAccess(preview, stmts, "proj_a", releaseAccess, opWrite),
		domain.ErrReleasePermissionDenied().Code)
	assertDomainCode(t, requireProjectAccess(preview, stmts, "proj_a", releaseAccess, opRead),
		domain.ErrReleasePermissionDenied().Code)

	// No credential at all answers as a miss, not as a denial, for the same
	// reason the foreign-project case does.
	assertDomainCode(t, requireProjectAccess(context.Background(), stmts, "proj_a", releaseAccess, opWrite),
		domain.ErrReleaseProjectNotFound().Code)
	assertDomainCode(t, requireProjectAccess(context.Background(), stmts, "proj_a", releaseAccess, opRead),
		domain.ErrReleaseNotFound().Code)

	t.Run("foothold but missing permission is forbidden", func(t *testing.T) {
		deny := false
		foothold := true
		narrow := stubAuthzStmts{allowCheck: &deny, foothold: &foothold}
		assertDomainCode(t, requireProjectAccess(operator, narrow, "proj_a", releaseAccess, opWrite),
			domain.ErrReleasePermissionDenied().Code)
	})

	// Listing runs a different gate, so the codes it refuses with are worth
	// pinning too. How that gate narrows a partial view is machinery every
	// resource shares, and TestRequireProjectListAccess already covers it.
	t.Run("listing refuses with the same release-flavored codes", func(t *testing.T) {
		_, _, err := requireProjectListAccess(operator, stmts, "proj_b", releaseAccess, domain.ResourceKindRelease)
		assertDomainCode(t, err, domain.ErrReleaseNotFound().Code)

		_, _, err = requireProjectListAccess(preview, stmts, "proj_a", releaseAccess, domain.ResourceKindRelease)
		assertDomainCode(t, err, domain.ErrReleasePermissionDenied().Code)

		_, _, err = requireProjectListAccess(context.Background(), stmts, "proj_a", releaseAccess, domain.ResourceKindRelease)
		assertDomainCode(t, err, domain.ErrReleaseNotFound().Code)
	})
}

// Pins the request contract of POST /releases/build at the decoder: a closed
// bundle with a single branding. A generator or schema change that loosens it
// fails here rather than reaching the handler.
func TestBuildReleaseRequestShape(t *testing.T) {
	t.Parallel()

	accepted := map[string]string{
		"branding only": `{"bundle":{"branding":{}}}`,
		// Every kind is optional, and a kind's array may be empty. An empty
		// bundle as a whole is the server's to refuse, not the decoder's.
		"empty kinds": `{"bundle":{"schemas":[],"flow_definitions":[]}}`,
		"schema url":  `{"bundle":{"schemas":[{"kind":"schema-url","url":"https://acme.example/human.json"}]}}`,
		"oauth only":  `{"bundle":{"oauth":{"enabled":true}}}`,
	}
	for name, body := range accepted {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := decodeBuildReleaseRequest(body)
			require.NoError(t, err)
		})
	}

	refused := map[string]string{
		"no bundle":          `{"message":"no content"}`,
		"pointers":           `{"pointers":[{"kind":"schema","revision_id":"sch_1"}],"bundle":{"branding":{}}}`,
		"unknown bundle key": `{"bundle":{"flowDefinitions":[{}]}}`,
		// A project has one branding: an array of them is refused at
		// decoding, before it can be materialised element by element.
		"branding as an array": `{"bundle":{"branding":[{},{}]}}`,
		// OAuth settings have one required field and no default for it, so an
		// empty object says nothing and is refused; so is a second key.
		"oauth without enabled":     `{"bundle":{"oauth":{}}}`,
		"oauth with an unknown key": `{"bundle":{"oauth":{"enabled":true,"issuer":"https://acme.example"}}}`,
		"oauth as an array":         `{"bundle":{"oauth":[{"enabled":true}]}}`,
	}
	for name, body := range refused {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := decodeBuildReleaseRequest(body)
			assert.Error(t, err)
		})
	}
}

// decodeBuildReleaseRequest runs what the server runs on a request body:
// decode, then validate.
func decodeBuildReleaseRequest(body string) (api.BuildReleaseRequest, error) {
	var req api.BuildReleaseRequest
	if err := req.Decode(jx.DecodeStr(body)); err != nil {
		return req, err
	}
	return req, req.Validate()
}

// A revoked release and one still served are both conflicts.
func TestReleaseErrorResponseConflicts(t *testing.T) {
	assert.Equal(t, http.StatusConflict, releaseErrorResponse(domain.ErrReleaseRevoked()).StatusCode)
	assert.Equal(t, http.StatusConflict, releaseErrorResponse(domain.ErrReleaseNotDeployed(nil)).StatusCode)
	assert.Equal(t, http.StatusConflict, releaseErrorResponse(domain.ErrReleaseNoDefault()).StatusCode)
	assert.Equal(t, http.StatusConflict, releaseErrorResponse(domain.ErrReleaseInUse(domain.ReleaseInUseDetails{})).StatusCode)
}

// The 409 names every origin still serving the release and its kind, so the
// caller can deploy, roll back or remove the preview before revoking again.
func TestReleaseInUseResponseCarriesOrigins(t *testing.T) {
	resp, ok := releaseInUseResponse(t.Context(), domain.ErrReleaseInUse(domain.ReleaseInUseDetails{Origins: []domain.ReleaseInUseOrigin{
		{Origin: "https://app.acme.com", DeploymentID: "dep_1", Kind: domain.DeploymentOriginKindPrimary},
		{Origin: "https://pr-1-acme.vercel.app", DeploymentID: "dep_2", Kind: domain.DeploymentOriginKindPreview},
	}}))
	require.True(t, ok)
	assert.Equal(t, api.ErrorCode(domain.ErrReleaseInUse(domain.ReleaseInUseDetails{}).Code), resp.Code)
	assert.Equal(t, []api.RevokeReleaseConflictDetailsOriginsItem{
		{Origin: "https://app.acme.com", DeploymentID: "dep_1", Kind: api.DeploymentKindPrimary},
		{Origin: "https://pr-1-acme.vercel.app", DeploymentID: "dep_2", Kind: api.DeploymentKindPreview},
	}, resp.Details.Origins)
}

// Without the origins the 409 cannot name them, so the generic envelope answers.
func TestReleaseInUseResponseNeedsOrigins(t *testing.T) {
	_, ok := releaseInUseResponse(t.Context(), domain.ErrReleaseInUse(domain.ReleaseInUseDetails{}).WithDetails(nil))
	assert.False(t, ok)
}

func TestRequireBuildKindScopes(t *testing.T) {
	t.Parallel()

	bundle := api.ConfigurationBundle{
		Branding: api.NewOptBranding(api.Branding{
			Layout: api.NewOptBrandingLayout(api.BrandingLayoutCentered),
		}),
		Idps: []api.IdpConnection{{Slug: "google"}},
	}

	t.Run("project.write covers every kind", func(t *testing.T) {
		ctx := WithScopeContext(context.Background(), ScopeContext{
			ProjectID: "proj_a",
			Scope:     []string{"project.write", "release.write"},
		})
		require.NoError(t, requireBuildKindScopes(ctx, bundle))
	})

	t.Run("a person's token builds with the kinds its ceiling carries", func(t *testing.T) {
		person := func(scopes ...string) context.Context {
			return WithScopeContext(context.Background(), ScopeContext{
				ProjectID:     "proj_a",
				PrincipalType: domain.AuthzPrincipalTypeUser,
				PrincipalID:   "user_a",
				Ceiling:       scopes,
				Limited:       true,
			})
		}
		require.NoError(t, requireBuildKindScopes(person("release.write", "idp.write", "branding.write"), bundle))
		err := requireBuildKindScopes(person("release.write", "idp.write"), bundle)
		assertDomainCode(t, err, domain.ErrReleasePermissionDenied().Code)
		assert.Contains(t, err.Error(), "branding.write")
	})

	t.Run("a person's session is decided by the role gate", func(t *testing.T) {
		ctx := WithScopeContext(context.Background(), ScopeContext{
			ProjectID:     "proj_a",
			PrincipalType: domain.AuthzPrincipalTypeUser,
			PrincipalID:   "user_a",
		})
		require.NoError(t, requireBuildKindScopes(ctx, bundle))
	})

	t.Run("missing branding.write is named", func(t *testing.T) {
		ctx := WithScopeContext(context.Background(), ScopeContext{
			ProjectID: "proj_a",
			Scope:     []string{"release.write", "idp.write"},
		})
		err := requireBuildKindScopes(ctx, bundle)
		require.Error(t, err)
		assertDomainCode(t, err, domain.ErrReleasePermissionDenied().Code)
		assert.Contains(t, err.Error(), "branding.write")
	})

	t.Run("missing idp.write is named", func(t *testing.T) {
		ctx := WithScopeContext(context.Background(), ScopeContext{
			ProjectID: "proj_a",
			Scope:     []string{"release.write", "branding.write"},
		})
		err := requireBuildKindScopes(ctx, bundle)
		require.Error(t, err)
		assertDomainCode(t, err, domain.ErrReleasePermissionDenied().Code)
		assert.Contains(t, err.Error(), "idp.write")
	})

	t.Run("missing policy.write is named", func(t *testing.T) {
		ctx := WithScopeContext(context.Background(), ScopeContext{
			ProjectID: "proj_a",
			Scope:     []string{"release.write"},
		})
		err := requireBuildKindScopes(ctx, api.ConfigurationBundle{
			Policies: []api.PublishPolicyRequest{api.NewPasswordSetPolicyInputPublishPolicyRequest(api.PasswordSetPolicyInput{
				Operation: api.PasswordSetPolicyInputOperationAuthFactorPasswordSet,
			})},
		})
		require.Error(t, err)
		assertDomainCode(t, err, domain.ErrReleasePermissionDenied().Code)
		assert.Contains(t, err.Error(), "policy.write")
	})

	t.Run("missing oauth_settings.write is named", func(t *testing.T) {
		ctx := WithScopeContext(context.Background(), ScopeContext{
			ProjectID: "proj_a",
			Scope:     []string{"release.write"},
		})
		err := requireBuildKindScopes(ctx, api.ConfigurationBundle{
			OAuth: api.NewOptOAuthSettings(api.OAuthSettings{Enabled: true}),
		})
		require.Error(t, err)
		assertDomainCode(t, err, domain.ErrReleasePermissionDenied().Code)
		assert.Contains(t, err.Error(), "oauth_settings.write")
	})

	t.Run("missing release_retention_settings.write is named", func(t *testing.T) {
		ctx := WithScopeContext(context.Background(), ScopeContext{
			ProjectID: "proj_a",
			Scope:     []string{"release.write"},
		})
		err := requireBuildKindScopes(ctx, api.ConfigurationBundle{
			ReleaseRetention: api.NewOptReleaseRetentionSettings(api.ReleaseRetentionSettings{}),
		})
		require.Error(t, err)
		assertDomainCode(t, err, domain.ErrReleasePermissionDenied().Code)
		assert.Contains(t, err.Error(), "release_retention_settings.write")
	})

	t.Run("the project secret builds with release retention", func(t *testing.T) {
		project := &domain.Project{ID: "proj_a"}
		ctx := WithScopeContext(context.Background(), ScopeContext{
			ProjectID: project.ID,
			Scope:     project.Token().Scope,
		})
		require.NoError(t, requireBuildKindScopes(ctx, api.ConfigurationBundle{
			ReleaseRetention: api.NewOptReleaseRetentionSettings(api.ReleaseRetentionSettings{Keep: api.NewOptInt(2)}),
		}))
	})

	t.Run("empty kinds need no extra scope", func(t *testing.T) {
		ctx := WithScopeContext(context.Background(), ScopeContext{
			ProjectID: "proj_a",
			Scope:     []string{"release.write"},
		})
		require.NoError(t, requireBuildKindScopes(ctx, api.ConfigurationBundle{}))
	})
}

// The bundle's oauth singleton maps onto the build input under the project
// the path names, so the service can validate it like branding.
func TestMapBuildReleaseRequestMapsOAuth(t *testing.T) {
	t.Parallel()

	input, err := mapBuildReleaseRequest("proj_1", &api.BuildReleaseRequest{
		Bundle: api.ConfigurationBundle{OAuth: api.NewOptOAuthSettings(api.OAuthSettings{Enabled: true})},
	})
	require.NoError(t, err)
	require.NotNil(t, input.OAuth)
	assert.Equal(t, "proj_1", input.OAuth.ProjectID)
	assert.True(t, input.OAuth.Enabled)

	without, err := mapBuildReleaseRequest("proj_1", &api.BuildReleaseRequest{})
	require.NoError(t, err)
	assert.Nil(t, without.OAuth)
}

// Release retention settings without keep keep none; a bundle without them sets none.
func TestMapBuildReleaseRequestMapsReleaseRetention(t *testing.T) {
	t.Parallel()

	input, err := mapBuildReleaseRequest("proj_1", &api.BuildReleaseRequest{
		Bundle: api.ConfigurationBundle{ReleaseRetention: api.NewOptReleaseRetentionSettings(api.ReleaseRetentionSettings{})},
	})
	require.NoError(t, err)
	assert.Equal(t, new(0), input.RetentionKeep)

	without, err := mapBuildReleaseRequest("proj_1", &api.BuildReleaseRequest{})
	require.NoError(t, err)
	assert.Nil(t, without.RetentionKeep)
}

// An OAuth settings revision is read back under its own envelope, and its
// errors map like branding's.
func TestOAuthSettingsResponses(t *testing.T) {
	t.Parallel()

	resp := oauthSettingsRevisionResponse(&domain.OAuthSettings{ID: "oauthset_1", Enabled: true})
	assert.Equal(t, "oauthset_1", resp.ID)
	assert.True(t, resp.OAuth.Enabled)

	assert.Equal(t, http.StatusNotFound, oauthSettingsErrorResponse(domain.ErrOAuthSettingsNotFound()).StatusCode)
	assert.Equal(t, http.StatusForbidden, oauthSettingsErrorResponse(domain.ErrOAuthSettingsPermissionDenied()).StatusCode)
	assert.Equal(t, http.StatusBadRequest, oauthSettingsErrorResponse(domain.ErrOAuthSettingsMissingProjectID()).StatusCode)
	assert.Equal(t, http.StatusNotFound, errorResponse(domain.ErrOAuthSettingsNotFound()).StatusCode, "errorResponse routes the prefix")
}
