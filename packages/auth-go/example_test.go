package auth_test

import (
	"fmt"
	"net/http"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/config"
	"go.zitadel.com/auth/guard"
	"go.zitadel.com/auth/session"
)

// A web application logs users in and protects a route.
func Example_web() {
	a, err := auth.New(config.ZitadelAuthConfig{Issuer: "https://zitadel.example.com", ClientID: "app"})
	if err != nil {
		fmt.Println(err)
		return
	}
	mux := http.NewServeMux()
	mux.Handle("/orders", guard.Middleware(a.Guards().Login())(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s, _ := session.From(r.Context())
		fmt.Fprintln(w, s.UserID)
	})))
	fmt.Println("ready")
	// Output: ready
}

// An API checks access tokens.
func Example_api() {
	a, err := auth.New(config.ZitadelAuthConfig{Issuer: "https://zitadel.example.com", ClientID: "api"})
	if err != nil {
		fmt.Println(err)
		return
	}
	api, err := a.Resource("https://api.example.com")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(api.MetadataURL())
	// Output: https://api.example.com/.well-known/oauth-protected-resource
}
