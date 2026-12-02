package mcp

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	openapibundled "github.com/zitadel/nextgen/api/openapi/bundled"
)

// listBudget is the most the whole tool list may weigh, in bytes of JSON, as
// a client whose credential carries every scope is shown it. Every session
// carries the list in the agent's context, so growth is a cost someone has to
// decide on (ADR 092 §3). It was 142,000 until a body heavier than
// bodyBudget was listed without its schema.
const listBudget = 100_000

func embeddedCatalog(t *testing.T) *catalog {
	t.Helper()
	c, err := readCatalog(openapibundled.Reader())
	require.NoError(t, err)
	return c
}

func operationNamed(t *testing.T, c *catalog, id string) operation {
	t.Helper()
	for _, op := range c.operations {
		if op.id == id {
			return op
		}
	}
	require.Failf(t, "no such operation", "the document has no operation %s", id)
	return operation{}
}

func TestCatalogOffersWhatAnOperatorCalls(t *testing.T) {
	t.Parallel()
	c := embeddedCatalog(t)
	for _, tt := range []struct {
		name     string
		id       string
		offered  bool
		readOnly bool
	}{
		{name: "a GET", id: "getUser", offered: true, readOnly: true},
		{name: "a POST the spec marks read-only", id: "queryUsers", offered: true, readOnly: true},
		{name: "a POST that evaluates and changes nothing", id: "evaluatePolicy", offered: true, readOnly: true},
		{name: "a create", id: "createUser", offered: true},
		{name: "a delete", id: "deleteUser", offered: true},
		{name: "an operation an application calls while a user signs in", id: "createAuthAttempt"},
		{name: "an operation that returns a client secret", id: "publishApplication", offered: true},
		{name: "an operation that returns a link anyone can redeem", id: "createInvitation", offered: true},
		{name: "an operation that returns a link whoever opens claims the project with", id: "createProjectClaim", offered: true},
		{name: "an application's operation that returns a session token", id: "createSession"},
		{name: "an operation only a session cookie authenticates", id: "getMySession", readOnly: true},
		{name: "an operation that needs no credential", id: "getLive", readOnly: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			op := operationNamed(t, c, tt.id)
			assert.Equal(t, tt.offered, op.offered(), "offered")
			assert.Equal(t, tt.readOnly, op.readOnly, "readOnly")
		})
	}
}

// An operation's scopes are the ones its bearer requirement names in the
// spec: what the API asks of a credential, and so what the endpoint lists by.
func TestCatalogReadsTheScopesAnOperationNames(t *testing.T) {
	t.Parallel()
	c := embeddedCatalog(t)

	assert.Equal(t, []string{"user.read"}, operationNamed(t, c, "getUser").scopes)
	assert.Equal(t, []string{"user.delete"}, operationNamed(t, c, "deleteUser").scopes)
	assert.Equal(t, []string{"user.read", "team_membership.read"}, operationNamed(t, c, "listUserTeams").scopes)
	for _, op := range c.operations {
		if op.offered() {
			assert.NotEmpty(t, op.scopes, "%s names no scope, so no credential would be shown it", op.id)
		}
	}
}

// A client shows a person the tool's title and a model its name. They are the
// operation's summary and its operationId, so one that says "Revoke" beside a
// name that says delete tells the two readers different things. The title
// opens with the verb the name opens with.
func TestToolTitleOpensWithTheVerbOfItsName(t *testing.T) {
	t.Parallel()
	offerings, err := embeddedCatalog(t).tools()
	require.NoError(t, err)
	for _, offering := range offerings {
		op := offering.op
		verb := op.id[:strings.IndexFunc(op.id+"A", unicode.IsUpper)]
		title := strings.ToLower(strings.ReplaceAll(op.summary, " ", ""))
		assert.True(t, strings.HasPrefix(title, verb),
			"%s is titled %q, which does not open with %q", op.id, op.summary, verb)
	}
}

