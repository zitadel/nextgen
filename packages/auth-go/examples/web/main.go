// Command web logs users in with Zitadel, protects pages and an API with guards,
// and answers each refusal with its own pages.
package main

import (
	"encoding/json"
	"fmt"
	"html"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/config"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/guard"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/permission"
	"go.zitadel.com/auth/resource"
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
	audience := identifier.ZitadelAudience(cfg.ClientID)
	readAPI, err := a.Resource("http://localhost:3000/api", resource.WithAudiences(audience), resource.WithScopes("todos:read"))
	if err != nil {
		return err
	}
	writeAPI, err := a.Resource("http://localhost:3000/api", resource.WithAudiences(audience), resource.WithScopes("todos:write"))
	if err != nil {
		return err
	}
	signedIn := a.Guards().Login()
	admin, err := a.Guards().Role("admin")
	if err != nil {
		return err
	}
	canRead, err := a.Guards().Permission(permission.Scope("todos:read"))
	if err != nil {
		return err
	}
	canWrite, err := a.Guards().Permission(permission.Scope("todos:write"))
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	mux.Handle("/auth/", a.Routes())
	mux.Handle("/", protect(signedIn, home))
	mux.Handle("/token", protect(signedIn, token))
	mux.Handle("/admin", protect(admin, adminPage))
	mux.Handle("/todos", protect(canRead, todosPage))
	mux.Handle("/todos/new", protect(canWrite, newTodoPage))
	mux.Handle("GET /api/todos", guard.Middleware(readAPI.Guard(), guard.WithErrorHandler(refused))(http.HandlerFunc(listTodos)))
	mux.Handle("POST /api/todos", guard.Middleware(writeAPI.Guard(), guard.WithErrorHandler(refused))(http.HandlerFunc(createTodo)))
	server := &http.Server{Addr: "localhost:3000", Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	return server.ListenAndServe()
}

func protect(g guard.ZitadelGuard, handler http.HandlerFunc) http.Handler {
	return guard.Middleware(g, guard.WithErrorHandler(refused))(handler)
}

func refused(w http.ResponseWriter, r *http.Request, refusal *guard.Refusal) {
	message := refusalMessage(refusal)
	if strings.HasPrefix(r.URL.Path, "/api/") {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(refusal.Status)
		_ = json.NewEncoder(w).Encode(map[string]any{"status": refusal.Status, "error": message})
		return
	}
	page(w, refusal.Status, http.StatusText(refusal.Status), "<p>"+html.EscapeString(message)+"</p>\n<p><a href=\"/\">Back to the start</a></p>")
}

func refusalMessage(refusal *guard.Refusal) string {
	switch {
	case strings.Contains(refusal.Header.Get("WWW-Authenticate"), "insufficient_scope"):
		return "Your token does not have the scope that this page needs."
	case refusal.Status == http.StatusUnauthorized:
		return "Sign in with a valid token to continue."
	case refusal.Status == http.StatusForbidden:
		return "Your account does not have the role or the scope that this page needs."
	default:
		return "The server could not check your access. Try again later."
	}
}

func page(w http.ResponseWriter, status int, title, body string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, "<!doctype html>\n<meta charset=\"utf-8\">\n<title>%s</title>\n<h1>%s</h1>\n%s\n", html.EscapeString(title), html.EscapeString(title), body)
}

func home(w http.ResponseWriter, r *http.Request) {
	s, _ := session.From(r.Context())
	page(w, http.StatusOK, "Signed in", "<p>Hello "+html.EscapeString(string(s.UserID))+".</p>\n"+
		"<ul>\n<li><a href=\"/todos\">Todos (needs the todos:read scope)</a></li>\n"+
		"<li><a href=\"/todos/new\">New todo (needs the todos:write scope)</a></li>\n"+
		"<li><a href=\"/admin\">Admin (needs the admin role)</a></li>\n"+
		"<li><a href=\"/token\">Access token, for curl</a></li>\n</ul>\n"+
		"<form method=\"post\" action=\"/auth/logout\"><button type=\"submit\">Sign out</button></form>")
}

func token(w http.ResponseWriter, r *http.Request) {
	s, _ := session.From(r.Context())
	value, err := s.AccessToken()
	if err != nil {
		http.Error(w, "no access token", http.StatusInternalServerError)
		return
	}
	_, _ = fmt.Fprintln(w, value.Reveal())
}

func adminPage(w http.ResponseWriter, r *http.Request) {
	page(w, http.StatusOK, "Admin", "<p>Only users with the admin role see this page.</p>")
}

func todosPage(w http.ResponseWriter, r *http.Request) {
	page(w, http.StatusOK, "Todos", "<p>Write the report.</p>\n<p>Review the pull request.</p>")
}

func newTodoPage(w http.ResponseWriter, r *http.Request) {
	page(w, http.StatusOK, "New todo", "<p>Only users with the todos:write scope see this page.</p>")
}

func listTodos(w http.ResponseWriter, r *http.Request) {
	caller, _ := resource.PrincipalFrom(r.Context())
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"owner": caller.ID(),
		"todos": []string{"Write the report", "Review the pull request"},
	})
}

func createTodo(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "created"})
}

func main() { log.Fatal(run()) }
