package mcp

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"
)

// operation is one operation of the API as the OpenAPI document declares it,
// with what decides whether it is a tool and how a call becomes a request.
type operation struct {
	id      string
	method  string
	path    string
	summary string
	// description is the first sentence of the operation's description, which
	// the spec writes to stand alone (api/openapi/AGENTS.md): what the
	// operation does and to what, where the summary only names it.
	description string
	// agentNote is what an agent needs beyond that sentence and would get
	// wrong without, as the spec says it in x-zitadel-agent-note: the rest of
	// the description stays on the operation's page, out of the list's
	// budget (ADR 092 §3).
	agentNote string
	// path and query are the parameters a call names; header and cookie
	// parameters are not arguments.
	pathParams  []parameter
	queryParams []parameter
	// body is the JSON request body, nil when the operation takes none.
	body *requestBody
	// bearer says a bearer authenticates it: its security names the oauth2
	// scheme, which a project secret and a token issued for a person are
	// sent under. Which of them the API takes on it is the API's to say
	// (Credential.Covers). An operation only a session cookie authenticates,
	// and one that needs no credential, is no tool.
	bearer bool
	// scopes are the scopes that requirement names: what a bearer must carry
	// for the API to answer the operation.
	scopes []string
	// cookie says it reads a cookie parameter, state only a browser carries.
	cookie bool
	// bodyPages says the body takes the page token, as a query operation's
	// does, where a list operation takes it in the query string.
	bodyPages bool
	// answers is what its success response is, which decides whether a call
	// can cut it to the fields it names.
	answers     answer
	readOnly    bool
	destructive bool
	// unasked says the endpoint sends this destructive call without asking
	// the person first (x-zitadel-unasked): it ends something that gives
	// access, and a client that cannot ask its user must still be able to
	// end it.
	unasked bool
	// asksWhereItCan says the endpoint asks the person before this call
	// where the client can answer, and sends it unasked where it cannot
	// (x-zitadel-asks): a call that is not destructive but hands out a
	// credential under a scope of its own, which the person ticked on
	// purpose (ADR 094 §5, ADR 095 §5).
	asksWhereItCan bool
	returnsSecret  bool
	takesSecret    bool
	appPlane       bool
	// self says the operation is a person's own (x-zitadel-self): only the
	// person, with their session or a token issued for them, calls it, and
	// no project secret can.
	self bool
	// tags are the spec's tags of the operation, which name the tool set it
	// is in.
	tags []string
	// shallow says the tool lists its body's resources by name only
	// (x-zitadel-agent-schema: shallow): each resource's fields are in the
	// skill the operation's agent note names, and the API checks them on
	// the call. It keeps a tool whose body holds every kind of config in the
	// list every session carries.
	shallow bool
	// coveredAs is the operation a credential must cover for the tool to be
	// offered, when the tool is written in code over another operation;
	// empty, it is the tool's own.
	coveredAs string
	// engine says the operation is the machinery behind the login config
	// (x-zitadel-surface: engine): releases, deployments and the per-kind
	// publishes. An agent changes sign-in through the login config, so no
	// such operation is a tool.
	engine bool
	// runtime says the operation is part of the HTTP API an app or a backend
	// calls with the project's secret (x-zitadel-surface: runtime), the one
	// promised outside the agent.
	runtime bool
}

// asks reports whether the endpoint asks the person at the client before it
// sends the operation's call (ADR 092 §6).
func (op operation) asks() bool {
	return (op.destructive && !op.unasked) || op.asksWhereItCan
}

type parameter struct {
	name        string
	required    bool
	description string
	schema      any
	// own says the operation declares the parameter itself, where most take
	// one the document shares: its description is then the operation's own
	// word on what the parameter means.
	own bool
}

type requestBody struct {
	required bool
	schema   any
}

// answer is the shape of an operation's success response, as far as the
// fields argument reads it.
type answer struct {
	// kind is whether the response is a resource, a page of them, or neither.
	kind answerKind
	// items is the property a page lists its resources under.
	items string
}