func TestCatalogMarksWhatDestroys(t *testing.T) {
	t.Parallel()
	c := embeddedCatalog(t)
	assert.True(t, operationNamed(t, c, "deleteUser").destructive, "every DELETE")
	assert.True(t, operationNamed(t, c, "revokeRelease").destructive, "a POST the spec marks")
	assert.True(t, operationNamed(t, c, "rollbackDeployment").destructive, "a rollback replaces what is live")
	assert.True(t, operationNamed(t, c, "createDeployment").destructive, "and so does a deployment")
	assert.True(t, operationNamed(t, c, "setUserPassword").destructive, "a PUT that replaces a credential")
	assert.False(t, operationNamed(t, c, "createUser").destructive)
}

// The endpoint asks before every destructive call but the ones the spec marks
// x-zitadel-unasked. Which those are is a decision, so they are named here:
// cancelInvitation ends an invitation's link, and a client that cannot ask
// its user must still be able to end one (ADR 092 §6).
func TestCatalogMarksWhatIsSentUnasked(t *testing.T) {
	t.Parallel()
	c := embeddedCatalog(t)
	var unasked []string
	for _, op := range c.operations {
		if !op.unasked {
			assert.Equal(t, op.destructive, op.asks(), op.id)
			continue
		}
		unasked = append(unasked, op.id)
		assert.True(t, op.destructive, "%s is marked unasked, which only a destructive operation can be", op.id)
		assert.False(t, op.asks(), op.id)
	}
	assert.Equal(t, []string{"cancelInvitation"}, unasked)
}

func TestInputSchemaNamesParametersAndBody(t *testing.T) {
	t.Parallel()
	c := embeddedCatalog(t)
	schema, onDemand, err := c.inputSchema(operationNamed(t, c, "updateUser"))
	require.NoError(t, err)
	assert.False(t, onDemand, "its body is short enough to list whole")

	properties, ok := schema["properties"].(map[string]any)
	require.True(t, ok)
	assert.Contains(t, properties, "user_id")
	assert.Contains(t, properties, bodyArgument)
	assert.Equal(t, []string{"user_id"}, schema["required"])
	assert.Equal(t, false, schema["additionalProperties"])
}

// A call may leave project_id out, since the credential names a project.
func TestInputSchemaNeverRequiresTheProject(t *testing.T) {
	t.Parallel()
	c := embeddedCatalog(t)
	schema, _, err := c.inputSchema(operationNamed(t, c, "listEvents"))
	require.NoError(t, err)

	assert.NotContains(t, schema, "required")
	properties, ok := schema["properties"].(map[string]any)
	require.True(t, ok)
	project, ok := properties[projectArgument].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, projectDefault, project["description"])
}

// The default is said only where it holds: on a project_id the endpoint fills
// in, and on the document's shared optional one. search declares its own,
// which a person's credential leaves to mean the projects they can act on,
// so its tool says what the operation says and not the default.
func TestProjectDefaultIsSaidOnlyWhereItHolds(t *testing.T) {
	t.Parallel()
	c := embeddedCatalog(t)
	describes := func(id string) any {
		schema, _, err := c.inputSchema(operationNamed(t, c, id))
		require.NoError(t, err)
		properties, ok := schema["properties"].(map[string]any)
		require.True(t, ok)
		project, ok := properties[projectArgument].(map[string]any)
		require.True(t, ok, id)
		return project["description"]
	}
	assert.Equal(t, projectDefault, describes("listProjectMembers"), "a required one, which the endpoint fills in")
	assert.Equal(t, projectDefault, describes("queryUsers"), "the document's shared optional one")
	search := describes("search")
	assert.NotEqual(t, projectDefault, search)
	assert.Contains(t, search, "The project to search")
}

