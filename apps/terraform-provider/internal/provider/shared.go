package provider

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"go.zitadel.com/zitadel/v5/api"
)

// configuredProviderData is the providerData that Configure hands a resource
// or data source. It is nil while the provider is not configured yet, as
// during validation.
func configuredProviderData(data any, diags *diag.Diagnostics) *providerData {
	if data == nil {
		return nil
	}
	d, ok := data.(*providerData)
	if !ok {
		diags.AddError("Unexpected provider data", fmt.Sprintf("expected *providerData, got %T", data))
		return nil
	}
	return d
}

// projectIDAttribute is the project_id of a resource that belongs to a
// project. Changing it moves the resource to another project, which the API
// cannot do, so it replaces the resource.
func projectIDAttribute() schema.StringAttribute {
	return schema.StringAttribute{
		MarkdownDescription: "The project the resource belongs to. Defaults to the provider's `project_id` when the " +
			"resource is created. A later change of the provider's `project_id` does not move the resource: " +
			"the plan fails and asks for the resource's own `project_id`.",
		Optional: true,
		Computed: true,
		PlanModifiers: []planmodifier.String{
			stringplanmodifier.RequiresReplaceIf(replacesAKnownProject,
				"A change of project_id replaces the resource.",
				"A change of `project_id` replaces the resource."),
			stringplanmodifier.UseStateForUnknown(),
		},
	}
}

// replacesAKnownProject replaces a resource whose project_id changes, but not
// one whose state holds none: a team_membership or role_assignment written
// before those resources had project_id is in the provider's project, which
// planDefaultProjectID and Read fill in.
func replacesAKnownProject(_ context.Context, req planmodifier.StringRequest, resp *stringplanmodifier.RequiresReplaceIfFuncResponse) {
	resp.RequiresReplace = !legacyProjectID(req.StateValue)
}

// legacyProjectID reports whether value, read from state, holds no project:
// the state of a resource written before it had project_id.
func legacyProjectID(value types.String) bool {
	return value.IsNull() || value.IsUnknown() || value.ValueString() == ""
}

// projectIDOrDefault returns value, or the provider's project_id when value
// is not set. It adds an error to diags when neither is.
func (d *providerData) projectIDOrDefault(value types.String, diags *diag.Diagnostics) string {
	if !value.IsNull() && !value.IsUnknown() && value.ValueString() != "" {
		return value.ValueString()
	}
	if d.projectID == "" {
		diags.AddAttributeError(path.Root("project_id"), "Missing project_id",
			"Set project_id on the resource, or on the provider.")
	}
	return d.projectID
}

// stateProjectID is the project of a resource read from state. A
// team_membership or role_assignment written by a provider before those
// resources had project_id holds none: they were created in the provider's
// project, so its project_id stands in, and *value is set to it so that Read
// writes it into state and the next plan does not replace the resource.
func (d *providerData) stateProjectID(value *types.String, diags *diag.Diagnostics) string {
	if legacyProjectID(*value) && d.projectID == "" {
		diags.AddAttributeError(path.Root("project_id"), "Missing project_id",
			"This resource was written to the state before it recorded its project, and the provider sets no "+
				"project_id. Set project_id on the provider, or ZITADEL_PROJECT_ID, to the project it was created "+
				"in. Its own project_id does not help here: reading and deleting it see only the state. Or remove "+
				"it from the state with `terraform state rm` and import it again with its project.")
		return ""
	}
	projectID := d.projectIDOrDefault(*value, diags)
	if projectID != "" && value.ValueString() != projectID {
		*value = types.StringValue(projectID)
	}
	return projectID
}

// recordPlannedProjectID is the Update of a resource whose every attribute
// but project_id requires replacement. The one change planned in place is a
// state written before the resource had project_id gaining its project, so
// Update records the planned project_id and keeps the rest of the state.
func recordPlannedProjectID(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var projectID types.String
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("project_id"), &projectID)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("project_id"), projectID)...)
}

// rfc3339Value is a time of the API as the provider writes it into state.
func rfc3339Value(t time.Time) types.String {
	return types.StringValue(t.UTC().Format(time.RFC3339))
}

// splitImportID splits an import ID of the form `<project_id>:<id>`, where
// idName names the second part in the error.
func splitImportID(importID, idName string) (projectID, id string, err error) {
	projectID, id, ok := strings.Cut(importID, ":")
	if !ok || projectID == "" || id == "" {
		return "", "", fmt.Errorf("expected <project_id>:<%s>, got %q", idName, importID)
	}
	return projectID, id, nil
}

