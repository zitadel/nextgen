package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"go.zitadel.com/zitadel/v5/api"
)

var (
	_ resource.ResourceWithConfigure   = (*configurationResource)(nil)
	_ resource.ResourceWithModifyPlan  = (*configurationResource)(nil)
	_ resource.ResourceWithImportState = (*configurationResource)(nil)
)

func newConfigurationResource() resource.Resource {
	return &configurationResource{}
}

type configurationResource struct {
	data *providerData
}

type configurationResourceModel struct {
	ProjectID       types.String         `tfsdk:"project_id"`
	Schemas         types.List           `tfsdk:"schemas"`
	FlowDefinitions types.List           `tfsdk:"flow_definitions"`
	Connections     types.List           `tfsdk:"connections"`
	Applications    types.List           `tfsdk:"applications"`
	Policies        types.List           `tfsdk:"policies"`
	Branding        jsontypes.Normalized `tfsdk:"branding"`
	OAuth           jsontypes.Normalized `tfsdk:"oauth"`
	Message         types.String         `tfsdk:"message"`
	GitSHA          types.String         `tfsdk:"git_sha"`
	GitDirty        types.Bool           `tfsdk:"git_dirty"`

	ID          types.String `tfsdk:"id"`
	Revision    types.String `tfsdk:"revision"`
	Live        types.Bool   `tfsdk:"live"`
	Origins     types.List   `tfsdk:"origins"`
	RevisionIDs types.Map    `tfsdk:"revision_ids"`
}

func (r *configurationResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_configuration"
}

func (r *configurationResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	documents := func(description string) schema.ListAttribute {
		return schema.ListAttribute{
			MarkdownDescription: description + " Each is a JSON document, as `file()` reads it from `.zitadel/` or " +
				"`jsonencode()` writes it.",
			Optional:    true,
			ElementType: jsontypes.NormalizedType{},
		}
	}
	resp.Schema = schema.Schema{
		MarkdownDescription: "The configuration a project serves on its primary origins, from the same documents " +
			"the `zitadel` CLI deploys from `.zitadel/`. Every apply makes the documents the whole configuration " +
			"in one step: a document left out is no longer served, and the project serves either all of them " +
			"or, when the apply fails, what it served before. Keep one `zitadel_configuration` per project.\n\n" +
			"A document whose content matches one of the project's recent revisions of the same handle reuses " +
			"that revision; other content allocates a new one. So applying the same documents again keeps the " +
			"`revision`, and applying earlier documents again serves their earlier revisions, which is how to " +
			"roll back. A policy is the exception: it reuses only its newest revision, so a policy changed back " +
			"gets a new revision with the same rules, and the `revision` differs from the earlier one. Changing " +
			"only `message`, `git_sha` or `git_dirty` keeps the `revision`.\n\n" +
			"Documents reference each other by handle: a flow's `user_schema` names a schema by its `objectType`, " +
			"and a flow step's `sso_providers` names IdPs by `slug`. A document references a `zitadel_variable` " +
			"as `${{ NAME }}`; inside a Terraform string, write it as `$${{ NAME }}`.\n\n" +
			"Terraform applies the documents again when the project no longer serves what this resource " +
			"applied: when an apply from elsewhere, such as `zitadel deploy`, replaced it, or when the project " +
			"has a primary origin added since, which serves nothing until the next apply. The plan after the " +
			"origin is added applies again, or set `replace_triggered_by` to the origin to apply in the same " +
			"run; `depends_on` only orders the two. An apply needs at least one primary " +
			"`zitadel_project_origin`.\n\n" +
			"An apply freezes the values of the variables the documents use, and a changed `zitadel_variable` " +
			"alone plans no apply here. List the variables in `replace_triggered_by` too, so a rotated secret " +
			"is served in the same run.\n\n" +
			"There is no history to keep: the documents are in your repository. Destroying this resource leaves " +
			"the configuration live and only removes it from the Terraform state.",
		Attributes: map[string]schema.Attribute{
			"project_id": projectIDAttribute(),
			"schemas": documents("The user schemas, as `POST /schemas` takes them. A schema in a configuration " +
				"must not declare `$id`."),
			"flow_definitions": documents("The flow definitions, as `POST /flow_definitions` takes them."),
			"connections": documents("The connections, as `POST /connections` takes them. A client secret is a " +
				"`${{ NAME }}` reference to a secret `zitadel_variable`, never the secret itself."),
			"applications": documents("The applications, as `POST /applications` takes them. A client secret is " +
				"a `${{ NAME }}` reference to a secret `zitadel_variable`."),
			"policies": documents("The operation policies, as `POST /policies` takes them, one per `operation`."),
			"branding": schema.StringAttribute{
				MarkdownDescription: "The branding of the login, as a JSON document.",
				Optional:            true,
				CustomType:          jsontypes.NormalizedType{},
			},
			"oauth": schema.StringAttribute{
				MarkdownDescription: "The OAuth settings of the project, as a JSON document such as " +
					"`jsonencode({ enabled = true })`. Leave it out and the project's OAuth authorization server " +
					"does not answer.",
				Optional:   true,
				CustomType: jsontypes.NormalizedType{},
			},
			"message": schema.StringAttribute{
				MarkdownDescription: "A short summary of what the apply changes, like a git commit message. It is " +
					"recorded only when the apply changes what the project serves.",
				Optional: true,
			},
			"git_sha": schema.StringAttribute{
				MarkdownDescription: "The source commit the documents came from.",
				Optional:            true,
			},
			"git_dirty": schema.BoolAttribute{
				MarkdownDescription: "Whether the working tree had uncommitted changes, so the documents do not " +
					"correspond exactly to `git_sha`.",
				Optional: true,
			},
			"id": schema.StringAttribute{
				MarkdownDescription: "The ID of the project, which has one configuration.",
				Computed:            true,
			},
			"revision": schema.StringAttribute{
				MarkdownDescription: "The revision the last apply made live: `sha256:` followed by 64 hex " +
					"characters, as `zitadel deploy` reports it.",
				Computed: true,
			},
			"live": schema.BoolAttribute{
				MarkdownDescription: "Whether the project serves `revision` on every primary origin now. False " +
					"once an apply from elsewhere replaced it, or a primary origin was added since.",
				Computed: true,
			},
			"origins": schema.ListAttribute{
				MarkdownDescription: "The primary origins the last apply made `revision` live on, sorted.",
				Computed:            true,
				ElementType:         types.StringType,
			},
			"revision_ids": schema.MapAttribute{
				MarkdownDescription: "The revision IDs the project serves, keyed by `<kind>/<handle>`, such as " +
					"`schema/human-user`. A `zitadel_user`'s `schema` takes the revision ID of its schema.",
				Computed:    true,
				ElementType: types.StringType,
			},
		},
	}
}

