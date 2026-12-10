package mcp

import (
	"bytes"
	"context"
	"embed"
	"fmt"
	"slices"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// appsExtension names MCP Apps (SEP-1865), which the endpoint declares among
// its capabilities: a host that speaks it renders a view, an HTML resource of
// the server, beside the result of a tool linked to it. A host that does not
// reads the same results as text.
const appsExtension = "io.modelcontextprotocol/ui"

// viewMIMEType is the media type of a view, which a host renders only as a
// view: HTML in the profile MCP Apps defines.
const viewMIMEType = "text/html;profile=mcp-app"

// Who may call a tool, as MCP Apps reads a tool's _meta.ui.visibility: the
// agent ("model"), a view of this server ("app"), or both. The host enforces
// it; the endpoint cannot tell a view's call from the agent's.
const (
	visibleToModel = "model"
	visibleToApp   = "app"
)

// view is one view the endpoint serves.
type view struct {
	// name is its resource's last segment: ui://zitadel/<name>.
	name, title, description string
	// linkedFrom are the tools whose results it shows, if any.
	linkedFrom []string
}

// views are the views of the endpoint (contract: agent-authority.md §11).
// Each only reads: it calls the tools a view may call, which are the reads.
var views = []view{
	{
		name:        "user",
		title:       "User",
		description: "The user card: attributes, status, teams, passkeys, recent sessions, and the agents that act for the user.",
		// getMyUser answers the same user schema, and is what an agent calls
		// first when the person asks about themselves.
		linkedFrom: []string{"getUser", "getMyUser"},
	},
	{
		name:        "events",
		title:       "Events",
		description: "Any page of events as it was read; filtered by a user, that user's recent events, newest first, as actor and as subject.",
		linkedFrom:  []string{"listEvents"},
	},
	{
		name:        "who-allowed",
		title:       "Who allowed this?",
		description: "The chain behind an agent's act: the client, the user, how the delegation was granted, the decisions under it and who approved them.",
		linkedFrom:  []string{"getDelegation"},
	},
}

// viewURI is a view's resource URI.
func viewURI(name string) string {
	return "ui://zitadel/" + name
}

// viewOf names the view a tool links to: its resource URI, or "" for none.
func viewOf(toolName string) string {
	for _, v := range views {
		if slices.Contains(v.linkedFrom, toolName) {
			return viewURI(v.name)
		}
	}
	return ""
}

// viewFiles are the views' sources: one HTML page each, and the script and
// style they share, which are put into every page so that each view is one
// self-contained file.
//
//go:embed views
var viewFiles embed.FS

// sharedMarker is where a view's page takes the shared script and style.
const sharedMarker = "<!-- zitadel:shared -->"

// readView reads a view's page with the shared script and style put in.
func readView(name string) ([]byte, error) {
	page, err := viewFiles.ReadFile("views/" + name + ".html")
	if err != nil {
		return nil, fmt.Errorf("view %s: %w", name, err)
	}
	if bytes.Count(page, []byte(sharedMarker)) != 1 {
		return nil, fmt.Errorf("view %s: the page must hold %s once", name, sharedMarker)
	}
	script, err := viewFiles.ReadFile("views/app.js")
	if err != nil {
		return nil, err
	}
	style, err := viewFiles.ReadFile("views/style.css")
	if err != nil {
		return nil, err
	}
	shared := bytes.Join([][]byte{[]byte("<style>\n"), style, []byte("</style>\n<script>\n"), script, []byte("</script>")}, nil)
	return bytes.Replace(page, []byte(sharedMarker), shared, 1), nil
}

// viewMeta is what a host reads of a view's resource: the CSP names no
// outside origin, so the view can reach nothing but its host, and the host
// draws the border.
func viewMeta() sdk.Meta {
	return sdk.Meta{"ui": map[string]any{
		"csp":           map[string]any{},
		"prefersBorder": true,
	}}
}

// toolMeta is a tool's _meta.ui: who may call it, and the view that shows
// its results. Only a read is visible to a view, so a view cannot create,
// change or delete anything, nor read a credential, even one that renders
// hostile text from a project.
func toolMeta(op operation) sdk.Meta {
	visibility := []string{visibleToModel}
	if op.readOnly && !op.returnsSecret {
		visibility = append(visibility, visibleToApp)
	}
	ui := map[string]any{"visibility": visibility}
	if uri := viewOf(op.id); uri != "" {
		ui["resourceUri"] = uri
	}
	return sdk.Meta{"ui": ui}
}

// serveViews adds the views to the server as resources.
func serveViews(server *sdk.Server) error {
	for _, v := range views {
		page, err := readView(v.name)
		if err != nil {
			return err
		}
		uri := viewURI(v.name)
		server.AddResource(&sdk.Resource{
			URI:         uri,
			Name:        v.name,
			Title:       v.title,
			Description: v.description,
			MIMEType:    viewMIMEType,
			Size:        int64(len(page)),
			Meta:        viewMeta(),
		}, func(context.Context, *sdk.ReadResourceRequest) (*sdk.ReadResourceResult, error) {
			return &sdk.ReadResourceResult{Contents: []*sdk.ResourceContents{{
				URI:      uri,
				MIMEType: viewMIMEType,
				Text:     string(page),
				Meta:     viewMeta(),
			}}}, nil
		})
	}
	return nil
}
