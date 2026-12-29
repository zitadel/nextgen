package config_test

import (
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.zitadel.com/auth/config"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/identifier"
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

func TestReadsEveryVariable(t *testing.T) {
	t.Parallel()
	c, err := config.FromEnv(env(full()))
	if err != nil || len(c.Secrets) != 2 || c.Lifetime.Idle != time.Minute || c.Lifetime.Max != 2*time.Minute || !c.ClientSecret.IsZero() {
		t.Fatal(c, err)
	}
}

func TestNeedsOnlyTwoVariablesWithoutWebLogin(t *testing.T) {
	t.Parallel()
	c, err := config.FromEnv(env(map[string]string{"ZITADEL_ISSUER": "https://id.example.com", "ZITADEL_CLIENT_ID": "app"}))
	if err != nil || c.RedirectURL != "" {
		t.Fatal(c, err)
	}
}


func TestNamesTheWrongVariableSetTo(t *testing.T) {
	t.Parallel()
	for name, value := range map[string]string{
		"ZITADEL_ISSUER": "", "ZITADEL_SESSION_IDLE": "x", "ZITADEL_SESSION_MAX": "0", "ZITADEL_SECRET": "a,,b",
	} {
		m := full()
		m[name] = value
		if _, err := config.FromEnv(env(m)); field(err) != name {
			t.Error(name, err)
		}
	}
}

func TestRefusesASecretThatIsSetButEmpty(t *testing.T) {
	t.Parallel()
	m := full()
	m["ZITADEL_CLIENT_SECRET"] = ""
	if _, err := config.FromEnv(env(m)); field(err) != "ZITADEL_CLIENT_SECRET" {
		t.Error(err)
	}
}

func TestNamesTheMissingVariable(t *testing.T) {
	t.Parallel()
	m := full()
	delete(m, "ZITADEL_ISSUER")
	if _, err := config.FromEnv(env(m)); field(err) != "ZITADEL_ISSUER" {
		t.Error(err)
	}
	for _, name := range []string{"ZITADEL_URL", "ZITADEL_PROJECT_SECRET"} {
		h := hostedEnv()
		delete(h, name)
		if _, err := config.FromEnv(env(h)); field(err) != name {
			t.Error(name, err)
		}
	}
}

func TestFromEnvRefusesASignOrALeadingZeroInSeconds(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"ZITADEL_SESSION_IDLE", "ZITADEL_SESSION_MAX"} {
		for _, value := range []string{"+900", "0900", "-900", " 900"} {
			m := full()
			m[name] = value
			if _, err := config.FromEnv(env(m)); field(err) != name {
				t.Error(name, value, err)
			}
		}
	}
}


func TestFillsTheLeewayAndTheReturnAddress(t *testing.T) {
	t.Parallel()
	base := config.ZitadelAuthConfig{Issuer: "https://id.example.com", ClientID: "app"}
	c, err := base.WithDefaults()
	if err != nil || c.Leeway != time.Minute || c.DefaultReturnTo != "/" || c.MFAAcrValues[0] != "mfa" || c.WebLogin() {
		t.Fatal(c, err)
	}
}

func TestKeepsALeewayOf0(t *testing.T) {
	t.Parallel()
	base := config.ZitadelAuthConfig{Issuer: "https://id.example.com", ClientID: "app"}
	off := base
	off.Leeway = config.NoLeeway
	if c, _ := off.WithDefaults(); c.Leeway != 0 {
		t.Error("leeway", c.Leeway)
	}
}

func TestKeepsALeewayOf5Minutes(t *testing.T) {
	t.Parallel()
	base := config.ZitadelAuthConfig{Issuer: "https://id.example.com", ClientID: "app"}
	most := base
	most.Leeway = 5 * time.Minute
	if c, err := most.WithDefaults(); err != nil || c.Leeway != 5*time.Minute {
		t.Error("leeway", c.Leeway, err)
	}
}

