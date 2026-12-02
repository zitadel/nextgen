package domain

import (
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	// PrefixClientDocument prefixes the error codes of a client that
	// presents a client ID metadata document (ADR 082 §9). No row has an id
	// of it: such a client is a document on its own host.
	PrefixClientDocument ResourcePrefix = "clientdoc"
	// MaxClientDocumentBytes bounds a document. The ones clients publish are
	// under a kilobyte; the draft suggests five.
	MaxClientDocumentBytes = 16 << 10
	// maxClientDocumentIDLength, maxClientDocumentRedirectURIs,
	// maxRedirectURILength and maxClientNameLength are the bounds
	// application.json sets for a registered client.
	maxClientDocumentIDLength     = 255
	maxClientDocumentRedirectURIs = 50
	maxRedirectURILength          = 2048
	maxClientNameLength           = 256
)

// ErrClientDocumentInvalid refuses a client whose document cannot be used:
// its URL is no client ID, it does not answer with a document, or the
// document does not describe a client this server serves. Details name the
// reason, which is the client's own to fix and safe to show it.
func ErrClientDocumentInvalid(reason string) Error {
	return newError(PrefixClientDocument.ErrorCodePrefix("invalid"), "client document: the client metadata document cannot be used", reason, nil)
}

// ErrClientDocumentUnavailable reports that a document could not be fetched
// for a reason that may pass: its host did not answer in time, or answered
// with a fault of its own. The client is not at fault and may try again.
func ErrClientDocumentUnavailable(reason string) Error {
	return newError(PrefixClientDocument.ErrorCodePrefix("unavailable"), "client document: the client metadata document could not be fetched", reason, nil)
}

// ErrClientDocumentNotAdmitted refuses a client whose document the project's
// policy does not admit (ADR 082 §9): its host is not one the policy names.
// The document was not fetched. The error says nothing of what the policy
// names.
func ErrClientDocumentNotAdmitted() Error {
	return newError(PrefixClientDocument.ErrorCodePrefix("not_admitted"), "client document: this server does not admit clients whose document that host serves", nil, nil)
}

// IsClientDocumentID reports whether clientID asks to be read as the URL of
// a client ID metadata document. No application's client has such an id:
// application.json admits no `:` or `/`.
func IsClientDocumentID(clientID string) bool {
	return strings.HasPrefix(clientID, "https://")
}

// ParseClientDocumentID returns the URL a client ID metadata document is
// fetched from, or why clientID is none
// (draft-ietf-oauth-client-id-metadata-document §3): https, a host, a path,
// and no fragment, credentials or dot segments, which a server and a
// fetcher may read differently.
func ParseClientDocumentID(clientID string) (*url.URL, error) {
	if !utf8.ValidString(clientID) || strings.ContainsFunc(clientID, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) }) {
		return nil, errors.New("the client_id has characters no URL has")
	}
	if len(clientID) > maxClientDocumentIDLength {
		return nil, errors.New("the client_id is longer than 255 characters")
	}
	u, err := url.Parse(clientID)
	if err != nil {
		return nil, errors.New("the client_id is not a URL")
	}
	switch {
	case u.Scheme != "https":
		return nil, errors.New("the client_id must be an https URL")
	case u.Hostname() == "":
		return nil, errors.New("the client_id has no host")
	case u.User != nil:
		return nil, errors.New("the client_id may not carry credentials")
	case u.Fragment != "" || strings.Contains(clientID, "#"):
		return nil, errors.New("the client_id may not have a fragment")
	case u.Path == "" || u.Path == "/":
		return nil, errors.New("the client_id must have a path")
	}
	for segment := range strings.SplitSeq(u.EscapedPath(), "/") {
		if unescaped, err := url.PathUnescape(segment); err != nil || unescaped == "." || unescaped == ".." {
			return nil, errors.New("the client_id may not have a dot segment in its path")
		}
	}
	// The document's client_id is compared with the string the client sent,
	// so only a URL that reads back as it was written is fetched.
	if u.String() != clientID || u.Host != strings.ToLower(u.Host) {
		return nil, errors.New("the client_id is not in its canonical form")
	}
	return u, nil
}

