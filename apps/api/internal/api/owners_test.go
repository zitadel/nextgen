package api_test

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/api/client"
	openapibundled "github.com/zitadel/nextgen/api/openapi/bundled"
	"github.com/zitadel/nextgen/internal/api"
)

// projectInQuery are the operations that name no project in their path but
// take one elsewhere, each with why the edge can still send it to the right
// server. A new one fails TestEveryOperationNamesItsOwner: a project's
// operation names its project in the path, where the edge reads it (ADR 103
// §8).
var projectInQuery = map[string]string{
	"POST /platform/search": "the platform's search; one naming a project in the query is answered 421 by the platform, naming the project's cell, whose own search is /projects/{project_id}/search",
}

var httpMethods = map[string]bool{"get": true, "post": true, "put": true, "patch": true, "delete": true}

// anyServer are the operations every server answers for itself.
var anyServer = map[string]bool{"GET /livez": true, "GET /readyz": true}

// TestEveryOperationNamesItsOwner holds every operation of the OpenAPI
// document to one side (ADR 103 §8): one under /projects/{project_id} is its
// project's cell's, or the platform's for the project's access; one that
// names no project in its path is the platform's, and takes no project_id
// unless projectInQuery says why; only the probes are every server's.
func TestEveryOperationNamesItsOwner(t *testing.T) {
	var doc map[string]any
	require.NoError(t, json.NewDecoder(openapibundled.Reader()).Decode(&doc))
	paths := doc["paths"].(map[string]any)
	param := regexp.MustCompile(`\{[a-z_]+\}`)
	checked := 0
	for template, item := range paths {
		for method, raw := range item.(map[string]any) {
			if !httpMethods[method] {
				continue
			}
			name := strings.ToUpper(method) + " " + template
			sample := strings.ReplaceAll(template, "{project_id}", "proj_us1_01JABC")
			sample = client.PathPrefix + param.ReplaceAllString(sample, "x_1")
			side := api.SideOfPath(sample)
			checked++
			switch {
			case anyServer[name]:
				if side != api.SideAny {
					t.Errorf("%s is a probe, but SideOfPath gives %s", name, side)
				}
			case strings.HasPrefix(template, "/projects/{project_id}"):
				if side == api.SideAny {
					t.Errorf("%s names its project, but SideOfPath gives no side", name)
				}
			case side == api.SideAny:
				t.Errorf("%s names no project and no side serves it: name the project in its path, or make it the platform's", name)
			default:
				if takesProject(doc, raw.(map[string]any)) && projectInQuery[name] == "" {
					t.Errorf("%s takes a project_id outside its path, where the edge cannot read it: put the project in the path, or list it in projectInQuery with why it still reaches the right server", name)
				}
			}
		}
	}
	require.Greater(t, checked, 200, "the OpenAPI document was not read")
}

// takesProject reports whether op takes a project_id as a parameter or a
// top-level field of its body.
func takesProject(doc map[string]any, op map[string]any) bool {
	params, _ := op["parameters"].([]any)
	for _, p := range params {
		if resolved, ok := resolve(doc, p).(map[string]any); ok && resolved["name"] == "project_id" {
			return true
		}
	}
	body, _ := resolve(doc, op["requestBody"]).(map[string]any)
	content, _ := body["content"].(map[string]any)
	for _, media := range content {
		schema, _ := resolve(doc, media.(map[string]any)["schema"]).(map[string]any)
		if props, ok := schema["properties"].(map[string]any); ok {
			if _, ok := props["project_id"]; ok {
				return true
			}
		}
	}
	return false
}

// resolve follows a local $ref.
func resolve(doc map[string]any, node any) any {
	m, ok := node.(map[string]any)
	if !ok {
		return node
	}
	ref, ok := m["$ref"].(string)
	if !ok {
		return node
	}
	var at any = doc
	for part := range strings.SplitSeq(strings.TrimPrefix(ref, "#/"), "/") {
		at = at.(map[string]any)[part]
	}
	return at
}
