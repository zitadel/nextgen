package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/cell"
)

type hopHandler struct {
	api.UnimplementedHandler
	deleted *[]string
}

func (h hopHandler) DeleteUser(_ context.Context, params api.DeleteUserParams) (api.DeleteUserRes, error) {
	*h.deleted = append(*h.deleted, string(params.UserID))
	return &api.DeleteUserNoContent{}, nil
}

// TestAHopServesOnlyTheRequestItWasSignedFor: a hop the control plane signed
// for one request is refused on another, whatever spelling of the bearer
// scheme carries it and however many Authorization headers come with it,
// through the cell's router and the API's own check alike.
func TestAHopServesOnlyTheRequestItWasSignedFor(t *testing.T) {
	secret := []byte("hop-secret")
	rt := cell.New(cell.Config{Self: "eu1", Secret: secret,
		PlatformDSN: "postgres://127.0.0.1:1/x", PlatformPrimaryDSN: "postgres://127.0.0.1:1/x"})
	allow := func(context.Context, cell.CheckQuestion) (cell.CheckAnswer, error) { return cell.CheckAnswer{}, nil }
	rt.SetPlatformAnswerers(allow, allow)

	var deleted []string
	servers, err := NewServers(hopHandler{deleted: &deleted}, NewSecurityHandler(nil).WithCell(rt),
		api.WithErrorHandler(OgenErrorHandler(0)), api.WithNotFound(OgenNotFound(nil)), api.WithMethodNotAllowed(OgenMethodNotAllowed))
	require.NoError(t, err)
	servers.PlatformProjectID = "proj_platform"
	mux := http.NewServeMux()
	identity := func(h http.Handler) http.Handler { return h }
	MountAPI(mux, identity, identity, servers)
	h := rt.Wrap(mux)

	const signedFor = "/api/v1/projects/proj_a/users/user_01KWH3B72K7M7F0N9WD3P2E4YM"
	const victim = "/api/v1/projects/proj_a/users/user_01KWH3B72K7M7F0N9WD3P2E4YN"
	hop, err := cell.Config{Secret: secret, Cells: []string{"eu1"}}.SignHop("proj_a", "eu1",
		cell.Person{User: "usr_admin", Home: "proj_platform"}, cell.RequestBinding(http.MethodDelete, signedFor, "", nil))
	require.NoError(t, err)

	serve := func(path string, auth ...string) int {
		r := httptest.NewRequest(http.MethodDelete, path, nil)
		for _, a := range auth {
			r.Header.Add("Authorization", a)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec.Code
	}
	for name, auth := range map[string][]string{
		"Bearer":           {"Bearer " + hop},
		"BEARER":           {"BEARER " + hop},
		"bEARER":           {"bEARER " + hop},
		"two spaces":       {"Bearer  " + hop},
		"decoy line first": {"Basic eDp5", "Bearer " + hop},
		"hop line first":   {"Bearer " + hop, "Basic eDp5"},
	} {
		assert.NotEqual(t, http.StatusNoContent, serve(victim, auth...), name)
	}
	assert.Empty(t, deleted)

	assert.Equal(t, http.StatusNoContent, serve(signedFor, "BEARER "+hop))
	assert.Equal(t, []string{"user_01KWH3B72K7M7F0N9WD3P2E4YM"}, deleted)

	// In-process, behind no router, a hop is taken for no request.
	_, err = NewSecurityHandler(nil).WithCell(rt).HandleOAuth2(withPathProject(context.Background(), "proj_a"),
		api.DeleteUserOperation, api.OAuth2{Token: hop})
	assert.Error(t, err)
}
