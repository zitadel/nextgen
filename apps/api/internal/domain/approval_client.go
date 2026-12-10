package domain

// ApprovalClientName is the name a sign-in shows for the approval page.
const ApprovalClientName = "Zitadel approvals"

// ApprovalClientDocument is the approval page's client on a project's
// issuer (docs/design/api/agent-authority.md §4): a public client that holds
// no secret, proves itself with PKCE, returns to the page's callback and
// keeps no sign-in, because every approval is a sign-in of its own. It is
// first-party: the person signs in to answer, which asks no consent of them.
//
// The server builds it from its own configuration and answers it from
// memory; no project declares it and no document of it is fetched.
func ApprovalClientDocument(clientID, redirectURI string) ApplicationClientDocument {
	id := clientID
	return ApplicationClientDocument{
		Name:         ApprovalClientName,
		ClientID:     &id,
		Type:         clientTypePublic,
		GrantTypes:   []string{grantTypeAuthorizationCode},
		RedirectURIs: []string{redirectURI},
		IsFirstParty: true,
	}
}
