// Command hosted is a web application with the hosted login of Zitadel.
package main

import (
	"cmp"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/config"
	"go.zitadel.com/auth/guard"
	"go.zitadel.com/auth/session"
)

// The login page loads the web component, which talks to Zitadel through the
// proxy of the library.
const loginPage = `<!doctype html>
<meta charset="utf-8">
<title>Sign in</title>
<script type="module" src="https://cdn.jsdelivr.net/npm/@zitadel/components"></script>
<zitadel-login variant="page" proxy-path="/__nextgen" project-id="%s"></zitadel-login>
`

func run() error {
	cfg, err := config.FromEnv(os.LookupEnv)
	if err != nil {
		return err
	}
	a, err := auth.New(cfg)
	if err != nil {
		return err
	}
	signedOut, err := a.Guards().SignedOut("/")
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	for _, pattern := range a.RoutePatterns() {
		mux.Handle(pattern, a.Routes())
	}
	mux.Handle("GET /login", guard.Middleware(signedOut)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprintf(w, loginPage, a.Config().ProjectID)
	})))
	mux.Handle("GET /{$}", guard.Middleware(a.Guards().Login())(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s, _ := session.From(r.Context())
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = fmt.Fprintf(w, "Hello %s\n", cmp.Or(s.Display, s.Identifier, string(s.UserID)))
	})))
	server := &http.Server{Addr: "localhost:3000", Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	return server.ListenAndServe()
}

func main() { log.Fatal(run()) }