// bothSchemas is an operation's input schema as a client lists it and as
// getToolSchema answers it, which are the same unless its body is too long to
// list.
func bothSchemas(t *testing.T, c *catalog, op operation) []map[string]any {
	t.Helper()
	listed, _, err := c.inputSchema(op)
	require.NoError(t, err, op.id)
	whole, err := c.wholeInputSchema(op)
	require.NoError(t, err, op.id)
	return []map[string]any{listed, whole}
}

// Every tool's schema stands alone, as listed and whole: a reference points
// into its own $defs, and nothing a client has no use for travels with it.
func TestInputSchemasStandAlone(t *testing.T) {
	t.Parallel()
	c := embeddedCatalog(t)
	for _, op := range c.operations {
		if !op.offered() {
			continue
		}
		for _, schema := range bothSchemas(t, c, op) {
			standsAlone(t, op, schema)
		}
	}
}

func standsAlone(t *testing.T, op operation, schema map[string]any) {
	t.Helper()
	defs, _ := schema["$defs"].(map[string]any)
	walk(schema, func(keyword string, value any) {
		if keyword == "$ref" {
			name, ok := strings.CutPrefix(value.(string), defsRefPrefix)
			require.Truef(t, ok, "%s refers to %v, outside its $defs", op.id, value)
			require.Containsf(t, defs, name, "%s refers to a schema its $defs lack", op.id)
		}
		assert.Falsef(t, droppedKeyword(keyword), "%s carries %s", op.id, keyword)
	})
	// Nor does anything else in it name a component of the document, as the
	// mapping of an OpenAPI discriminator does: a client that resolves what
	// it reads would find nothing there.
	encoded, err := json.Marshal(schema)
	require.NoError(t, err, op.id)
	assert.NotContainsf(t, string(encoded), "#/components/", "%s names a component of the document", op.id)
	// Every component it holds is one it refers to: a body listed without
	// its schema leaves the body's components out.
	for name := range defs {
		assert.Containsf(t, string(encoded), `"`+defsRefPrefix+name+`"`, "%s carries %s and refers to it nowhere", op.id, name)
	}
}

// walk visits every keyword of a schema. The names in a map of named
// schemas (`properties`) are the document's own, not keywords, and data
// (`enum`, `default`) holds none.
func walk(node any, visit func(keyword string, value any)) {
	switch value := node.(type) {
	case []any:
		for _, item := range value {
			walk(item, visit)
		}
	case map[string]any:
		for keyword, item := range value {
			visit(keyword, item)
			named, isMap := item.(map[string]any)
			switch {
			case holdsData(keyword):
			case namesSchemas(keyword) && isMap:
				for _, schema := range named {
					walk(schema, visit)
				}
			default:
				walk(item, visit)
			}
		}
	}
}

// A property keeps its name whatever it is called: a user schema's
// `x-auth-methods` is a property, not a vendor extension, and a schema that
// requires it must still describe it.
func TestInputSchemaKeepsPropertiesNamedLikeExtensions(t *testing.T) {
	t.Parallel()
	c := embeddedCatalog(t)
	for _, op := range c.operations {
		if !op.offered() {
			continue
		}
		schema, err := c.wholeInputSchema(op)
		require.NoError(t, err, op.id)
		var check func(node any)
		check = func(node any) {
			switch value := node.(type) {
			case []any:
				for _, item := range value {
					check(item)
				}
			case map[string]any:
				properties, _ := value["properties"].(map[string]any)
				if required, ok := value["required"].([]any); ok && properties != nil {
					for _, name := range required {
						assert.Containsf(t, properties, name, "%s requires %v and does not describe it", op.id, name)
					}
				}
				for keyword, item := range value {
					if !holdsData(keyword) {
						check(item)
					}
				}
			}
		}
		check(schema)
	}

	at := slices.IndexFunc(c.operations, func(op operation) bool { return op.id == "publishSchema" })
	require.GreaterOrEqual(t, at, 0)
	schema, err := c.wholeInputSchema(c.operations[at])
	require.NoError(t, err)
	encoded, err := json.Marshal(schema)
	require.NoError(t, err)
	for _, name := range []string{"x-auth-methods", "x-identifier", "x-display"} {
		assert.Containsf(t, string(encoded), `"`+name+`":`, "publishSchema lost the property %s", name)
	}
}

