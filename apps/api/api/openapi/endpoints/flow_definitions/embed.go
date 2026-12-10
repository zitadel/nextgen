// Package flow_definitions embeds the default flow definitions for use by the
// internal packages, and maps wire flow definitions to the domain.
package flow_definitions

import (
	"strings"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	configdefaults "github.com/zitadel/nextgen/packages/config/defaults"
)

func DefaultLoginFlowDefinitions(serverURL string, projectID string) ([]*domain.FlowDefinition, error) {
	definition, err := fromDocument(configdefaults.DefaultLoginFlowDefinition(), serverURL, projectID)
	if err != nil {
		return nil, err
	}
	return []*domain.FlowDefinition{definition}, nil
}

// PlatformLoginFlowDefinitions is the platform project's login flow: the
// default one without email verification and password recovery, which the
// platform project, having no mail provider, could not deliver.
func PlatformLoginFlowDefinitions(serverURL string, projectID string) ([]*domain.FlowDefinition, error) {
	definition, err := fromDocument(configdefaults.PlatformLoginFlowDefinition(), serverURL, projectID)
	if err != nil {
		return nil, err
	}
	return []*domain.FlowDefinition{definition}, nil
}

// fromDocument decodes a flow definition file as the login config carries
// it, then maps it to the domain as the API handler does.
func fromDocument(document []byte, serverURL string, projectID string) (*domain.FlowDefinition, error) {
	content := strings.ReplaceAll(string(document), "${SERVER_URL}", serverURL)

	definition := &api.FlowDefinition{}
	if err := definition.UnmarshalJSON([]byte(content)); err != nil {
		return nil, err
	}
	if err := definition.Validate(); err != nil {
		return nil, err
	}

	purposes, err := domain.FlowDefinitionPurposesFromStrings(definition.GetPurposes())
	if err != nil {
		return nil, err
	}
	steps, err := StepsFromAPI(definition.GetSteps())
	if err != nil {
		return nil, err
	}
	return domain.NewFlowDefinition(
		"",
		projectID,
		definition.GetName(),
		configdefaults.DefaultFlowSchemaURI,
		definition.GetUserSchema(),
		purposes,
		AudienceFromAPI(definition.GetAudience()),
		steps,
	)
}