type answerKind uint8

const (
	// answersOther is a response with no JSON object to cut: none, or not an
	// object.
	answersOther answerKind = iota
	// answersResource is one resource as a JSON object.
	answersResource
	// answersPage is a page of resources: one list, and what the page says
	// beside it, such as next_page_token.
	answersPage
)

// document is the slice of a dereferenceable OpenAPI document the catalog
// reads. Schemas stay generic JSON: they are copied into tool input schemas,
// never interpreted here.
type document struct {
	Paths      map[string]map[string]json.RawMessage `json:"paths"`
	Components struct {
		Schemas    map[string]any              `json:"schemas"`
		Parameters map[string]documentParam    `json:"parameters"`
		Responses  map[string]documentResponse `json:"responses"`
	} `json:"components"`
}

type documentResponse struct {
	Ref     string `json:"$ref"`
	Content map[string]struct {
		Schema any `json:"schema"`
	} `json:"content"`
}

type documentParam struct {
	Ref         string `json:"$ref"`
	Name        string `json:"name"`
	In          string `json:"in"`
	Required    bool   `json:"required"`
	Description string `json:"description"`
	Schema      any    `json:"schema"`
}

type documentOperation struct {
	OperationID string                `json:"operationId"`
	Summary     string                `json:"summary"`
	Description string                `json:"description"`
	Security    []map[string][]string `json:"security"`
	Parameters  []documentParam       `json:"parameters"`
	RequestBody *struct {
		Required bool `json:"required"`
		Content  map[string]struct {
			Schema any `json:"schema"`
		} `json:"content"`
	} `json:"requestBody"`
	Responses     map[string]documentResponse `json:"responses"`
	ReadOnly      bool                        `json:"x-zitadel-read-only"`
	Destructive   bool                        `json:"x-zitadel-destructive"`
	Unasked       bool                        `json:"x-zitadel-unasked"`
	Asks          bool                        `json:"x-zitadel-asks"`
	ReturnsSecret bool                        `json:"x-zitadel-returns-secret"`
	TakesSecret   bool                        `json:"x-zitadel-takes-secret"`
	Self          bool                        `json:"x-zitadel-self"`
	Plane         string                      `json:"x-zitadel-plane"`
	AgentNote     string                      `json:"x-zitadel-agent-note"`
	Lists         string                      `json:"x-zitadel-lists"`
	Surface       string                      `json:"x-zitadel-surface"`
	AgentSchema   string                      `json:"x-zitadel-agent-schema"`
	Tags          []string                    `json:"tags"`
}

// methods are the HTTP methods an operation is declared under, in the order
// the tools of one path are listed.
var methods = []string{http.MethodGet, http.MethodPut, http.MethodPost, http.MethodDelete, http.MethodPatch}

const (
	schemaRefPrefix    = "#/components/schemas/"
	parameterRefPrefix = "#/components/parameters/"
	responseRefPrefix  = "#/components/responses/"
	defsRefPrefix      = "#/$defs/"
)

// catalog is every operation of an OpenAPI document, and the component
// schemas their input schemas refer to.
type catalog struct {
	operations []operation
	schemas    map[string]any
}

