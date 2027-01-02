// Command web is a Fiber application. It logs users in with Zitadel, shows a
// signed-in page and logs them out. Its API takes bearer tokens with a scope,
// and its admin page needs a role. A body limit applies to one route. The app
// answers every refusal itself, and the handler of a route never runs for a
// refused request. The MCP example is in packages/auth-go/examples/mcp, because
// this connector does not support MCP.
package main

import (
	"bytes"
	"errors"
	"html/template"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/recover"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/config"
	"go.zitadel.com/auth/credential"
	fiberauth "go.zitadel.com/auth/fiber"
	"go.zitadel.com/auth/guard"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/resource"
	"go.zitadel.com/auth/session"
)

const (
	apiAddress = identifier.ZitadelResourceURL("http://localhost:3000")
	apiScope   = identifier.ZitadelScope("todos:read")
	adminRole  = identifier.ZitadelRole("admin")
	noteLimit  = 1024
)

var (
	page = template.Must(template.New("page").Parse(`<!doctype html>
<title>Fiber example</title>
<p>Hello {{.}}</p>
<p><a href="/admin">Admin</a></p>
<form method="post" action="/auth/logout"><button>Log out</button></form>
`))
	adminPage = template.Must(template.New("admin").Parse(`<!doctype html>
<title>Admin</title>
<p>Hello admin {{.}}</p>
`))
	refusedPage = template.Must(template.New("refused").Parse(`<!doctype html>
<title>Refused</title>
<p>This page refused the request with status {{.}}. Sign in with an account that has access.</p>
`))
)

type limited struct {
	guard.ZitadelGuard
	limit int64
}

func (l limited) BodyLimit() int64 { return l.limit }

func refused(c fiber.Ctx, err error) error {
	refusal, ok := errors.AsType[*guard.Refusal](err)
	if !ok {
		return err
	}
	if strings.HasPrefix(c.Path(), "/api/") {
		return c.JSON(fiber.Map{"error": http.StatusText(refusal.Status)})
	}
	var body bytes.Buffer
	if err := refusedPage.Execute(&body, refusal.Status); err != nil {
		return err
	}
	c.Type("html", "utf-8")
	return c.Send(body.Bytes())
}

func render(c fiber.Ctx, t *template.Template, data any) error {
	var body bytes.Buffer
	if err := t.Execute(&body, data); err != nil {
		return err
	}
	c.Type("html", "utf-8")
	return c.Send(body.Bytes())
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
	api, err := a.Resource(apiAddress, resource.WithScopes(apiScope), resource.WithAudiences(identifier.ZitadelAudience(cfg.ClientID)))
	if err != nil {
		return err
	}
	admin, err := a.Guards().Role(adminRole)
	if err != nil {
		return err
	}
	answer := fiberauth.Config{ErrorHandler: refused}

	app := fiber.New(fiber.Config{ReadTimeout: 10 * time.Second})
	app.Use(recover.New())
	fiberauth.Register(app, a)
	app.Get("/", fiberauth.Require(a.Guards().Login()), func(c fiber.Ctx) error {
		s, _ := fiberauth.CurrentSession(c)
		return render(c, page, s.UserID)
	})
	app.Get("/admin", fiberauth.RequireWithConfig(admin, answer), func(c fiber.Ctx) error {
		return render(c, adminPage, fiberauth.CurrentPrincipal(c).ID())
	})
	app.Get("/api/orders", fiberauth.RequireWithConfig(api.Guard(), answer), func(c fiber.Ctx) error {
		return c.JSON(fiber.Map{"caller": string(fiberauth.CurrentPrincipal(c).ID()), "orders": []string{"order-1"}})
	})
	app.Post("/api/notes", fiberauth.RequireWithConfig(limited{ZitadelGuard: api.Guard(), limit: noteLimit}, answer), func(c fiber.Ctx) error {
		return c.JSON(fiber.Map{"bytes": len(c.Body())})
	})
	log.Print("Open http://localhost:3000")
	return app.Listen("localhost:3000")
}

func main() { log.Fatal(run()) }
