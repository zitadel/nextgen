package login_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"go.zitadel.com/auth/config"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/internal/vectors"
	"go.zitadel.com/auth/login"
	"net/url"
)

func TestParseReturnTo(t *testing.T) {
	t.Parallel()
	origin := mustURL(t, "https://app.example.com/auth/callback")
	for value, want := range map[string]string{
		"/orders?x=1#y":                 "/orders?x=1#y",
		"https://app.example.com/a":     "/a",
		"https://evil.example.com/a":    "",
		"http://app.example.com/a":      "",
		"//evil.example.com":            "",
		`/\evil.example.com`:            "",
		"/%2F%2Fevil":                   "",
		"javascript:alert(1)":           "",
		"/a\n":                          "",
		"\x20/a":                        "",
		"orders":                        "",
		"":                              "",
		"https://u@app.example.com/a":   "",
		"https://app.example.com//evil": "",
	} {
		got := ""
		if r, ok := login.ParseReturnTo(value, origin); ok {
			got = r.URL().String()
		}
		if got != want {
			t.Errorf("%q: %q, want %q", value, got, want)
		}
	}
}

func TestAttemptCookie(t *testing.T) {
	t.Parallel()
	secret, _ := credential.NewSecret(strings.Repeat("s", 32))
	sealer, err := credential.NewSealer([]credential.ZitadelSecret{secret})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1000, 0)
	jar, _ := login.NewAttemptCookie(sealer, func() time.Time { return now }, false)
	var list []login.ZitadelLoginAttempt
	for i := range 7 {
		list = append(list, login.ZitadelLoginAttempt{State: string(rune('a' + i)), CreatedAt: now.Unix()})
	}
	cookie, err := jar.Write(list)
	if err != nil || cookie.Name != login.AttemptName || !cookie.Secure || !cookie.HttpOnly {
		t.Fatal(cookie, err)
	}
	if got := jar.Read([]*http.Cookie{cookie}); len(got) != 5 || got[0].State != "c" {
		t.Fatal(got)
	}
	now = now.Add(11 * time.Minute)
	if got := jar.Read([]*http.Cookie{cookie}); len(got) != 0 {
		t.Fatal("expired", got)
	}
	if cleared, _ := jar.Write(nil); cleared.MaxAge >= 0 {
		t.Fatal(cleared)
	}
}

func TestReturnToVectors(t *testing.T) {
	t.Parallel()
	var v struct {
		Origin  string
		Safe    []struct{ Value, Path string }
		Refused []string
	}
	vectors.Load(t, "return_to.json", &v)
	origin, err := url.Parse(v.Origin)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range v.Safe {
		if got, ok := login.ParseReturnTo(c.Value, origin); !ok || got.URL().Path != c.Path {
			t.Error(c.Value, ok)
		}
	}
	for _, value := range v.Refused {
		if got, ok := login.ParseReturnTo(value, origin); ok {
			t.Errorf("%q accepted as %s", value, got.URL())
		}
	}
}

func TestAttemptVectors(t *testing.T) {
	t.Parallel()
	var v struct {
		Secret   string
		Payloads []struct {
			Name, Sealed string
			Now          int64
		}
	}
	vectors.Load(t, "cookie.json", &v)
	secret, _ := credential.NewSecret(v.Secret)
	opener, err := credential.NewSealer([]credential.ZitadelSecret{secret})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range v.Payloads {
		if p.Name != "login attempts" {
			continue
		}
		c, err := login.NewAttemptCookie(opener, func() time.Time { return time.Unix(p.Now, 0) }, false)
		if err != nil {
			t.Fatal(err)
		}
		list := c.Read([]*http.Cookie{{Name: login.AttemptName, Value: p.Sealed}})
		if len(list) != 1 || list[0].State != "state-1" || list[0].Verifier != "verifier-1" || !list[0].Assurance.MFA {
			t.Fatal(list)
		}
		return
	}
	t.Fatal("no attempt payload")
}

func TestResourceVectorAttempt(t *testing.T) {
	t.Parallel()
	var v struct {
		Secret   string
		Payloads []struct {
			Sealed string
			Now    int64
		}
	}
	vectors.Load(t, "resources.json", &v)
	secret, _ := credential.NewSecret(v.Secret)
	sealer, err := credential.NewSealer([]credential.ZitadelSecret{secret})
	if err != nil {
		t.Fatal(err)
	}
	p := v.Payloads[1]
	c, err := login.NewAttemptCookie(sealer, func() time.Time { return time.Unix(p.Now, 0) }, false)
	if err != nil {
		t.Fatal(err)
	}
	list := c.Read([]*http.Cookie{{Name: login.AttemptName, Value: p.Sealed}})
	if len(list) != 1 || len(list[0].Resources) != 2 || list[0].Projects["https://payroll.example.com"] != "287456" {
		t.Fatal(list)
	}
}

func TestLoginPageVectors(t *testing.T) {
	t.Parallel()
	var v struct {
		LoginRedirects []struct {
			Name, LoginPath, Request, Path string
			Options                        config.ZitadelSignInOptions
			Query                          map[string]string
		}
	}
	vectors.Load(t, "hosted.json", &v)
	for _, c := range v.LoginRedirects {
		request, err := url.Parse(c.Request)
		if err != nil {
			t.Fatal(err)
		}
		got := login.LoginPageURL(c.LoginPath, request, c.Options)
		want := url.Values{}
		for name, value := range c.Query {
			want.Set(name, value)
		}
		if got.Path != c.Path || got.Query().Encode() != want.Encode() || got.Host != "" {
			t.Error(c.Name, got)
		}
	}
}

func TestPendingSignInVectors(t *testing.T) {
	t.Parallel()
	var v struct {
		PendingSignIn struct{ Pending, None []string }
	}
	vectors.Load(t, "hosted.json", &v)
	for want, queries := range map[bool][]string{true: v.PendingSignIn.Pending, false: v.PendingSignIn.None} {
		for _, raw := range queries {
			q, err := url.ParseQuery(raw)
			if err != nil {
				t.Fatal(err)
			}
			if login.PendingSignIn(q) != want {
				t.Errorf("%q: not %v", raw, want)
			}
		}
	}
}
