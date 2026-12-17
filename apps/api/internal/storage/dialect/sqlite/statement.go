package sqlite

import (
	"context"
	"database/sql"

	"github.com/zitadel/nextgen/internal/service"
)

// queryExecutor abstracts *sql.DB and *sql.Tx so entity statements work
// against either connection type.
type queryExecutor interface {
	Exec(ctx context.Context, query string, args ...any) (sql.Result, error)
	Query(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRow(ctx context.Context, query string, args ...any) *sql.Row
}

type statements struct {
	signupProtectionStatements
	projectStatements
	projectRegistryStatements
	cellStatements
	cellOutboxStatements
	originStatements
	flowDefinitionStatements
	cryptoKeyStatements
	jsonSchemaStatements
	releaseStatements
	idpConnectionStatements
	applicationStatements
	policyStatements
	idpIdentityLinkStatements
	deploymentStatements
	previewStatements
	teamStatements
	teamMembershipStatements
	assertionJTIStatements
	delegationStatements
	tokenStatements
	sessionStatements
	authAttemptStatements
	userStatements
	userPasswordStatements
	userTOTPStatements
	userPasskeyStatements
	userRecoveryCodesStatements
	brandingStatements
	oauthSettingsStatements
	variableStatements
	variableSetStatements
	claimStatements
	authRequestStatements
	refreshGrantStatements
	consentStatements
	invitationStatements
	resourceScopeStatements
	searchEntryStatements
	authzAssignmentStatements
	authzMembershipEdgeStatements
	authzCatalogStatements
	authzResolverStatements
	eventStatements
	jobStatements
}

func (s statements) Statements() service.AllStatements {
	return s
}

// IsStatements implements [service.Statements].
func (s statements) IsStatements() {}

// newStatements builds every statement on client. cell is the cell the ids of
// new projects name; empty, no project id is minted.
func newStatements(client queryExecutor, cell string) statements {
	client = traced(client)
	return statements{
		signupProtectionStatements:    newSignupProtectionStatements(client),
		projectStatements:             newProjectStatements(client, cell),
		projectRegistryStatements:     newProjectRegistryStatements(client),
		cellStatements:                newCellStatements(client),
		cellOutboxStatements:          newCellOutboxStatements(client),
		originStatements:              newOriginStatements(client),
		flowDefinitionStatements:      newFlowDefinitionStatements(client),
		cryptoKeyStatements:           newCryptoKeyStatements(client),
		jsonSchemaStatements:          newJSONSchemaStatements(client),
		releaseStatements:             newReleaseStatements(client),
		idpConnectionStatements:       newIDPConnectionStatements(client),
		applicationStatements:         newApplicationStatements(client),
		policyStatements:              newPolicyStatements(client),
		idpIdentityLinkStatements:     newIDPIdentityLinkStatements(client),
		deploymentStatements:          newDeploymentStatements(client),
		previewStatements:             newPreviewStatements(client),
		teamStatements:                newTeamStatements(client),
		teamMembershipStatements:      newTeamMembershipStatements(client),
		assertionJTIStatements:        newAssertionJTIStatements(client),
		delegationStatements:          newDelegationStatements(client),
		tokenStatements:               newTokenStatements(client),
		sessionStatements:             newSessionStatements(client),
		authAttemptStatements:         newAuthAttemptStatements(client),
		userStatements:                newUserStatements(client),
		userPasswordStatements:        newUserPasswordStatements(client),
		userTOTPStatements:            newUserTOTPStatements(client),
		userPasskeyStatements:         newUserPasskeyStatements(client),
		userRecoveryCodesStatements:   newUserRecoveryCodesStatements(client),
		brandingStatements:            newBrandingStatements(client),
		oauthSettingsStatements:       newOAuthSettingsStatements(client),
		variableStatements:            newVariableStatements(client),
		variableSetStatements:         newVariableSetStatements(client),
		claimStatements:               newClaimStatements(client),
		authRequestStatements:         newAuthRequestStatements(client),
		refreshGrantStatements:        newRefreshGrantStatements(client),
		consentStatements:             newConsentStatements(client),
		invitationStatements:          newInvitationStatements(client),
		resourceScopeStatements:       newResourceScopeStatements(client),
		searchEntryStatements:         newSearchEntryStatements(client),
		authzAssignmentStatements:     newAuthzAssignmentStatements(client),
		authzMembershipEdgeStatements: newAuthzMembershipEdgeStatements(client),
		authzCatalogStatements:        newAuthzCatalogStatements(client),
		authzResolverStatements:       newAuthzResolverStatements(client),
		eventStatements:               newEventStatements(client),
		jobStatements:                 newJobStatements(client),
	}
}

var _ service.Statements = (*statements)(nil)
var _ service.AllStatements = (*statements)(nil)

type statement struct {
	client queryExecutor
}

// IsStatements implements [service.Statements].
func (s *statement) IsStatements() {}

var _ service.Statements = (*statement)(nil)
