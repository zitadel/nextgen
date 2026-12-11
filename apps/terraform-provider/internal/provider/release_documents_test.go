package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestReleaseSameDocuments(t *testing.T) {
	documents := func(values ...string) types.List {
		elements := make([]attr.Value, 0, len(values))
		for _, v := range values {
			elements = append(elements, jsontypes.NewNormalizedValue(v))
		}
		return types.ListValueMust(jsontypes.NormalizedType{}, elements)
	}
	model := func(change func(*releaseResourceModel)) *releaseResourceModel {
		m := &releaseResourceModel{
			ProjectID:       types.StringValue("proj_1"),
			ID:              types.StringValue("rel_1"),
			Schemas:         documents(`{"objectType":"human-user","type":"object"}`),
			FlowDefinitions: types.ListNull(jsontypes.NormalizedType{}),
			IDPs:            types.ListNull(jsontypes.NormalizedType{}),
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
		change func(*releaseResourceModel)
		want   bool
	}{
		{name: "only the message changed", change: func(m *releaseResourceModel) {
			m.Message, m.GitSHA, m.GitDirty = types.StringValue("second"), types.StringValue("abc"), types.BoolValue(true)
			m.ID = types.StringUnknown()
		}, want: true},
		{name: "a document spelled differently", change: func(m *releaseResourceModel) {
			m.Schemas = documents(`{ "type": "object", "objectType": "human-user" }`)
		}, want: true},
		{name: "a document changed", change: func(m *releaseResourceModel) {
			m.Schemas = documents(`{"objectType":"human-user","type":"array"}`)
		}},
		{name: "a document added", change: func(m *releaseResourceModel) {
			m.Policies = documents(`{"operation":"createUser"}`)
		}},
		{name: "an unknown document", change: func(m *releaseResourceModel) {
			m.Schemas = types.ListValueMust(jsontypes.NormalizedType{}, []attr.Value{jsontypes.NewNormalizedUnknown()})
		}},
		{name: "the oauth settings removed", change: func(m *releaseResourceModel) {
			m.OAuth = jsontypes.NewNormalizedNull()
		}},
		{name: "another project", change: func(m *releaseResourceModel) {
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
