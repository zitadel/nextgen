package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"go.zitadel.com/zitadel/v5/api"
)

// appliedConfiguration answers an apply with version dep_a and reads back
// version served, with the schema the documents hold and a connection they
// do not.
type appliedConfiguration struct {
	t        *testing.T
	served   string
	warnings string
	sent     map[string]any
}

func (a *appliedConfiguration) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	switch {
	case r.Method == http.MethodPost && r.URL.Path == api.PathPrefix+"/projects/proj_1/apply":
		if err := json.NewDecoder(r.Body).Decode(&a.sent); err != nil {
			a.t.Errorf("apply body: %v", err)
		}
		_, _ = w.Write([]byte(`{"version":"dep_a","live":true,"changed":true,"changes":[],` +
			`"resources":["idp/google","schema/human-user"],"origins":["https://app.example.com"],` +
			`"warnings":[` + a.warnings + `]}`))
	case r.Method == http.MethodGet && r.URL.Path == api.PathPrefix+"/projects/proj_1/configuration":
		_, _ = w.Write([]byte(`{"version":"` + a.served + `","applied_at":"2026-12-18T00:00:00Z",` +
			`"message":null,"git_sha":null,"git_dirty":false,"origins":["https://app.example.com"],` +
			`"resources":[{"kind":"idp","handle":"google","revision_id":"rev_google"},` +
			`{"kind":"schema","handle":"human-user","revision_id":"rev_human_user"}]}`))
	default:
		a.t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
	}
}

// applyDocuments applies a configuration of one schema, `human-user`, against
// server, and returns what the resource recorded and said.
func applyDocuments(t *testing.T, server http.Handler) (*configurationResourceModel, diag.Diagnostics) {
	t.Helper()
	schema, err := os.ReadFile(filepath.Join("testdata", "human-user.json"))
	if err != nil {
		t.Fatal(err)
	}
	httpServer := httptest.NewServer(server)
	defer httpServer.Close()
	client, err := api.New(httpServer.URL, bearerToken("t"))
	if err != nil {
		t.Fatal(err)
	}
	r := &configurationResource{data: &providerData{client: client, hasToken: true}}
	document := jsontypes.NormalizedType{}
	m := &configurationResourceModel{
		ProjectID: types.StringValue("proj_1"),
		Schemas: types.ListValueMust(document, []attr.Value{
			jsontypes.NewNormalizedValue(string(schema)),
		}),
		FlowDefinitions: types.ListNull(document),
		Connections:     types.ListNull(document),
		Applications:    types.ListNull(document),
		Policies:        types.ListNull(document),
		Branding:        jsontypes.NewNormalizedNull(),
		OAuth:           jsontypes.NewNormalizedNull(),
		Message:         types.StringNull(),
		GitSHA:          types.StringNull(),
		GitDirty:        types.BoolNull(),
		Version:         types.StringNull(),
		Origins:         types.ListNull(types.StringType),
		RevisionIDs:     types.MapNull(types.StringType),
	}
	var diags diag.Diagnostics
	r.apply(context.Background(), m, &diags)
	return m, diags
}

// TestConfigurationApplySavesOverChangesMadeElsewhere proves an apply sends
// force: the plan showed what it saves over.
func TestConfigurationApplySavesOverChangesMadeElsewhere(t *testing.T) {
	server := &appliedConfiguration{t: t, served: "dep_a"}

	applyDocuments(t, server)

	if server.sent["force"] != true {
		t.Errorf("force = %v, want true", server.sent["force"])
	}
}

// TestConfigurationApplyRecordsItsOwnResources proves an apply records the
// revisions of the resources its documents hold, not of every resource the
// project serves: a connection managed through the API is not this one's.
func TestConfigurationApplyRecordsItsOwnResources(t *testing.T) {
	m, diags := applyDocuments(t, &appliedConfiguration{t: t, served: "dep_a"})

	if diags.HasError() {
		t.Fatalf("apply failed: %v", diags)
	}
	want := types.MapValueMust(types.StringType, map[string]attr.Value{
		"schema/human-user": types.StringValue("rev_human_user"),
	})
	if !m.RevisionIDs.Equal(want) || m.Version.ValueString() != "dep_a" {
		t.Errorf("recorded version %s and revision IDs %s, want dep_a and %s", m.Version, m.RevisionIDs, want)
	}
}

// TestConfigurationApplyReadsBackItsOwnVersion proves an apply records only
// what it made live: when another save lands between the apply and the read
// back, the revisions the read answers may be that save's, so nothing is kept.
func TestConfigurationApplyReadsBackItsOwnVersion(t *testing.T) {
	m, diags := applyDocuments(t, &appliedConfiguration{t: t, served: "dep_b"})

	if !diags.HasError() || !strings.Contains(diags.Errors()[0].Detail(), "another save changed it in between") {
		t.Fatalf("diagnostics = %v, want an error saying another save changed it in between", diags)
	}
	if !m.Version.IsNull() || !m.RevisionIDs.IsNull() {
		t.Errorf("recorded version %s and revision IDs %s from another save", m.Version, m.RevisionIDs)
	}
}

// TestConfigurationApplyWarns proves a warning of the apply reaches the
// Terraform output, and the apply still records what it saved.
func TestConfigurationApplyWarns(t *testing.T) {
	m, diags := applyDocuments(t, &appliedConfiguration{t: t, served: "dep_a", warnings: `{"resource":` +
		`"flow_definition/b2b-login","rule":"required_field_not_collected","field":"given_name",` +
		`"message":"no step collects the required field given_name"}`})

	if diags.HasError() || len(diags.Warnings()) != 1 || m.Version.ValueString() != "dep_a" {
		t.Fatalf("diagnostics = %v and version %s, want one warning and dep_a", diags, m.Version)
	}
	want := "flow_definition/b2b-login given_name: no step collects the required field given_name " +
		"(required_field_not_collected)"
	if detail := diags.Warnings()[0].Detail(); !strings.HasPrefix(detail, want) {
		t.Errorf("warning = %q, want it to start with %q", detail, want)
	}
}