// What is data stays as it is, and a keyword is still dropped where it is
// one.
func TestRewriteTellsNamesAndDataFromKeywords(t *testing.T) {
	t.Parallel()
	c := embeddedCatalog(t)
	rewritten, err := c.rewrite(map[string]any{
		"type":     "object",
		"x-vendor": true,
		"example":  map[string]any{"a": 1},
		"properties": map[string]any{
			"x-auth-methods": map[string]any{"type": "object", "x-vendor": true, "description": "First. Second."},
			"example":        map[string]any{"type": "string", "example": "e"},
			"description":    map[string]any{"type": "string"},
		},
		"default": map[string]any{"x-auth-methods": map[string]any{"example": 1}, "description": "First. Second."},
		"enum":    []any{map[string]any{"x-kept": true}},
	}, map[string]any{})
	require.NoError(t, err)
	assert.Equal(t, map[string]any{
		"type": "object",
		"properties": map[string]any{
			"x-auth-methods": map[string]any{"type": "object", "description": "First."},
			"example":        map[string]any{"type": "string"},
			"description":    map[string]any{"type": "string"},
		},
		"default": map[string]any{"x-auth-methods": map[string]any{"example": 1}, "description": "First. Second."},
		"enum":    []any{map[string]any{"x-kept": true}},
	}, rewritten)
}

func TestToolListStaysWithinItsBudget(t *testing.T) {
	t.Parallel()
	offerings, err := embeddedCatalog(t).tools()
	require.NoError(t, err)
	listed := []any{schemaTool()}
	var onDemand []string
	for _, offering := range offerings {
		listed = append(listed, offering.tool)
		if offering.onDemand {
			onDemand = append(onDemand, offering.op.id)
		}
	}
	encoded, err := json.Marshal(listed)
	require.NoError(t, err)

	t.Logf("%d tools weigh %d bytes; %d list their body without its schema: %v", len(listed), len(encoded), len(onDemand), onDemand)
	assert.Less(t, len(encoded), listBudget)
}

// One tool may not outweigh toolBudget, since every session pays for it. An
// operation that does is left out, and this names each one, so that the next
// operation to grow past the budget is dropped by a decision and not by
// surprise. A body too long to list does not make one: it is listed without
// its schema. So buildRelease, whose bundle repeats the schema of every kind
// of config, is a tool.
func TestOnlyTheseOperationsOutweighATool(t *testing.T) {
	t.Parallel()
	c := embeddedCatalog(t)
	offerings, err := c.tools()
	require.NoError(t, err)
	listed := map[string]bool{}
	for _, offering := range offerings {
		listed[offering.op.id] = true
	}
	var outweighing []string
	for _, op := range c.operations {
		if op.offered() && !listed[op.id] {
			outweighing = append(outweighing, op.id)
		}
	}

	assert.Empty(t, outweighing)
	assert.True(t, listed["buildRelease"])
}

