package provider

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

func TestPlanDefaultProjectID(t *testing.T) {
	ctx := context.Background()
	r := &roleAssignmentResource{data: &providerData{projectID: "proj_new"}}
	var schemaResp resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
	schema := schemaResp.Schema
	objectType := schema.Type().TerraformType(ctx).(tftypes.Object)

	// assignment returns a role assignment's object with project_id set to projectID: a
	// string, nil for null, or tftypes.UnknownValue.
	assignment := func(projectID any) tftypes.Value {
		values := map[string]tftypes.Value{}
		for name, typ := range objectType.AttributeTypes {
			values[name] = tftypes.NewValue(typ, nil)
		}
		values["role"] = tftypes.NewValue(tftypes.String, "viewer")
		values["user_id"] = tftypes.NewValue(tftypes.String, "user_1")
		values["project_id"] = tftypes.NewValue(tftypes.String, projectID)
		return tftypes.NewValue(objectType, values)
	}
	tests := []struct {
		name        string
		configured  any
		state       any // nil: the role assignment is being created
		planned     any
		wantProject string
		wantError   bool
	}{
		{name: "a new resource takes the provider's project", planned: tftypes.UnknownValue, wantProject: "proj_new"},
		{name: "an existing resource in the provider's project", state: "proj_new", planned: "proj_new", wantProject: "proj_new"},
		{name: "the provider's project changed", state: "proj_old", planned: "proj_old", wantError: true},
		{name: "the resource's own project", configured: "proj_old", state: "proj_old", planned: "proj_old", wantProject: "proj_old"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			state := tftypes.NewValue(objectType, nil)
			if tt.state != nil {
				state = assignment(tt.state)
			}
			req := resource.ModifyPlanRequest{
				Config: tfsdk.Config{Schema: schema, Raw: assignment(tt.configured)},
				Plan:   tfsdk.Plan{Schema: schema, Raw: assignment(tt.planned)},
				State:  tfsdk.State{Schema: schema, Raw: state},
			}
			resp := &resource.ModifyPlanResponse{Plan: req.Plan}
			r.ModifyPlan(ctx, req, resp)
			if resp.Diagnostics.HasError() != tt.wantError {
				t.Fatalf("errors = %v, want error %t", resp.Diagnostics, tt.wantError)
			}
			if tt.wantError {
				return
			}
			var planned types.String
			resp.Diagnostics.Append(resp.Plan.GetAttribute(ctx, path.Root("project_id"), &planned)...)
			if planned.ValueString() != tt.wantProject {
				t.Errorf("planned project_id = %s, want %s", planned, tt.wantProject)
			}
			if len(resp.RequiresReplace) != 0 {
				t.Errorf("RequiresReplace = %v, want none", resp.RequiresReplace)
			}
		})
	}
}
