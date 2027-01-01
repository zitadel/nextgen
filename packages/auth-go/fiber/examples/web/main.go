// Command web logs users in with Zitadel in a Fiber application, shows a
// protected page and logs them out.
package main

import (
	"bytes"
	"html/template"
	"log"
	"os"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/recover"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/config"
	"go.zitadel.com/auth/credential"
	fiberauth "go.zitadel.com/auth/fiber"
	"go.zitadel.com/auth/session"
)

var page = template.Must(template.New("page").Parse(`<!doctype html>
<title>Fiber example</title>
<p>Hello {{.}}</p>
<form method="post" action="/auth/logout"><button>Log out</button></form>
`))

// run keeps sessions in a store, so that a logout message of the server can end
// them. The memory store is for development. Use a database in production.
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

	app := fiber.New(fiber.Config{ReadTimeout: 10 * time.Second})
	app.Use(recover.New())
	fiberauth.Register(app, a)
	app.Get("/", fiberauth.Require(a.Guards().Login()), func(c fiber.Ctx) error {
		s, _ := fiberauth.CurrentSession(c)
		var body bytes.Buffer
		if err := page.Execute(&body, s.UserID); err != nil {
			return err
		}
		c.Type("html", "utf-8")
		return c.Send(body.Bytes())
	})
	log.Print("Open http://localhost:3000")
	return app.Listen("localhost:3000")
}

func main() { log.Fatal(run()) }
