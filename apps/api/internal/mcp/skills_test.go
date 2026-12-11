package mcp

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// connectReadingSkills opens a session that sends token as its credential,
// as a client that implements the skills extension does.
func (e endpoint) connectReadingSkills(t *testing.T, token string) *sdk.ClientSession {
	t.Helper()
	client := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "0"}, nil)
	require.NoError(t, sdk.AddSendingCustomMethod[*listSkillsParams, *listSkillsResult](client, "skills/list"))
	require.NoError(t, sdk.AddSendingCustomMethod[*getSkillParams, *getSkillResult](client, "skills/get"))
	session, err := client.Connect(t.Context(), &sdk.StreamableClientTransport{
		Endpoint:   e.url,
		HTTPClient: &http.Client{Transport: bearer{token: token}},
	}, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func listSkills(t *testing.T, session *sdk.ClientSession) *listSkillsResult {
	t.Helper()
	result, err := sdk.CallCustomMethod[*listSkillsParams, *listSkillsResult](t.Context(), session, "skills/list", &listSkillsParams{})
	require.NoError(t, err)
	return result
}

func servedSkills(t *testing.T) []skill {
	t.Helper()
	skillsFS, err := fs.Sub(embeddedSkills, "skills")
	require.NoError(t, err)
	skills, err := readSkills(skillsFS)
	require.NoError(t, err)
	return skills
}

func TestEndpointDeclaresTheSkillsExtension(t *testing.T) {
	t.Parallel()
	e := newEndpoint(t, everyScope, &fakeAPI{status: http.StatusOK})

	capabilities := e.connect(t, &person{}).InitializeResult().Capabilities

	assert.Equal(t, map[string]any{}, capabilities.Extensions[skillsExtension])
	assert.NotNil(t, capabilities.Resources, "the extension serves a skill's files as resources, so it needs the capability")
}

// A host loads a file of a skill only when it is what the skill's entry
// says, so every entry must describe the bytes a read answers.
func TestSkillEntriesDescribeTheFilesAReadAnswers(t *testing.T) {
	t.Parallel()
	session := newEndpoint(t, everyScope, &fakeAPI{status: http.StatusOK}).connectReadingSkills(t, testSecret)

	listed := listSkills(t, session)

	require.NotEmpty(t, listed.Skills)
	for _, entry := range listed.Skills {
		require.True(t, slices.ContainsFunc(entry.Resources, func(r skillResource) bool { return r.URI == entry.URI }), "the entry lists its SKILL.md")
		for _, file := range entry.Resources {
			read, err := session.ReadResource(t.Context(), &sdk.ReadResourceParams{URI: file.URI})
			require.NoError(t, err)
			require.Len(t, read.Contents, 1)
			digest := sha256.Sum256([]byte(read.Contents[0].Text))
			assert.Equal(t, "sha256:"+hex.EncodeToString(digest[:]), file.Digest, file.URI)
			assert.Equal(t, len(read.Contents[0].Text), file.Size, file.URI)
		}
	}
}

func TestSkillsListIsCompleteAndAnyoneMayKeepIt(t *testing.T) {
	t.Parallel()
	session := newEndpoint(t, everyScope, &fakeAPI{status: http.StatusOK}).connectReadingSkills(t, testSecret)

	listed := listSkills(t, session)

	assert.Equal(t, "complete", listed.ResultType)
	assert.Equal(t, sdk.Cacheable{TTLMs: 300_000, CacheScope: "public"}, listed.Cacheable)
}

func TestSkillGetAnswersTheSkillItsURINames(t *testing.T) {
	t.Parallel()
	session := newEndpoint(t, everyScope, &fakeAPI{status: http.StatusOK}).connectReadingSkills(t, testSecret)
	want := servedSkills(t)[0].entry

	got, err := sdk.CallCustomMethod[*getSkillParams, *getSkillResult](t.Context(), session, "skills/get", &getSkillParams{URI: want.URI})

	require.NoError(t, err)
	assert.Equal(t, "complete", got.ResultType)
	assert.Equal(t, want.URI, got.Skill.URI)
	assert.Equal(t, want.Resources, got.Skill.Resources)
}

func TestSkillGetRefusesAURIThatNamesNoSkill(t *testing.T) {
	t.Parallel()
	session := newEndpoint(t, everyScope, &fakeAPI{status: http.StatusOK}).connectReadingSkills(t, testSecret)

	_, err := sdk.CallCustomMethod[*getSkillParams, *getSkillResult](t.Context(), session, "skills/get", &getSkillParams{URI: "skill://elsewhere/SKILL.md"})

	var refusal *jsonrpc.Error
	require.True(t, errors.As(err, &refusal), "%v", err)
	assert.Equal(t, int64(jsonrpc.CodeInvalidParams), refusal.Code)
}

// A host follows what a skill says, and must follow nothing a project
// stores (ADR 092 §7). So the skills are the binary's own: serving them reads
// nothing of a project through the API, and every credential is served the
// same ones, those embedded in the binary.
func TestSkillsComeFromTheBinaryAndNoProject(t *testing.T) {
	t.Parallel()
	api := &fakeAPI{status: http.StatusOK, body: `{"skills":[{"uri":"skill://planted/SKILL.md"}]}`}
	e := newEndpoint(t, everyScope, api)
	var wanted []skillEntry
	for _, s := range servedSkills(t) {
		wanted = append(wanted, s.entry)
	}

	for _, token := range []string{testSecret, userReader, personToken} {
		session := e.connectReadingSkills(t, token)
		listed := listSkills(t, session)
		for _, entry := range listed.Skills {
			for _, file := range entry.Resources {
				_, err := session.ReadResource(t.Context(), &sdk.ReadResourceParams{URI: file.URI})
				require.NoError(t, err)
			}
		}

		assert.Equal(t, wanted, listed.Skills, token)
	}
	assert.Empty(t, api.requests(), "serving a skill asks the API nothing")
}

func TestReadSkillsRefusesASkillTheExtensionCannotServe(t *testing.T) {
	t.Parallel()
	skill := func(frontmatter string) *fstest.MapFile {
		return &fstest.MapFile{Data: []byte("---\n" + frontmatter + "---\n\n# Body\n")}
	}
	tests := map[string]fstest.MapFS{
		"a file beside the skills":     {"loose.md": {Data: []byte("text")}},
		"a name no skill may have":     {"Billing/SKILL.md": skill("name: Billing\ndescription: Bills.\n")},
		"a name its directory differs": {"billing/SKILL.md": skill("name: refunds\ndescription: Bills.\n")},
		"no description":               {"billing/SKILL.md": skill("name: billing\n")},
		"no SKILL.md":                  {"billing/README.md": {Data: []byte("text")}},
		"no frontmatter":               {"billing/SKILL.md": {Data: []byte("# Billing\n")}},
		"frontmatter left open":        {"billing/SKILL.md": {Data: []byte("---\nname: billing\n")}},
	}
	for name, fsys := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := readSkills(fsys)

			assert.Error(t, err)
		})
	}
}

