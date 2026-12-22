// The Shop: a web app that draws its own login and keeps its users and
// sessions in Zitadel. Server-rendered, standard library only.
package main

import (
	"embed"
	"encoding/json"
	"html/template"
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/zitadel/nextgen/examples/login-poc/go/zitadel"
)

const (
	sessionCookie = "shop_session"
	// signInCookie remembers the sign-in in progress between two pages.
	signInCookie  = "shop_sign_in"
	passkeyCookie = "shop_passkey"
)

//go:embed templates static
var files embed.FS

var pages = template.Must(template.New("").Funcs(template.FuncMap{
	"json": func(value any) (string, error) {
		raw, err := json.Marshal(value)
		return string(raw), err
	},
}).ParseFS(files, "templates/*.html"))

// The Shop's own words for the refusals it expects.
var messages = map[string]string{
	"sign_in.refused":         "That email and password don't match.",
	"sign_up.closed":          "We're not taking new accounts right now.",
	"sign_up.captcha_refused": "Please confirm that you're human.",
	"user.already_exists":     "You already have an account. Sign in instead.",
}

type shop struct {
	zitadel *zitadel.Client
	siteKey string
	secure  bool
}

type page struct {
	Email, Error, SiteKey string
	Caller                *zitadel.Caller
	Step                  *zitadel.Step
	Passkey               *zitadel.Passkey
}

func main() {
	origin := env("APP_ORIGIN", "http://localhost:3000")
	client, err := zitadel.New(os.Getenv("ZITADEL_URL"), os.Getenv("ZITADEL_PROJECT_ID"), os.Getenv("ZITADEL_PROJECT_SECRET"), origin)
	if err != nil {
		log.Fatal(err)
	}
	s := &shop{zitadel: client, siteKey: os.Getenv("TURNSTILE_SITE_KEY"), secure: strings.HasPrefix(origin, "https://")}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.home)
	mux.HandleFunc("GET /sign-in", s.signInPage)
	mux.HandleFunc("POST /sign-in", s.signIn)
	mux.HandleFunc("POST /sign-in/passkey", s.signInWithPasskey)
	mux.HandleFunc("GET /sign-up", s.signUpPage)
	mux.HandleFunc("POST /sign-up", s.signUp)
	mux.HandleFunc("POST /sign-out", s.signOut)
	mux.HandleFunc("GET /passkey", s.passkeyPage)
	mux.HandleFunc("POST /passkey", s.savePasskey)
	mux.Handle("GET /static/", http.FileServerFS(files))

	addr := env("ADDR", "localhost:3000")
	log.Printf("the Shop runs on %s", origin)
	log.Fatal(http.ListenAndServe(addr, http.NewCrossOriginProtection().Handler(mux)))
}

func (s *shop) home(w http.ResponseWriter, r *http.Request) {
	caller, ok := s.caller(w, r)
	if ok {
		s.render(w, "home", page{Caller: caller})
	}
}

func (s *shop) signInPage(w http.ResponseWriter, r *http.Request) {
	step, err := s.zitadel.SignIn(r, "", "")
	if err != nil {
		s.fail(w, err)
		return
	}
	s.next(w, r, step, page{})
}

func (s *shop) signIn(w http.ResponseWriter, r *http.Request) {
	email := r.PostFormValue("email")
	step, err := s.zitadel.SignIn(r, email, r.PostFormValue("password"))
	if err != nil {
		s.retrySignIn(w, r, email, err)
		return
	}
	s.next(w, r, step, page{Email: email})
}

func (s *shop) signInWithPasskey(w http.ResponseWriter, r *http.Request) {
	step, err := s.zitadel.ContinueWithPasskey(r, cookie(r, signInCookie), r.PostFormValue("credential"))
	if err != nil {
		s.retrySignIn(w, r, "", err)
		return
	}
	s.next(w, r, step, page{})
}

// retrySignIn shows the form again with what went wrong, on a fresh sign-in.
func (s *shop) retrySignIn(w http.ResponseWriter, r *http.Request, email string, cause error) {
	message, known := messages[zitadel.Code(cause)]
	if !known {
		s.fail(w, cause)
		return
	}
	step, err := s.zitadel.SignIn(r, "", "")
	if err != nil {
		s.fail(w, err)
		return
	}
	s.next(w, r, step, page{Email: email, Error: message})
}