// readCatalog reads the operations of an OpenAPI document. The order is the
// document's: by path as the bundle sorts them, then by method.
func readCatalog(r io.Reader) (*catalog, error) {
	var doc document
	if err := json.NewDecoder(r).Decode(&doc); err != nil {
		return nil, fmt.Errorf("decode the OpenAPI document: %w", err)
	}
	paths := make([]string, 0, len(doc.Paths))
	for path := range doc.Paths {
		paths = append(paths, path)
	}
	slices.Sort(paths)

	c := &catalog{schemas: doc.Components.Schemas}
	for _, path := range paths {
		item := doc.Paths[path]
		var shared []documentParam
		if raw, ok := item["parameters"]; ok {
			if err := json.Unmarshal(raw, &shared); err != nil {
				return nil, fmt.Errorf("decode the parameters of %s: %w", path, err)
			}
		}
		for _, method := range methods {
			raw, ok := item[strings.ToLower(method)]
			if !ok {
				continue
			}
			var declared documentOperation
			if err := json.Unmarshal(raw, &declared); err != nil {
				return nil, fmt.Errorf("decode %s %s: %w", method, path, err)
			}
			op, err := newOperation(method, path, declared, shared, doc.Components.Parameters)
			if err != nil {
				return nil, err
			}
			op.bodyPages = c.bodyHas(op, pageToken)
			op.answers = c.answerOf(declared.Responses, doc.Components.Responses)
			if declared.Lists != "" {
				listed, err := c.listedBy(op, declared.Lists, declared.Responses, doc.Components.Responses)
				if err != nil {
					return nil, err
				}
				op.answers = listed
			}
			c.operations = append(c.operations, op)
		}
	}
	return c, nil
}

func newOperation(method, path string, declared documentOperation, shared []documentParam, components map[string]documentParam) (operation, error) {
	op := operation{
		id:             declared.OperationID,
		method:         method,
		path:           path,
		summary:        declared.Summary,
		description:    firstSentence(declared.Description),
		agentNote:      strings.Join(strings.Fields(declared.AgentNote), " "),
		readOnly:       method == http.MethodGet || declared.ReadOnly,
		destructive:    method == http.MethodDelete || declared.Destructive,
		unasked:        declared.Unasked,
		asksWhereItCan: declared.Asks,
		returnsSecret:  declared.ReturnsSecret,
		takesSecret:    declared.TakesSecret,
		appPlane:       declared.Plane == "app",
		self:           declared.Self,
		tags:           declared.Tags,
		engine:         declared.Surface == surfaceEngine,
		runtime:        declared.Surface == surfaceRuntime,
		shallow:        declared.AgentSchema == "shallow",
	}
	if op.id == "" {
		return operation{}, fmt.Errorf("%s %s has no operationId", method, path)
	}
	for _, requirement := range declared.Security {
		if scopes, ok := requirement["oauth2"]; ok {
			op.bearer = true
			op.scopes = scopes
		}
	}
	for _, param := range append(slices.Clone(shared), declared.Parameters...) {
		own := true
		if name, ok := strings.CutPrefix(param.Ref, parameterRefPrefix); ok {
			if name == sessionProjectParameter {
				continue
			}
			resolved, found := components[name]
			if !found {
				return operation{}, fmt.Errorf("%s refers to the parameter %s, which the document lacks", op.id, name)
			}
			param, own = resolved, false
		}
		p := parameter{name: param.Name, required: param.Required, description: param.Description, schema: param.Schema, own: own}
		switch param.In {
		case "path":
			op.pathParams = append(op.pathParams, p)
		case "query":
			op.queryParams = append(op.queryParams, p)
		case "cookie":
			op.cookie = true
		}
	}
	if declared.RequestBody != nil {
		if media, ok := declared.RequestBody.Content["application/json"]; ok {
			op.body = &requestBody{required: declared.RequestBody.Required, schema: media.Schema}
		}
	}
	return op, nil
}

// sessionProjectParameter is the document's parameter that holds a browser's
// session cookie to the project of the app that sends it, since a browser
// sends one cookie to every app on its host. A bearer belongs to one project
// and is sent by the client that holds it, so the parameter could only refuse
// a tool's call, and its project_id would read as the project to act on.
// No tool takes it.
const sessionProjectParameter = "session-project-id"

// pageToken is the field a call sends to ask for the next page, and
// nextPageToken the one a page answers it with.
const (
	pageToken     = "page_token"
	nextPageToken = "next_page_token"
)