// clientMetadata are the fields this server reads of a client ID metadata
// document, named as RFC 7591 §2 has them.
type clientMetadata struct {
	ClientID                string   `json:"client_id"`
	ClientName              string   `json:"client_name"`
	RedirectURIs            []string `json:"redirect_uris"`
	GrantTypes              []string `json:"grant_types"`
	ResponseTypes           []string `json:"response_types"`
	TokenEndpointAuthMethod *string  `json:"token_endpoint_auth_method"`
	// TokenEndpointAuthMethods lists every method the client can use, where
	// the singular field names the one it prefers. Clients that publish it
	// choose among what the list and the server's metadata share.
	TokenEndpointAuthMethods []string `json:"token_endpoint_auth_methods_supported"`
}

// ParseClientDocument reads the document fetched from clientID as a client
// of this server: a public one, never first-party, with the redirect URIs
// and grant types of the document that the server serves. It returns why a
// document describes no such client.
//
// Everything in the document is the client's own text. The name is kept as
// text to show, cut to a length and without control characters; no URL in
// it is fetched.
func ParseClientDocument(clientID string, body []byte) (ApplicationClientDocument, error) {
	var metadata clientMetadata
	if err := json.Unmarshal(body, &metadata); err != nil {
		return ApplicationClientDocument{}, errors.New("the document is not a JSON object of client metadata")
	}
	// A plain string comparison, as the draft asks: the document says which
	// URL it describes, so one host cannot serve another's document.
	if metadata.ClientID != clientID {
		return ApplicationClientDocument{}, errors.New("the document's client_id is not the URL it was fetched from")
	}
	// A document names no shared secret, and the server reads no key of a
	// client yet, so the one method it serves is none, which is also what a
	// document that names no method means. A client that prefers a key and
	// lists none beside it is served as a public client: it chooses among
	// the methods its list and the server's metadata share.
	offersNone := metadata.TokenEndpointAuthMethod == nil || *metadata.TokenEndpointAuthMethod == "none"
	if len(metadata.TokenEndpointAuthMethods) > 0 {
		offersNone = slices.Contains(metadata.TokenEndpointAuthMethods, "none")
	}
	// The method is not echoed: the reason is shown where the client's own
	// text has no place (RFC 6749 §5.2 restricts an error's description).
	if !offersNone {
		return ApplicationClientDocument{}, errors.New("token_endpoint_auth_method is not supported: the server serves none")
	}
	if len(metadata.ResponseTypes) > 0 && !slices.Contains(metadata.ResponseTypes, "code") {
		return ApplicationClientDocument{}, errors.New("response_types does not list code")
	}
	// RFC 7591 §2: a client that lists no grant types uses the
	// authorization code grant. Grants the server does not serve are left
	// out: a document may list them for another server.
	grantTypes := []string{grantTypeAuthorizationCode}
	if len(metadata.GrantTypes) > 0 {
		if !slices.Contains(metadata.GrantTypes, grantTypeAuthorizationCode) {
			return ApplicationClientDocument{}, errors.New("grant_types does not list authorization_code")
		}
		if slices.Contains(metadata.GrantTypes, grantTypeRefreshToken) {
			grantTypes = append(grantTypes, grantTypeRefreshToken)
		}
	}
	// A redirect URI the server would not return to is left out, as a grant
	// type is: a custom scheme, or plain http to another machine.
	var redirectURIs []string
	for _, uri := range metadata.RedirectURIs {
		if len(uri) > maxRedirectURILength || validateRedirectURI(uri) != nil || slices.Contains(redirectURIs, uri) {
			continue
		}
		redirectURIs = append(redirectURIs, uri)
		if len(redirectURIs) == maxClientDocumentRedirectURIs {
			break
		}
	}
	if len(redirectURIs) == 0 {
		return ApplicationClientDocument{}, errors.New("redirect_uris lists no https URL and no http URL on a loopback host")
	}
	return ApplicationClientDocument{
		Name:         clientDocumentName(metadata.ClientName),
		ClientID:     &clientID,
		Type:         clientTypePublic,
		GrantTypes:   grantTypes,
		RedirectURIs: redirectURIs,
	}, nil
}

// clientDocumentName is name as it is shown: one line of at most
// maxClientNameLength characters.
func clientDocumentName(name string) string {
	name = strings.Join(strings.FieldsFunc(name, func(r rune) bool {
		return unicode.IsControl(r) || unicode.IsSpace(r) || !unicode.IsPrint(r)
	}), " ")
	if runes := []rune(name); len(runes) > maxClientNameLength {
		name = string(runes[:maxClientNameLength])
	}
	return name
}
