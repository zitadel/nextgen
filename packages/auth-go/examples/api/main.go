// Command api is an HTTP API that accepts Zitadel access tokens.
package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/config"
	"go.zitadel.com/auth/guard"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/resource"
)

func run() error {
	cfg, err := config.FromEnv(os.LookupEnv)
	if err != nil {
		return err
	}
	a, err := auth.New(cfg)
	if err != nil {
		return err
	}
	options := []resource.ZitadelResourceOption{resource.WithRoles("admin")}
	// The audience of the token when it is not the address of the API, for
	// example the ID of a Zitadel project.
	if audience := os.Getenv("API_AUDIENCE"); audience != "" {
		options = append(options, resource.WithAudiences(identifier.ZitadelAudience(audience)))
	}
	api, err := a.Resource(identifier.ZitadelResourceURL("http://localhost:3001"), options...)
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	mux.Handle("/.well-known/oauth-protected-resource", api.Document())
	mux.Handle("/orders", guard.Middleware(api.Guard())(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		caller, _ := resource.PrincipalFrom(r.Context())
		_, _ = fmt.Fprintf(w, "Orders of %s\n", caller.ID())
	})))
	server := &http.Server{Addr: "localhost:3001", Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	return server.ListenAndServe()
}

func main() { log.Fatal(run()) }
