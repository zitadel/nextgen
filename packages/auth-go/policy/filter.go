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
	"go.zitadel.com/auth/authzen"
	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/internal/bridge"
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
			// An entry is shown when every rule that it is under says so.
			visible := func(resource bool, metas ...mcp.Meta) bool {
				everyone, usable := true, true
				ruled := false
				for _, meta := range metas {
					rule, has, err := parseRule(meta)
					_, mapped := meta[CoazKey]
					if err != nil || mapped && g.options.decider == nil {
						return false
					}
					if has {
						ruled = true
						everyone = everyone && g.shownToEveryone(rule)
					}
					switch {
					case !present:
						// Without a token only an entry that nothing restricts is
						// shown. A mapped entry needs a policy, which cannot be
						// asked about nobody.
						usable = usable && !mapped && (rule.Public || !has)
					case !rule.Public:
						usable = usable && permitted(p, rule) && !serviceLogin(p, rule) &&
							(!resource || rule.Team.Argument == "")
					}
				}
				if !ruled {
					everyone = g.options.everyone
				}
				return len(metas) > 0 && (everyone || usable)
			}
			// The policy decides about a listed entry as it would about its
			// call. It is not asked about a caller without a token.
			var entries []listed
			policy := g.options.decider != nil && present
			// The answer depends on the caller, so no cache can share it.
			switch r := result.(type) {
			case *mcp.ListToolsResult:
				r.Tools = keep(r.Tools, func(t *mcp.Tool) bool { return visible(false, t.Meta) })
				for _, t := range r.Tools {
					entries = append(entries, listed{[]mcp.Meta{t.Meta}, message{method: "tools/call", name: t.Name,
						params: map[string]any{"name": t.Name}}})
				}
				r.CacheScope = "private"
				if policy {
					r.Tools, err = allowedBy(ctx, g, p, r.Tools, entries)
				}
			case *mcp.ListPromptsResult:
				r.Prompts = keep(r.Prompts, func(t *mcp.Prompt) bool { return visible(false, t.Meta) })
				for _, t := range r.Prompts {
					entries = append(entries, listed{[]mcp.Meta{t.Meta}, message{method: "prompts/get", name: t.Name,
						params: map[string]any{"name": t.Name}}})
				}
				r.CacheScope = "private"
				if policy {
					r.Prompts, err = allowedBy(ctx, g, p, r.Prompts, entries)
				}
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
				for _, t := range r.Resources {
					entries = append(entries, listed{under(t), message{method: "resources/read", uri: t.URI,
						params: map[string]any{"uri": t.URI}}})
				}
				r.CacheScope = "private"
				if policy {
					r.Resources, err = allowedBy(ctx, g, p, r.Resources, entries)
				}
			case *mcp.ListResourceTemplatesResult:
				// A template has no address yet, so the policy cannot decide.
				r.ResourceTemplates = keep(r.ResourceTemplates, func(t *mcp.ResourceTemplate) bool { return visible(true, t.Meta) })
				r.CacheScope = "private"
			}
			if err != nil {
				bridge.Internals(g.auth).Services.Logger.Error("the policy decision point gave no answer")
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

// allShown reports rules that all show their entry to every caller.
func (g *ZitadelMCPEndpoint) allShown(metas []mcp.Meta) bool {
	all, ruled := true, false
	for _, meta := range metas {
		rule, has, err := parseRule(meta)
		if err != nil {
			return false
		}
		if has {
			ruled, all = true, all && g.shownToEveryone(rule)
		}
	}
	return ruled && all || !ruled && g.options.everyone
}

func keep[T any](list []T, visible func(T) bool) []T {
	return slices.DeleteFunc(slices.Clone(list), func(item T) bool { return !visible(item) })
}

// listed is one entry of a list, the rules that it is under and the message
// that would use it.
type listed struct {
	metas []mcp.Meta
	use   message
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

// listBatch is the most questions that one request to the policy holds.
const listBatch = 20

// allowedBy keeps the entries that the policy allows. An entry whose mapping
// reads the arguments of a call has no answer before the call, so it stays.
func allowedBy[T any](ctx context.Context, g *ZitadelMCPEndpoint, p dialect.ZitadelPrincipal, items []T, entries []listed) ([]T, error) {
	var questions []authzen.ZitadelEvaluation
	// of is the item that each question is about.
	var of []int
	refused := make([]bool, len(items))
	for i, e := range entries {
		if g.allShown(e.metas) {
			continue
		}
		var mappings []*coazMapping
		var err error
		arguments := false
		for _, meta := range e.metas {
			var mapping *coazMapping
			if mapping, err = g.mapping(meta); err != nil {
				break
			}
			if mapping != nil {
				mappings = append(mappings, mapping)
				arguments = arguments || mapping.readsArguments()
			}
		}
		if err == nil && arguments {
			continue
		}
		var next []authzen.ZitadelEvaluation
		if err == nil {
			next, err = g.questions(p, mappings, e.use)
		}
		if err != nil {
			// A call would be refused too.
			refused[i] = true
			continue
		}
		for _, q := range next {
			questions, of = append(questions, q), append(of, i)
		}
	}
	allowed, err := g.ask(ctx, questions)
	if err != nil {
		return nil, err
	}
	for i, yes := range allowed {
		if !yes {
			refused[of[i]] = true
		}
	}
	var out []T
	for i, item := range items {
		if !refused[i] {
			out = append(out, item)
		}
	}
	if out == nil {
		out = []T{}
	}
	return out, nil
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

// everyAnswer is an engine that can answer all questions of a request, also the
// ones after a no.
type everyAnswer interface {
	EvaluateAll(context.Context, []authzen.ZitadelEvaluation) ([]permission.ZitadelAnswer, error)
}

// ask gets an answer to every question. An engine may stop at its first no, so
// without EvaluateAll the questions after a no are asked again.
func (g *ZitadelMCPEndpoint) ask(ctx context.Context, questions []authzen.ZitadelEvaluation) ([]bool, error) {
	allowed := make([]bool, len(questions))
	evaluate := g.options.decider.Evaluate
	all, complete := g.options.decider.(everyAnswer)
	if complete {
		evaluate = all.EvaluateAll
	}
	for start := 0; start < len(questions); {
		batch := questions[start:min(start+listBatch, len(questions))]
		answers, err := evaluate(ctx, batch)
		if err != nil {
			return nil, err
		}
		if len(answers) != len(batch) {
			return nil, failure.New(failure.CodeServerUnavailable)
		}
		used := len(batch)
		for i, a := range answers {
			allowed[start+i] = a.Allowed
			if !a.Allowed && !complete {
				used = i + 1
				break
			}
		}
		start += used
	}
	return allowed, nil
}
