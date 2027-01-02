package ginspec_test

import (
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/config"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/dialect"
	ginauth "go.zitadel.com/auth/gin"
	"go.zitadel.com/auth/identifier"
)

const api = "https://orders.example.com"

type app struct {
	auth    *auth.ZitadelAuth
	url     string
	router  *gin.Engine
	browser *http.Client
}

// newApp starts a Gin application that logs in at one issuer of the mock server.
func newApp(t *testing.T, issuer string, opts ...auth.ZitadelOption) app {
	t.Helper()
	router := gin.New()
	web := httptest.NewServer(router)
	t.Cleanup(web.Close)
	secret, err := credential.NewSecret("test-client-secret")
	if err != nil {
		t.Fatal(err)
	}
	seal, _ := credential.NewSecret("0123456789abcdef0123456789abcdef")
	a, err := auth.New(config.ZitadelAuthConfig{
		Issuer: identifier.ZitadelIssuer(server + "/" + issuer), ClientID: "test-client", ClientSecret: secret,
		RedirectURL: web.URL + "/auth/callback", Secrets: []credential.ZitadelSecret{seal},
		Lifetime: config.ZitadelLifetime{Idle: time.Hour, Max: 2 * time.Hour},
	}, append([]auth.ZitadelOption{auth.WithDialect(dialect.NewV4())}, opts...)...)
	if err != nil {
		t.Fatal(err)
	}
	ginauth.Register(router, a)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return app{auth: a, url: web.URL, router: router, browser: &http.Client{Jar: jar, Transport: pageLoad{}}}
}

type pageLoad struct{}

func (pageLoad) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Accept", "text/html")
	return http.DefaultTransport.RoundTrip(r)
}

// whoami answers with the user of the session and their access token.
func whoami(c *gin.Context) {
	s, _ := ginauth.CurrentSession(c)
	token, err := s.AccessToken()
	if err != nil {
		c.String(http.StatusInternalServerError, err.Error())
		return
	}
	c.Header("X-Token", token.Reveal())
	c.String(http.StatusOK, string(s.UserID))
}

func (a app) get(t *testing.T, path string) (*http.Response, string) {
	t.Helper()
	res, err := a.browser.Get(a.url + path)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res, string(body)
}
