package mcp

import (
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEndpointDeclaresTheAppsExtension(t *testing.T) {
	t.Parallel()
	e := newEndpoint(t, everyScope, &fakeAPI{status: http.StatusOK})

	capabilities := e.connect(t, &person{}).InitializeResult().Capabilities

	assert.Equal(t, map[string]any{"mimeTypes": []any{viewMIMEType}}, capabilities.Extensions[appsExtension])
}

// outsideReference is a URL in a view, or a reference a page would load:
// a view is one file, and its CSP names no outside origin, so a host blocks
// whatever it would fetch.
var outsideReference = regexp.MustCompile(`(?i)(https?:)?//[a-z0-9.-]+\.[a-z]{2,}|\bsrc\s*=|\bhref\s*=|@import|url\(`)

// asHTML are the ways a page parses a string as markup. Project text, which
// people and agents wrote, is put on a view only as text.
var asHTML = regexp.MustCompile(`innerHTML|outerHTML|insertAdjacentHTML|document\.write|createContextualFragment|DOMParser|srcdoc`)

// Each view is a resource a host reads and renders: the MIME type of MCP
// Apps, one self-contained file that refers to nothing outside, a CSP that
// names no outside origin, and only text, never markup, built from data.
func TestViewsAreSelfContainedResources(t *testing.T) {
	t.Parallel()
	session := newEndpoint(t, everyScope, &fakeAPI{status: http.StatusOK}).connect(t, &person{})

	listed, err := session.ListResources(t.Context(), nil)
	require.NoError(t, err)
	for _, v := range views {
		uri := viewURI(v.name)
		i := slices.IndexFunc(listed.Resources, func(r *sdk.Resource) bool { return r.URI == uri })
		require.GreaterOrEqual(t, i, 0, "%s is listed", uri)
		assert.Equal(t, viewMIMEType, listed.Resources[i].MIMEType, uri)
		assert.Equal(t, map[string]any{"csp": map[string]any{}, "prefersBorder": true}, listed.Resources[i].Meta["ui"], uri)

		read, err := session.ReadResource(t.Context(), &sdk.ReadResourceParams{URI: uri})
		require.NoError(t, err)
		require.Len(t, read.Contents, 1)
		page := read.Contents[0]
		assert.Equal(t, viewMIMEType, page.MIMEType, uri)
		assert.Equal(t, map[string]any{"csp": map[string]any{}, "prefersBorder": true}, page.Meta["ui"], uri)
		assert.True(t, strings.HasPrefix(page.Text, "<!DOCTYPE html>"), "%s is an HTML5 document", uri)
		assert.NotContains(t, page.Text, sharedMarker, "%s carries the shared script and style", uri)
		assert.Contains(t, page.Text, "ui/initialize", "%s speaks to its host", uri)
		assert.Empty(t, outsideReference.FindAllString(page.Text, -1), "%s refers to nothing outside itself", uri)
		assert.Empty(t, asHTML.FindAllString(page.Text, -1), "%s puts data on the page only as text", uri)
		assert.Equal(t, int64(len(page.Text)), listed.Resources[i].Size, uri)
	}
}

// A tool that shows a view names it, and the view exists.
func TestToolsLinkTheirViews(t *testing.T) {
	t.Parallel()
	session := newEndpoint(t, everyScope, &fakeAPI{status: http.StatusOK}).connect(t, &person{})

	listed, err := session.ListTools(t.Context(), nil)
	require.NoError(t, err)
	linked := map[string]string{}
	for _, tool := range listed.Tools {
		ui, _ := tool.Meta["ui"].(map[string]any)
		if uri, ok := ui["resourceUri"].(string); ok {
			linked[tool.Name] = uri
		}
	}
	assert.Equal(t, map[string]string{
		"getUser":       "ui://zitadel/user",
		"getMyUser":     "ui://zitadel/user",
		"listEvents":    "ui://zitadel/events",
		"getDelegation": "ui://zitadel/who-allowed",
	}, linked)
}

// A view may call only the tools whose visibility includes "app", which the
// host enforces (the endpoint cannot tell a view's call from the agent's).
// So every tool that creates, changes or deletes, and every tool that answers
// a credential, is the agent's alone: a view cannot act, even one that
// renders hostile text from a project.
func TestOnlyReadsAreVisibleToViews(t *testing.T) {
	t.Parallel()
	offerings, err := embeddedCatalog(t).tools()
	require.NoError(t, err)
	aggregate, ok, err := embeddedCatalog(t).aggregateOffering()
	require.NoError(t, err)
	require.True(t, ok)
	offerings = append(offerings, aggregate)

	reads := 0
	for _, offering := range offerings {
		ui, ok := offering.tool.Meta["ui"].(map[string]any)
		require.True(t, ok, "%s declares its visibility", offering.op.id)
		visibility, ok := ui["visibility"].([]string)
		require.True(t, ok, "%s declares its visibility", offering.op.id)
		require.Contains(t, visibility, visibleToModel, "the agent may call %s", offering.op.id)
		if !offering.op.readOnly || offering.op.returnsSecret {
			assert.Equal(t, []string{visibleToModel}, visibility, "%s is the agent's alone", offering.op.id)
			continue
		}
		reads++
		assert.Equal(t, []string{visibleToModel, visibleToApp}, visibility, "a view may call %s", offering.op.id)
	}
	assert.Positive(t, reads)
	for _, name := range []string{"revokeDelegation", "deleteUser", "applyLoginConfig", "createMyPersonalAccessToken"} {
		i := slices.IndexFunc(offerings, func(o offering) bool { return o.op.id == name })
		require.GreaterOrEqual(t, i, 0, name)
		assert.Equal(t, []string{visibleToModel}, offerings[i].tool.Meta["ui"].(map[string]any)["visibility"], name)
	}
}

// What each view calls is a tool a view may call: a read.
func TestViewsCallOnlyReads(t *testing.T) {
	t.Parallel()
	offerings, err := embeddedCatalog(t).tools()
	require.NoError(t, err)
	called := regexp.MustCompile(`zitadel\.call\("([A-Za-z]+)"`)
	for _, v := range views {
		page, err := readView(v.name)
		require.NoError(t, err)
		calls := called.FindAllStringSubmatch(string(page), -1)
		require.NotEmpty(t, calls, v.name)
		for _, call := range calls {
			i := slices.IndexFunc(offerings, func(o offering) bool { return o.op.id == call[1] })
			require.GreaterOrEqual(t, i, 0, "%s calls %s, which is a tool", v.name, call[1])
			assert.Contains(t, offerings[i].tool.Meta["ui"].(map[string]any)["visibility"], visibleToApp, "%s calls %s", v.name, call[1])
		}
	}
}
