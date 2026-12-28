// Package config holds the settings of the library, read once and never changed.
package config

import (
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/internal/fail"
	"go.zitadel.com/auth/internal/wire"
)

// DefaultLeeway is the accepted clock difference.
const DefaultLeeway = time.Minute

// maxLeeway keeps expired tokens from being accepted for long.
const maxLeeway = 5 * time.Minute

// NoLeeway turns the leeway off.
const NoLeeway = time.Duration(-1)

// DefaultLoginPath is the login page of the application in hosted mode.
const DefaultLoginPath = "/login"

// DefaultProxyTimeout is the time limit of a call of the hosted mode.
const DefaultProxyTimeout = 5 * time.Second

// ZitadelSignInOptions go on the login page of the hosted mode.
type ZitadelSignInOptions struct {
	// AccountName prefills the account.
	AccountName string
	// FlowPurpose is one of login, register, recovery, profiling, reauth and
	// link_account.
	FlowPurpose string
	// TeamID signs in to this team.
	TeamID string
}

func plain(value string, limit int) bool {
	return utf8.RuneCountInString(value) <= limit &&
		!strings.ContainsFunc(value, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) })
}

// Validate checks the values that are set.
func (o ZitadelSignInOptions) Validate() error {
	switch {
	case o.FlowPurpose != "" && !slices.Contains([]string{"login", "register", "recovery", "profiling", "reauth", "link_account"}, o.FlowPurpose):
		return fail.ConfigInvalid("flowPurpose")
	case !plain(o.AccountName, 254):
		return fail.ConfigInvalid("accountName")
	case !plain(o.TeamID, 128):
		return fail.ConfigInvalid("teamId")
	}
	return nil
}

// ParseLocalPath accepts a path of this site, with or without a query: it starts
// with one slash and has no backslash, control character, empty segment or dot
// segment. It returns the value as it is.
func ParseLocalPath(value string) (string, bool) {
	if !strings.HasPrefix(value, "/") || strings.HasPrefix(value, "//") || !utf8.ValidString(value) ||
		strings.ContainsFunc(value, func(r rune) bool { return r == '\\' || r <= 0x1f || r == 0x7f }) {
		return "", false
	}
	path, _, _ := strings.Cut(value, "#")
	path, _, _ = strings.Cut(path, "?")
	segments := strings.Split(path[1:], "/")
	for i, segment := range segments {
		segment = strings.ReplaceAll(strings.ToLower(segment), "%2e", ".")
		if segment == "." || segment == ".." || segment == "" && i != len(segments)-1 {
			return "", false
		}
	}
	return value, true
}

// ZitadelLifetime is how long a login lives.
type ZitadelLifetime struct {
	// Idle is the longest time between two requests.
	Idle time.Duration
	// Max is the longest life of a session.
	Max time.Duration
}

// Validate needs both values, with Idle not longer than Max.
func (l ZitadelLifetime) Validate() error {
	switch {
	case l.Idle <= 0:
		return fail.ConfigInvalid("lifetime.idle")
	case l.Max <= 0 || l.Max < l.Idle:
		return fail.ConfigInvalid("lifetime.max")
	}
	return nil
}

// ZitadelAuthConfig holds all plain settings.
type ZitadelAuthConfig struct {
	Issuer       identifier.ZitadelIssuer
	ClientID     identifier.ZitadelClientID
	ClientSecret credential.ZitadelSecret
	// RedirectURL is the public address of the callback route. It is required
	// for web login.
	RedirectURL string
	// Secrets seal cookies and cached tokens. The first one encrypts.
	Secrets         []credential.ZitadelSecret
	Lifetime        ZitadelLifetime
	Scopes          []identifier.ZitadelScope
	DefaultReturnTo string
	// Leeway is the accepted clock difference, at most 5 minutes. Zero means DefaultLeeway.
	Leeway time.Duration
	// Timeout is the time limit of each call. Zero means ten seconds.
	Timeout time.Duration
	// MFAAcrValues are the acr values that count as two factors. Nil means mfa.
	MFAAcrValues []string

	// ProjectID and ProjectSecret select the hosted mode, in which the login
	// runs in the web components of Zitadel and Issuer is the address of the
	// server. They need no client.
	ProjectID     identifier.ZitadelProjectID
	ProjectSecret credential.ZitadelSecret
	// LoginPath is the login page of the application in hosted mode. Empty
	// means /login.
	LoginPath string
	// SignIn goes on the login page of each redirect of a guard.
	SignIn ZitadelSignInOptions
	// TrustForwardedHeaders reads X-Forwarded-Host, -Proto and -For. Set it
	// only behind a proxy that writes them.
	TrustForwardedHeaders bool
	// ProxyTimeout is the time limit of each call of the hosted mode. Zero
	// means five seconds.
	ProxyTimeout time.Duration
}

// Hosted reports whether the settings are those of the hosted mode.
func (c ZitadelAuthConfig) Hosted() bool { return c.ClientID == "" && c.ProjectID != "" }

