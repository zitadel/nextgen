// Command web logs users in with Zitadel in an Echo application, shows a
// protected page and logs them out.
package main

import (
	"bytes"
	"html/template"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/config"
	"go.zitadel.com/auth/credential"
	echoauth "go.zitadel.com/auth/echo"
	"go.zitadel.com/auth/session"
)

var page = template.Must(template.New("page").Parse(`<!doctype html>
<title>Echo example</title>
<p>Hello {{.}}</p>
<form method="post" action="/auth/logout"><button>Log out</button></form>
`))

// run keeps sessions in a store, so that a logout message of the server can end
// them. The memory store is for development. Use a database in production. The
// app has no proxy in front of it, so it trusts no forwarded address.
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

	e := echo.New()
	e.Use(middleware.Recover())
	e.IPExtractor = echo.ExtractIPDirect()
	echoauth.Register(e, a)
	e.GET("/", func(c *echo.Context) error {
		s, _ := echoauth.CurrentSession(c)
		var body bytes.Buffer
		if err := page.Execute(&body, s.UserID); err != nil {
			return err
		}
		return c.HTMLBlob(http.StatusOK, body.Bytes())
	}, echoauth.Require(a.Guards().Login()))
	server := &http.Server{Addr: "localhost:3000", Handler: e, ReadHeaderTimeout: 10 * time.Second}
	log.Print("Open http://localhost:3000")
	return server.ListenAndServe()
}

func main() { log.Fatal(run()) }