// A body too long to list is listed as an object that says where its schema
// is, and getToolSchema answers that schema whole, as it answers every tool's.
// A body short enough is listed whole, and its tool never sends an agent to
// read it elsewhere.
func TestABodyTooLongToListIsReadOnDemand(t *testing.T) {
	t.Parallel()
	c := embeddedCatalog(t)
	offerings, err := c.tools()
	require.NoError(t, err)
	byName := map[string]offering{}
	for _, offering := range offerings {
		byName[offering.op.id] = offering
	}
	body := func(schema map[string]any) map[string]any {
		properties, _ := schema["properties"].(map[string]any)
		listed, _ := properties[bodyArgument].(map[string]any)
		return listed
	}

	t.Run("a long one is an object with a pointer", func(t *testing.T) {
		t.Parallel()
		branding := byName["publishBranding"]
		require.True(t, branding.onDemand)
		schema, ok := branding.tool.InputSchema.(map[string]any)
		require.True(t, ok)
		assert.Equal(t, map[string]any{"type": "object", "description": onDemandBody}, body(schema))
		assert.Equal(t, map[string]any{"project-id": map[string]any{"pattern": "^[a-zA-Z0-9_-]+$", "type": "string"}}, schema["$defs"],
			"the body's components stay out of the list, and the parameter's stay in")
	})
	t.Run("its whole schema is what getToolSchema answers", func(t *testing.T) {
		t.Parallel()
		var whole map[string]any
		require.NoError(t, json.Unmarshal(byName["publishBranding"].whole, &whole))
		assert.Equal(t, map[string]any{"$ref": defsRefPrefix + "branding"}, body(whole))
		assert.Contains(t, whole["$defs"], "branding-theme-side")
		standsAlone(t, byName["publishBranding"].op, whole)
	})
	t.Run("a short one is listed whole", func(t *testing.T) {
		t.Parallel()
		team := byName["createTeam"]
		assert.False(t, team.onDemand)
		schema, ok := team.tool.InputSchema.(map[string]any)
		require.True(t, ok)
		assert.Equal(t, map[string]any{"$ref": defsRefPrefix + "create-team-request"}, body(schema))
		assert.JSONEq(t, string(team.whole), string(must(json.Marshal(schema))))
	})
	t.Run("every listed body is whole and short, or says where it is", func(t *testing.T) {
		t.Parallel()
		for _, offering := range offerings {
			if offering.op.body == nil {
				assert.False(t, offering.onDemand, offering.op.id)
				continue
			}
			schema, ok := offering.tool.InputSchema.(map[string]any)
			require.True(t, ok)
			if offering.onDemand {
				assert.Equal(t, onDemandBody, body(schema)["description"], offering.op.id)
				assert.Greater(t, len(offering.whole), len(must(json.Marshal(schema))), offering.op.id)
				continue
			}
			assert.JSONEq(t, string(offering.whole), string(must(json.Marshal(schema))), offering.op.id)
			assert.NotContains(t, must(json.Marshal(schema)), onDemandBody, offering.op.id)
		}
	})
}

func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}

// getToolSchema is the endpoint's own name, which no operation may take: a
// tool of that name would be shadowed, and the endpoint refuses to build.
func TestNoOperationTakesTheSchemaToolsName(t *testing.T) {
	t.Parallel()
	for _, op := range embeddedCatalog(t).operations {
		assert.NotEqual(t, schemaToolName, op.id)
	}

	c := &catalog{operations: []operation{{id: schemaToolName, method: http.MethodGet, path: "/x", secret: true, scopes: []string{"x.read"}}}}
	_, err := c.tools()
	require.Error(t, err)
}

// A note goes into the tool's description after the operation's first
// sentence, on one line, so an agent reads what it would otherwise get wrong.
func TestToolDescriptionCarriesTheAgentNote(t *testing.T) {
	t.Parallel()
	op := operationNamed(t, embeddedCatalog(t), "search")
	require.NotEmpty(t, op.agentNote)
	assert.NotContains(t, op.agentNote, "\n")
	description := tool(op, nil).Description
	assert.True(t, strings.HasPrefix(description, op.does()+" API: POST /search. "+op.agentNote), description)
}

// An operation that answers with a credential is a tool like any other, and
// its description tells the agent what to do with the answer. The ones an
// application calls while a user signs in stay out, by their plane.
func TestToolsThatAnswerWithACredentialSaySo(t *testing.T) {
	t.Parallel()
	c := embeddedCatalog(t)
	offerings, err := c.tools()
	require.NoError(t, err)
	var saying []string
	for _, offering := range offerings {
		says := strings.Contains(offering.tool.Description, secretNote)
		assert.Equal(t, offering.op.returnsSecret, says, offering.op.id)
		if says {
			saying = append(saying, offering.op.id)
		}
	}
	slices.Sort(saying)
	assert.Equal(t, []string{"createInvitation", "createProjectClaim", "publishApplication"}, saying)
	for _, op := range c.operations {
		if op.returnsSecret && op.appPlane {
			assert.False(t, op.offered(), "%s is an application's, and no tool", op.id)
		}
	}
}

