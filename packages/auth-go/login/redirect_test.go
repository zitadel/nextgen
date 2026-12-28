package login_test

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.zitadel.com/auth/config"
	"go.zitadel.com/auth/credential"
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
	v := struct{ Origin string }{
		Origin: "https://app.example.com/auth/callback",
	}
	origin, err := url.Parse(v.Origin)
	if err != nil {
		t.Fatal(err)
	}
	for i, c := range []struct{ Value, Path string }{
		{
			Value: "/",
			Path:  "/",
		},
		{
			Value: "/orders",
			Path:  "/orders",
		},
		{
			Value: "/orders?page=2#top",
			Path:  "/orders",
		},
		{
			Value: "https://app.example.com/orders",
			Path:  "/orders",
		},
	} {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			if got, ok := login.ParseReturnTo(c.Value, origin); !ok || got.URL().Path != c.Path {
				t.Error(c.Value, ok)
			}
		})
	}
	for _, value := range []string{
		"",
		"orders",
		"https://evil.example.com/",
		"//evil.com",
		"/\\evil.com",
		"\\\\evil.com",
		"/%5Cevil.com",
		"/\tevil.com",
		"/\n/evil.com",
		" /orders",
		"https://user@app.example.com/",
		"javascript:alert(1)",
		"http://app.example.com/orders",
		"/%2F%2Fevil.com",
	} {
		t.Run(value, func(t *testing.T) {
			if got, ok := login.ParseReturnTo(value, origin); ok {
				t.Errorf("%q accepted as %s", value, got.URL())
			}
		})
	}
}

func TestAttemptVectors(t *testing.T) {
	t.Parallel()
	v := struct{ Secret string }{
		Secret: "0123456789abcdef0123456789abcdef",
	}
	secret, _ := credential.NewSecret(v.Secret)
	opener, err := credential.NewSealer([]credential.ZitadelSecret{secret})
	if err != nil {
		t.Fatal(err)
	}
	type payload struct {
		Sealed string
		Now    int64
	}
	for _, p := range []payload{
		{
			Now:    1700000000,
			Sealed: "ATP4Vf3MobtzuxuSgz8KgEaUItiCIr8heDT2QtC-oSMqt1P_jFy5H_CQ3MPkUqcSq3AeGwYW_ZsDIUOrcpHwq6FFw4EaiDN2Xlu6kMFKU8wdaHti32TWxKfZce96n9_tH4rUrhwSOJS0Nfkl8ABODUzfeuBbUtEcQ6I7Un9qiS0ReiAPd6Gfq_W_nJr2K_XGMwu0sxDUPI0x-6-bOTpkIuQLYTQD1I-vQyrlP0iCyrDrW_VY7oRdU2XblKhIpp40seWWUauJcC5rihyl4hPr_dlB-8DYJzhbuxGWP1MPrFr1q49JUYu_lFtMgej9mVyi0RoN6ZtEM3iojsZX",
		},
	} {
		t.Run("login attempts", func(t *testing.T) {
			c, err := login.NewAttemptCookie(opener, func() time.Time { return time.Unix(p.Now, 0) }, false)
			if err != nil {
				t.Fatal(err)
			}
			list := c.Read([]*http.Cookie{{Name: login.AttemptName, Value: p.Sealed}})
			if len(list) != 1 || list[0].State != "state-1" || list[0].Verifier != "verifier-1" || !list[0].Assurance.MFA {
				t.Fatal(list)
			}
		})
	}
}

func TestResourceVectorAttempt(t *testing.T) {
	t.Parallel()
	v := struct{ Secret string }{
		Secret: "0123456789abcdef0123456789abcdef",
	}
	secret, _ := credential.NewSecret(v.Secret)
	sealer, err := credential.NewSealer([]credential.ZitadelSecret{secret})
	if err != nil {
		t.Fatal(err)
	}
	type payload struct {
		Sealed string
		Now    int64
	}
	for _, p := range []payload{
		{
			Now:    1700000000,
			Sealed: "AXLntN22yAsJZFqsj0AII_9vcfrxC6Xg0Ft1XGorCjxKz-zJKfpiqobwWJTOyPsowtLEYNU48lebUxwIOw6i4n8WbiHbEDfWO49acFeCisOMMXvulgPQbtrKe61KrCqUdcDGDHZd-0u2qHSSk015n25wul4jYrkodXEQ4rlHXcLG7hbt8X0CNJAdaIBRWAUn_8UHamKFvcyOiM0rpEQI4uS6tYwMJKBnCAcjXSyf4RWptSgrDQ-YiYsbQRh-qn_MGyz7eDWth1o0j9i6d0_rBCCxGy27_a07K5Hb1WyHxtlwJIF7IKp-0xwmFS1gOZj_rBTIjOamiokgqnsIRYfrhs2nkAqK39o",
		},
	} {
		t.Run("login attempts", func(t *testing.T) {
			c, err := login.NewAttemptCookie(sealer, func() time.Time { return time.Unix(p.Now, 0) }, false)
			if err != nil {
				t.Fatal(err)
			}
			list := c.Read([]*http.Cookie{{Name: login.AttemptName, Value: p.Sealed}})
			if len(list) != 1 || len(list[0].Resources) != 2 || list[0].Projects["https://payroll.example.com"] != "287456" {
				t.Fatal(list)
			}
		})
	}
}

