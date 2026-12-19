package provider

import (
	"slices"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"go.zitadel.com/zitadel/v5/api"
)

func TestConfigurationSameDocuments(t *testing.T) {
	documents := func(values ...string) types.List {
		elements := make([]attr.Value, 0, len(values))
		for _, v := range values {
			elements = append(elements, jsontypes.NewNormalizedValue(v))
		}
		return types.ListValueMust(jsontypes.NormalizedType{}, elements)
	}
	model := func(change func(*configurationResourceModel)) *configurationResourceModel {
		m := &configurationResourceModel{
			ProjectID:       types.StringValue("proj_1"),
			Version:         types.StringValue("dep_1"),
			Schemas:         documents(`{"objectType":"human-user","type":"object"}`),
			FlowDefinitions: types.ListNull(jsontypes.NormalizedType{}),
			Connections:     types.ListNull(jsontypes.NormalizedType{}),
			Applications:    types.ListNull(jsontypes.NormalizedType{}),
			Policies:        types.ListNull(jsontypes.NormalizedType{}),
			Branding:        jsontypes.NewNormalizedNull(),
			OAuth:           jsontypes.NewNormalizedValue(`{"enabled":true}`),
			Message:         types.StringValue("first"),
		}
		if change != nil {
			change(m)
		}
		return m
	}
	tests := []struct {
		name   string
		change func(*configurationResourceModel)
		want   bool
	}{
		{name: "only the message changed", change: func(m *configurationResourceModel) {
			m.Message, m.GitSHA, m.GitDirty = types.StringValue("second"), types.StringValue("abc"), types.BoolValue(true)
			m.Version = types.StringUnknown()
		}, want: true},
		{name: "a document spelled differently", change: func(m *configurationResourceModel) {
			m.Schemas = documents(`{ "type": "object", "objectType": "human-user" }`)
		}, want: true},
		{name: "a document changed", change: func(m *configurationResourceModel) {
			m.Schemas = documents(`{"objectType":"human-user","type":"array"}`)
		}},
		{name: "a document added", change: func(m *configurationResourceModel) {
			m.Policies = documents(`{"operation":"createUser"}`)
		}},
		{name: "an unknown document", change: func(m *configurationResourceModel) {
			m.Schemas = types.ListValueMust(jsontypes.NormalizedType{}, []attr.Value{jsontypes.NewNormalizedUnknown()})
		}},
		{name: "the oauth settings removed", change: func(m *configurationResourceModel) {
			m.OAuth = jsontypes.NewNormalizedNull()
		}},
		{name: "another project", change: func(m *configurationResourceModel) {
			m.ProjectID = types.StringValue("proj_2")
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := model(nil).sameDocuments(model(tt.change)); got != tt.want {
				t.Errorf("sameDocuments() = %t, want %t", got, tt.want)
			}
		})
	}
}

// TestConfigurationChangedElsewhere proves the plan applies again for a save
// elsewhere to a resource the documents hold, and for nothing else.
func TestConfigurationChangedElsewhere(t *testing.T) {
	applied := &configurationResourceModel{RevisionIDs: types.MapValueMust(types.StringType, map[string]attr.Value{
		"schema/human-user":             types.StringValue("rev_1"),
		"flow_definition/default-login": types.StringValue("rev_2"),
	})}
	served := func(schema string, others ...api.ServedResource) []api.ServedResource {
		return append([]api.ServedResource{
			{Kind: api.ReleasePointerKindSchema, Handle: "human-user", RevisionID: schema},
			{Kind: api.ReleasePointerKindFlowDefinition, Handle: "default-login", RevisionID: "rev_2"},
		}, others...)
	}
	tests := []struct {
		name   string
		served []api.ServedResource
		want   []string
	}{
		{name: "nothing changed", served: served("rev_1")},
		{name: "a connection the documents do not hold was added", served: served("rev_1",
			api.ServedResource{Kind: api.ReleasePointerKindIdp, Handle: "google", RevisionID: "rev_3"})},
		{name: "the schema was changed", served: served("rev_4"), want: []string{"schema/human-user"}},
		{name: "the flow was deleted", served: served("rev_1")[:1], want: []string{"flow_definition/default-login"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := applied.changedElsewhere(tt.served); !slices.Equal(got, tt.want) {
				t.Errorf("changedElsewhere() = %v, want %v", got, tt.want)
			}
		})
	}
}
