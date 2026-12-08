package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

type stubClaims struct {
	service.ClaimService
	init    *service.ClaimInitResult
	initErr error
	gotHash string
}

func (s *stubClaims) Init(_ context.Context, _ string, secretHash string) (*service.ClaimInitResult, error) {
	s.gotHash = secretHash
	return s.init, s.initErr
}

// TestCellClaimAnswersCarryResultsAndRefusals: a cell's claim question gets
// the control plane's result, and a refusal comes back as the same domain
// error, with the typed details the 409 body reads.
func TestCellClaimAnswersCarryResultsAndRefusals(t *testing.T) {
	ctx := context.Background()
	claims := &stubClaims{init: &service.ClaimInitResult{ClaimURL: "https://console.example.com/claim", ChallengeID: "ch_1", ExpiresAt: time.Unix(1700000000, 0).UTC()}}
	answer := CellClaimAnswerer(claims, nil)

	status, body := answer(ctx, cell.ClaimQuestion{Op: "init", ProjectID: "proj_1", SecretHash: "h"})
	require.Equal(t, http.StatusOK, status)
	var reply cellClaimReply
	require.NoError(t, json.Unmarshal(body, &reply))
	assert.Equal(t, claims.init, reply.Init)
	assert.Equal(t, "h", claims.gotHash)

	conflict := domain.ErrProjectAlreadyClaimed()
	conflict.Details = domain.ClaimConflictDetails{TeamID: "team_1", DashboardURL: "https://console.example.com/p"}
	claims.initErr = conflict
	status, body = answer(ctx, cell.ClaimQuestion{Op: "init", ProjectID: "proj_1", SecretHash: "h"})
	require.Equal(t, http.StatusOK, status)
	reply = cellClaimReply{}
	require.NoError(t, json.Unmarshal(body, &reply))
	require.NotNil(t, reply.Error)
	err := claimErrorFromWire(*reply.Error)
	assert.True(t, errors.Is(err, domain.ErrProjectAlreadyClaimed()))
	resp, ok := alreadyClaimedResponse(err)
	require.True(t, ok, "the cell answers the typed 409")
	assert.Equal(t, "team_1", string(resp.Details.TeamID))

	claims.initErr = domain.ErrInternal(errors.New("db down"))
	status, _ = answer(ctx, cell.ClaimQuestion{Op: "init", ProjectID: "proj_1", SecretHash: "h"})
	assert.Equal(t, http.StatusServiceUnavailable, status, "a fault stays a fault, never a refusal")
}

type renamingProjects struct {
	service.ProjectService
	got service.UpdateProjectRequest
}

func (p *renamingProjects) Update(_ context.Context, req service.UpdateProjectRequest) (*domain.Project, error) {
	p.got = req
	return &domain.Project{ID: req.ID, Name: *req.Name}, nil
}

// TestCellRenameRenamesTheStub: a cell's word that its project secret renamed
// the project renames the control plane's stub, and nothing else.
func TestCellRenameRenamesTheStub(t *testing.T) {
	projects := &renamingProjects{}
	answer := CellClaimAnswerer(&stubClaims{}, projects)
	status, body := answer(context.Background(), cell.ClaimQuestion{Op: "rename", ProjectID: "proj_1", Name: "Renamed"})
	require.Equal(t, http.StatusOK, status)
	var reply cellClaimReply
	require.NoError(t, json.Unmarshal(body, &reply))
	assert.Nil(t, reply.Error)
	assert.Equal(t, "proj_1", projects.got.ID)
	require.NotNil(t, projects.got.Name)
	assert.Equal(t, "Renamed", *projects.got.Name)
	assert.Nil(t, projects.got.PasswordHashPolicy)
}
