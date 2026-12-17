package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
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
			Revision:        types.StringValue("sha256:"),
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
			m.Revision = types.StringUnknown()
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
