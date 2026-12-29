package mcp

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	openapibundled "github.com/zitadel/nextgen/api/openapi/bundled"
)

// The list is charged to every session's context (ADR 092 §3), so what it
// may hold is a decision, held by three checks with toolBudget, the most one
// tool may weigh before it is listed only by name.
const (
	// readListBudget is the most the list a default consent yields may
	// weigh, in bytes of JSON: a person's token with every scope that reads,
	// which is what the consent screen starts with ticked. Raised from 80,000
	// when every project operation moved under /projects/{project_id}: each
	// tool's description names the longer path.
	readListBudget = 84_000
)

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

// An operation that takes a secret shows its body only where the body says
// which of its fields holds the secret (writeOnly), and then only the fields
// beside it. No body says so yet, so every such question hides its body.
func TestCatalogShowsOnlyTheBodyBesideASecret(t *testing.T) {
	t.Parallel()
	shown := map[string][]string{}
	for _, op := range embeddedCatalog(t).operations {
		if op.takesSecret {
			shown[op.id] = op.shownBody
		}
	}
	assert.Equal(t, map[string][]string{
		"setUserPassword":         nil,
		"setPlatformUserPassword": nil,
		"setVariables":            nil,
		"setPlatformVariables":    nil,
	}, shown)
}

// A field holds a secret when it says writeOnly itself, beside a $ref, or in
// the schema its $ref names: the question hides each of them and shows a
// plain field.
func TestCatalogFindsWriteOnlyBesideAndBehindARef(t *testing.T) {
	t.Parallel()
	const document = `{"paths":{"/things":{"post":{"operationId":"writeThing","x-zitadel-takes-secret":true,` +
		`"requestBody":{"content":{"application/json":{"schema":{"type":"object","properties":{` +
		`"plain":{"type":"string"},` +
		`"inline":{"type":"string","writeOnly":true},` +
		`"beside":{"$ref":"#/components/schemas/Text","writeOnly":true},` +
		`"behind":{"$ref":"#/components/schemas/Secret"}}}}}},` +
		`"responses":{"204":{"description":"done"}}}}},` +
		`"components":{"schemas":{"Text":{"type":"string"},"Secret":{"type":"string","writeOnly":true}}}}`
	c, err := readCatalog(strings.NewReader(document))
	require.NoError(t, err)
	assert.Equal(t, []string{"plain"}, operationNamed(t, c, "writeThing").shownBody)
}