func TestLoginPageVectors(t *testing.T) {
	t.Parallel()
	type redirectCase struct {
		Name, LoginPath, Request, Path string
		Options                        config.ZitadelSignInOptions
		Query                          map[string]string
	}
	for _, c := range []redirectCase{
		{
			Name:      "next holds the path and the query",
			LoginPath: "/login",
			Request:   "/reports?tab=open",
			Options:   config.ZitadelSignInOptions{},
			Path:      "/login",
			Query: map[string]string{
				"next": "/reports?tab=open",
			},
		},
		{
			Name:      "sign-in options go beside next",
			LoginPath: "/login",
			Request:   "/a",
			Options: config.ZitadelSignInOptions{
				AccountName: "ada@example.com",
				FlowPurpose: "reauth",
				TeamID:      "acme",
			},
			Path: "/login",
			Query: map[string]string{
				"next":         "/a",
				"account_name": "ada@example.com",
				"flow_purpose": "reauth",
				"team_id":      "acme",
			},
		},
		{
			Name:      "an earlier next is not nested",
			LoginPath: "/login",
			Request:   "/a?next=%2Fb&x=1",
			Options:   config.ZitadelSignInOptions{},
			Path:      "/login",
			Query: map[string]string{
				"next": "/a?x=1",
			},
		},
		{
			Name:      "the login path keeps its query but not its next",
			LoginPath: "/login?lang=de&next=%2Fz",
			Request:   "/a",
			Options:   config.ZitadelSignInOptions{},
			Path:      "/login",
			Query: map[string]string{
				"lang": "de",
				"next": "/a",
			},
		},
	} {
		t.Run(c.Name, func(t *testing.T) {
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
		})
	}
}

func TestPendingSignInVectors(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		raw  string
		want bool
	}{
		{raw: "auth_request=1", want: true},
		{raw: "flow=abc", want: true},
		{raw: "flow=", want: true},
		{raw: "flow_purpose=profiling", want: true},
		{raw: "flow_purpose=reauth", want: true},
		{raw: "flow_purpose=link_account", want: true},
		{raw: "", want: false},
		{raw: "flow_purpose=login", want: false},
		{raw: "flow_purpose=register", want: false},
		{raw: "flow_purpose=recovery", want: false},
		{raw: "next=%2Fa", want: false},
	} {
		t.Run(c.raw, func(t *testing.T) {
			q, err := url.ParseQuery(c.raw)
			if err != nil {
				t.Fatal(err)
			}
			if login.PendingSignIn(q) != c.want {
				t.Errorf("%q: not %v", c.raw, c.want)
			}
		})
	}
}

func TestParseReturnToNormalizesLikeABrowser(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		origin, value string
		accepted      bool
	}{
		{"https://app.example.com/cb", "/a/../b", true},
		{"https://app.example.com/cb", "///other.example.com/../..", false},
		{"https://app.example.com/cb", "https://app.example.com//other.example.com/../..", false},
		{"https://app.example.com/cb", "/.//evil.com", false},
		{"https://app.example.com/cb", "/..//evil.com", false},
		{"https://app.example.com/cb", "/a/..//evil.com", false},
		{"https://app.example.com/cb", "/%2e//evil.com", false},
		{"https://app.example.com/cb", "/a/%2E%2e//evil.com", false},
		{"https://app.example.com/cb", "/a/../%5Cevil.com", false},
		{"https://app.example.com/cb", "https://app.example.com/a/..//evil.com", false},
		{"https://app.example.com/cb", "https://app.example.com:443/a", true},
		{"https://app.example.com/cb", "https://app.example.com:443", true},
		{"https://app.example.com:443/cb", "https://app.example.com/a", true},
		{"http://app.example.com/cb", "http://app.example.com:80/a", true},
		{"https://app.example.com/cb", "https://app.example.com:80/a", false},
		{"https://app.example.com/cb", "https://app.example.com:8443/a", false},
	} {
		if _, ok := login.ParseReturnTo(c.value, mustURL(t, c.origin)); ok != c.accepted {
			t.Errorf("%q from %s: %v", c.value, c.origin, ok)
		}
	}
}