// WithDefaults validates the settings that every application needs and returns
// a copy that shares no slice with the input.
func (c ZitadelAuthConfig) WithDefaults() (ZitadelAuthConfig, error) {
	issuer, err := url.Parse(string(c.Issuer))
	if err != nil || !wire.Secure(issuer) || issuer.User != nil || issuer.RawQuery != "" || issuer.Fragment != "" {
		return c, fail.ConfigInvalid("issuer")
	}
	switch {
	case c.Hosted() && c.ProjectSecret.IsZero():
		return c, fail.ConfigInvalid("projectSecret")
	case !c.Hosted() && c.ClientID == "":
		return c, fail.ConfigInvalid("clientId")
	}
	if c.LoginPath == "" {
		c.LoginPath = DefaultLoginPath
	}
	if _, ok := ParseLocalPath(c.LoginPath); !ok {
		return c, fail.ConfigInvalid("loginPath")
	}
	if err := c.SignIn.Validate(); err != nil {
		return c, err
	}
	switch {
	case c.ProxyTimeout == 0:
		c.ProxyTimeout = DefaultProxyTimeout
	case c.ProxyTimeout < 0:
		return c, fail.ConfigInvalid("proxyTimeout")
	}
	if c.MFAAcrValues == nil {
		c.MFAAcrValues = []string{"mfa"}
	}
	switch {
	case c.Leeway == 0:
		c.Leeway = DefaultLeeway
	case c.Leeway == NoLeeway:
		c.Leeway = 0
	case c.Leeway < 0 || c.Leeway > maxLeeway:
		return c, fail.ConfigInvalid("leeway")
	}
	if c.DefaultReturnTo == "" {
		c.DefaultReturnTo = "/"
	}
	if !strings.HasPrefix(c.DefaultReturnTo, "/") || strings.HasPrefix(c.DefaultReturnTo, "//") || strings.Contains(c.DefaultReturnTo, `\`) {
		return c, fail.ConfigInvalid("defaultReturnTo")
	}
	if c.MFAAcrValues == nil {
		c.MFAAcrValues = []string{"mfa"}
	}
	c.Secrets = slices.Clone(c.Secrets)
	c.Scopes = slices.Clone(c.Scopes)
	c.MFAAcrValues = slices.Clone(c.MFAAcrValues)
	return c, nil
}

// WebLogin reports whether any setting of web login is present.
func (c ZitadelAuthConfig) WebLogin() bool {
	return c.RedirectURL != "" || len(c.Secrets) > 0 || c.Lifetime != ZitadelLifetime{}
}

// ValidateWebLogin checks the settings that web login needs.
func (c ZitadelAuthConfig) ValidateWebLogin() error {
	u, err := url.Parse(c.RedirectURL)
	if c.RedirectURL == "" || err != nil || !wire.Secure(u) || u.Fragment != "" {
		return fail.ConfigInvalid("redirectUrl")
	}
	if _, err := credential.NewSealer(c.Secrets); err != nil {
		return err
	}
	return c.Lifetime.Validate()
}

// FromEnv reads the ZITADEL_ variables, such as with os.LookupEnv.
func FromEnv(lookup func(string) (string, bool)) (ZitadelAuthConfig, error) {
	var c ZitadelAuthConfig
	required := func(name string) (string, error) {
		v, ok := lookup(name)
		if !ok || v == "" {
			return "", fail.ConfigInvalid(name)
		}
		return v, nil
	}
	// Without a client ID, a project ID selects the hosted mode.
	if id, _ := lookup("ZITADEL_CLIENT_ID"); id == "" {
		if project, _ := lookup("ZITADEL_PROJECT_ID"); project != "" {
			return hostedFromEnv(required, identifier.ZitadelProjectID(project))
		}
	}
	issuer, err := required("ZITADEL_ISSUER")
	if err != nil {
		return c, err
	}
	client, err := required("ZITADEL_CLIENT_ID")
	if err != nil {
		return c, err
	}
	c.Issuer, c.ClientID = identifier.ZitadelIssuer(issuer), identifier.ZitadelClientID(client)
	if v, ok := lookup("ZITADEL_CLIENT_SECRET"); ok {
		if c.ClientSecret, err = credential.NewSecret(v); err != nil {
			return c, fail.ConfigInvalid("ZITADEL_CLIENT_SECRET")
		}
	}
	c.RedirectURL, _ = lookup("ZITADEL_REDIRECT_URL")
	if v, ok := lookup("ZITADEL_SECRET"); ok {
		for part := range strings.SplitSeq(v, ",") {
			s, err := credential.NewSecret(strings.TrimSpace(part))
			if err != nil {
				return c, fail.ConfigInvalid("ZITADEL_SECRET")
			}
			c.Secrets = append(c.Secrets, s)
		}
	}
	for name, target := range map[string]*time.Duration{"ZITADEL_SESSION_IDLE": &c.Lifetime.Idle, "ZITADEL_SESSION_MAX": &c.Lifetime.Max} {
		v, ok := lookup(name)
		if !ok {
			continue
		}
		seconds, err := strconv.ParseInt(v, 10, 32)
		if err != nil || seconds <= 0 || strconv.FormatInt(seconds, 10) != v {
			return c, fail.ConfigInvalid(name)
		}
		*target = time.Duration(seconds) * time.Second
	}
	return c, nil
}

func hostedFromEnv(required func(string) (string, error), project identifier.ZitadelProjectID) (ZitadelAuthConfig, error) {
	c := ZitadelAuthConfig{ProjectID: project}
	address, err := required("ZITADEL_URL")
	if err != nil {
		return c, err
	}
	secret, err := required("ZITADEL_PROJECT_SECRET")
	if err != nil {
		return c, err
	}
	c.Issuer = identifier.ZitadelIssuer(address)
	if c.ProjectSecret, err = credential.NewSecret(secret); err != nil {
		return c, fail.ConfigInvalid("ZITADEL_PROJECT_SECRET")
	}
	return c, nil
}
