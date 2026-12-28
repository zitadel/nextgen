package policy

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"math"
	"net/http"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.zitadel.com/auth/authzen"
	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/internal/bridge"
	"go.zitadel.com/auth/internal/fail"
	"go.zitadel.com/auth/permission"
)

// CoazKey is the _meta key of a COAZ mapping.
const CoazKey = "net.openid.authzen/coaz-mcp"

// ZitadelCoazEvaluator answers the questions of the endpoint.
type ZitadelCoazEvaluator interface {
	Evaluate(ctx context.Context, questions []authzen.ZitadelEvaluation) ([]permission.ZitadelAnswer, error)
}

// ZitadelCoazResource is the resource of a question.
type ZitadelCoazResource struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

// ZitadelCoazEvaluation is the question of one entry. A value that starts with
// $ is an expression.
type ZitadelCoazEvaluation struct {
	Action   string
	Resource ZitadelCoazResource
	Context  map[string]any
}

// WithDecider asks a policy decision point about every request with a token.
// It is the decider of the endpoint: give either this or WithAuthZen.
func WithDecider(evaluator ZitadelCoazEvaluator) ZitadelPolicyOption {
	return func(g *endpointOptions) { g.decider = evaluator }
}

// WithAuthZen asks the AuthZEN decision point at this address about every
// request with a token, with the default settings of the decider. An empty
// address is refused. Give either this or WithDecider.
func WithAuthZen(address string) ZitadelPolicyOption {
	return func(g *endpointOptions) { g.authzenURL = &address }
}

// WithExpressionEvaluator fills mapping expressions, for a full CEL library.
func WithExpressionEvaluator(evaluator authzen.ZitadelExpressionEvaluator) ZitadelPolicyOption {
	return func(g *endpointOptions) { g.cel = evaluator }
}

// Coaz returns the _meta of an entry that asks one question: may the caller do
// action on the resource of resourceType with this ID. The ID is an Arg or a
// literal value.
func Coaz(action, resourceType, id string) mcp.Meta {
	return Create(ZitadelPolicy{Coaz: []ZitadelCoazEvaluation{{Action: action, Resource: ZitadelCoazResource{Type: resourceType, ID: id}}}})
}

// coazOf writes the questions of an entry. One question is written as
// "evaluation", several as "evaluations" under one subject, which is the caller
// of all of them. It returns nil without questions.
func coazOf(list []ZitadelCoazEvaluation) any {
	subject := map[string]any{"type": "identity", "id": "$token.sub"}
	evaluations := make([]map[string]any, 0, len(list))
	for _, e := range list {
		evaluation := map[string]any{
			"action":   map[string]any{"name": e.Action},
			"resource": map[string]any{"type": e.Resource.Type, "id": e.Resource.ID},
		}
		if e.Context != nil {
			evaluation["context"] = e.Context
		}
		evaluations = append(evaluations, evaluation)
	}
	switch len(evaluations) {
	case 0:
		return nil
	case 1:
		evaluations[0]["subject"] = subject
		return map[string]any{"evaluation": evaluations[0]}
	default:
		return map[string]any{"subject": subject, "evaluations": evaluations}
	}
}

// coazMapping is a declared mapping: one template for each question.
type coazMapping struct{ questions []map[string]any }

var members = []string{"subject", "action", "resource", "context"}

// mapping reads a declared mapping and refuses what it cannot fill later.
func (g *ZitadelMCPEndpoint) mapping(meta map[string]any) (*coazMapping, error) {
	value, ok := meta[CoazKey]
	if !ok {
		return nil, nil
	}
	malformed := fail.ConfigInvalid(CoazKey)
	raw, err := json.Marshal(value)
	var top map[string]any
	if err != nil || json.Unmarshal(raw, &top) != nil {
		return nil, malformed
	}
	var list []map[string]any
	one, single := top["evaluation"].(map[string]any)
	many, several := top["evaluations"].([]any)
	switch {
	case single && len(top) == 1:
		list = []map[string]any{one}
	case top["evaluation"] == nil && several && len(many) > 0:
		for _, item := range many {
			object, ok := item.(map[string]any)
			// The subject is the caller of all questions, never of one.
			if !ok || object["subject"] != nil {
				return nil, malformed
			}
			merged := map[string]any{}
			for key, v := range top {
				if key != "evaluations" {
					merged[key] = v
				}
			}
			maps.Copy(merged, object)
			list = append(list, merged)
		}
	default:
		return nil, malformed
	}
	for _, q := range list {
		for key := range q {
			if !slices.Contains(members, key) {
				return nil, malformed
			}
		}
		action, _ := q["action"].(map[string]any)
		resource, _ := q["resource"].(map[string]any)
		for _, value := range []any{action["name"], resource["type"], resource["id"]} {
			if _, ok := value.(string); !ok {
				return nil, malformed
			}
		}
		if declared, set := q["subject"]; set {
			if subject, _ := declared.(map[string]any); subject["id"] != "$token.sub" {
				return nil, malformed
			}
		}
		if err := g.checkExpressions(q); err != nil {
			return nil, err
		}
	}
	return &coazMapping{questions: list}, nil
}

