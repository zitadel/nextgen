package server

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/api"
	"github.com/zitadel/nextgen/internal/cell/cphttp"
	"github.com/zitadel/nextgen/internal/mcp"
	"github.com/zitadel/nextgen/internal/oauth"
	"github.com/zitadel/nextgen/internal/storage/dialect/idgen"
)

// projectFreeRoutes are the server's patterns that name no project, each with
// the side that serves it and why no project's data needs its cell there.
// A pattern missing here that names no project fails
// TestEveryRouteNamesItsOwner: put the project in its path, so the edge can
// route it to the project's cell (ADR 103 §8), or add it here with the reason
// it is the platform's or every server's.
var projectFreeRoutes = map[string]struct {
	side api.Side
	why  string
}{
	"/":                              {api.SideAny, "the root alias of the API: SideOfPath sorts each path below it, and the cells URL map test holds every operation to it"},
	"/api/v1/":                       {api.SideAny, "the API: SideOfPath sorts each path below it, and the cells URL map test holds every operation to it"},
	"/api/v1":                        {api.SideAny, "the API's own root, which names no operation"},
	"/api/v1/openapi.json":           {api.SideAny, "the OpenAPI document every server embeds"},
	"/livez":                         {api.SideAny, "a probe of the server answering it"},
	"/readyz":                        {api.SideAny, "a probe of the server answering it"},
	"/csp-report":                    {api.SideAny, "a browser's policy report, which names no project and stores nothing"},
	"/cron/events-retention":         {api.SideAny, "the operator's trigger of the server it is sent to"},
	"/cron/jobs":                     {api.SideAny, "the operator's trigger of the server it is sent to"},
	"/console/runtime.json":          {api.SideAny, "the console's runtime document: the platform project and its publishable key"},
	"/ui/console":                    {api.SideAny, "the console's static files"},
	"/ui/console/":                   {api.SideAny, "the console's static files"},
	"/idp/{slug}/callback":           {api.SideAny, "the callback of a project created before cells: a server sends one of another cell's project on to its project's own path (IDPCallbackHandler)"},
	"/__nextgen/idp/{slug}/callback": {api.SideAny, "as /idp/{slug}/callback, on the instance as the browser's origin"},
	"/.well-known/":                  {api.SidePlatform, "the OAuth metadata: the platform project's issuer's, and below it each project's, which SideOfPath gives its cell by the project the path names"},
	"/oauth/":                        {api.SidePlatform, "the OAuth endpoints: the platform project's issuer's, and below it each project's, which SideOfPath gives its cell by the project the path names"},
	"/oauth/authorize":               {api.SidePlatform, "the platform project's issuer"},
	"/oauth/token":                   {api.SidePlatform, "the platform project's issuer"},
	"/oauth/userinfo":                {api.SidePlatform, "the platform project's issuer"},
	"/oauth/revoke":                  {api.SidePlatform, "the platform project's issuer"},
	"/oauth/end_session":             {api.SidePlatform, "the platform project's issuer"},
	"/oauth/jwks":                    {api.SidePlatform, "the platform project's issuer"},
	"/oauth/.well-known/openid-configuration":           {api.SidePlatform, "the platform project's issuer"},
	"/oauth/cli-client.json":                            {api.SidePlatform, "the CLI's client document, the platform project's"},
	"/api/v1/mcp":                                       {api.SidePlatform, "the platform's MCP endpoint: its own tools and every project's access; a project's other tools are at its own endpoint"},
	"/api/v1/mcp/":                                      {api.SidePlatform, "the platform's MCP endpoint, its tool sets"},
	"/.well-known/oauth-protected-resource/api/v1/mcp":  {api.SidePlatform, "the platform's MCP endpoint's metadata"},
	"/.well-known/oauth-protected-resource/api/v1/mcp/": {api.SidePlatform, "the platform's MCP endpoint's metadata, per tool set"},
	"/_cp/v1/": {api.SidePlatform, "the cells' calls to the platform, which the edge never routes"},
}

var routeWildcard = regexp.MustCompile(`\{([a-z_]+)(\.\.\.)?\}`)

// TestEveryRouteNamesItsOwner holds every pattern the server mounts, with
// every optional mount on, to the side that serves it: a pattern that names a
// project is its cell's, and one that names none is listed in
// projectFreeRoutes with the side SideOfPath gives it. The operations of the
// OpenAPI document are checked by name in internal/api and against the URL
// map in cmd/cloud-router.
func TestEveryRouteNamesItsOwner(t *testing.T) {
	serveTheSourceConsole(t)
	publicBase, err := url.Parse("https://api.example.com")
	require.NoError(t, err)
	handlers := oauth.New(oauth.Config{PublicBase: publicBase, Admission: denyAll{}, Settings: notEnabled{}, SigningKeys: noKeys{}})
	trigger := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	security := api.NewSecurityHandler(nil)
	_, patterns, err := buildHTTPRoutes(uiConfig(true), idgen.NewULID(), doubleServers(t, echo), idpCallbackEcho(),
		staticResolver(consoleRuntime{Mode: ConsoleModeStandalone}, nil),
		nil, trigger, trigger, handlers,
		mountMCP(security, &mcp.Discovery{Resource: "https://api.example.com/api/v1/mcp"}),
		mountProjectMCP(security, &mcp.Discovery{Resource: "https://api.example.com" + projectMCPPath, Path: projectMCPMetadataPath}),
		mountCellCalls(cphttp.PlatformConfig{}))
	require.NoError(t, err)
	require.Greater(t, len(patterns), 20, "the server mounted too few patterns to be the whole server")

	for _, pattern := range patterns {
		if _, path, ok := strings.Cut(pattern, " "); ok {
			pattern = path
		}
		sample := routeWildcard.ReplaceAllStringFunc(pattern, func(w string) string {
			switch routeWildcard.FindStringSubmatch(w)[1] {
			case "project_id", "tenant":
				return "proj_us1_01JABC"
			}
			return "x"
		})
		if strings.HasSuffix(sample, "/") {
			sample += "x"
		}
		side := api.SideOfPath(sample)
		if strings.Contains(pattern, "{project_id}") || strings.Contains(pattern, "{tenant}") {
			if side != api.SideCell {
				t.Errorf("%s names a project but is served by the %s (%s): a project's path is its cell's", pattern, side, sample)
			}
			continue
		}
		owner, listed := projectFreeRoutes[pattern]
		if !listed {
			t.Errorf("%s names no project: put the project in its path, or list it in projectFreeRoutes with why no project's data needs its cell there", pattern)
			continue
		}
		if side != owner.side {
			t.Errorf("%s is listed as the %s's, but SideOfPath gives %s for %s", pattern, owner.side, side, sample)
		}
	}
}
