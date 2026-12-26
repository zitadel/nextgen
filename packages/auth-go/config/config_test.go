package config_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"go.zitadel.com/auth/config"
	"go.zitadel.com/auth/failure"
)

func field(err error) string {
	if e, ok := errors.AsType[*failure.ZitadelAuthError](err); ok {
		return e.Field
	}
	return ""
}

func env(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) { v, ok := m[k]; return v, ok }
}

func full() map[string]string {
	return map[string]string{
		"ZITADEL_ISSUER": "https://id.example.com", "ZITADEL_CLIENT_ID": "app",
		"ZITADEL_REDIRECT_URL": "https://app.example.com/auth/callback",
		"ZITADEL_SECRET":       strings.Repeat("a", 32) + "," + strings.Repeat("b", 32),
		"ZITADEL_SESSION_IDLE": "60", "ZITADEL_SESSION_MAX": "120",
	}
}

func TestFromEnv(t *testing.T) {
	t.Parallel()
	c, err := config.FromEnv(env(full()))
	if err != nil || len(c.Secrets) != 2 || c.Lifetime.Max != 2*time.Minute || !c.ClientSecret.IsZero() {
		t.Fatal(c, err)
	}
	if err := c.ValidateWebLogin(); err != nil {
		t.Fatal(err)
	}
}

func TestFromEnvNamesTheVariable(t *testing.T) {
	t.Parallel()
	for name, value := range map[string]string{
		"ZITADEL_ISSUER": "", "ZITADEL_CLIENT_ID": "", "ZITADEL_CLIENT_SECRET": "",
		"ZITADEL_SESSION_IDLE": "x", "ZITADEL_SESSION_MAX": "0", "ZITADEL_SECRET": "a,,b",
	} {
		m := full()
		m[name] = value
		if _, err := config.FromEnv(env(m)); field(err) != name {
			t.Error(name, err)
		}
	}
}

func TestWithDefaults(t *testing.T) {
	t.Parallel()
	base := config.ZitadelAuthConfig{Issuer: "https://id.example.com", ClientID: "app"}
	c, err := base.WithDefaults()
	if err != nil || c.Leeway != time.Minute || c.DefaultReturnTo != "/" || c.MFAAcrValues[0] != "mfa" || c.WebLogin() {
		t.Fatal(c, err)
	}
	off := base
	off.Leeway = config.NoLeeway
	if c, _ := off.WithDefaults(); c.Leeway != 0 {
		t.Error("leeway", c.Leeway)
	}
	for want, change := range map[string]func(*config.ZitadelAuthConfig){
		"issuer":          func(c *config.ZitadelAuthConfig) { c.Issuer = "http://id.example.com" },
		"clientId":        func(c *config.ZitadelAuthConfig) { c.ClientID = "" },
		"leeway":          func(c *config.ZitadelAuthConfig) { c.Leeway = -time.Second },
		"defaultReturnTo": func(c *config.ZitadelAuthConfig) { c.DefaultReturnTo = "//evil.example" },
	} {
		bad := base
		change(&bad)
		if _, err := bad.WithDefaults(); field(err) != want {
			t.Error(want, err)
		}
	}
}

func TestValidateWebLogin(t *testing.T) {
	t.Parallel()
	for want, name := range map[string]string{"redirectUrl": "ZITADEL_REDIRECT_URL", "secrets": "ZITADEL_SECRET", "lifetime.idle": "ZITADEL_SESSION_IDLE", "lifetime.max": "ZITADEL_SESSION_MAX"} {
		m := full()
		delete(m, name)
		c, err := config.FromEnv(env(m))
		if err != nil {
			t.Fatal(err)
		}
		if err := c.ValidateWebLogin(); !errors.Is(err, failure.CodeConfigInvalid) || field(err) != want {
			t.Error(want, err)
		}
	}
}