func (g *ZitadelMCPEndpoint) checkExpressions(value any) error {
	checker, ok := g.options.cel.(interface{ Check(string) error })
	switch v := value.(type) {
	case string:
		if ok && strings.HasPrefix(v, "$") && !strings.HasPrefix(v, "$$") {
			return checker.Check(v[1:])
		}
	case map[string]any:
		for _, item := range v {
			if err := g.checkExpressions(item); err != nil {
				return err
			}
		}
	case []any:
		for _, item := range v {
			if err := g.checkExpressions(item); err != nil {
				return err
			}
		}
	}
	return nil
}

// fill replaces the expressions of a template. A missing optional value leaves
// its member out.
func (g *ZitadelMCPEndpoint) fill(value any, token, params map[string]any) (any, bool, error) {
	switch v := value.(type) {
	case string:
		if rest, ok := strings.CutPrefix(v, "$$"); ok {
			return "$" + rest, true, nil
		}
		if rest, ok := strings.CutPrefix(v, "$"); ok {
			return g.options.cel.Evaluate(rest, token, params)
		}
	case map[string]any:
		out := map[string]any{}
		for key, item := range v {
			filled, present, err := g.fill(item, token, params)
			if err != nil {
				return nil, false, err
			}
			if present {
				out[key] = filled
			}
		}
		return out, true, nil
	case []any:
		out := []any{}
		for _, item := range v {
			filled, present, err := g.fill(item, token, params)
			if err != nil {
				return nil, false, err
			}
			if present {
				out = append(out, filled)
			}
		}
		return out, true, nil
	}
	return value, true, nil
}

var argumentPath = regexp.MustCompile(`arguments((?:\??\.\??[A-Za-z_]\w*|\[\s*["'][^"']*["']\s*\])+)`)

var word = regexp.MustCompile(`[A-Za-z_]\w*`)

// arguments are the names of the tool arguments that the expressions read.
func (m *coazMapping) arguments() []string {
	raw, err := json.Marshal(m.questions)
	if err != nil {
		return nil
	}
	var out []string
	for _, path := range argumentPath.FindAllStringSubmatch(string(raw), -1) {
		out = append(out, word.FindAllString(path[1], -1)...)
	}
	return out
}

// readsArguments reports a mapping that needs the arguments of a call.
func (m *coazMapping) readsArguments() bool {
	raw, err := json.Marshal(m.questions)
	return err != nil || strings.Contains(string(raw), "params.arguments") || len(m.arguments()) > 0
}

var errNoMapping = errors.New("the method has no mapping")

// audience is the value of aud that names this server.
func (g *ZitadelMCPEndpoint) audience(claims map[string]any) string {
	if one, ok := claims["aud"].(string); ok {
		return one
	}
	list, _ := claims["aud"].([]any)
	for _, item := range list {
		if s, ok := item.(string); ok && (s == string(g.options.url) || slices.Contains(g.options.audiences, identifier.ZitadelAudience(s))) {
			return s
		}
	}
	return string(g.options.url)
}

// defaults are the mappings of the binding for methods without a declared one.
func (g *ZitadelMCPEndpoint) defaults(claims map[string]any, m message) ([]map[string]any, error) {
	question := func(action, kind string, id any) map[string]any {
		return map[string]any{
			"action":   map[string]any{"name": action},
			"resource": map[string]any{"type": kind, "id": id},
			"context":  map[string]any{"agent": "$token.?client_id"},
		}
	}
	server := g.audience(claims)
	// Values that come from the request are data and never expressions.
	data := func(s string) string {
		if strings.HasPrefix(s, "$") {
			return "$" + s
		}
		return s
	}
	var escaped func(any) any
	escaped = func(value any) any {
		switch v := value.(type) {
		case string:
			return data(v)
		case map[string]any:
			out := make(map[string]any, len(v))
			for key, item := range v {
				out[key] = escaped(item)
			}
			return out
		case []any:
			out := make([]any, len(v))
			for i, item := range v {
				out[i] = escaped(item)
			}
			return out
		}
		return value
	}
	text := func(key string) string {
		s, _ := m.params[key].(string)
		return data(s)
	}
	one := func(q map[string]any) []map[string]any { return []map[string]any{q} }
	switch m.method {
	case "tools/list", "resources/list", "resources/templates/list", "prompts/list", "tasks/list":
		return one(question(m.method, "mcp_server", data(server))), nil
	case "logging/setLevel":
		q := question(m.method, "mcp_server", data(server))
		q["context"].(map[string]any)["level"] = text("level")
		return one(q), nil
	case "tools/call", "prompts/get":
		kind := "tool"
		if m.method == "prompts/get" {
			kind = "prompt"
		}
		return one(question(m.method, kind, data(m.name))), nil
	case "resources/read", "resources/subscribe", "resources/unsubscribe":
		return one(question(m.method, "resource", data(m.uri))), nil
	case "completion/complete":
		if m.refType == "ref/prompt" {
			return one(question(m.method, "prompt", data(m.name))), nil
		}
		return one(question(m.method, "resource", data(m.uri))), nil
	case "tasks/get", "tasks/result", "tasks/cancel":
		return one(question(m.method, "task", text("taskId"))), nil
	case "subscriptions/listen":
		// Each resource is a question of its own, with its own mapping.
		q := question(m.method, "mcp_server", data(server))
		if notifications, set := m.params["notifications"]; set {
			q["context"].(map[string]any)["notifications"] = escaped(notifications)
		}
		return one(q), nil
	}
	return nil, errNoMapping
}

