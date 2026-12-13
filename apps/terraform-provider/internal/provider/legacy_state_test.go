package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"go.zitadel.com/zitadel/v5/api"
)

// legacyResource is a resource whose state may hold no project_id: it was
// written before the resource had one.
type legacyResource interface {
	resource.Resource
	resource.ResourceWithConfigure
}

// legacyState returns the schema of r and a state of it with the given
// string attributes; project_id is left null.
func legacyState(t *testing.T, r legacyResource, attrs map[string]string) (tfsdk.State, tftypes.Object) {
	t.Helper()
	ctx := context.Background()
	var schemaResp resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
	objectType := schemaResp.Schema.Type().TerraformType(ctx).(tftypes.Object)
	values := map[string]tftypes.Value{}
	for name, typ := range objectType.AttributeTypes {
		values[name] = tftypes.NewValue(typ, nil)
	}
	for name, value := range attrs {
		values[name] = tftypes.NewValue(tftypes.String, value)
	}
	return tfsdk.State{Schema: schemaResp.Schema, Raw: tftypes.NewValue(objectType, values)}, objectType
}

// notFoundServer answers every request 404, but removing a team member 204
// as the API does for a non-member, and records the methods it was
// asked.
func notFoundServer(t *testing.T) (*providerData, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var methods []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		methods = append(methods, r.Method)
		mu.Unlock()
		if r.Method == http.MethodDelete && strings.Contains(r.URL.Path, "/memberships/") {
			// Removing a user who is no member answers 204.
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		code := "user.not_found"
		if strings.Contains(r.URL.Path, "role_assignments") || strings.Contains(r.URL.Path, "role-assignments") {
			code = "role_assignment.not_found"
		}
		_, _ = w.Write([]byte(`{"code":"` + code + `","message":"not found"}`))
	}))
	t.Cleanup(server.Close)
	client, err := api.New(server.URL, bearerToken("t"))
	if err != nil {
		t.Fatal(err)
	}
	return &providerData{client: client, hasToken: true, projectID: "proj_provider"}, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), methods...)
	}
}

// A state written before project_id names an object the provider's project
// does not hold: it may live in another project, so neither Read nor Delete
// lets Terraform forget it.
func TestLegacyStateKeepsWhatTheProvidersProjectDoesNotHold(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name  string
		r     func(*providerData) legacyResource
		attrs map[string]string
	}{
		{
			name:  "team_membership",
			r:     func(d *providerData) legacyResource { return &teamMembershipResource{data: d} },
			attrs: map[string]string{"team_id": "team_1", "user_id": "user_1"},
		},
		{
			name:  "role_assignment",
			r:     func(d *providerData) legacyResource { return &roleAssignmentResource{data: d} },
			attrs: map[string]string{"id": "ra_1", "role": "viewer", "user_id": "user_1"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name+" read", func(t *testing.T) {
			data, _ := notFoundServer(t)
			r := tt.r(data)
			state, _ := legacyState(t, r, tt.attrs)
			resp := &resource.ReadResponse{State: state}
			r.Read(ctx, resource.ReadRequest{State: state}, resp)
			if !resp.Diagnostics.HasError() {
				t.Fatal("Read gave no error")
			}
			if resp.State.Raw.IsNull() {
				t.Error("Read removed the resource from the state")
			}
			if msg := resp.Diagnostics.Errors()[0].Detail(); !strings.Contains(msg, "terraform state rm") {
				t.Errorf("the error does not say how to go on: %s", msg)
			}
		})
		t.Run(tt.name+" delete", func(t *testing.T) {
			data, methods := notFoundServer(t)
			r := tt.r(data)
			state, _ := legacyState(t, r, tt.attrs)
			resp := &resource.DeleteResponse{State: state}
			r.Delete(ctx, resource.DeleteRequest{State: state}, resp)
			if !resp.Diagnostics.HasError() {
				t.Fatalf("Delete gave no error; asked %v", methods())
			}
			if msg := resp.Diagnostics.Errors()[0].Detail(); !strings.Contains(msg, "records no project") {
				t.Errorf("the error does not say the state records no project: %s", msg)
			}
		})
	}
}

// Update records the project that a plan from a state written before
// project_id gives the resource, so that apply does not report an
// inconsistent result.
func TestUpdateRecordsThePlannedProject(t *testing.T) {
	ctx := context.Background()
	for _, r := range []legacyResource{&teamMembershipResource{}, &roleAssignmentResource{}} {
		state, objectType := legacyState(t, r, map[string]string{"user_id": "user_1"})
		stateValues := map[string]tftypes.Value{}
		if err := state.Raw.As(&stateValues); err != nil {
			t.Fatal(err)
		}
		// A copy: the map As gives is the state's own.
		values := map[string]tftypes.Value{}
		for name, value := range stateValues {
			values[name] = value
		}
		values["project_id"] = tftypes.NewValue(tftypes.String, "proj_planned")
		plan := tfsdk.Plan{Schema: state.Schema, Raw: tftypes.NewValue(objectType, values)}
		resp := &resource.UpdateResponse{State: state}
		r.Update(ctx, resource.UpdateRequest{Plan: plan, State: state}, resp)
		if resp.Diagnostics.HasError() {
			t.Fatal(resp.Diagnostics)
		}
		var projectID, userID types.String
		resp.Diagnostics.Append(resp.State.GetAttribute(ctx, path.Root("project_id"), &projectID)...)
		resp.Diagnostics.Append(resp.State.GetAttribute(ctx, path.Root("user_id"), &userID)...)
		if projectID.ValueString() != "proj_planned" || userID.ValueString() != "user_1" {
			t.Errorf("%T: state project_id = %s, user_id = %s", r, projectID, userID)
		}
	}
}