// bodyHas reports whether an operation's JSON body declares a property, on
// the body's own schema or the component schema it refers to.
func (c *catalog) bodyHas(op operation, property string) bool {
	if op.body == nil {
		return false
	}
	schema, _ := op.body.schema.(map[string]any)
	if ref, ok := schema["$ref"].(string); ok {
		schema, _ = c.schemas[strings.TrimPrefix(ref, schemaRefPrefix)].(map[string]any)
	}
	properties, _ := schema["properties"].(map[string]any)
	_, found := properties[property]
	return found
}

// listedBy is the answer of an operation that marks, in x-zitadel-lists, the
// list its resources come in, where the answer is no page by answerOf's rule
// (search: results beside its scope, and no next_page_token). fields then cuts
// each listed resource and keeps what the answer says beside them, as a page
// keeps next_page_token. A mark that names no list of the answer is a fault
// of the document.
func (c *catalog) listedBy(op operation, list string, responses map[string]documentResponse, components map[string]documentResponse) (answer, error) {
	if op.answers.kind != answersResource {
		return answer{}, fmt.Errorf("%s marks x-zitadel-lists %q, and does not answer a JSON object", op.id, list)
	}
	for status, response := range responses {
		if !strings.HasPrefix(status, "2") {
			continue
		}
		if name, ok := strings.CutPrefix(response.Ref, responseRefPrefix); ok {
			response = components[name]
		}
		media, ok := response.Content["application/json"]
		if !ok {
			continue
		}
		properties, _ := c.resolve(media.Schema)["properties"].(map[string]any)
		if property, ok := properties[list]; ok && c.resolve(property)["type"] == "array" {
			return answer{kind: answersPage, items: list}, nil
		}
	}
	return answer{}, fmt.Errorf("%s marks x-zitadel-lists %q, which its answer does not hold as a list", op.id, list)
}

// answerOf reads what an operation's success response is: the first 2xx
// response, by status, that holds JSON. A page is an object that declares
// next_page_token and one list beside it; any other object is a resource.
func (c *catalog) answerOf(responses map[string]documentResponse, components map[string]documentResponse) answer {
	statuses := make([]string, 0, len(responses))
	for status := range responses {
		if strings.HasPrefix(status, "2") {
			statuses = append(statuses, status)
		}
	}
	slices.Sort(statuses)
	for _, status := range statuses {
		response := responses[status]
		if name, ok := strings.CutPrefix(response.Ref, responseRefPrefix); ok {
			response = components[name]
		}
		media, ok := response.Content["application/json"]
		if !ok {
			continue
		}
		schema := c.resolve(media.Schema)
		properties, _ := schema["properties"].(map[string]any)
		if _, ok := properties[nextPageToken]; ok {
			var lists []string
			for name, property := range properties {
				if c.resolve(property)["type"] == "array" {
					lists = append(lists, name)
				}
			}
			if len(lists) == 1 && len(properties) == 2 {
				return answer{kind: answersPage, items: lists[0]}
			}
		}
		if objectSchema(schema) {
			return answer{kind: answersResource}
		}
		return answer{}
	}
	return answer{}
}

// resolve follows a schema's reference to the component schema it names.
func (c *catalog) resolve(schema any) map[string]any {
	object, _ := schema.(map[string]any)
	for range 8 {
		ref, ok := object["$ref"].(string)
		if !ok {
			break
		}
		object, _ = c.schemas[strings.TrimPrefix(ref, schemaRefPrefix)].(map[string]any)
	}
	return object
}

// objectSchema reports a schema whose instances are JSON objects: it says
// so, declares properties, or combines schemas that do.
func objectSchema(schema map[string]any) bool {
	if schema == nil {
		return false
	}
	if kind, ok := schema["type"]; ok {
		return kind == "object"
	}
	if _, ok := schema["properties"]; ok {
		return true
	}
	for _, keyword := range []string{"allOf", "oneOf", "anyOf"} {
		if _, ok := schema[keyword]; ok {
			return true
		}
	}
	return false
}