// noteBudget is the most one agent note may weigh: a sentence or two, since
// every session pays for it in the list (ADR 092 §3).
const noteBudget = 400

func TestAgentNotesStayShort(t *testing.T) {
	t.Parallel()
	for _, op := range embeddedCatalog(t).operations {
		if op.agentNote == "" {
			continue
		}
		assert.LessOrEqual(t, len(op.agentNote), noteBudget, op.id)
		assert.True(t, strings.HasSuffix(op.agentNote, "."), "%s: a note ends a sentence", op.id)
		assert.True(t, op.offered(), "%s: a note on an operation no client is offered reaches nobody", op.id)
	}
}

func TestFirstSentence(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name     string
		markdown string
		want     string
	}{
		{name: "ends at the first full stop", markdown: "Returns a user. It never returns a secret.", want: "Returns a user."},
		{name: "keeps a code span's full stops", markdown: "Reads `a.b.c` first. Then more.", want: "Reads `a.b.c` first."},
		{name: "keeps a link's full stops", markdown: "See [the docs](https://a.b/c. D) first. Then more.", want: "See [the docs](https://a.b/c. D) first."},
		{name: "passes an abbreviation's full stop", markdown: "Takes a value, e.g. Five. Then more.", want: "Takes a value, e.g. Five."},
		{name: "stops at the first paragraph", markdown: "One line\n\nAnother paragraph.", want: "One line"},
		{name: "joins a wrapped sentence", markdown: "One\n  sentence over lines. Two.", want: "One sentence over lines."},
		{name: "is empty for nothing", markdown: "", want: ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, firstSentence(tt.markdown))
		})
	}
}

func TestCatalogReadsWhatAnOperationAnswers(t *testing.T) {
	t.Parallel()
	c := embeddedCatalog(t)
	for _, tt := range []struct {
		id      string
		answers answer
	}{
		{id: "listEvents", answers: answer{kind: answersPage, items: "events"}},
		{id: "queryUsers", answers: answer{kind: answersPage, items: "users"}},
		{id: "getUser", answers: answer{kind: answersResource}},
		// A oneOf of the event types is still one resource.
		{id: "getEvent", answers: answer{kind: answersResource}},
		{id: "createUser", answers: answer{kind: answersResource}},
		{id: "deleteUser", answers: answer{}},
	} {
		t.Run(tt.id, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.answers, operationNamed(t, c, tt.id).answers)
		})
	}
}

// The fields argument is the endpoint's own, so no operation may take a
// parameter of that name, which its tool could then not pass on.
func TestNoOperationTakesAParameterCalledFields(t *testing.T) {
	t.Parallel()
	for _, op := range embeddedCatalog(t).operations {
		for _, param := range append(slices.Clone(op.pathParams), op.queryParams...) {
			assert.NotEqual(t, fieldsArgument, param.name, op.id)
		}
	}
}

func TestInputSchemaTakesFieldsWhereTheAnswerIsAResource(t *testing.T) {
	t.Parallel()
	c := embeddedCatalog(t)
	for id, takes := range map[string]bool{
		"listEvents": true, "queryUsers": true, "getUser": true, "deleteUser": false,
		// Their answers hold a credential shown once, which a path could cut.
		"publishApplication": false, "createInvitation": false, "createProjectClaim": false,
	} {
		schema, _, err := c.inputSchema(operationNamed(t, c, id))
		require.NoError(t, err)
		_, ok := schema["properties"].(map[string]any)[fieldsArgument]
		assert.Equal(t, takes, ok, id)
	}
}
