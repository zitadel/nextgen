package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"go.zitadel.com/zitadel/v5/api"
)

// TestConfigurationApplyReadsBackItsOwnRevision proves an apply records only
// what it made live: when another apply lands between the PUT and the read
// back, the resources the read answers are that apply's, so nothing is kept.
func TestConfigurationApplyReadsBackItsOwnRevision(t *testing.T) {
	const (
		revisionA = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		revisionB = "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	)
	tests := []struct {
		name    string
		served  string
		wantErr string
	}{
		{name: "the read answers the applied revision", served: revisionA},
		{name: "another apply landed in between", served: revisionB, wantErr: "another apply changed it in between"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != api.PathPrefix+"/projects/proj_1/configuration" {
					t.Errorf("request to %s", r.URL.Path)
				}
				w.Header().Set("Content-Type", "application/json")
				switch r.Method {
				case http.MethodPut:
					_, _ = w.Write([]byte(`{"revision":"` + revisionA + `","previous_revision":null,"changed":true,` +
						`"dry_run":false,"changes":[],"origins":["https://app.example.com"]}`))
				case http.MethodGet:
					_, _ = w.Write([]byte(`{"revision":"` + tt.served + `","applied_at":"2026-12-17T00:00:00Z",` +
						`"message":null,"git_sha":null,"git_dirty":false,"origins":["https://app.example.com"],` +
						`"resources":[{"kind":"schema","handle":"user","revision_id":"rev_of_` + tt.served[7:11] + `"}]}`))
				default:
					t.Errorf("unexpected %s", r.Method)
				}
			}))
			defer server.Close()
			client, err := api.New(server.URL, bearerToken("t"))
			if err != nil {
				t.Fatal(err)
			}
			r := &configurationResource{data: &providerData{client: client, hasToken: true}}
			document := jsontypes.NormalizedType{}
			m := &configurationResourceModel{
				ProjectID:       types.StringValue("proj_1"),
				Schemas:         types.ListNull(document),
				FlowDefinitions: types.ListNull(document),
				Connections:     types.ListNull(document),
				Applications:    types.ListNull(document),
				Policies:        types.ListNull(document),
				Branding:        jsontypes.NewNormalizedNull(),
				OAuth:           jsontypes.NewNormalizedNull(),
				Message:         types.StringNull(),
				GitSHA:          types.StringNull(),
				GitDirty:        types.BoolNull(),
				Revision:        types.StringNull(),
				Origins:         types.ListNull(types.StringType),
				RevisionIDs:     types.MapNull(types.StringType),
			}

			var diags diag.Diagnostics
			r.apply(context.Background(), m, &diags)

			if tt.wantErr == "" {
				if diags.HasError() {
					t.Fatalf("apply failed: %v", diags)
				}
				if m.Revision.ValueString() != revisionA {
					t.Errorf("revision = %s, want %s", m.Revision.ValueString(), revisionA)
				}
				return
			}
			if !diags.HasError() || !strings.Contains(diags.Errors()[0].Detail(), tt.wantErr) {
				t.Fatalf("diagnostics = %v, want an error saying %q", diags, tt.wantErr)
			}
			if !m.Revision.IsNull() || !m.RevisionIDs.IsNull() {
				t.Errorf("recorded revision %s and revision IDs %s from another apply", m.Revision, m.RevisionIDs)
			}
		})
	}
}
