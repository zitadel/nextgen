// Command web logs users in with Zitadel in a Gin application, shows a
// protected page and logs them out.
package main

import (
	"html/template"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/gin-gonic/gin"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/config"
	"go.zitadel.com/auth/credential"
	ginauth "go.zitadel.com/auth/gin"
	"go.zitadel.com/auth/session"
)

var page = template.Must(template.New("page").Parse(`<!doctype html>
<title>Gin example</title>
<p>Hello {{.}}</p>
<form method="post" action="/auth/logout"><button>Log out</button></form>
`))

func run() error {
	cfg, err := config.FromEnv(os.LookupEnv)
	if err != nil {
		return err
	}
	// Sessions live in a store, so that a logout message of the server can end
	// them. The memory store is for development. Use a database in production.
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

	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	router.Use(gin.Recovery())
	// The app has no proxy in front of it, so it trusts no forwarded address.
	if err := router.SetTrustedProxies(nil); err != nil {
		return err
	}
	ginauth.Register(router, a)
	router.GET("/", ginauth.Require(a.Guards().Login()), func(c *gin.Context) {
		s, _ := ginauth.CurrentSession(c)
		c.Header("Content-Type", "text/html; charset=utf-8")
		c.Status(http.StatusOK)
		if err := page.Execute(c.Writer, s.UserID); err != nil {
			_ = c.Error(err)
		}
	})
	server := &http.Server{Addr: "localhost:3000", Handler: router, ReadHeaderTimeout: 10 * time.Second}
	log.Print("Open http://localhost:3000")
	return server.ListenAndServe()
}

func main() { log.Fatal(run()) }
