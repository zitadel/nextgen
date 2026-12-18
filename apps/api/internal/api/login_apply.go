package api

import (
	"context"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

func (h *Handler) PublishLogins(ctx context.Context, req *api.PublishLoginsReq, params api.PublishLoginsParams) (api.PublishLoginsRes, error) {
	projectID := string(params.ProjectID)
	logins, err := h.logins(ctx, projectID, opWrite)
	if err != nil {
		return nil, err
	}
	input := service.ApplyInput{
		ProjectID:    projectID,
		Complete:     req.Complete.Or(false),
		Update:       req.Update.Or(false),
		AllOrNothing: req.AllOrNothing.Or(false),
		DryRun:       req.DryRun.Or(false),
	}
	if bundle, sent := req.Bundle.Get(); sent {
		bundle.FlowDefinitions, bundle.Applications = nil, nil
		if input.Shared, err = mapBuildReleaseRequest(projectID, &api.BuildReleaseRequest{Bundle: bundle}); err != nil {
			return nil, err
		}
	}
	for _, login := range req.Logins {
		applied := service.ApplyLogin{Slug: string(login.Slug)}
		if name, named := login.Name.Get(); named {
			applied.Name = &name
		}
		for _, flow := range login.Flows {
			definition, err := mapCreateRequestToService(&api.CreateFlowDefinitionRequest{FlowDefinition: flow}, projectID)
			if err != nil {
				return nil, err
			}
			applied.Flows = append(applied.Flows, definition)
		}
		input.Logins = append(input.Logins, applied)
	}
	for _, application := range req.Applications {
		document, err := application.Application.MarshalJSON()
		if err != nil {
			return nil, domain.ErrRequestInvalid().WithParent(err)
		}
		applied := service.ApplyApplication{Document: document}
		if application.Login.Set {
			// null removes the application's Login.
			applied.Login = new(application.Login.Value)
		}
		if application.Origins != nil {
			applied.Origins = &application.Origins
		}
		input.Applications = append(input.Applications, applied)
	}
	output, err := logins.Apply(ctx, input)
	if err != nil {
		return nil, loginRefusal(err)
	}
	response := &api.PublishLoginsOK{
		Saved:          output.Saved,
		Logins:         make([]api.ApplyLoginResult, len(output.Logins)),
		Applications:   make([]api.ApplyApplicationResult, len(output.Applications)),
		NotInFolder:    output.NotInFolder,
		UpdatesRefused: output.UpdatesRefused,
	}
	for i, login := range output.Logins {
		changed := login.Changed
		if changed == nil {
			changed = []string{}
		}
		response.Logins[i] = api.ApplyLoginResult{Login: *toAPILogin(login.View), Created: login.Created, Updated: login.Updated, Changed: changed}
	}
	for i, application := range output.Applications {
		result := api.ApplyApplicationResult{
			Application: application.Slug,
			Set:         application.Set,
			Origins:     application.Origins,
			Reasons:     toAPILoginReasons(application.Reasons),
		}
		if application.Login != "" {
			result.Login = api.NewOptString(application.Login)
		}
		for _, secret := range application.Secrets {
			result.ClientSecrets = append(result.ClientSecrets, api.ApplicationClientSecret{Client: secret.Slug, ClientID: secret.ClientID, Secret: secret.Secret})
		}
		response.Applications[i] = result
	}
	return response, nil
}
