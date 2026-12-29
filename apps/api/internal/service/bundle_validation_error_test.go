package service_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

func TestBundleValidationError(t *testing.T) {
	t.Parallel()

	err := &service.BundleValidationError{
		Resources: []service.BundleResourceFailure{
			{
				Kind:   domain.ReleasePointerKindSchema,
				Index:  0,
				Handle: "human-user",
				Err:    domain.ErrJSONSchemaInvalid().WithMessage("bad schema"),
			},
			{
				Kind:   domain.ReleasePointerKindIDP,
				Index:  1,
				Handle: "google",
				Err:    domain.ErrIDPProtocolBlockMissing("oidc"),
			},
		},
	}
	require.Error(t, err)
	assert.Contains(t, err.Error(), "schema[0]")
	assert.Contains(t, err.Error(), "idp[1]")
	assert.Len(t, err.Resources, 2)
}
