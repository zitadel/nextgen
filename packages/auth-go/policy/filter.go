package policy

import (
	"context"
	"errors"
	"runtime"
	"slices"
	"sync"
	"weak"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/internal/bridge"
	"go.zitadel.com/auth/internal/deciders"
	"go.zitadel.com/auth/permission"
)

// filter makes the lists of a server show only what the caller of an HTTP
// request can call, and what is visible to everyone. The server keeps the middleware, so it is added once.
func (g *ZitadelMCPEndpoint) filter(server *mcp.Server) {
	key := weak.Make(server)
	g.mu.Lock()
	once := g.filtered[key]
	if once == nil {
		once = &sync.Once{}
		g.filtered[key] = once
	}
	g.mu.Unlock()
	// Every request waits until the server has the filter.
	once.Do(func() { g.addFilter(server, key) })
}

func (g *ZitadelMCPEndpoint) addFilter(server *mcp.Server, key weak.Pointer[mcp.Server]) {
	runtime.AddCleanup(server, func(key weak.Pointer[mcp.Server]) {
		g.mu.Lock()
		defer g.mu.Unlock()
		delete(g.filtered, key)
	}, key)
	server.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			// The lists that the endpoint reads itself have no HTTP request.
			overHTTP := req.GetExtra() != nil && req.GetExtra().Header != nil
			var result mcp.Result
			var err error
			if overHTTP && listing(method) {
				result, err = allPages(ctx, next, method, req)
			} else {
				result, err = next(ctx, method, req)
			}
			if err != nil || !overHTTP {
				return result, err
			}
			p, present := CallerFrom(req)
			decider := bridge.Internals(g.auth).Decider
			var askErr error
			// An entry is shown when every rule that it is under says so.
			visible := func(resource bool, metas ...mcp.Meta) bool {
				everyone, usable := true, true
				ruled := false
				for _, meta := range metas {
					rule, has, err := parseRule(meta)
					if err != nil {
						return false
					}
					if has {
						ruled = true
						everyone = everyone && g.shownToEveryone(rule)
					}
					switch {
					case !present:
						// Without a token only an entry that nothing restricts is
						// shown.
						usable = usable && (rule.Public || !has)
					case !rule.Public:
						ok, err := permitted(ctx, decider, p, rule)
						if err == nil && ok && deciders.Answers(decider, "scope") {
							ok, err = scopesAllowed(ctx, decider, p, rule)
						}
						if temporary(err) {
							askErr = err
							return false
						}
						usable = usable && err == nil && ok && !serviceLogin(p, rule) &&
							(!resource || rule.Team.Argument == "")
					}
				}
				if !ruled {
					everyone = g.options.everyone
				}
				return len(metas) > 0 && (everyone || usable)
			}
			switch r := result.(type) {
			case *mcp.ListToolsResult:
				r.Tools = keep(r.Tools, func(t *mcp.Tool) bool { return visible(false, t.Meta) })
				r.CacheScope = "private"
			case *mcp.ListPromptsResult:
				r.Prompts = keep(r.Prompts, func(t *mcp.Prompt) bool { return visible(false, t.Meta) })
				r.CacheScope = "private"
			case *mcp.ListResourcesResult:
				// A resource is also under the rules of the templates that match it.
				var templates []*mcp.ResourceTemplate
				if templates, err = g.templates(ctx, key.Value()); err != nil {
					break
				}
				under := func(t *mcp.Resource) []mcp.Meta {
					metas := []mcp.Meta{t.Meta}
					for _, template := range templates {
						if matches(template.URITemplate, t.URI) {
							metas = append(metas, template.Meta)
						}
					}
					return metas
				}
				r.Resources = keep(r.Resources, func(t *mcp.Resource) bool { return visible(true, under(t)...) })
				r.CacheScope = "private"
			case *mcp.ListResourceTemplatesResult:
				// A template has no address yet, so its rules cannot be checked against one.
				r.ResourceTemplates = keep(r.ResourceTemplates, func(t *mcp.ResourceTemplate) bool { return visible(true, t.Meta) })
				r.CacheScope = "private"
			}
			if askErr != nil {
				return nil, &jsonrpc.Error{Code: -32603, Message: string(failure.CodeOf(askErr))}
			}
			if err != nil {
				bridge.Internals(g.auth).Services.Logger.Error("the resource templates of the server could not be read")
				return nil, &jsonrpc.Error{Code: -32603, Message: string(failure.CodePermissionMissing)}
			}
			return result, err
		}
	})
}

