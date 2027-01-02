// Command web logs users in with Zitadel in a Gin application. It shows a
// protected page, an admin page that needs a role, an API that takes a bearer
// token with a scope, and an upload with a body limit, and it logs users out.
package main

import (
	"errors"
	"html/template"
	"io"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/gin-gonic/gin"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/config"
	"go.zitadel.com/auth/credential"
	ginauth "go.zitadel.com/auth/gin"
	"go.zitadel.com/auth/guard"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/session"
)

const (
	apiAddress  = identifier.ZitadelResourceURL("https://orders.example.com")
	apiScope    = identifier.ZitadelScope("todos:read")
	adminRole   = identifier.ZitadelRole("admin")
	uploadLimit = 16 << 10
)

var page = template.Must(template.New("page").Parse(`<!doctype html>
<title>Gin example</title>
<p>Hello {{.}}</p>
<p><a href="/admin">Admin page</a></p>
<form method="post" action="/auth/logout"><button>Log out</button></form>
`))

// bodyLimited adds a body limit to a guard. The library reads the limit through
// guard.ZitadelBodyLimiter.
type bodyLimited struct {
	guard.ZitadelGuard
	limit int64
}

// BodyLimit is the largest body that the guard lets through.
func (g bodyLimited) BodyLimit() int64 { return g.limit }

// refused answers a refused request in the style of this app, as JSON. The
// status, WWW-Authenticate and any Set-Cookie of the refusal are already on the
// response, so they reach the client.
func refused(c *gin.Context, err error) {
	refusal, ok := errors.AsType[*guard.Refusal](err)
	if !ok {
		return
	}
	c.JSON(refusal.Status, gin.H{"error": http.StatusText(refusal.Status), "status": refusal.Status})
}

// run builds the application and serves it on localhost:3000.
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
	guards := a.Guards()
	admin, err := guards.Role(adminRole)
	if err != nil {
		return err
	}
	app := ginauth.Config{ErrorHandler: refused}

	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	router.Use(gin.Recovery())
	if err := router.SetTrustedProxies(nil); err != nil {
		return err
	}
	ginauth.Register(router, a)
	router.GET("/", ginauth.Require(guards.Login()), func(c *gin.Context) {
		s, _ := ginauth.CurrentSession(c)
		c.Header("Content-Type", "text/html; charset=utf-8")
		c.Status(http.StatusOK)
		if err := page.Execute(c.Writer, s.UserID); err != nil {
			_ = c.Error(err)
		}
	})
	router.GET("/admin", ginauth.RequireWithConfig(admin, app), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"user": ginauth.CurrentPrincipal(c).ID()})
	})
	router.GET("/api/orders", ginauth.RequireScope(a, apiAddress, apiScope), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"orders": []string{}})
	})
	router.POST("/upload", ginauth.RequireWithConfig(bodyLimited{guards.Login(), uploadLimit}, app), func(c *gin.Context) {
		body, err := io.ReadAll(c.Request.Body)
		if err != nil {
			_ = c.Error(err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"bytes": len(body)})
	})
	server := &http.Server{Addr: "localhost:3000", Handler: router, ReadHeaderTimeout: 10 * time.Second}
	log.Print("Open http://localhost:3000")
	return server.ListenAndServe()
}

func main() { log.Fatal(run()) }
