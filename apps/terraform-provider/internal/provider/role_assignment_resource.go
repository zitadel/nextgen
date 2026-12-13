package provider

import (
	"context"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"go.zitadel.com/zitadel/v5/api"
)

var (
	_ resource.ResourceWithConfigure   = (*roleAssignmentResource)(nil)
	_ resource.ResourceWithModifyPlan  = (*roleAssignmentResource)(nil)
	_ resource.ResourceWithImportState = (*roleAssignmentResource)(nil)
)

func newRoleAssignmentResource() resource.Resource {
	return &roleAssignmentResource{}
}

type roleAssignmentResource struct {
	data *providerData
}

type roleAssignmentResourceModel struct {
	ProjectID types.String `tfsdk:"project_id"`
	ID        types.String `tfsdk:"id"`
	Role      types.String `tfsdk:"role"`
	UserID    types.String `tfsdk:"user_id"`
	TeamID    types.String `tfsdk:"team_id"`
	ExpiresAt types.String `tfsdk:"expires_at"`
	CreatedAt types.String `tfsdk:"created_at"`
}

func (r *roleAssignmentResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_role_assignment"
}

func (r *roleAssignmentResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	requiresReplace := []planmodifier.String{stringplanmodifier.RequiresReplace()}
	resp.Schema = schema.Schema{
		MarkdownDescription: "A role assignment: it gives a user or a team the `viewer`, `editor` or `admin` role on a " +
			"project. A role assignment cannot be changed: every change replaces it.",
		Attributes: map[string]schema.Attribute{
			"project_id": projectIDAttribute(),
			"id": schema.StringAttribute{
				MarkdownDescription: "The ID of the role assignment.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"role": schema.StringAttribute{
				MarkdownDescription: "The role on the project: `viewer`, `editor` or `admin`.",
				Required:            true,
				PlanModifiers:       requiresReplace,
				Validators:          []validator.String{oneOfEnum(api.CreateRoleAssignmentRequestRole("").AllValues())},
			},
			"user_id": schema.StringAttribute{
				MarkdownDescription: "The user who holds the role. Exactly one of `user_id` and `team_id` is set.",
				Optional:            true,
				PlanModifiers:       requiresReplace,
				Validators: []validator.String{
					stringvalidator.ExactlyOneOf(path.MatchRoot("user_id"), path.MatchRoot("team_id")),
				},
			},
			"team_id": schema.StringAttribute{
				MarkdownDescription: "The team that holds the role. Exactly one of `user_id` and `team_id` is set.",
				Optional:            true,
				PlanModifiers:       requiresReplace,
			},
			"expires_at": schema.StringAttribute{
				MarkdownDescription: "When the role assignment stops authorizing, as an RFC 3339 time in the future. An " +
					"expired role assignment stays until it is destroyed.",
				Optional:      true,
				PlanModifiers: requiresReplace,
			},
			"created_at": schema.StringAttribute{
				MarkdownDescription: "When the role assignment was created.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *roleAssignmentResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.data = configuredProviderData(req.ProviderData, &resp.Diagnostics)
}

func (r *roleAssignmentResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	r.data.planDefaultProjectID(ctx, req, resp)
}

func (r *roleAssignmentResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan roleAssignmentResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	projectID := r.data.projectIDOrDefault(plan.ProjectID, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	request := &api.CreateRoleAssignmentRequest{Role: api.CreateRoleAssignmentRequestRole(plan.Role.ValueString())}
	if !plan.UserID.IsNull() {
		request.User = api.NewOptUserLocator(api.UserLocator{UserID: api.NewOptUserID(api.UserID(plan.UserID.ValueString()))})
	}
	if !plan.TeamID.IsNull() {
		request.Team = api.NewOptTeamLocator(api.TeamLocator{TeamID: api.NewOptTeamID(api.TeamID(plan.TeamID.ValueString()))})
	}
	if !plan.ExpiresAt.IsNull() {
		expiresAt, err := time.Parse(time.RFC3339, plan.ExpiresAt.ValueString())
		if err != nil {
			resp.Diagnostics.AddAttributeError(path.Root("expires_at"), "Invalid expires_at", err.Error())
			return
		}
		request.ExpiresAt = api.NewOptDateTime(expiresAt)
	}

	assignment, err := successResponse[*api.RoleAssignment](r.data.client.CreateRoleAssignment(ctx, request,
		api.CreateRoleAssignmentParams{ProjectID: api.ProjectID(projectID)}))
	if err != nil {
		resp.Diagnostics.AddError("Cannot create the role assignment", err.Error())
		return
	}
	plan.ProjectID = types.StringValue(projectID)
	plan.ID = types.StringValue(assignment.ID)
	plan.CreatedAt = rfc3339Value(assignment.CreatedAt)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *roleAssignmentResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state roleAssignmentResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	legacy := legacyProjectID(state.ProjectID)
	projectID := r.data.stateProjectID(&state.ProjectID, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	assignment, err := successResponse[*api.RoleAssignment](r.data.client.GetRoleAssignment(ctx, api.GetRoleAssignmentParams{
		ProjectID:        api.ProjectID(projectID),
		RoleAssignmentID: state.ID.ValueString(),
	}))
	if legacy && isNotFound(err) {
		resp.Diagnostics.AddError("Cannot read the role assignment", notInAssumedProject(err, projectID).Error())
		return
	}
	if gone, err := r.data.objectGone(ctx, projectID, err); gone {
		resp.State.RemoveResource(ctx)
		return
	} else if err != nil {
		resp.Diagnostics.AddError("Cannot read the role assignment", err.Error())
		return
	}
	state.Role = types.StringValue(string(assignment.Role))
	state.CreatedAt = rfc3339Value(assignment.CreatedAt)
	state.UserID = types.StringNull()
	if user, ok := assignment.User.Get(); ok {
		state.UserID = types.StringValue(string(user.UserID))
	}
	state.TeamID = types.StringNull()
	if team, ok := assignment.Team.Get(); ok {
		state.TeamID = types.StringValue(team.TeamID)
	}
	if expiresAt, ok := assignment.ExpiresAt.Get(); ok {
		// Keep the configuration's spelling of the same time.
		configured, err := time.Parse(time.RFC3339, state.ExpiresAt.ValueString())
		if err != nil || !configured.Equal(expiresAt) {
			state.ExpiresAt = rfc3339Value(expiresAt)
		}
	} else {
		state.ExpiresAt = types.StringNull()
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *roleAssignmentResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	recordPlannedProjectID(ctx, req, resp)
}

func (r *roleAssignmentResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state roleAssignmentResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	legacy := legacyProjectID(state.ProjectID)
	projectID := r.data.stateProjectID(&state.ProjectID, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	_, err := successResponse[*api.DeleteRoleAssignmentNoContent](r.data.client.DeleteRoleAssignment(ctx, api.DeleteRoleAssignmentParams{
		ProjectID:        api.ProjectID(projectID),
		RoleAssignmentID: state.ID.ValueString(),
	}))
	if legacy && isNotFound(err) {
		// A state with no project: the assignment may be in another project.
		resp.Diagnostics.AddError("Cannot delete the role assignment", notInAssumedProject(err, projectID).Error())
		return
	}
	if gone, err := r.data.objectGone(ctx, projectID, err); !gone && err != nil {
		resp.Diagnostics.AddError("Cannot delete the role assignment", err.Error())
	}
}

// ImportState takes `<project_id>:<role_assignment_id>`.
func (r *roleAssignmentResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	projectID, assignmentID, err := splitImportID(req.ID, "role_assignment_id")
	if err != nil {
		resp.Diagnostics.AddError("Invalid import ID", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("project_id"), projectID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), assignmentID)...)
}