func (r *configurationResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.data = configuredProviderData(req.ProviderData, &resp.Diagnostics)
}

// ModifyPlan applies again when the project no longer serves what this
// resource applied, and otherwise keeps what the apply computed when only
// message, git_sha or git_dirty changed: the same documents are the same
// revision, so the users that reference revision_ids plan no change.
//
// Applying again undoes an apply made elsewhere, which may be a rollback
// during an incident, so the plan warns and names the revision it replaces.
func (r *configurationResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	r.data.planDefaultProjectID(ctx, req, resp)
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() || resp.Diagnostics.HasError() {
		return
	}
	var plan, state configurationResourceModel
	resp.Diagnostics.Append(resp.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if state.Live.ValueBool() {
		if state.sameDocuments(&plan) {
			plan.keepApplied(&state)
			resp.Diagnostics.Append(resp.Plan.Set(ctx, &plan)...)
		}
		return
	}
	live, err := successResponse[*api.Configuration](r.data.client.GetConfiguration(ctx,
		api.GetConfigurationParams{ProjectID: api.ProjectID(state.ProjectID.ValueString())}))
	if err != nil {
		resp.Diagnostics.AddError("Cannot read what the project serves", err.Error())
		return
	}
	if revision, ok := live.Revision.Get(); ok && string(revision) != state.Revision.ValueString() {
		resp.Diagnostics.AddAttributeWarning(path.Root("revision"), "This plan undoes revision "+string(revision),
			fmt.Sprintf("The project serves revision %s, applied outside Terraform at %s, over revision %s "+
				"that this resource applied. Applying this plan applies this resource's documents over it.\n\n"+
				"If that revision is meant to stay, such as a rollback during an incident, do not apply this "+
				"plan: change the documents to match it first, or remove this resource from the configuration.",
				revision, live.AppliedAt.Value.Format(time.RFC3339), state.Revision.ValueString()))
	}
	plan.Live = types.BoolValue(true)
	plan.Revision = types.StringUnknown()
	plan.Origins = types.ListUnknown(types.StringType)
	plan.RevisionIDs = types.MapUnknown(types.StringType)
	resp.Diagnostics.Append(resp.Plan.Set(ctx, &plan)...)
}

// sameDocuments reports whether m and o hold the same documents, as JSON
// values, for the same project, so that they apply the same revision. An
// imported configuration has no documents in state, so it is the same only
// for a configuration with none.
func (m *configurationResourceModel) sameDocuments(o *configurationResourceModel) bool {
	if m.Revision.IsNull() || m.Revision.IsUnknown() || !m.ProjectID.Equal(o.ProjectID) {
		return false
	}
	lists := [][2]types.List{
		{m.Schemas, o.Schemas}, {m.FlowDefinitions, o.FlowDefinitions}, {m.Connections, o.Connections},
		{m.Applications, o.Applications}, {m.Policies, o.Policies},
	}
	for _, l := range lists {
		a, b := l[0], l[1]
		if a.IsUnknown() || b.IsUnknown() || a.IsNull() != b.IsNull() || len(a.Elements()) != len(b.Elements()) {
			return false
		}
		for i := range a.Elements() {
			x, okX := a.Elements()[i].(jsontypes.Normalized)
			y, okY := b.Elements()[i].(jsontypes.Normalized)
			if !okX || !okY || !sameJSON(x, y) {
				return false
			}
		}
	}
	return sameJSON(m.Branding, o.Branding) && sameJSON(m.OAuth, o.OAuth)
}

// sameJSON reports whether a and b are both null, or the same JSON value.
func sameJSON(a, b jsontypes.Normalized) bool {
	if a.IsUnknown() || b.IsUnknown() || a.IsNull() != b.IsNull() {
		return false
	}
	if a.IsNull() {
		return true
	}
	var x, y any
	if json.Unmarshal([]byte(a.ValueString()), &x) != nil || json.Unmarshal([]byte(b.ValueString()), &y) != nil {
		return false
	}
	return reflect.DeepEqual(x, y)
}

// keepApplied sets the attributes the API computed for the apply in applied.
func (m *configurationResourceModel) keepApplied(applied *configurationResourceModel) {
	m.ID, m.Revision, m.Live = applied.ID, applied.Revision, applied.Live
	m.Origins, m.RevisionIDs = applied.Origins, applied.RevisionIDs
}

func (r *configurationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan configurationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	projectID := r.data.projectIDOrDefault(plan.ProjectID, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	plan.ProjectID = types.StringValue(projectID)
	r.apply(ctx, &plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// Update applies the documents again. When they are the ones the project
// serves, the apply changes nothing and answers the same revision.
func (r *configurationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan configurationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	r.apply(ctx, &plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// apply makes the documents m describes what the project serves and sets the
// attributes the API computes.
func (r *configurationResource) apply(ctx context.Context, m *configurationResourceModel, diags *diag.Diagnostics) {
	request, err := m.setRequest()
	if err != nil {
		diags.AddError("Invalid configuration document", err.Error())
		return
	}
	projectID := api.ProjectID(m.ProjectID.ValueString())
	applied, err := successResponse[*api.SetConfigurationResult](r.data.client.SetConfiguration(ctx, request,
		api.SetConfigurationParams{ProjectID: projectID}))
	if err != nil {
		diags.AddError("Cannot apply the configuration", err.Error())
		return
	}
	// The answer names the revision and the origins; what each handle
	// resolved to is read back. Another apply can land between the two calls,
	// and its resources are not this one's: the read must answer the revision
	// this apply made live, or nothing of it is recorded.
	live, err := successResponse[*api.Configuration](r.data.client.GetConfiguration(ctx,
		api.GetConfigurationParams{ProjectID: projectID}))
	if err != nil {
		diags.AddError("Cannot read the applied configuration", err.Error())
		return
	}
	appliedRevision := string(applied.Revision.Value)
	if served, ok := live.Revision.Get(); !ok || string(served) != appliedRevision {
		diags.AddError("Cannot read the applied configuration", fmt.Sprintf(
			"The apply made revision %s live, but the project served %s when it was read back: "+
				"another apply changed it in between. Run terraform apply again to send these documents.",
			appliedRevision, servedName(live)))
		return
	}
	m.ID = m.ProjectID
	m.Revision = types.StringValue(appliedRevision)
	m.Live = types.BoolValue(true)
	origins := make([]string, len(applied.Origins))
	for i, origin := range applied.Origins {
		origins[i] = string(origin)
	}
	diags.Append(m.setServed(origins, live.Resources)...)
}

// servedName names the revision a read answered, for a message.
func servedName(live *api.Configuration) string {
	if served, ok := live.Revision.Get(); ok {
		return "revision " + string(served)
	}
	return "no configuration"
}

// setRequest is the setConfiguration request for the documents in m. The
// documents are put together as the JSON body the API takes and decoded into
// the client's request type, which checks their shape.
func (m *configurationResourceModel) setRequest() (*api.SetConfigurationRequest, error) {
	bundle := map[string]any{}
	// Each list's attribute is named after its key in the bundle.
	lists := []struct {
		kind string
		list types.List
	}{
		{"schemas", m.Schemas},
		{"flow_definitions", m.FlowDefinitions},
		{"connections", m.Connections},
		{"applications", m.Applications},
		{"policies", m.Policies},
	}
	for _, l := range lists {
		kind, list := l.kind, l.list
		if list.IsNull() {
			continue
		}
		documents := make([]json.RawMessage, 0, len(list.Elements()))
		for i, element := range list.Elements() {
			document, ok := element.(jsontypes.Normalized)
			if !ok || document.IsNull() {
				return nil, fmt.Errorf("%s[%d] is not a JSON document", kind, i)
			}
			documents = append(documents, json.RawMessage(document.ValueString()))
		}
		bundle[kind] = documents
	}
	if !m.Branding.IsNull() {
		bundle["branding"] = json.RawMessage(m.Branding.ValueString())
	}
	if !m.OAuth.IsNull() {
		bundle["oauth"] = json.RawMessage(m.OAuth.ValueString())
	}

	body := map[string]any{"bundle": bundle}
	if !m.Message.IsNull() {
		body["message"] = m.Message.ValueString()
	}
	if !m.GitSHA.IsNull() {
		body["git_sha"] = m.GitSHA.ValueString()
	}
	if !m.GitDirty.IsNull() {
		body["git_dirty"] = m.GitDirty.ValueBool()
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	request := &api.SetConfigurationRequest{}
	if err := request.UnmarshalJSON(raw); err != nil {
		return nil, err
	}
	return request, nil
}

// Read checks whether the project still serves what this resource applied,
// on every primary origin. What it serves otherwise is left in the API: the
// documents are this resource's, and the next apply sends them again.
func (r *configurationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state configurationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	projectID := api.ProjectID(state.ProjectID.ValueString())
	live, err := successResponse[*api.Configuration](r.data.client.GetConfiguration(ctx,
		api.GetConfigurationParams{ProjectID: projectID}))
	if gone, err := r.data.objectGone(ctx, state.ProjectID.ValueString(), err); gone {
		resp.State.RemoveResource(ctx)
		return
	} else if err != nil {
		resp.Diagnostics.AddError("Cannot read what the project serves", err.Error())
		return
	}
	project, err := successResponse[*api.ProjectDetailResponse](r.data.client.GetProject(ctx,
		api.GetProjectParams{ProjectID: projectID}))
	if err != nil {
		resp.Diagnostics.AddError("Cannot read the project's origins", err.Error())
		return
	}
	served := make([]string, len(live.Origins))
	for i, origin := range live.Origins {
		served[i] = string(origin)
	}
	revision, applied := live.Revision.Get()
	isLive := applied && string(revision) == state.Revision.ValueString()
	for _, origin := range project.Origins {
		if origin.Kind == api.ProjectOriginKindPrimary && !slices.Contains(served, origin.Pattern) {
			isLive = false
		}
	}
	state.ID = state.ProjectID
	state.Live = types.BoolValue(isLive)
	if state.Revision.IsNull() && applied {
		// An imported configuration: it is what the project serves.
		state.Revision = types.StringValue(string(revision))
		state.Live = types.BoolValue(true)
	}
	if isLive || state.Origins.IsNull() {
		resp.Diagnostics.Append(state.setServed(served, live.Resources)...)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *configurationResource) Delete(context.Context, resource.DeleteRequest, *resource.DeleteResponse) {
	// A project always serves a configuration once one was applied: an empty
	// one would end every sign-in. Destroying the resource leaves it live.
}

// ImportState takes the project's ID. An imported configuration has no
// documents in state, so the next apply sends the configuration's documents;
// when they are what the project serves, that is the same revision again.
func (r *configurationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("project_id"), req.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
}

// setServed sets the origins and the revision of each resource the project
// serves.
func (m *configurationResourceModel) setServed(origins []string, resources []api.ServedResource) diag.Diagnostics {
	var diags diag.Diagnostics
	values := make([]attr.Value, len(origins))
	for i, origin := range origins {
		values[i] = types.StringValue(origin)
	}
	var d diag.Diagnostics
	m.Origins, d = types.ListValue(types.StringType, values)
	diags.Append(d...)
	revisionIDs := make(map[string]attr.Value, len(resources))
	for _, resource := range resources {
		revisionIDs[string(resource.Kind)+"/"+resource.Handle] = types.StringValue(resource.RevisionID)
	}
	m.RevisionIDs, d = types.MapValue(types.StringType, revisionIDs)
	diags.Append(d...)
	return diags
}