func TestRefusesAWrongSetting(t *testing.T) {
	t.Parallel()
	base := config.ZitadelAuthConfig{Issuer: "https://id.example.com", ClientID: "app"}
	most := base
	most.Leeway = 5*time.Minute + time.Nanosecond
	if _, err := most.WithDefaults(); field(err) != "leeway" {
		t.Error("leeway", err)
	}
	for want, change := range map[string]func(*config.ZitadelAuthConfig){
		"issuer":          func(c *config.ZitadelAuthConfig) { c.Issuer = "http://id.example.com" },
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

func TestWithDefaultsRefusesUserInfoInTheIssuer(t *testing.T) {
	t.Parallel()
	for _, issuer := range []identifier.ZitadelIssuer{"https://user:s3cret@id.example.com", "https://user@id.example.com"} {
		_, err := config.ZitadelAuthConfig{Issuer: issuer, ClientID: "app"}.WithDefaults()
		if field(err) != "issuer" || strings.Contains(err.Error(), "s3cret") {
			t.Error(err)
		}
	}
}

func TestRefusesAMissingSetting(t *testing.T) {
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

func hostedEnv() map[string]string {
	return map[string]string{
		"ZITADEL_URL": "https://id.example.com", "ZITADEL_PROJECT_ID": "abc", "ZITADEL_PROJECT_SECRET": "s",
	}
}


func TestReadsTheThreeVariables(t *testing.T) {
	t.Parallel()
	c, err := config.FromEnv(env(hostedEnv()))
	if err != nil || !c.Hosted() || c.Issuer != "https://id.example.com" || c.ProjectID != "abc" || c.ProjectSecret.IsZero() {
		t.Fatal(c, err)
	}
}

func TestNeedsNoClientIDToCheckTokens(t *testing.T) {
	t.Parallel()
	c, err := config.ZitadelAuthConfig{Issuer: "https://id.example.com"}.WithDefaults()
	if err != nil || c.Hosted() || c.ClientID != "" {
		t.Fatal(c, err)
	}
	m := full()
	delete(m, "ZITADEL_CLIENT_ID")
	c, err = config.FromEnv(env(m))
	if err != nil || c.ClientID != "" {
		t.Fatal(c, err)
	}
}

func TestStaysInTheOIDCModeWithAProjectID(t *testing.T) {
	t.Parallel()
	m := full()
	m["ZITADEL_PROJECT_ID"] = "abc"
	c, err := config.FromEnv(env(m))
	if err != nil || c.Hosted() || c.Issuer != "https://id.example.com" || c.ClientID != "app" {
		t.Fatal(c, err)
	}
}


func TestFillsTheLoginPageAndTheTimeLimit(t *testing.T) {
	t.Parallel()
	c, err := config.FromEnv(env(hostedEnv()))
	if err != nil {
		t.Fatal(err)
	}
	c, err = c.WithDefaults()
	if err != nil || c.LoginPath != "/login" || c.ProxyTimeout != 5*time.Second || c.TrustForwardedHeaders {
		t.Fatal(c, err)
	}
}

func TestRefusesAWrongSettingForHosted(t *testing.T) {
	t.Parallel()
	c, err := config.FromEnv(env(hostedEnv()))
	if err != nil {
		t.Fatal(err)
	}
	c, err = c.WithDefaults()
	if err != nil {
		t.Fatal(err)
	}
	for want, change := range map[string]func(*config.ZitadelAuthConfig){
		"projectSecret": func(c *config.ZitadelAuthConfig) { c.ProjectSecret = credential.ZitadelSecret{} },
		"proxyTimeout":  func(c *config.ZitadelAuthConfig) { c.ProxyTimeout = -time.Second },
		"flowPurpose":   func(c *config.ZitadelAuthConfig) { c.SignIn.FlowPurpose = "other" },
	} {
		bad := c
		change(&bad)
		if _, err := bad.WithDefaults(); field(err) != want {
			t.Error(want, err)
		}
	}
}

func TestAcceptsALoginPath(t *testing.T) {
	t.Parallel()
	base := config.ZitadelAuthConfig{Issuer: "https://id.example.com", ClientID: "app"}
	for _, path := range []string{
		"/login",
		"/auth/sign-in",
		"/login/",
		"/login?lang=de",
		"/a.b/login",
	} {
		t.Run(path, func(t *testing.T) {
			c := base
			c.LoginPath = path
			if _, err := c.WithDefaults(); err != nil {
				t.Errorf("%q: %v", path, err)
			}
		})
	}
}

func TestRefusesALoginPath(t *testing.T) {
	t.Parallel()
	base := config.ZitadelAuthConfig{Issuer: "https://id.example.com", ClientID: "app"}
	for _, path := range []string{
		"",
		"login",
		"//evil.example",
		"https://evil.example/login",
		"/\\evil.example",
		"/a//b",
		"/../admin",
		"/a/%2e%2e/b",
		"/./login",
		"/\tlogin",
		"/log\nin",
	} {
		t.Run(path, func(t *testing.T) {
			c := base
			c.LoginPath = path
			if path == "" {
				// Empty means the default.
				if got, err := c.WithDefaults(); err != nil || got.LoginPath == "" {
					t.Errorf("no default: %v", err)
				}
				return
			}
			if _, err := c.WithDefaults(); field(err) != "loginPath" {
				t.Errorf("%q: %v", path, err)
			}
			if _, ok := config.ParseLocalPath(path); ok {
				t.Errorf("%q is accepted", path)
			}
		})
	}
}

func TestAcceptsSignInOptions(t *testing.T) {
	t.Parallel()
	for i, o := range []config.ZitadelSignInOptions{
		{},
		{
			AccountName: "ada@example.com",
			FlowPurpose: "reauth",
			TeamID:      "acme",
		},
		{
			FlowPurpose: "link_account",
		},
	} {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			if err := o.Validate(); err != nil {
				t.Error(o, err)
			}
		})
	}
}

func TestRefusesSignInOptions(t *testing.T) {
	t.Parallel()
	for i, o := range []config.ZitadelSignInOptions{
		{
			FlowPurpose: "other",
		},
		{
			AccountName: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		},
		{
			AccountName: "a\u0000b",
		},
		{
			AccountName: "a\u202eb",
		},
		{
			TeamID: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		},
		{
			TeamID: "a\nb",
		},
	} {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			if err := o.Validate(); !errors.Is(err, failure.CodeConfigInvalid) {
				t.Error(o, err)
			}
		})
	}
}

