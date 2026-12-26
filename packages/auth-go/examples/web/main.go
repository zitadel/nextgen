// Command web logs users in with Zitadel and shows a protected page.
package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/config"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/guard"
	"go.zitadel.com/auth/session"
)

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
	mux := http.NewServeMux()
	mux.Handle("/auth/", a.Routes())
	mux.Handle("/", guard.Middleware(a.Guards().Login())(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s, _ := session.From(r.Context())
		_, _ = fmt.Fprintf(w, "Hello %s\n", s.UserID)
	})))
	// For the local try only: it shows the access token, so that you can call
	// the API and the MCP server with curl. Do not copy it into a real app.
	mux.Handle("/token", guard.Middleware(a.Guards().Login())(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s, _ := session.From(r.Context())
		token, err := s.AccessToken()
		if err != nil {
			http.Error(w, "no access token", http.StatusInternalServerError)
			return
		}
		_, _ = fmt.Fprintln(w, token.Reveal())
	})))
	server := &http.Server{Addr: "localhost:3000", Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	return server.ListenAndServe()
}

func main() { log.Fatal(run()) }