// A field that holds a writeOnly field anywhere inside it is hidden whole:
// in a member of allOf, oneOf or anyOf, on a nested property, on items, or
// behind a $ref inside one. A schema that refers to itself, holding no
// secret, is shown, and reading it ends.
func TestCatalogFindsWriteOnlyAtAnyDepth(t *testing.T) {
	t.Parallel()
	const document = `{"paths":{"/things":{"post":{"operationId":"writeThing","x-zitadel-takes-secret":true,` +
		`"requestBody":{"content":{"application/json":{"schema":{"type":"object","properties":{` +
		`"plain":{"type":"string"},` +
		`"marked":{"type":"string","writeOnly":true},` +
		`"all":{"allOf":[{"type":"string"},{"writeOnly":true}]},` +
		`"one":{"oneOf":[{"type":"string","writeOnly":true},{"type":"integer"}]},` +
		`"any":{"anyOf":[{"type":"integer"},{"type":"string","writeOnly":true}]},` +
		`"nested":{"type":"object","properties":{"inner":{"type":"string","writeOnly":true}}},` +
		`"listed":{"type":"array","items":{"type":"string","writeOnly":true}},` +
		`"mapped":{"type":"object","additionalProperties":{"type":"string","writeOnly":true}},` +
		`"referred":{"type":"object","properties":{"inner":{"$ref":"#/components/schemas/Secret"}}},` +
		`"tree":{"$ref":"#/components/schemas/Tree"}}}}}},` +
		`"responses":{"204":{"description":"done"}}}}},` +
		`"components":{"schemas":{"Secret":{"type":"string","writeOnly":true},` +
		`"Tree":{"type":"object","properties":{"children":{"type":"array","items":{"$ref":"#/components/schemas/Tree"}}}}}}}`
	c, err := readCatalog(strings.NewReader(document))
	require.NoError(t, err)
	assert.Equal(t, []string{"plain", "tree"}, operationNamed(t, c, "writeThing").shownBody)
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
		{name: "a person's own read, which a person's token authenticates too", id: "getMyUser", offered: true, readOnly: true},
		{name: "the projects a person can act on", id: "listMyProjects", offered: true, readOnly: true},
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
		if op.asksWhereItCan {
			continue
		}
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

// A call that is not destructive is asked about where the client can ask
// only when the spec marks it x-zitadel-asks. Which those are is a decision:
// each gives somebody access. createMyPersonalAccessToken hands out a
// credential that leaves the audience of the token that created it (ADR 094
// §5, ADR 095 §5), a connection lets a provider's people in, and the others
// give a role, a membership or a link to one (ADR 092 §6).
func TestCatalogMarksWhatIsAskedWhereTheClientCan(t *testing.T) {
	t.Parallel()
	c := embeddedCatalog(t)
	var marked []string
	for _, op := range c.operations {
		if op.asksWhereItCan {
			marked = append(marked, op.id)
			assert.False(t, op.destructive, "%s destroys, so it is asked about everywhere", op.id)
			assert.True(t, op.asks(), op.id)
		}
	}
	assert.ElementsMatch(t, []string{
		"createInvitation",
		"createMyPersonalAccessToken",
		"createPlatformTeamMembership",
		"createProjectClaim",
		"createRoleAssignment",
		"createTeamMembership",
		"publishConnection",
		"publishPlatformConnection",
		"setPlatformTeamRole",
	}, marked)
}

// Only these are asked about with a question longer than [maxQuestion].
func TestLongQuestions(t *testing.T) {
	t.Parallel()
	var long []string
	for _, op := range embeddedCatalog(t).operations {
		if op.asks() && op.longBody {
			long = append(long, op.id)
		}
	}
	assert.ElementsMatch(t, []string{
		"createDeployment", "createPlatformDeployment", "createMyPersonalAccessToken",
		"publishConnection", "publishPlatformConnection",
	}, long)
}

// A question cuts one body field, message, because it decides nothing. That
// holds for the operations that take one today: a new one has to be read
// before it joins the list.
func TestOnlyDeploymentsAreAskedAboutWithAMessage(t *testing.T) {
	t.Parallel()
	c := embeddedCatalog(t)
	var taking []string
	for _, op := range c.operations {
		if op.asks() && c.bodyHas(op, freeTextField) {
			taking = append(taking, op.id)
		}
	}
	assert.ElementsMatch(t, []string{
		"createDeployment", "createPlatformDeployment", "rollbackDeployment", "rollbackPlatformDeployment",
	}, taking)
}

func TestInputSchemaNamesParametersAndBody(t *testing.T) {
	t.Parallel()
	c := embeddedCatalog(t)
	schema, err := c.inputSchema(operationNamed(t, c, "updateUser"))
	require.NoError(t, err)

	properties, ok := schema["properties"].(map[string]any)
	require.True(t, ok)
	assert.Contains(t, properties, "user_id")
	assert.Contains(t, properties, bodyArgument)
	assert.Equal(t, []string{"user_id", bodyArgument}, schema["required"])
	assert.Equal(t, false, schema["additionalProperties"])
}

// A body the operation requires is required of the call: a client that
// checks the call against the schema asks for it, where one that does not
// would send no body and be refused by the API (ADR 092 §2).
func TestInputSchemaRequiresTheBodyTheOperationRequires(t *testing.T) {
	t.Parallel()
	c := embeddedCatalog(t)
	checked := 0
	for _, op := range c.operations {
		if !op.offered() || op.body == nil {
			continue
		}
		schema, err := c.inputSchema(op)
		require.NoError(t, err)
		required, _ := schema["required"].([]string)
		assert.Equal(t, op.body.required, slices.Contains(required, bodyArgument), op.id)
		if op.body.required {
			checked++
		}
	}
	assert.Positive(t, checked, "some tool's operation requires its body")
	for _, id := range []string{"search", "evaluatePolicy"} {
		assert.True(t, operationNamed(t, c, id).body.required, id)
	}
}

// A call may leave project_id out, since the credential names a project.
func TestInputSchemaNeverRequiresTheProject(t *testing.T) {
	t.Parallel()
	c := embeddedCatalog(t)
	schema, err := c.inputSchema(operationNamed(t, c, "listEvents"))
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
		schema, err := c.inputSchema(operationNamed(t, c, id))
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

// A person's own reads take the parameter that holds a browser's session to
// the project of the app that sends it. A bearer belongs to one project, so
// the parameter could only refuse a tool's call, and its project_id would
// read as the project to act on: no tool takes it.
func TestNoToolTakesTheSessionsProject(t *testing.T) {
	t.Parallel()
	c := embeddedCatalog(t)
	for _, id := range []string{"getMyUser", "listMyProjects", "listMyTeams"} {
		schema, err := c.inputSchema(operationNamed(t, c, id))
		require.NoError(t, err)
		properties, ok := schema["properties"].(map[string]any)
		require.True(t, ok)
		assert.NotContains(t, properties, projectArgument, id)
	}
	schema, err := c.inputSchema(operationNamed(t, c, "listMyProjects"))
	require.NoError(t, err)
	properties, ok := schema["properties"].(map[string]any)
	require.True(t, ok)
	assert.Contains(t, properties, "name_contains", "the operation's own parameters stay")
}

// Every tool's schema stands alone: a reference points into its own $defs,
// and nothing a client has no use for travels with it.
func TestInputSchemasStandAlone(t *testing.T) {
	t.Parallel()
	c := embeddedCatalog(t)
	for _, op := range c.operations {
		if !op.offered() {
			continue
		}
		schema, err := c.inputSchema(op)
		require.NoError(t, err, op.id)
		defs, _ := schema["$defs"].(map[string]any)
		walk(schema, func(keyword string, value any) {
			if keyword == "$ref" {
				name, ok := strings.CutPrefix(value.(string), defsRefPrefix)
				require.Truef(t, ok, "%s refers to %v, outside its $defs", op.id, value)
				require.Containsf(t, defs, name, "%s refers to a schema its $defs lack", op.id)
			}
			assert.Falsef(t, droppedKeyword(keyword), "%s carries %s", op.id, keyword)
		})
		// Nor does anything else in it name a component of the document, as
		// the mapping of an OpenAPI discriminator does: a client that
		// resolves what it reads would find nothing there.
		encoded, err := json.Marshal(schema)
		require.NoError(t, err, op.id)
		assert.NotContainsf(t, string(encoded), "#/components/", "%s names a component of the document", op.id)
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
		schema, err := c.inputSchema(op)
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
	schema, err := c.inputSchema(c.operations[at])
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

// shownBy is what a plain connection lists to a person's credential that
// carries the scopes allows says, and what the list weighs as a client gets
// it.
func shownBy(t *testing.T, allows func(scope string) bool) ([]string, int) {
	t.Helper()
	offerings, err := embeddedCatalog(t).tools()
	require.NoError(t, err)
	person := Credential{Person: true, Covers: func(_ string, scopes []string) bool {
		return !slices.ContainsFunc(scopes, func(scope string) bool { return !allows(scope) })
	}}
	var names []string
	var listed []any
	for _, offering := range offerings {
		if !(selection{}).includes(offering) || !person.covers(offering.op) {
			continue
		}
		names = append(names, offering.op.id)
		listed = append(listed, offering.tool)
	}
	encoded, err := json.Marshal(listed)
	require.NoError(t, err)
	return names, len(encoded)
}

// The list a default consent yields stays within readListBudget: it is what
// most sessions of a person's agent carry.
func TestToolListADefaultConsentYieldsStaysWithinItsBudget(t *testing.T) {
	t.Parallel()
	names, weight := shownBy(t, func(scope string) bool { return strings.HasSuffix(scope, ".read") })
	t.Logf("a credential with every scope that reads is listed %d tools, %d bytes", len(names), weight)
	assert.Less(t, weight, readListBudget)
}

// One tool may not outweigh toolBudget in a list every session carries. A
// tool that does is heavy: it is in a set of its own, named after it, and
// listed only where the URL names that set. This names each one, so that the
// next tool to grow past the budget leaves the plain list by a decision and
// not by surprise.
func TestOnlyTheseToolsAreHeavy(t *testing.T) {
	t.Parallel()
	offerings, err := embeddedCatalog(t).tools()
	require.NoError(t, err)
	var heavy []string
	for _, offering := range offerings {
		encoded, err := json.Marshal(offering.tool)
		require.NoError(t, err)
		assert.Equal(t, len(encoded) > toolBudget, offering.heavy, offering.op.id)
		if offering.heavy {
			heavy = append(heavy, offering.op.id)
			assert.Equal(t, setName(offering.op.id), offering.set, "a heavy tool's set is named after it")
		}
	}

	// buildRelease takes the files of .zitadel/ as written on disk, and its
	// input repeats the schema of every kind of config; so does the
	// platform's.
	assert.Equal(t, []string{"buildPlatformRelease", "buildRelease"}, heavy)
}

// The tool sets are the spec's tags, each operation in the set of its one
// tag. A set's name is in the URL a person configures a client with, so it is
// contract: renaming a tag, or adding one, breaks or changes a configured
// URL, and is decided here.
func TestToolSetsAreTheSpecsTags(t *testing.T) {
	t.Parallel()
	sets, err := ToolSets(openapibundled.Reader(), nil)
	require.NoError(t, err)
	assert.Equal(t, []string{
		"applications", "branding", "build_platform_release", "build_release", "connections", "delegations", "deployments", "events",
		"flow_definitions", "invitations",
		"oauth_settings", "platform", "platform_accounts", "policies", "previews", "projects", "releases",
		"role_assignments", "schemas", "search", "sessions", "teams", "users",
		"variables",
	}, sets)
	for _, op := range embeddedCatalog(t).operations {
		if op.offered() {
			assert.Len(t, op.tags, 1, "%s is in the set of its one tag", op.id)
		}
	}
}

func TestSetName(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"Users": "users", "Flow Definitions": "flow_definitions", "OAuth Settings": "oauth_settings",
		"Connections": "connections", "buildRelease": "build_release", "getOAuthSettings": "get_oauth_settings",
	} {
		assert.Equal(t, want, setName(in), in)
	}
}

// A note goes into the tool's description after the operation's first
// sentence, on one line, so an agent reads what it would otherwise get wrong.
func TestToolDescriptionCarriesTheAgentNote(t *testing.T) {
	t.Parallel()
	op := operationNamed(t, embeddedCatalog(t), "search")
	require.NotEmpty(t, op.agentNote)
	assert.NotContains(t, op.agentNote, "\n")
	description := tool(op, nil).Description
	assert.True(t, strings.HasPrefix(description, op.does()+" API: POST /platform/search. "+op.agentNote), description)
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
	assert.Equal(t, []string{"createInvitation", "createMyPersonalAccessToken", "createProject", "createProjectClaim", "publishApplication", "publishPlatformApplication", "rotateApplicationClientSecret", "rotatePlatformApplicationClientSecret"}, saying)
	for _, op := range c.operations {
		if op.returnsSecret && op.appPlane {
			assert.False(t, op.offered(), "%s is an application's, and no tool", op.id)
		}
	}
}

// A tool's arguments are its operation's, read from the spec: a field the
// spec adds to createProject's body, as CockroachDB deployments add
// home_region, is an argument of its tool with no change here. The tool's
// body lists exactly the properties the document's request schema declares.
func TestCreateProjectToolTakesTheSpecsBody(t *testing.T) {
	t.Parallel()
	var doc struct {
		Paths      map[string]map[string]json.RawMessage `json:"paths"`
		Components struct {
			Schemas map[string]struct {
				Properties map[string]any `json:"properties"`
				Required   []string       `json:"required"`
			} `json:"schemas"`
		} `json:"components"`
	}
	require.NoError(t, json.NewDecoder(openapibundled.Reader()).Decode(&doc))
	var declared struct {
		RequestBody struct {
			Content map[string]struct {
				Schema struct {
					Ref string `json:"$ref"`
				} `json:"schema"`
			} `json:"content"`
		} `json:"requestBody"`
	}
	require.NoError(t, json.Unmarshal(doc.Paths["/projects"]["post"], &declared))
	name := strings.TrimPrefix(declared.RequestBody.Content["application/json"].Schema.Ref, schemaRefPrefix)
	spec, ok := doc.Components.Schemas[name]
	require.True(t, ok, "createProject's body is the component %q", name)
	require.NotEmpty(t, spec.Properties)

	c := embeddedCatalog(t)
	op := operationNamed(t, c, "createProject")
	require.True(t, op.offered(), "createProject is a tool: a person's token may call it")
	require.Equal(t, []string{"project.write"}, op.scopes)
	schema, err := c.inputSchema(op)
	require.NoError(t, err)
	body := schema["properties"].(map[string]any)[bodyArgument].(map[string]any)
	defs := schema["$defs"].(map[string]any)
	resolved := defs[strings.TrimPrefix(body["$ref"].(string), defsRefPrefix)].(map[string]any)
	properties := resolved["properties"].(map[string]any)
	assert.ElementsMatch(t, slices.Collect(maps.Keys(spec.Properties)), slices.Collect(maps.Keys(properties)))
	assert.Contains(t, properties, "team_id", "an agent names the team that owns the project (ADR 054 §7)")
	assert.ElementsMatch(t, spec.Required, resolved["required"])
	assert.Contains(t, schema["required"], bodyArgument)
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
		schema, err := c.inputSchema(operationNamed(t, c, id))
		require.NoError(t, err)
		_, ok := schema["properties"].(map[string]any)[fieldsArgument]
		assert.Equal(t, takes, ok, id)
	}
}

// search names its list in x-zitadel-lists, so fields cuts each result; a
// mark that names no list of the answer stops the catalog, rather than
// cutting an answer the mark does not describe.
func TestListMarkNamesAListOfTheAnswer(t *testing.T) {
	t.Parallel()
	search := operationNamed(t, embeddedCatalog(t), "search")
	assert.Equal(t, answer{kind: answersPage, items: "results"}, search.answers)

	const document = `{"paths":{"/things":{"get":{"operationId":"listThings","x-zitadel-lists":"%s",` +
		`"responses":{"200":{"content":{"application/json":{"schema":{"type":"object","properties":` +
		`{"things":{"type":"array","items":{"type":"object"}},"total":{"type":"integer"}}}}}}}}}}}`
	_, err := readCatalog(strings.NewReader(fmt.Sprintf(document, "things")))
	require.NoError(t, err)
	_, err = readCatalog(strings.NewReader(fmt.Sprintf(document, "total")))
	require.ErrorContains(t, err, `listThings marks x-zitadel-lists "total"`)
}