// offered reports whether an operation can be a tool at all: a bearer
// authenticates it, it needs nothing only a browser carries, and an
// application does not call it while one of its users signs in (ADR 092 §4).
// What its answer holds does not decide: an operation that answers with a
// credential is a tool whose description says so. The caller's credential
// decides who is shown it: a person's own reads are a person's token's, never
// a project secret's (ADR 094 §6).
func (op operation) offered() bool {
	return op.bearer && !op.cookie && !op.appPlane && !op.engine
}

// surfaceEngine is the x-zitadel-surface of an operation that only the login
// config calls. runtime marks what an app or a backend calls over HTTP, and
// an operation with no surface is an agent's, offered here and nowhere else.
const surfaceEngine = "engine"

// surfaceRuntime is the x-zitadel-surface of an operation of the promised
// HTTP API: what an app, a backend or CI calls, with or without an agent.
const surfaceRuntime = "runtime"

// bodyArgument is the argument a tool takes its JSON body under.
const bodyArgument = "body"

// fieldsArgument is the argument a tool whose operation answers a resource,
// or a page of them, takes the dot-paths to keep under.
const fieldsArgument = "fields"

// projectArgument is the parameter a call may leave out: the credential's
// project stands in for it.
const projectArgument = "project_id"

const projectDefault = "Defaults to the project the credential belongs to."

// inputSchema is the JSON Schema of a tool's arguments: the path and query
// parameters by name and the JSON body as "body". The component schemas it
// refers to travel in its $defs, so the schema stands alone. Every description
// is cut to its first sentence and every example is dropped: a client holds
// the whole list in an agent's context, and the API validates the call anyway.
func (c *catalog) inputSchema(op operation) (map[string]any, error) {
	defs := map[string]any{}
	properties := map[string]any{}
	var required []string
	for _, param := range append(slices.Clone(op.pathParams), op.queryParams...) {
		if param.name == bodyArgument || param.name == fieldsArgument {
			return nil, fmt.Errorf("%s has a parameter called %s, which its tool keeps for itself", op.id, param.name)
		}
		property, err := c.property(param.schema, defs)
		if err != nil {
			return nil, fmt.Errorf("%s, parameter %s: %w", op.id, param.name, err)
		}
		description := firstSentence(param.description)
		switch {
		case param.name != projectArgument:
			if param.required {
				required = append(required, param.name)
			}
		case param.required || !param.own:
			// The endpoint fills in a required one, and the document's
			// shared optional one says the API does the same.
			description = projectDefault
		}
		// An optional project_id an operation declares itself, as search
		// does, means what that operation says: its own first sentence, and
		// the tool's note on what leaving it out does.
		if description != "" {
			property["description"] = description
		}
		properties[param.name] = property
	}
	if op.body != nil {
		property, err := c.property(op.body.schema, defs)
		if err != nil {
			return nil, fmt.Errorf("%s, body: %w", op.id, err)
		}
		properties[bodyArgument] = property
		// A client that checks a call against the schema asks for the body
		// the API cannot answer without, rather than sending none.
		if op.body.required {
			required = append(required, bodyArgument)
		}
	}
	if op.takesFields() {
		// Bare, without a description: the server's instructions say what
		// it does once, where every tool repeating it would weigh on every
		// session (toolBudget).
		properties[fieldsArgument] = map[string]any{"type": "array", "items": map[string]any{"type": "string"}}
	}
	schema := map[string]any{
		"type":                 "object",
		"properties":           properties,
		"additionalProperties": false,
	}
	if len(required) > 0 {
		schema["required"] = required
	}
	if op.shallow {
		defs = shallowDefs(properties, defs)
	}
	if len(defs) > 0 {
		schema["$defs"] = defs
	}
	return schema, nil
}

// shallowDepth is how many references deep a shallow tool's schema keeps
// whole: the body, and what it holds. A deeper object is a stub that says
// what it is.
const shallowDepth = 2