func TestRefusesAWrongSettingForWebLogin(t *testing.T) {
	t.Parallel()
	short, _ := credential.NewSecret("short")
	for _, c := range []struct {
		field  string
		change func(*config.ZitadelAuthConfig)
	}{
		{"redirectUrl", func(c *config.ZitadelAuthConfig) { c.RedirectURL = "http://app.example.com/auth/callback" }},
		{"redirectUrl", func(c *config.ZitadelAuthConfig) { c.RedirectURL = "https://app.example.com/auth/callback#part" }},
		{"secrets", func(c *config.ZitadelAuthConfig) { c.Secrets = []credential.ZitadelSecret{short} }},
		{"lifetime.max", func(c *config.ZitadelAuthConfig) {
			c.Lifetime = config.ZitadelLifetime{Idle: 10 * time.Second, Max: 5 * time.Second}
		}},
	} {
		cfg, err := config.FromEnv(env(full()))
		if err != nil {
			t.Fatal(err)
		}
		c.change(&cfg)
		if err := cfg.ValidateWebLogin(); !errors.Is(err, failure.CodeConfigInvalid) || field(err) != c.field {
			t.Error(c.field, err)
		}
	}
}

func TestWithDefaultsKeepsAnAtSignInTheIssuerPath(t *testing.T) {
	t.Parallel()
	c, err := config.ZitadelAuthConfig{Issuer: "https://id.example.com/@x", ClientID: "app"}.WithDefaults()
	if err != nil || c.Issuer != "https://id.example.com/@x" {
		t.Fatal(c.Issuer, err)
	}
}

func TestNeedsNoWebSecretWithARedirectAddress(t *testing.T) {
	t.Parallel()
	c, err := config.FromEnv(env(hostedEnv()))
	if err != nil {
		t.Fatal(err)
	}
	c.RedirectURL = "https://app.example.com/auth/callback"
	if _, err := c.WithDefaults(); err != nil {
		t.Fatal(err)
	}
}

func TestRefusesAnIdleTimeOf0(t *testing.T) {
	t.Parallel()
	cfg, err := config.FromEnv(env(full()))
	if err != nil {
		t.Fatal(err)
	}
	cfg.Lifetime = config.ZitadelLifetime{Idle: 0, Max: 5 * time.Second}
	if err := cfg.ValidateWebLogin(); field(err) != "lifetime.idle" {
		t.Error(err)
	}
}

func TestAcceptsCompleteWebSettings(t *testing.T) {
	t.Parallel()
	c, err := config.FromEnv(env(full()))
	if err != nil {
		t.Fatal(err)
	}
	if err := c.ValidateWebLogin(); err != nil {
		t.Fatal(err)
	}
}
