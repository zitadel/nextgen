package oauth

import (
	"net/url"
	"strings"
)

// EndpointURLs are the absolute endpoint URLs of one issuer, as its
// metadata names them.
type EndpointURLs struct {
	Authorization string
	Token         string
	Revocation    string
	JWKS          string
	Userinfo      string
	EndSession    string
}

// EndpointFactory builds the endpoint URLs of an issuer. The endpoints a
// browser visits, authorization and end session, are under the issuer: the
// app proxy rewrites them onto the project ID path. The ones a client calls
// from its back channel, token, revocation, JWKS and userinfo, are on the
// server's own public base, at the same project ID path under its path, so
// that no proxy sits in between and no forwarded header is needed. On a
// project's custom domain all of them are on that domain, under Prefix.
type EndpointFactory struct {
	publicBase *url.URL
}

// NewEndpointFactory builds endpoint URLs whose back-channel endpoints are
// under publicBase.
func NewEndpointFactory(publicBase *url.URL) EndpointFactory {
	return EndpointFactory{publicBase: publicBase}
}

// For returns the endpoint URLs of issuer.
func (f EndpointFactory) For(issuer Issuer) EndpointURLs {
	front := strings.TrimSuffix(issuer.URL.String(), "/")
	back := f.back(issuer.ProjectID, issuer.Platform)
	if issuer.Hosted {
		front += Prefix
		back = front
	}
	return EndpointURLs{
		Authorization: front + AuthorizePath,
		EndSession:    front + EndSessionPath,
		Token:         back + TokenPath,
		Revocation:    back + RevokePath,
		JWKS:          back + JWKSPath,
		Userinfo:      back + UserinfoPath,
	}
}

// Token is the URL of a project's token endpoint under the public base, which
// every issuer of the project has but the one on its custom domain. platform
// says whether it is the platform project.
func (f EndpointFactory) Token(projectID string, platform bool) string {
	return f.back(projectID, platform) + TokenPath
}

// back is what the back-channel endpoints of a project are under.
func (f EndpointFactory) back(projectID string, platform bool) string {
	back := f.publicBase.JoinPath(Prefix).String()
	if !platform {
		back += "/" + projectID
	}
	return back
}
