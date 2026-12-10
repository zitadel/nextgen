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
// app proxy rewrites them onto the project ID path. So are the ones a client
// calls during and after a grant, token, revocation and userinfo, on a
// customer project's issuer: clients such as Claude refuse a token endpoint
// on another domain than the issuer's, and the app proxy forwards them as
// it does the rest. JWKS, which a resource server reads, is on the server's
// own public base, at the same project ID path under its path, so that no
// proxy sits in between; a resource server's SDK reads the back-channel
// issuer off it. The server still answers token, revocation and userinfo
// there too, for a back end that calls it directly. The platform's issuer
// has all of them on the public base.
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
	back := f.publicBase.JoinPath(Prefix).String()
	client := back
	if !issuer.Platform {
		back += "/" + issuer.ProjectID
		client = front
	}
	return EndpointURLs{
		Authorization: front + AuthorizePath,
		EndSession:    front + EndSessionPath,
		Token:         client + TokenPath,
		Revocation:    client + RevokePath,
		JWKS:          back + JWKSPath,
		Userinfo:      client + UserinfoPath,
	}
}