// oneOfEnum validates a string against the values of an API enum, as the
// client generated from the API's spec lists them, such as
// api.ProjectOriginKind("").AllValues().
func oneOfEnum[T ~string](values []T) validator.String {
	allowed := make([]string, 0, len(values))
	for _, v := range values {
		allowed = append(allowed, string(v))
	}
	return stringvalidator.OneOf(allowed...)
}

// objectGone reports whether err says an object of the project was deleted:
// the API answered that it does not exist, and the provider can still read
// the project. A credential that lost access to the project gets the same
// answer for every object in it, so then objectGone returns an error rather
// than letting Terraform forget the object.
func (d *providerData) objectGone(ctx context.Context, projectID string, err error) (bool, error) {
	if !isNotFound(err) {
		return false, err
	}

	_, projectErr := successResponse[*api.ProjectResponse](d.client.GetProject(ctx,
		api.GetProjectParams{ProjectID: api.ProjectID(projectID)}))
	if projectErr != nil {
		return false, fmt.Errorf("%w; the project %s cannot be read either (%v), so the credential may have "+
			"lost access to it, and the object is kept in the state", err, projectID, projectErr)
	}
	return true, nil
}

// notInAssumedProject is the error for an object that a state with no
// project_id names and the provider's project does not hold: it may have
// been created in another project before the provider's project_id changed,
// so the provider keeps it in the state rather than create it again.
func notInAssumedProject(err error, projectID string) error {
	return fmt.Errorf("%w; the state records no project for it and the provider's project %s does not hold it. "+
		"If it is gone, remove it from the state with `terraform state rm`. If it was created in another project, "+
		"remove it from the state and import it again with that project (`terraform import`), or point the "+
		"provider's project_id at that project", err, projectID)
}

// planDefaultProjectID plans the provider's project_id for a resource whose
// configuration sets none.
//
// A resource that already exists keeps its project: when the provider's
// project_id changed since it was created, the plan fails rather than moving
// the resource, which would replace it and delete it, with its data, in the
// project it is in. Pointing the provider, or ZITADEL_PROJECT_ID, at another
// project must not delete a project's users. To move the resource, set its own
// project_id.
func (d *providerData) planDefaultProjectID(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if d == nil || d.projectID == "" || req.Plan.Raw.IsNull() {
		return
	}
	var configured, planned types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("project_id"), &configured)...)
	resp.Diagnostics.Append(resp.Plan.GetAttribute(ctx, path.Root("project_id"), &planned)...)
	if resp.Diagnostics.HasError() || !configured.IsNull() || planned.ValueString() == d.projectID {
		return
	}
	if req.State.Raw.IsNull() {
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("project_id"), d.projectID)...)
		return
	}
	var current types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("project_id"), &current)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if legacyProjectID(current) {
		// Written before the resource had project_id, so created in the
		// provider's project: plan that, as Read records it.
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("project_id"), d.projectID)...)
		return
	}
	resp.Diagnostics.AddAttributeError(path.Root("project_id"), "The provider's project_id changed",
		fmt.Sprintf("This resource is in project %s, and the provider's project_id is now %s. Moving it would "+
			"replace it: delete it in %s and create it again in %s. It is not moved by the provider's project_id.\n\n"+
			"To keep it where it is, set project_id = %q on the resource. To move it, set project_id = %q on the "+
			"resource. To stop managing it, remove it from the state with `terraform state rm`.",
			current.ValueString(), d.projectID, current.ValueString(), d.projectID,
			current.ValueString(), d.projectID))
}

// noSurroundingSpace refuses a value that starts or ends with whitespace,
// which the API trims, so the value would not be what the configuration says.
func noSurroundingSpace() validator.String {
	return stringvalidator.RegexMatches(regexp.MustCompile(`^\S(.*\S)?$`),
		"must not be empty or start or end with whitespace, which the API removes")
}

// cellID refuses a value no cell can have, such as the empty string a variable
// left unset gives: the create would leave it out, and the state then holds
// what the server chose instead of what the configuration says.
func cellID() validator.String {
	return stringvalidator.RegexMatches(regexp.MustCompile(`^[a-z][a-z0-9]{1,15}$`),
		"must be a cell ID: 2 to 16 lowercase letters or digits, starting with a letter. "+
			"Leave it out, or set it to null, on a server without cells")
}