// shownToEveryone reports an entry that every caller who can list sees.
func (g *ZitadelMCPEndpoint) shownToEveryone(rule ZitadelPolicy) bool {
	if rule.VisibleToEveryone != nil {
		return *rule.VisibleToEveryone
	}
	return g.options.everyone
}

// scopesAllowed asks the decider of the application for each scope of a rule. It
// is used only when the decider answers scopes, because the list does not check
// the scopes of the token itself.
func scopesAllowed(ctx context.Context, decider permission.ZitadelDecider, p dialect.ZitadelPrincipal, rule ZitadelPolicy) (bool, error) {
	for _, scope := range rule.Scopes {
		allowed, err := answer(ctx, decider, p, permission.Scope(scope))
		if err != nil || !allowed {
			return false, err
		}
	}
	return true, nil
}

func keep[T any](list []T, visible func(T) bool) []T {
	return slices.DeleteFunc(slices.Clone(list), func(item T) bool { return !visible(item) })
}

// templates are the resource templates of a server.
func (g *ZitadelMCPEndpoint) templates(ctx context.Context, server *mcp.Server) ([]*mcp.ResourceTemplate, error) {
	ctx, cancel := context.WithTimeout(ctx, bridge.Internals(g.auth).Services.Timeout)
	defer cancel()
	var out []*mcp.ResourceTemplate
	err := g.serverLists(server).use(ctx, server, func(e entries) error {
		out = e.templates
		return nil
	})
	return out, err
}

// allPages reads every page of a list and returns it as one. A cursor of the
// server names the last entry of its page, which can be one that the caller
// must not learn of, so no cursor leaves the endpoint.
func allPages(ctx context.Context, next mcp.MethodHandler, method string, req mcp.Request) (mcp.Result, error) {
	var all mcp.Result
	err := pages(func(cursor string) (string, error) {
		result, err := next(ctx, method, at(req, cursor))
		if err != nil {
			return "", err
		}
		following := ""
		switch r := result.(type) {
		case *mcp.ListToolsResult:
			if first, ok := all.(*mcp.ListToolsResult); ok {
				r.Tools = append(first.Tools, r.Tools...)
			}
			following, r.NextCursor = r.NextCursor, ""
		case *mcp.ListPromptsResult:
			if first, ok := all.(*mcp.ListPromptsResult); ok {
				r.Prompts = append(first.Prompts, r.Prompts...)
			}
			following, r.NextCursor = r.NextCursor, ""
		case *mcp.ListResourcesResult:
			if first, ok := all.(*mcp.ListResourcesResult); ok {
				r.Resources = append(first.Resources, r.Resources...)
			}
			following, r.NextCursor = r.NextCursor, ""
		case *mcp.ListResourceTemplatesResult:
			if first, ok := all.(*mcp.ListResourceTemplatesResult); ok {
				r.ResourceTemplates = append(first.ResourceTemplates, r.ResourceTemplates...)
			}
			following, r.NextCursor = r.NextCursor, ""
		}
		all = result
		return following, nil
	})
	if errors.Is(err, errTooManyPages) {
		return nil, &jsonrpc.Error{Code: -32603, Message: errTooManyPages.Error()}
	}
	if err != nil {
		return nil, err
	}
	return all, nil
}

// at is a list request for the page after a cursor.
func at(req mcp.Request, cursor string) mcp.Request {
	switch r := req.(type) {
	case *mcp.ListToolsRequest:
		out, params := *r, mcp.ListToolsParams{}
		if r.Params != nil {
			params = *r.Params
		}
		params.Cursor, out.Params = cursor, &params
		return &out
	case *mcp.ListPromptsRequest:
		out, params := *r, mcp.ListPromptsParams{}
		if r.Params != nil {
			params = *r.Params
		}
		params.Cursor, out.Params = cursor, &params
		return &out
	case *mcp.ListResourcesRequest:
		out, params := *r, mcp.ListResourcesParams{}
		if r.Params != nil {
			params = *r.Params
		}
		params.Cursor, out.Params = cursor, &params
		return &out
	case *mcp.ListResourceTemplatesRequest:
		out, params := *r, mcp.ListResourceTemplatesParams{}
		if r.Params != nil {
			params = *r.Params
		}
		params.Cursor, out.Params = cursor, &params
		return &out
	}
	return req
}
