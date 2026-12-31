package domain

import (
	"crypto/rand"
	"encoding/hex"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

// PrefixProjectDomain prefixes the id of a project's domain (ADR 047, ADR
// 105) and its error codes.
const PrefixProjectDomain ResourcePrefix = "dom"

const (
	// MaxProjectDomains is how many domains a project may hold, pending ones
	// included. Each one lets a caller make the server ask DNS, so the number
	// is bounded.
	MaxProjectDomains = 10

	// projectDomainRecordLabel is the label under a hostname that holds the
	// TXT record. A label of its own, because a hostname with a CNAME, which
	// a custom domain has, may hold no other record (RFC 1034 §3.6.2).
	projectDomainRecordLabel = "_zitadel-challenge."
	// projectDomainRecordKey starts the TXT record's value.
	projectDomainRecordKey = "zitadel-domain-verification="

	maxHostnameLength = 253
	maxLabelLength    = 63

	// localSuffix ends the names that are always the machine that asks
	// (RFC 6761 §6.3).
	localSuffix = ".localhost"
)

// LoginPath is where the login page is on a project's domain, and on an app's
// origin unless the app says otherwise.
const LoginPath = "/login"

// ProjectDomainStatus says how far a domain is.
type ProjectDomainStatus string

const (
	// ProjectDomainStatusPending is a domain whose DNS proof is outstanding.
	// It reserves nothing: other projects may add the same hostname.
	ProjectDomainStatusPending ProjectDomainStatus = "pending"
	// ProjectDomainStatusVerified is a domain that belongs to its project,
	// and to no other.
	ProjectDomainStatusVerified ProjectDomainStatus = "verified"
)

// ProjectDomain is a hostname a project serves its login on (ADR 104).
type ProjectDomain struct {
	ProjectID string
	ID        string
	// Hostname is lower case, without a port or a trailing dot.
	Hostname string
	// VerificationToken is what the TXT record has to hold. It is public, as
	// the record is, and random per domain, so a record left behind proves
	// nothing for a project that adds the hostname later. A name the
	// deployment gave the project has none: there is nothing to prove.
	VerificationToken string
	CreatedAt         time.Time
	// VerifiedAt is when the project proved the hostname, nil while pending.
	VerifiedAt *time.Time
}

// Status is pending until the hostname is proven.
func (d *ProjectDomain) Status() ProjectDomainStatus {
	if d.VerifiedAt == nil {
		return ProjectDomainStatusPending
	}
	return ProjectDomainStatusVerified
}

// Local reports whether the hostname is a name of the local machine, which
// DNS does not know: nobody can prove it, and nobody else gets there.
func (d *ProjectDomain) Local() bool { return strings.HasSuffix(d.Hostname, localSuffix) }

// Given reports whether the deployment gave the project this name
// ([ProjectHostname]). Every other hostname is the project's own.
func (d *ProjectDomain) Given() bool { return d.VerificationToken == "" }

// Origin is where a browser finds the hostname: on https and its own port,
// which is what a certificate vouches for. A local name has no certificate and
// answers as the server does, on the scheme and port of its address.
func (d *ProjectDomain) Origin(server *url.URL) string {
	if !d.Local() || server == nil {
		return "https://" + d.Hostname
	}
	origin := server.Scheme + "://" + d.Hostname
	if port := server.Port(); port != "" {
		origin += ":" + port
	}
	return origin
}

// VerificationRecordName is the DNS name of the TXT record that proves the
// hostname.
func (d *ProjectDomain) VerificationRecordName() string {
	return projectDomainRecordLabel + d.Hostname
}

// VerificationRecordValue is what that TXT record has to hold.
func (d *ProjectDomain) VerificationRecordValue() string {
	return projectDomainRecordKey + d.VerificationToken
}

// ProvenBy reports whether one of the TXT records proves the hostname.
func (d *ProjectDomain) ProvenBy(records []string) bool {
	want := d.VerificationRecordValue()
	for _, record := range records {
		if strings.TrimSpace(record) == want {
			return true
		}
	}
	return false
}

// ProjectHostname is the name a deployment gives a project under
// projectsDomain. It is the project's ID, which no other project has or will
// have, so the name never becomes another's and tells nobody whose it is.
func ProjectHostname(projectID, projectsDomain string) string {
	_, name, _ := strings.Cut(projectID, "_")
	return strings.ToLower(strings.ReplaceAll(name, "_", "-")) + "." + projectsDomain
}

// NewDomainVerificationToken returns the random part of a TXT record.
func NewDomainVerificationToken() string {
	token := make([]byte, 16)
	// crypto/rand.Read never fails (Go 1.24).
	_, _ = rand.Read(token)
	return hex.EncodeToString(token)
}

// NormalizeProjectDomain is NormalizeHostname for a hostname a project is to
// prove, which leaves room for the label of its TXT record.
func NormalizeProjectDomain(raw string) (string, error) {
	hostname, err := NormalizeHostname(raw)
	if err != nil {
		return "", err
	}
	if len(projectDomainRecordLabel)+len(hostname) > maxHostnameLength {
		return "", ErrProjectDomainInvalid()
	}
	return hostname, nil
}

// NormalizeHostname lowercases a hostname, drops a trailing dot and holds it
// to a name a browser can open a page on by TLS or on the local machine:
// letters, digits and hyphens in at least two labels, such as auth.example.com
// or app.localhost. It takes no wildcard, address, port or URL. A name with
// other letters goes in as its ASCII form (`xn--…`).
func NormalizeHostname(raw string) (string, error) {
	hostname := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(raw)), ".")
	if len(hostname) > maxHostnameLength {
		return "", ErrProjectDomainInvalid()
	}
	if _, err := netip.ParseAddr(hostname); err == nil {
		return "", ErrProjectDomainInvalid()
	}
	labels := strings.Split(hostname, ".")
	if len(labels) < 2 {
		return "", ErrProjectDomainInvalid()
	}
	for _, label := range labels {
		if !validHostnameLabel(label) {
			return "", ErrProjectDomainInvalid()
		}
	}
	// No top-level domain is a number, and `127.1` is an address to a browser.
	if strings.Trim(labels[len(labels)-1], "0123456789") == "" {
		return "", ErrProjectDomainInvalid()
	}
	return hostname, nil
}