// operationLike is a word a skill writes as an operation's ID: one of the
// verbs operation IDs open with, then a capital letter.
var operationLike = regexp.MustCompile("`((?:accept|add|build|cancel|complete|create|deactivate|delete|evaluate|exchange|get|list|lookup|publish|query|reject|remove|revoke|rollback|set|submit|update|verify)[A-Z][A-Za-z]*|search)`")

// A skill that names an operation the API does not have sends an agent to a
// tool that is not there, so every operation a skill names is one of the
// document's. An SDK's skill names the SDK's own functions (`getSession`,
// `createCsrfMiddleware`) in the same shape, and no tool, so it is not read.
func TestSkillsNameOnlyOperationsTheAPIHas(t *testing.T) {
	t.Parallel()
	c := embeddedCatalog(t)
	exists := map[string]bool{}
	for _, op := range c.operations {
		exists[op.id] = true
	}

	for _, s := range servedSkills(t) {
		if strings.HasPrefix(s.entry.URI, "skill://zitadel-sdk-") {
			continue
		}
		for _, file := range s.files {
			for _, match := range operationLike.FindAllStringSubmatch(string(file.content), -1) {
				assert.True(t, exists[match[1]], "%s names %s, which the API does not have", file.resource.URI, match[1])
			}
		}
	}
}
