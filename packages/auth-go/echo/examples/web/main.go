// Command web is an Echo application. It logs users in with Zitadel, shows a
// signed-in page, an admin page, an API that takes bearer tokens, an upload
// route with a body limit, and logs users out. The app answers each refusal
// itself and keeps the challenge and the cookies of the refusal.
package main

import (
	"bytes"
	"errors"
	"html/template"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/config"
	"go.zitadel.com/auth/credential"
	echoauth "go.zitadel.com/auth/echo"
	"go.zitadel.com/auth/guard"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/resource"
	"go.zitadel.com/auth/session"
)

const (
	apiAddress                          = "http://localhost:3000/api"
	todosRead   identifier.ZitadelScope = "todos:read"
	uploadLimit int64                   = 1 << 10
)

var page = template.Must(template.New("page").Parse(`<!doctype html>
<title>Echo example</title>
<p>Hello {{.}}</p>
<p><a href="/admin">Admin page</a>, for the role admin</p>
<form method="post" action="/auth/logout"><button>Log out</button></form>
`))

var refusedPage = template.Must(template.New("refused").Parse(`<!doctype html>
<title>Not allowed</title>
<p>{{.Status}} {{.Text}}</p>
<p>The app refused this request. <a href="/">Back to your page</a></p>
`))

type bodyLimited struct {
	guard.ZitadelGuard
	limit int64
}

func (g bodyLimited) BodyLimit() int64 { return g.limit }

func home(c *echo.Context) error {
	s, _ := echoauth.CurrentSession(c)
	var body bytes.Buffer
	if err := page.Execute(&body, s.UserID); err != nil {
		return err
	}
	return c.HTMLBlob(http.StatusOK, body.Bytes())
}

func adminPage(c *echo.Context) error {
	return c.String(http.StatusOK, "Admin of "+string(echoauth.CurrentPrincipal(c).ID()))
}

func todos(c *echo.Context) error {
	return c.JSON(http.StatusOK, map[string]any{
		"user":  string(echoauth.CurrentPrincipal(c).ID()),
		"todos": []string{"read the docs", "ship the example"},
	})
}

func upload(c *echo.Context) error {
	body, err := io.ReadAll(c.Request().Body)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]int{"bytes": len(body)})
}

func refused(c *echo.Context, err error) error {
	refusal, ok := errors.AsType[*guard.Refusal](err)
	if !ok {
		return err
	}
	text := http.StatusText(refusal.Status)
	if strings.HasPrefix(c.Request().URL.Path, "/api/") {
		return c.JSON(refusal.Status, map[string]any{"error": "refused", "status": refusal.Status, "message": text})
	}
	var body bytes.Buffer
	if err := refusedPage.Execute(&body, map[string]any{"Status": refusal.Status, "Text": text}); err != nil {
		return err
	}
	return c.HTMLBlob(refusal.Status, body.Bytes())
}

func run() error {
	cfg, err := config.FromEnv(os.LookupEnv)
	if err != nil {
		return err
	}
	sealer, err := credential.NewSealer(cfg.Secrets)
	if err != nil {
		return err
	}
	sessions, err := session.NewStored(session.NewMemoryStore(), sealer, cfg.Lifetime, time.Now)
	if err != nil {
		return err
	}
	a, err := auth.New(cfg, auth.WithSessionSource(sessions))
	if err != nil {
		return err
	}
	admin, err := a.Guards().Role("admin")
	if err != nil {
		return err
	}
	api, err := a.Resource(apiAddress, resource.WithScopes(todosRead))
	if err != nil {
		return err
	}

	e := echo.New()
	e.Use(middleware.Recover())
	e.IPExtractor = echo.ExtractIPDirect()
	echoauth.Register(e, a)
	e.GET("/", home, echoauth.Require(a.Guards().Login()))
	e.GET("/admin", adminPage, echoauth.RequireWithConfig(admin, echoauth.Config{ErrorHandler: refused}))
	e.GET("/api/todos", todos, echoauth.RequireScope(a, apiAddress, todosRead))
	e.POST("/api/upload", upload, echoauth.RequireWithConfig(bodyLimited{ZitadelGuard: api.Guard(), limit: uploadLimit}, echoauth.Config{ErrorHandler: refused}))

	server := &http.Server{Addr: "localhost:3000", Handler: e, ReadHeaderTimeout: 10 * time.Second}
	log.Print("Open http://localhost:3000")
	return server.ListenAndServe()
}

func main() { log.Fatal(run()) }
