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