// shallowDefs cuts the component schemas a shallow tool's arguments reach
// past shallowDepth to their first sentence, and drops what then goes
// unreached. A scalar component, such as an enum, stays whole: it weighs
// little, and a client checks a call against it.
func shallowDefs(properties map[string]any, defs map[string]any) map[string]any {
	depth := map[string]int{}
	frontier := refsIn(properties)
	for level := 0; len(frontier) > 0; level++ {
		var next []string
		for _, name := range frontier {
			if _, seen := depth[name]; seen {
				continue
			}
			depth[name] = level
			if level < shallowDepth || !holdsSchemas(defs[name]) {
				next = append(next, refsIn(defs[name])...)
			}
		}
		frontier = next
	}
	cut := make(map[string]any, len(depth))
	for name, level := range depth {
		def := defs[name]
		if level >= shallowDepth && holdsSchemas(def) {
			def = stub(def)
		}
		cut[name] = def
	}
	return cut
}

// holdsSchemas reports a schema that holds other schemas: an object's
// properties, an array's items, or a choice of schemas.
func holdsSchemas(schema any) bool {
	object, _ := schema.(map[string]any)
	for _, keyword := range []string{"properties", "items", "allOf", "oneOf", "anyOf", "additionalProperties", "patternProperties"} {
		if _, ok := object[keyword]; ok {
			return true
		}
	}
	return false
}

// stub is a schema cut to what it is: its type and its first sentence.
func stub(schema any) map[string]any {
	object, _ := schema.(map[string]any)
	cut := map[string]any{}
	if kind, ok := object["type"]; ok {
		cut["type"] = kind
	}
	if description, ok := object["description"]; ok {
		cut["description"] = description
	}
	return cut
}

// refsIn are the names of the $defs a schema refers to, in the order met.
func refsIn(node any) []string {
	var names []string
	switch value := node.(type) {
	case []any:
		for _, item := range value {
			names = append(names, refsIn(item)...)
		}
	case map[string]any:
		for keyword, item := range value {
			if keyword == "$ref" {
				if ref, ok := item.(string); ok {
					if name, ok := strings.CutPrefix(ref, defsRefPrefix); ok {
						names = append(names, name)
					}
				}
				continue
			}
			names = append(names, refsIn(item)...)
		}
	}
	return names
}

// property copies a schema for a tool's input schema, with the component
// schemas it reaches collected into defs. A parameter's schema is an object or
// absent; anything else is a document this cannot read.
func (c *catalog) property(schema any, defs map[string]any) (map[string]any, error) {
	if schema == nil {
		return map[string]any{}, nil
	}
	copied, err := c.rewrite(schema, defs)
	if err != nil {
		return nil, err
	}
	object, ok := copied.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("its schema is %T, not an object", copied)
	}
	return object, nil
}

// droppedKeyword reports a keyword left out of a tool's input schema: examples weigh much
// and constrain nothing, and vendor extensions mean nothing to a client. Nor
// does OpenAPI's discriminator, which is no JSON Schema keyword, and whose
// mapping names the document's components, where a tool's schema has none.
func droppedKeyword(keyword string) bool {
	return keyword == "example" || keyword == "examples" || keyword == "discriminator" || strings.HasPrefix(keyword, "x-")
}

// namesSchemas reports a keyword whose value maps names to schemas. Its keys
// are the document's own names (a property called `x-auth-methods`, or
// `example`), not keywords, so none of them is dropped or read as one.
func namesSchemas(keyword string) bool {
	switch keyword {
	case "properties", "patternProperties", "dependentSchemas", "$defs", "definitions":
		return true
	}
	return false
}

// holdsData reports a keyword whose value is data and no schema: it is
// copied as it stands, whatever its keys are called.
func holdsData(keyword string) bool {
	return keyword == "enum" || keyword == "const" || keyword == "default"
}

