package api

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	api "github.com/zitadel/nextgen/internal/api/generated"
)

func TestPathArg(t *testing.T) {
	t.Parallel()
	const pattern = "/projects/{project_id}/origins/{origin}"
	assert.Equal(t, "proj_1", pathArg(pattern, []string{"proj_1", "https%3A%2F%2Fshop.example"}, "project_id"))
	assert.Equal(t, "https://shop.example", pathArg(pattern, []string{"proj_1", "https%3A%2F%2Fshop.example"}, "origin"))
	assert.Empty(t, pathArg(pattern, []string{"proj_1"}, "origin"), "an argument the route did not match")
	assert.Empty(t, pathArg("/invitations", nil, "project_id"))
}

// An agent's call of an approved operation asks; an origin is a let-in
// operation on the platform alone, or with an asserted token anywhere
// (agent-authority.md §4).
func TestAsksApproval(t *testing.T) {
	t.Parallel()
	s := SecurityHandler{platformProjectID: "proj_platform"}
	on := func(projectID string) context.Context {
		return context.WithValue(context.Background(), ownRequestKey{}, &ownRequest{projectID: projectID})
	}
	assert.True(t, s.asksApproval(on("proj_shop"), api.CreateInvitationOperation, false))
	assert.False(t, s.asksApproval(on("proj_shop"), api.QueryUsersOperation, false), "a read")
	assert.True(t, s.asksApproval(on("proj_platform"), api.AddProjectOriginOperation, false))
	assert.False(t, s.asksApproval(on("proj_shop"), api.AddProjectOriginOperation, false), "a customer project's origin")
	assert.True(t, s.asksApproval(on("proj_shop"), api.RemoveProjectOriginOperation, true), "an asserted token")
	assert.False(t, s.asksApproval(context.Background(), api.AddProjectOriginOperation, false), "no request named")
}