func (s *shop) signUpPage(w http.ResponseWriter, _ *http.Request) {
	s.render(w, "sign-up", page{SiteKey: s.siteKey})
}

func (s *shop) signUp(w http.ResponseWriter, r *http.Request) {
	email := r.PostFormValue("email")
	step, err := s.zitadel.SignUp(r, email, r.PostFormValue("password"), r.PostFormValue("cf-turnstile-response"))
	if err != nil {
		message, known := messages[zitadel.Code(err)]
		if zitadel.Code(err) == "user.password_policy_violation" {
			message, known = "Please choose a longer password.", true
		}
		if !known {
			s.fail(w, err)
			return
		}
		s.render(w, "sign-up", page{Email: email, Error: message, SiteKey: s.siteKey})
		return
	}
	s.next(w, r, step, page{})
}

// next signs the person in when the step is done, and otherwise shows what it
// still needs.
func (s *shop) next(w http.ResponseWriter, r *http.Request, step *zitadel.Step, p page) {
	if step.Done() {
		s.setCookie(w, sessionCookie, step.Session)
		s.setCookie(w, signInCookie, "")
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	s.setCookie(w, signInCookie, step.ID)
	p.Step, p.Passkey = step, step.Passkey
	if len(step.Missing) > 0 && step.Passkey != nil {
		s.render(w, "second-step", p)
		return
	}
	s.render(w, "sign-in", p)
}

func (s *shop) signOut(w http.ResponseWriter, r *http.Request) {
	caller, ok := s.caller(w, r)
	if !ok {
		return
	}
	if caller != nil {
		if err := s.zitadel.SignOut(r.Context(), caller); err != nil {
			s.fail(w, err)
			return
		}
	}
	s.setCookie(w, sessionCookie, "")
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *shop) passkeyPage(w http.ResponseWriter, r *http.Request) {
	caller, ok := s.caller(w, r)
	if !ok {
		return
	}
	if caller == nil {
		http.Redirect(w, r, "/sign-in", http.StatusSeeOther)
		return
	}
	id, prompt, err := s.zitadel.AddPasskey(r.Context(), caller)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.setCookie(w, passkeyCookie, id)
	s.render(w, "passkey", page{Caller: caller, Passkey: prompt})
}

func (s *shop) savePasskey(w http.ResponseWriter, r *http.Request) {
	caller, ok := s.caller(w, r)
	if !ok {
		return
	}
	if caller == nil {
		http.Redirect(w, r, "/sign-in", http.StatusSeeOther)
		return
	}
	if err := s.zitadel.SavePasskey(r.Context(), caller, cookie(r, passkeyCookie), r.PostFormValue("credential")); err != nil {
		s.fail(w, err)
		return
	}
	s.setCookie(w, passkeyCookie, "")
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// caller is who sent the request, nil for a visitor. It answers the request
// itself, and false, when Zitadel cannot say.
func (s *shop) caller(w http.ResponseWriter, r *http.Request) (*zitadel.Caller, bool) {
	caller, err := s.zitadel.Caller(r.Context(), cookie(r, sessionCookie))
	if err != nil {
		s.fail(w, err)
		return nil, false
	}
	return caller, true
}

func (s *shop) setCookie(w http.ResponseWriter, name, value string) {
	maxAge := 0
	if value == "" {
		maxAge = -1
	}
	http.SetCookie(w, &http.Cookie{
		Name: name, Value: value, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: s.secure, SameSite: http.SameSiteLaxMode,
	})
}

func (s *shop) render(w http.ResponseWriter, name string, p page) {
	w.Header().Set("Cache-Control", "no-store")
	if err := pages.ExecuteTemplate(w, name, p); err != nil {
		log.Print(err)
	}
}

func (s *shop) fail(w http.ResponseWriter, err error) {
	log.Print(err)
	http.Error(w, "Something went wrong. Please try again.", http.StatusBadGateway)
}

func cookie(r *http.Request, name string) string {
	c, err := r.Cookie(name)
	if err != nil {
		return ""
	}
	return c.Value
}

func env(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
