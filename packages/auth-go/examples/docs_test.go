// The Go code of README.md, SKILL.md and docs/mcp.md must compile, and the README must name
// every option and variable.
package examples_test

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	_ "github.com/gin-gonic/gin"
	_ "github.com/gofiber/fiber/v3"
	_ "github.com/labstack/echo/v5"

	_ "go.zitadel.com/auth/echo"
	_ "go.zitadel.com/auth/fiber"
	_ "go.zitadel.com/auth/gin"
	_ "go.zitadel.com/auth/otelauth"
)

// context is what a snippet can use without declaring it.
const context = `func _(t *testing.T, ctx context.Context, w http.ResponseWriter, r *http.Request, mux *http.ServeMux,
	handler http.Handler, cfg config.ZitadelAuthConfig, a *auth.ZitadelAuth, err error, signer jose.ZitadelSigner,
	senderKeys []jose.ZitadelPublicKey, projectSecret, signingKey credential.ZitadelSecret,
	source token.ZitadelTokenSource, server *mcp.Server, deleteTool mcp.ToolHandlerFor[struct{}, any]) error {
	{
%s
	}
	return nil
}
`

var paths = map[string]string{
	"auth": "go.zitadel.com/auth", "ginauth": "go.zitadel.com/auth/gin", "otelauth": "go.zitadel.com/auth/otelauth",
	"echoauth": "go.zitadel.com/auth/echo", "fiberauth": "go.zitadel.com/auth/fiber", "echo": "github.com/labstack/echo/v5",
	"fiber":  "github.com/gofiber/fiber/v3",
	"policy": "go.zitadel.com/auth/policy", "client": "go.zitadel.com/auth/client", "gin": "github.com/gin-gonic/gin",
	"mcp": "github.com/modelcontextprotocol/go-sdk/mcp", "context": "context", "errors": "errors", "fmt": "fmt",
	"log": "log", "http": "net/http", "os": "os", "time": "time", "testing": "testing",
}

func init() {
	for _, name := range []string{"authorize", "config", "credential", "guard", "jose", "login", "logout",
		"permission", "port", "proof", "resource", "session", "testkit", "token", "webhook"} {
		paths[name] = "go.zitadel.com/auth/" + name
	}
}

// program makes a file of a snippet, which is a whole file or the body of a
// function.
func program(snippet string) string {
	if strings.HasPrefix(snippet, "package ") {
		return snippet
	}
	body := strings.Replace(context, "%s", snippet, 1)
	var imports []string
	for name, path := range paths {
		if regexp.MustCompile(`\b` + name + `\.[A-Z]`).MatchString(body) {
			imports = append(imports, strconv.Quote(path))
		}
	}
	return "package snippet\nimport (\n" + strings.Join(imports, "\n") + "\n)\n" + body
}

func TestSnippetsCompile(t *testing.T) {
	t.Parallel()
	files := token.NewFileSet()
	source := importer.ForCompiler(files, "source", nil)
	blocks := regexp.MustCompile("(?s)```go\n(.*?)```")
	for _, document := range []string{"README.md", "SKILL.md", "docs/mcp.md"} {
		text, err := os.ReadFile(filepath.Join("..", document))
		if err != nil {
			t.Fatal(err)
		}
		for i, block := range blocks.FindAllStringSubmatch(string(text), -1) {
			name := document + " snippet " + strconv.Itoa(i+1)
			file, err := parser.ParseFile(files, name, program(block[1]), 0)
			if err != nil {
				t.Error(err)
				continue
			}
			check := types.Config{Importer: source, Error: func(err error) {
				// A snippet shows a value and does not use it.
				if !strings.Contains(err.Error(), "declared and not used") {
					t.Error(err)
				}
			}}
			_, _ = check.Check("snippet", files, []*ast.File{file}, nil)
		}
	}
}

func TestTheReadmeNamesEveryOptionAndVariable(t *testing.T) {
	t.Parallel()
	readme, err := os.ReadFile("../README.md")
	if err != nil {
		t.Fatal(err)
	}
	wanted := regexp.MustCompile(`(?m)^func (?:\([^)]*\) )?([A-Z]\w*)\(.*\) Zitadel\w*Option \{|"(ZITADEL_[A-Z_]+)"`)
	err = filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		code, err := os.ReadFile(path)
		for _, found := range wanted.FindAllStringSubmatch(string(code), -1) {
			name := found[1] + found[2]
			if !regexp.MustCompile(`\b` + name + `\b`).Match(readme) {
				t.Error("README.md does not name", name, "of", path)
			}
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func sectionHeadings(t *testing.T, document string) []string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join("..", document))
	if err != nil {
		t.Fatal(err)
	}
	unfenced := regexp.MustCompile("(?s)```.*?```").ReplaceAllString(string(text), "")
	var headings []string
	for _, found := range regexp.MustCompile(`(?m)^## (.+)$`).FindAllStringSubmatch(unfenced, -1) {
		headings = append(headings, found[1])
	}
	return headings
}

func TestTheReadmeHasTheSectionsOfAllLibraries(t *testing.T) {
	t.Parallel()
	want := []string{
		"Install",
		"Supported frameworks",
		"net/http",
		"Quick start",
		"Login",
		"Protect routes",
		"Protect an API",
		"Protect an MCP server",
		"Sessions and logout",
		"Hosted login",
		"Permissions",
		"Configuration",
		"Testing",
		"Examples",
		"License",
	}
	if got := sectionHeadings(t, "README.md"); !slices.Equal(got, want) {
		t.Fatal(got)
	}
}

func TestTheSkillHasNoDeeperHeadings(t *testing.T) {
	t.Parallel()
	text, err := os.ReadFile("../SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	if regexp.MustCompile(`(?m)^###`).Match(text) {
		t.Fatal("SKILL.md has a heading below level two")
	}
}