// rewrite copies a schema node: a reference to a component schema becomes a
// reference into $defs, and the component is copied there the first time it is
// met, which is what ends a schema that refers to itself.
func (c *catalog) rewrite(node any, defs map[string]any) (any, error) {
	switch value := node.(type) {
	case []any:
		copied := make([]any, len(value))
		for i, item := range value {
			rewritten, err := c.rewrite(item, defs)
			if err != nil {
				return nil, err
			}
			copied[i] = rewritten
		}
		return copied, nil
	case map[string]any:
		copied := make(map[string]any, len(value))
		for keyword, item := range value {
			if droppedKeyword(keyword) {
				continue
			}
			if holdsData(keyword) {
				copied[keyword] = item
				continue
			}
			if named, ok := item.(map[string]any); ok && namesSchemas(keyword) {
				schemas := make(map[string]any, len(named))
				for name, schema := range named {
					rewritten, err := c.rewrite(schema, defs)
					if err != nil {
						return nil, err
					}
					schemas[name] = rewritten
				}
				copied[keyword] = schemas
				continue
			}
			if keyword == "description" {
				if text, ok := item.(string); ok {
					copied[keyword] = firstSentence(text)
					continue
				}
			}
			if keyword == "$ref" {
				ref, _ := item.(string)
				name, ok := strings.CutPrefix(ref, schemaRefPrefix)
				if !ok {
					return nil, fmt.Errorf("the reference %q is not to a component schema", ref)
				}
				if err := c.define(name, defs); err != nil {
					return nil, err
				}
				copied[keyword] = defsRefPrefix + name
				continue
			}
			rewritten, err := c.rewrite(item, defs)
			if err != nil {
				return nil, err
			}
			copied[keyword] = rewritten
		}
		return copied, nil
	default:
		return node, nil
	}
}

// define copies a component schema into defs, once.
func (c *catalog) define(name string, defs map[string]any) error {
	if _, ok := defs[name]; ok {
		return nil
	}
	component, ok := c.schemas[name]
	if !ok {
		return fmt.Errorf("the document lacks the schema %s", name)
	}
	// Held before the copy, so a schema that reaches itself finds its name
	// taken and stops.
	defs[name] = nil
	rewritten, err := c.rewrite(component, defs)
	if err != nil {
		return err
	}
	defs[name] = rewritten
	return nil
}

var (
	paragraphBreak = regexp.MustCompile(`\n\s*\n`)
	whitespace     = regexp.MustCompile(`\s+`)
	// A code span's or a link's full stops end no sentence.
	maskedSpan = regexp.MustCompile("`[^`]*`|\\[[^\\]]*\\]\\([^)]*\\)")
	// A sentence ends at a full stop, question or exclamation mark, and any
	// closing quote or bracket, followed by a space and something other than a
	// lower-case letter.
	sentenceEnd = regexp.MustCompile(`[.!?]["'’”)\]]*( +)[^a-z ]`)
	// An abbreviation's full stop ends no sentence either.
	abbreviation = regexp.MustCompile(`\b(?:[Ee]\.g|[Ii]\.e|[Cc]f|[Vv]s|[Aa]pprox|[Ii]ncl)$`)
)

// firstSentence is the first sentence of a Markdown description's first
// paragraph, as the docs read it (apps/docs/lib/description.ts): the spec's
// descriptions run to paragraphs, and the first sentence says on its own what
// a field is (api/openapi/AGENTS.md).
func firstSentence(markdown string) string {
	paragraph := paragraphBreak.Split(strings.TrimSpace(markdown), 2)[0]
	paragraph = strings.TrimSpace(whitespace.ReplaceAllString(paragraph, " "))
	masked := maskedSpan.ReplaceAllStringFunc(paragraph, func(span string) string {
		return strings.Map(func(r rune) rune {
			if r == '.' || r == '!' || r == '?' {
				return 'X'
			}
			return r
		}, span)
	})
	for from := 0; ; {
		match := sentenceEnd.FindStringSubmatchIndex(masked[from:])
		if match == nil {
			return paragraph
		}
		// match[2] is where the space after the sentence starts; the mark
		// itself sits at match[0].
		mark, end := from+match[0], from+match[2]
		if !abbreviation.MatchString(masked[:mark]) {
			return paragraph[:end]
		}
		from = end
	}
}
