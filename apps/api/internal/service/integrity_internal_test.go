package service

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/zitadel/nextgen/internal/domain"
)

// A single save answers an invalid document of its own with that document's
// error, and a broken link the rules name, or any save of files, with a
// refusal of the configuration.
func TestOwnDocumentError(t *testing.T) {
	t.Parallel()

	one := func(err domain.Error) error {
		return &BundleValidationError{Resources: []BundleResourceFailure{{Kind: domain.ReleasePointerKindBranding, Handle: "default", Err: err}}}
	}
	invalidBranding := domain.ErrBrandingInvalid("typography.font_url needs a typography.font_family", nil)
	unknownField := domain.ErrFlowDefinitionInvalid(`step "identifier": not a property in the user schema: "company"`, nil)

	for name, tc := range map[string]struct {
		err       error
		fromFiles bool
		want      string
	}{
		"own document":           {err: one(invalidBranding), want: invalidBranding.Code},
		"own document, as files": {err: one(invalidBranding), fromFiles: true},
		"broken link":            {err: one(unknownField)},
		"release wording":        {err: one(domain.ErrReleaseInvalid("schema \"x\" appears twice", nil))},
		"two resources": {err: &BundleValidationError{Resources: []BundleResourceFailure{
			{Kind: domain.ReleasePointerKindBranding, Err: invalidBranding},
			{Kind: domain.ReleasePointerKindBranding, Err: invalidBranding},
		}}},
		"not a bundle error": {err: invalidBranding},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, ok := ownDocumentError(tc.err, tc.fromFiles)
			if tc.want == "" {
				assert.False(t, ok, got.Code)
				return
			}
			assert.True(t, ok)
			assert.Equal(t, tc.want, got.Code)
		})
	}
}

// A document's refusal that maps locations to reasons names each location,
// so a save of files says as much as the resource's own endpoint.
func TestIntegrityFailuresNameEachLocation(t *testing.T) {
	t.Parallel()

	got := integrityFailures("application/shop", domain.ErrApplicationInvalid(map[string]string{
		"/clients/1/secret": "another client in the release names this variable",
		"/clients/0/secret": "another client in the release names this variable",
	}, nil))
	assert.Equal(t, []domain.IntegrityFailure{
		{Resource: "application/shop", Rule: domain.IntegrityRuleInvalid, Field: "/clients/0/secret", Message: "application: invalid: another client in the configuration names this variable"},
		{Resource: "application/shop", Rule: domain.IntegrityRuleInvalid, Field: "/clients/1/secret", Message: "application: invalid: another client in the configuration names this variable"},
	}, got)

	taken := integrityFailures("application/crm", domain.ErrApplicationClientIDTaken().WithDetails(map[string]string{"client_id": "crm-web"}))
	assert.Equal(t, []domain.IntegrityFailure{{
		Resource: "application/crm", Rule: domain.IntegrityRuleInvalid, Field: "client_id",
		Message: "application: another client of the project holds this client_id: crm-web",
	}}, taken)

	immutable := integrityFailures("idp/google", domain.ErrIDPConnectionFieldImmutable(map[string][]string{"fields": {"oidc.issuer"}}))
	assert.Equal(t, []domain.IntegrityFailure{{
		Resource: "idp/google", Rule: domain.IntegrityRuleInvalid, Field: "oidc.issuer",
		Message: domain.ErrIDPConnectionFieldImmutable(nil).Message,
	}}, immutable)
}