func validHostnameLabel(label string) bool {
	if label == "" || len(label) > maxLabelLength || label[0] == '-' || label[len(label)-1] == '-' {
		return false
	}
	for _, r := range label {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' {
			return false
		}
	}
	return true
}

// ProjectDomainField enumerates the fields of a domain a list filters and
// orders by.
type ProjectDomainField uint8

const (
	ProjectDomainFieldUnspecified ProjectDomainField = iota
	ProjectDomainFieldProjectID
	ProjectDomainFieldID
	ProjectDomainFieldCreatedAt
)

// ErrProjectDomainInvalid is a hostname a project cannot serve its login on.
func ErrProjectDomainInvalid() Error {
	return newError(PrefixProjectDomain.ErrorCodePrefix("invalid"), "domain: must be a hostname such as auth.example.com, with no scheme, port, path or wildcard; write a name with other letters in its xn-- form", nil, nil)
}

// ErrProjectDomainReserved is a hostname the deployment itself answers on.
func ErrProjectDomainReserved() Error {
	return newError(PrefixProjectDomain.ErrorCodePrefix("reserved"), "domain: this hostname belongs to the Zitadel deployment itself", nil, nil)
}

// ErrProjectDomainNotFound is a domain the project does not have.
func ErrProjectDomainNotFound() Error {
	return newError(PrefixProjectDomain.ErrorCodePrefix("not_found"), "domain: not found", nil, nil)
}

// ErrProjectDomainPermissionDenied is a caller that may not read or change
// the project's domains.
func ErrProjectDomainPermissionDenied() Error {
	return newError(PrefixProjectDomain.ErrorCodePrefix("permission_denied"), "domain: permission denied", nil, nil)
}

// ErrProjectDomainLimit is a project that holds MaxProjectDomains already.
func ErrProjectDomainLimit() Error {
	return newError(PrefixProjectDomain.ErrorCodePrefix("limit_reached"), "domain: the project has as many domains as it may have; remove one first", nil, nil)
}

// ErrProjectDomainProjectUnclaimed is a project no team owns yet, which the
// deployment gives no name: nobody would answer for the login page on it.
func ErrProjectDomainProjectUnclaimed() Error {
	return newError(PrefixProjectDomain.ErrorCodePrefix("project_unclaimed"), "claim the project before it gets a name from this server; a hostname of your own needs no claim", nil, nil)
}

// ErrProjectDomainTaken is a proven hostname another project verified first.
func ErrProjectDomainTaken() Error {
	return newError(PrefixProjectDomain.ErrorCodePrefix("taken"), "domain: another project has verified this hostname; remove it there first", nil, nil)
}

// ProjectDomainRecordDetails names the DNS record a verification looked for.
type ProjectDomainRecordDetails struct {
	Type  string `json:"type"`
	Name  string `json:"name"`
	Value string `json:"value"`
}

// ErrProjectDomainNotProven is a hostname whose TXT record DNS does not hold.
// details is a [ProjectDomainRecordDetails].
func ErrProjectDomainNotProven(details any) Error {
	return newError(PrefixProjectDomain.ErrorCodePrefix("not_proven"), "domain: the TXT record was not found; a new record can take a few minutes to be visible", details, nil)
}
