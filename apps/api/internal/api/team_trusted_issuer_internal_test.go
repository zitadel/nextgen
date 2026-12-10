package api

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
)

// A team's trusted issuer lets people in, so after the team check the write
// asks to write the project's identity providers: an editor of the team who
// may not do that is refused, and on the platform project only an operator
// may. The gate rows pin the first check; this pins the second.
func TestSetTeamTrustedIssuerAsksToWriteIdentityProviders(t *testing.T) {
	t.Parallel()

	const teamID = "team_trusting"
	for _, tc := range []struct {
		name string
		// project is the team's project; platform the server's platform project.
		project, platform string
		answers           []bool
		wantRelations     []string
		wantOperator      bool
		wantMessage       string
	}{
		{
			name:          "an editor of the team who may not write identity providers is refused",
			project:       contractTarget,
			answers:       []bool{true, false},
			wantRelations: []string{editor, editor},
		},
		{
			name:          "on the platform project an admin who is no operator is refused",
			project:       domain.PlatformProjectID,
			platform:      domain.PlatformProjectID,
			answers:       []bool{true, true, true},
			wantRelations: []string{editor, editor, admin},
			wantOperator:  true,
			wantMessage:   "platform operators",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newGateFixture(t, true, tc.answers...)
			f.handler.platformProjectID = tc.platform
			f.stmts.rsi[teamID] = domain.ResourceScope{ResourceID: teamID, ResourceKind: domain.ResourceKindTeam, ProjectID: tc.project, TeamID: new(teamID)}
			ctx := WithScopeContext(t.Context(), ScopeContext{
				ProjectID:         tc.project,
				PlatformProjectID: tc.platform,
				PrincipalType:     domain.AuthzPrincipalTypeUser,
				PrincipalID:       "user_alice",
			})

			_, err := f.handler.SetTeamTrustedIssuer(ctx, &api.SetTeamTrustedIssuerRequest{Issuer: "https://issuer.example"},
				api.SetTeamTrustedIssuerParams{TeamID: api.TeamID(teamID)})

			assertDomainCode(t, err, domain.ErrIDPConnectionPermissionDenied().Code)
			if tc.wantMessage != "" {
				assert.Contains(t, err.Error(), tc.wantMessage)
			}
			checks := f.stmts.recordedChecks()
			var relations []string
			for _, check := range checks {
				relations = append(relations, check.Relation)
				assert.Equal(t, tc.project, check.ProjectID)
			}
			assert.Equal(t, tc.wantRelations, relations, "the team, then the identity providers")
			require.NotEmpty(t, checks)
			assert.Equal(t, teamID, checks[0].ResourceID, "the first check is the team's")
			assert.Empty(t, checks[1].ResourceID, "the second is the project's")
			f.stmts.mu.Lock()
			defer f.stmts.mu.Unlock()
			assert.Equal(t, tc.wantOperator, len(f.stmts.operators) > 0)
		})
	}
}