// identifierText is a text or a number as the text of an ID. A number must be a
// whole number up to 2^53-1, which every reader of the message takes for the
// same one, so that 1.0 is "1" in every library.
func identifierText(value any) (string, bool) {
	switch v := value.(type) {
	case string:
		return v, true
	case json.Number:
		f, err := v.Float64()
		if err != nil || !exact(v) {
			return "", false
		}
		value = f
	}
	if f, ok := value.(float64); ok && (f != math.Trunc(f) || math.Abs(f) > 1<<53-1) {
		return "", false
	}
	switch reflect.ValueOf(value).Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64:
	default:
		return "", false
	}
	raw, err := json.Marshal(value)
	if string(raw) == "-0" {
		return "0", err == nil
	}
	return string(raw), err == nil
}

func (g *ZitadelMCPEndpoint) questions(p dialect.ZitadelPrincipal, mappings []*coazMapping, m message) ([]authzen.ZitadelEvaluation, error) {
	claims := map[string]any(p.Claims())
	var templates []map[string]any
	for _, mapping := range mappings {
		templates = append(templates, mapping.questions...)
	}
	if len(mappings) == 0 {
		var err error
		if templates, err = g.defaults(claims, m); err != nil {
			return nil, err
		}
	}
	out := make([]authzen.ZitadelEvaluation, 0, len(templates))
	for _, template := range templates {
		filled, _, err := g.fill(template, claims, m.params)
		if err != nil {
			return nil, err
		}
		q := filled.(map[string]any)
		entity := func(key string) (authzen.ZitadelEntity, bool) {
			object, _ := q[key].(map[string]any)
			kind, ok1 := identifierText(object["type"])
			id, ok2 := identifierText(object["id"])
			return authzen.ZitadelEntity{Type: kind, ID: id}, ok1 && ok2 && kind != "" && id != ""
		}
		subject := authzen.ZitadelEntity{Type: "identity", ID: string(p.ID())}
		if q["subject"] != nil {
			declared, ok := entity("subject")
			if !ok || declared.ID != subject.ID {
				return nil, fail.ConfigInvalid("subject")
			}
			subject = declared
		}
		resource, ok := entity("resource")
		action, _ := q["action"].(map[string]any)
		name, _ := identifierText(action["name"])
		if !ok || name == "" || subject.ID == "" {
			return nil, fail.ConfigInvalid(CoazKey)
		}
		context, _ := q["context"].(map[string]any)
		out = append(out, authzen.ZitadelEvaluation{Subject: subject, Action: name, Resource: resource, Context: context})
	}
	return out, nil
}

// asked is one message that the policy decides about.
type asked struct {
	message  message
	mappings []*coazMapping
}

// decide is the policy enforcement point. Every doubt refuses the request.
func (g *ZitadelMCPEndpoint) decide(w http.ResponseWriter, r *http.Request, p dialect.ZitadelPrincipal, all []asked) bool {
	m := all[0].message
	switch {
	case m.method == "", m.method == "initialize", m.method == "ping", m.method == "server/discover",
		strings.HasPrefix(m.method, "notifications/"):
		return true
	}
	deny := func(code int, reason failure.ZitadelErrorCode) bool {
		refused(w, reason)
		w.Header().Set("Content-Type", "application/json")
		id := m.id
		if id == nil {
			id = json.RawMessage("null")
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"jsonrpc": "2.0", "id": id,
			"error": map[string]any{"code": code, "message": string(reason)},
		})
		return false
	}
	// Each message is asked on its own, so that one request stays in a batch.
	for _, a := range all {
		if code, reason, ok := g.decided(r.Context(), p, a); !ok {
			return deny(code, reason)
		}
	}
	return true
}

// decided asks about one message, and gives the refusal of a no.
func (g *ZitadelMCPEndpoint) decided(ctx context.Context, p dialect.ZitadelPrincipal, a asked) (int, failure.ZitadelErrorCode, bool) {
	questions, err := g.questions(p, a.mappings, a.message)
	switch {
	case errors.Is(err, errNoMapping):
		return -32001, failure.CodePermissionMissing, false
	case err != nil:
		return -32602, failure.CodeConfigInvalid, false
	}
	answers, err := g.options.decider.Evaluate(ctx, questions)
	if errors.Is(err, failure.CodeConfigInvalid) {
		return -32602, failure.CodeConfigInvalid, false
	}
	if err != nil || len(answers) != len(questions) {
		bridge.Internals(g.auth).Services.Logger.Error("the policy decision point gave no answer")
		return -32603, failure.CodePermissionMissing, false
	}
	for _, answer := range answers {
		if !answer.Allowed {
			return -32001, failure.CodePermissionMissing, false
		}
	}
	return 0, "", true
}
