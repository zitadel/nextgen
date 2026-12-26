// Package config holds the settings of the library, read once and never changed.
package config

import (
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/internal/wire"
)

// DefaultLeeway is the accepted clock difference.
const DefaultLeeway = time.Minute

// NoLeeway turns the leeway off.
const NoLeeway = time.Duration(-1)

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
		return failure.ConfigInvalid("lifetime.idle")
	case l.Max <= 0 || l.Max < l.Idle:
		return failure.ConfigInvalid("lifetime.max")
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
	// Leeway is the accepted clock difference. Zero means DefaultLeeway.
	Leeway time.Duration
	// Timeout is the time limit of each call. Zero means ten seconds.
	Timeout time.Duration
	// MFAAcrValues are the acr values that count as two factors. Nil means mfa.
	MFAAcrValues []string
}

// WithDefaults validates the settings that every application needs and returns
// a copy that shares no slice with the input.
func (c ZitadelAuthConfig) WithDefaults() (ZitadelAuthConfig, error) {
	issuer, err := url.Parse(string(c.Issuer))
	if err != nil || !wire.Secure(issuer) || issuer.RawQuery != "" || issuer.Fragment != "" {
		return c, failure.ConfigInvalid("issuer")
	}
	if c.ClientID == "" {
		return c, failure.ConfigInvalid("clientId")
	}
	if c.MFAAcrValues == nil {
		c.MFAAcrValues = []string{"mfa"}
	}
	switch {
	case c.Leeway == 0:
		c.Leeway = DefaultLeeway
	case c.Leeway == NoLeeway:
		c.Leeway = 0
	case c.Leeway < 0:
		return c, failure.ConfigInvalid("leeway")
	}
	if c.DefaultReturnTo == "" {
		c.DefaultReturnTo = "/"
	}
	if !strings.HasPrefix(c.DefaultReturnTo, "/") || strings.HasPrefix(c.DefaultReturnTo, "//") || strings.Contains(c.DefaultReturnTo, `\`) {
		return c, failure.ConfigInvalid("defaultReturnTo")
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
		return failure.ConfigInvalid("redirectUrl")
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
			return "", failure.ConfigInvalid(name)
		}
		return v, nil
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
			return c, failure.ConfigInvalid("ZITADEL_CLIENT_SECRET")
		}
	}
	c.RedirectURL, _ = lookup("ZITADEL_REDIRECT_URL")
	if v, ok := lookup("ZITADEL_SECRET"); ok {
		for part := range strings.SplitSeq(v, ",") {
			s, err := credential.NewSecret(strings.TrimSpace(part))
			if err != nil {
				return c, failure.ConfigInvalid("ZITADEL_SECRET")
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
		if err != nil || seconds <= 0 {
			return c, failure.ConfigInvalid(name)
		}
		*target = time.Duration(seconds) * time.Second
	}
	return c, nil
}
