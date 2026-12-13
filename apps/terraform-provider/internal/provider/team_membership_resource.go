package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"go.zitadel.com/zitadel/v5/api"
)

var (
	_ resource.ResourceWithConfigure   = (*teamMembershipResource)(nil)
	_ resource.ResourceWithImportState = (*teamMembershipResource)(nil)
	_ resource.ResourceWithModifyPlan  = (*teamMembershipResource)(nil)
)

func newTeamMembershipResource() resource.Resource {
	return &teamMembershipResource{}
}

type teamMembershipResource struct {
	data *providerData
}

type teamMembershipResourceModel struct {
	ProjectID types.String `tfsdk:"project_id"`
	TeamID    types.String `tfsdk:"team_id"`
	UserID    types.String `tfsdk:"user_id"`
}

func (r *teamMembershipResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_team_membership"
}

func (r *teamMembershipResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A user's active membership of a team in the same project. The user carries the roles " +
			"the team holds. Destroying the membership removes the user from the team and removes their role assignments " +
			"that are limited to it.",
		Attributes: map[string]schema.Attribute{
			"project_id": projectIDAttribute(),
			"team_id": schema.StringAttribute{
				MarkdownDescription: "The team.",
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"user_id": schema.StringAttribute{
				MarkdownDescription: "The user, of the team's project.",
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
		},
	}
}

func (r *teamMembershipResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.data = configuredProviderData(req.ProviderData, &resp.Diagnostics)
}

func (r *teamMembershipResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	r.data.planDefaultProjectID(ctx, req, resp)
}

func (r *teamMembershipResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan teamMembershipResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	projectID := r.data.projectIDOrDefault(plan.ProjectID, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	plan.ProjectID = types.StringValue(projectID)

	_, err := successResponse[*api.TeamMembership](r.data.client.CreateTeamMembership(ctx,
		&api.CreateTeamMembershipRequest{UserID: api.UserID(plan.UserID.ValueString())},
		api.CreateTeamMembershipParams{ProjectID: api.ProjectID(projectID), TeamID: api.TeamID(plan.TeamID.ValueString())}))
	if err != nil {
		resp.Diagnostics.AddError("Cannot add the user to the team", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// Read asks for the user as a member of the team, which the API answers only
// while the user is an active member.
func (r *teamMembershipResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state teamMembershipResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	legacy := legacyProjectID(state.ProjectID)
	projectID := api.ProjectID(r.data.stateProjectID(&state.ProjectID, &resp.Diagnostics))
	if resp.Diagnostics.HasError() {
		return
	}
	_, err := successResponse[*api.User](r.data.client.GetUser(ctx, api.GetUserParams{
		ProjectID: projectID,
		UserID:    api.UserID(state.UserID.ValueString()),
		TeamID:    api.NewOptTeamID(api.TeamID(state.TeamID.ValueString())),
	}))
	if err == nil {
		resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
		return
	}
	if legacy && isNotFound(err) {
		resp.Diagnostics.AddError("Cannot read the team membership", notInAssumedProject(err, string(projectID)).Error())
		return
	}
	// The API also answers not found when the credential cannot see the
	// team: only forget the membership when the team can still be read.
	if isNotFound(err) {
		_, teamErr := successResponse[*api.TeamResponse](r.data.client.GetTeam(ctx, api.GetTeamParams{ProjectID: projectID, TeamID: api.TeamID(state.TeamID.ValueString())}))
		if teamErr == nil {
			resp.State.RemoveResource(ctx)
			return
		}
		err = fmt.Errorf("%w; the team %s cannot be read either (%v), so the credential may have lost access to "+
			"it, and the membership is kept in the state", err, state.TeamID.ValueString(), teamErr)
	}
	resp.Diagnostics.AddError("Cannot read the team membership", err.Error())
}

func (r *teamMembershipResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	recordPlannedProjectID(ctx, req, resp)
}

func (r *teamMembershipResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state teamMembershipResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	legacy := legacyProjectID(state.ProjectID)
	projectID := r.data.stateProjectID(&state.ProjectID, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	if legacy {
		// Removing a user who is no member answers 204, so a state with no
		// project would forget a membership of another project: check that
		// the provider's project holds it first.
		_, err := successResponse[*api.User](r.data.client.GetUser(ctx, api.GetUserParams{
			ProjectID: api.ProjectID(projectID),
			UserID:    api.UserID(state.UserID.ValueString()),
			TeamID:    api.NewOptTeamID(api.TeamID(state.TeamID.ValueString())),
		}))
		if isNotFound(err) {
			err = notInAssumedProject(err, projectID)
		}
		if err != nil {
			resp.Diagnostics.AddError("Cannot remove the user from the team", err.Error())
			return
		}
	}
	_, err := successResponse[*api.DeleteTeamMembershipNoContent](r.data.client.DeleteTeamMembership(ctx,
		api.DeleteTeamMembershipParams{
			ProjectID: api.ProjectID(projectID),
			TeamID:    api.TeamID(state.TeamID.ValueString()),
			UserID:    api.UserID(state.UserID.ValueString()),
		}))
	if err != nil {
		// Removing a user who is no member answers 204: an error is the
		// team or the credential, not a membership that is gone.
		resp.Diagnostics.AddError("Cannot remove the user from the team", err.Error())
	}
}

// ImportState takes `<project_id>:<team_id>:<user_id>`.
func (r *teamMembershipResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts := strings.Split(req.ID, ":")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		resp.Diagnostics.AddError("Invalid import ID", "Expected <project_id>:<team_id>:<user_id>, got "+req.ID)
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("project_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("team_id"), parts[1])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("user_id"), parts[2])...)
}
