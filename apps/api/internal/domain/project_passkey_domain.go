package domain

import (
	"net/url"
	"strings"

	"golang.org/x/net/publicsuffix"
)

// ErrProjectPasskeyDomainInvalid is a passkey domain the project cannot use.
// The call sites say which rule refused it, with [Error.WithMessage].
func ErrProjectPasskeyDomainInvalid() Error {
	return newError(PrefixProject.ErrorCodePrefix("passkey_domain_invalid"), "the passkey domain is invalid", nil, nil)
}

// NormalizePasskeyDomain holds a passkey domain to a hostname a browser takes
// as a relying party ID: lower case, and no public suffix such as `co.uk` or
// `vercel.app`, which browsers refuse because its subdomains belong to
// different people.
func NormalizePasskeyDomain(raw string) (string, error) {
	hostname, err := NormalizeHostname(raw)
	if err != nil {
		return "", ErrProjectPasskeyDomainInvalid().
			WithMessage("The passkey domain must be a hostname such as example.com, with no scheme, port, path or wildcard.")
	}
	if suffix, _ := publicsuffix.PublicSuffix(hostname); suffix == hostname {
		return "", ErrProjectPasskeyDomainInvalid().
			WithMessage("The passkey domain " + hostname + " is a public suffix, which browsers refuse. Use a name of your own under it.")
	}
	return hostname, nil
}

// CheckPasskeyDomain refuses a passkey domain that no page of the project is
// on or under: no page could use it, so it is a mistake. domains are the
// project's domains; a pending one does not count. A name the deployment gave
// the project counts only for itself, because what is above it is every
// project's.
func (p *Project) CheckPasskeyDomain(passkeyDomain string, domains []*ProjectDomain) error {
	for _, origin := range p.Origins {
		// A wildcard stands for labels under the rest of the name, so the
		// pattern's own text is under the passkey domain when its pages are.
		if pattern, err := url.Parse(origin.Pattern); err == nil && underDomain(pattern.Hostname(), passkeyDomain) {
			return nil
		}
	}
	for _, d := range domains {
		if d.Status() == ProjectDomainStatusVerified &&
			(d.Hostname == passkeyDomain || !d.Given() && underDomain(d.Hostname, passkeyDomain)) {
			return nil
		}
	}
	return ErrProjectPasskeyDomainInvalid().
		WithMessage("None of the project's origins or verified domains is " + passkeyDomain + " or under it. Add one first.")
}

// PasskeyRPID is the WebAuthn relying party ID for a page on hostname: the
// project's passkey domain when the page is on or under it, else the hostname
// itself, since a browser refuses any other name. A preview on a shared host
// and a page on localhost so keep passkeys of their own. A nil project has no
// passkey domain.
func (p *Project) PasskeyRPID(hostname string) string {
	if p != nil && p.PasskeyDomain != "" && underDomain(strings.ToLower(hostname), p.PasskeyDomain) {
		return p.PasskeyDomain
	}
	return hostname
}

// underDomain reports whether hostname is parent or a subdomain of it.
func underDomain(hostname, parent string) bool {
	return hostname == parent || strings.HasSuffix(hostname, "."+parent)
}
