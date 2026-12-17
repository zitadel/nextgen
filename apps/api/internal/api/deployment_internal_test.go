package api

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
)

func TestDeploymentErrorResponseStatuses(t *testing.T) {
	cases := []struct {
		err    domain.Error
		status int
	}{
		{domain.ErrDeploymentNotFound(), http.StatusNotFound},
		{domain.ErrDeploymentConflict(domain.DeploymentConflictDetails{}), http.StatusConflict},
		{domain.ErrDeploymentInvalid().WithMessage("bad"), http.StatusBadRequest},
		{domain.ErrDeploymentVariablesMissing(domain.DeploymentOriginKindPrimary, []string{"GONE"}), http.StatusBadRequest},
		{domain.ErrDeploymentVariablesNotSecret(domain.DeploymentOriginKindPrimary, []string{"PLAIN"}), http.StatusBadRequest},
		{domain.ErrDeploymentPermissionDenied(), http.StatusForbidden},
	}
	for _, tc := range cases {
		t.Run(tc.err.Code, func(t *testing.T) {
			resp := deploymentErrorResponse(tc.err)
			assert.Equal(t, tc.status, resp.StatusCode)
		})
	}
}

// An apply that references a variable the project holds no value for
// answers dep.variables_missing with the kind and the names on the body.
func TestSetConfigurationVariablesBadRequest(t *testing.T) {
	err := domain.ErrDeploymentVariablesMissing(domain.DeploymentOriginKindPrimary, []string{"GOOGLE_CLIENT_SECRET", "GOOGLE_CLIENT_ID"})
	resp, ok := setConfigurationVariablesBadRequest(t.Context(), err)
	require.True(t, ok)
	assert.Equal(t, api.ErrorCode(err.Code), resp.Code)
	assert.Equal(t, err.Message, resp.Message)
	assert.Equal(t, api.NewOptSetConfigurationBadRequestDetailsKind(api.SetConfigurationBadRequestDetailsKindPrimary), resp.Details.Value.Kind)
	assert.Equal(t, []string{"GOOGLE_CLIENT_ID", "GOOGLE_CLIENT_SECRET"}, resp.Details.Value.Names)

	_, ok = setConfigurationVariablesBadRequest(t.Context(), domain.ErrDeploymentInvalid())
	assert.False(t, ok, "any other error is left to NewError")
}

// The explanation is the message, so the body matches the contract.
func TestDeploymentInvalidCarriesItsExplanationAsMessage(t *testing.T) {
	resp := deploymentErrorResponse(domain.ErrDeploymentInvalid().WithMessage("ttl is only valid for preview URLs"))
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	assert.Equal(t, "ttl is only valid for preview URLs", resp.Response.Message)
	assert.False(t, resp.Response.Details.Set)
}
