package service

import (
	"time"

	"context"
	"encoding/json"
	"slices"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
)

// UndoneVersionEnder ends what a login config version let in, when an undo
// takes the version back (agent-authority.md §7): an undo that only put the
// old config back live would leave every session and refresh grant the
// version issued working.
type UndoneVersionEnder struct {
	pool StatementPool
}

// NewUndoneVersionEnder builds the ender over pool.
func NewUndoneVersionEnder(pool StatementPool) *UndoneVersionEnder {
	return &UndoneVersionEnder{pool: pool}
}

// LetIn reports whether undone, compared with target, the version an undo
// goes back to, let more in: an identity provider, a client, an API (or a
// scope or grant type of one), or a sign-in method. A flow definition holds
// the sign-in methods, so any flow definition undone has and target does not
// have at the same revision counts as letting in.
func (e *UndoneVersionEnder) LetIn(ctx context.Context, undone, target *domain.Release) (_ bool, err error) {
	ctx, end := startSpan(ctx, "UndoneVersionEnder.LetIn")
	defer end(&err)

	if undone == nil || target == nil {
		return false, nil
	}
	targetIDPs := target.Pins(domain.ReleasePointerKindIDP)
	for handle := range undone.Pins(domain.ReleasePointerKindIDP) {
		if _, ok := targetIDPs[handle]; !ok {
			return true, nil
		}
	}
	targetFlows := target.Pins(domain.ReleasePointerKindFlowDefinition)
	for handle, pin := range undone.Pins(domain.ReleasePointerKindFlowDefinition) {
		if was, ok := targetFlows[handle]; !ok || was.RevisionID != pin.RevisionID {
			return true, nil
		}
	}
	targetApps := target.Pins(domain.ReleasePointerKindApplication)
	for handle, pin := range undone.Pins(domain.ReleasePointerKindApplication) {
		was, ok := targetApps[handle]
		if !ok {
			return true, nil
		}
		if was.RevisionID == pin.RevisionID {
			continue
		}
		added, err := e.applicationAdds(ctx, undone.ProjectID, was.RevisionID, pin.RevisionID)
		if err != nil || added {
			return added, err
		}
	}
	return false, nil
}

// applicationAdds reports whether the application at revision next has a
// client, a grant type or redirect URI of a client, an API or a scope of an
// API that the one at revision prev does not.
func (e *UndoneVersionEnder) applicationAdds(ctx context.Context, projectID, prev, next string) (bool, error) {
	stmts := e.pool.Statements()
	before, err := stmts.GetApplicationRevision(ctx, projectID, prev)
	if err != nil {
		return false, err
	}
	after, err := stmts.GetApplicationRevision(ctx, projectID, next)
	if err != nil {
		return false, err
	}
	was, err := parseLetIn(before.Document)
	if err != nil {
		return false, err
	}
	now, err := parseLetIn(after.Document)
	if err != nil {
		return false, err
	}
	return now.adds(was), nil
}

// letInDocument is the part of an application document that says who may
// get in and to what. It is read loosely, so that a field another lane adds
// to the document does not break it.
type letInDocument struct {
	Clients []letInClient `json:"clients"`
	APIs    []letInAPI    `json:"apis"`
}

type letInClient struct {
	Slug         string   `json:"slug"`
	GrantTypes   []string `json:"grant_types"`
	RedirectURIs []string `json:"redirect_uris"`
}

type letInAPI struct {
	Identifier string   `json:"identifier"`
	ThirdParty bool     `json:"third_party"`
	Clients    []string `json:"clients"`
	Scopes     []struct {
		Name string `json:"name"`
	} `json:"scopes"`
}

func parseLetIn(document []byte) (letInDocument, error) {
	var doc letInDocument
	if err := json.Unmarshal(document, &doc); err != nil {
		return letInDocument{}, domain.ErrInternal(err).WithMessage("undo: failed to read an application revision")
	}
	return doc, nil
}

func (d letInDocument) adds(was letInDocument) bool {
	for _, client := range d.Clients {
		i := slices.IndexFunc(was.Clients, func(c letInClient) bool { return c.Slug == client.Slug })
		if i < 0 || !subset(client.GrantTypes, was.Clients[i].GrantTypes) || !subset(client.RedirectURIs, was.Clients[i].RedirectURIs) {
			return true
		}
	}
	for _, api := range d.APIs {
		i := slices.IndexFunc(was.APIs, func(a letInAPI) bool { return a.Identifier == api.Identifier })
		if i < 0 {
			return true
		}
		prev := was.APIs[i]
		if api.ThirdParty && !prev.ThirdParty || !subset(api.Clients, prev.Clients) || !subset(api.scopeNames(), prev.scopeNames()) {
			return true
		}
	}
	return false
}

func (a letInAPI) scopeNames() []string {
	names := make([]string, 0, len(a.Scopes))
	for _, scope := range a.Scopes {
		names = append(names, scope.Name)
	}
	return names
}

// subset reports whether every value of a is in b.
func subset(a, b []string) bool {
	for _, v := range a {
		if !slices.Contains(b, v) {
			return false
		}
	}
	return true
}

// End ends what version issued in the project, in one transaction: the
// sign-ins still running under it (auth attempts and authorization requests
// sealed to it), its sessions with their tokens, and its refresh grants,
// whose access tokens the verifier then refuses. Each session and grant
// ended writes its event with reason config_undone. An access token issued
// without a refresh grant lasts at most [domain.AccessTokenTTL] and names a
// session that no longer exists.
func (e *UndoneVersionEnder) End(ctx context.Context, projectID, version string) (err error) {
	ctx, end := startSpan(ctx, "UndoneVersionEnder.End")
	defer end(&err)

	return e.pool.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		stmts := tx.Statements()
		if err := stmts.DeleteAuthAttemptsByRelease(ctx, projectID, version); err != nil {
			return err
		}
		if err := stmts.DeleteAuthRequestsByRelease(ctx, projectID, version); err != nil {
			return err
		}
		sessions, err := stmts.DeleteSessionsByLoginConfigVersion(ctx, projectID, version)
		if err != nil {
			return err
		}
		for _, session := range sessions {
			if err := emitSessionUndone(ctx, stmts, session); err != nil {
				return err
			}
		}
		grants, err := stmts.ListRefreshGrantsByLoginConfigVersion(ctx, projectID, version)
		if err != nil {
			return err
		}
		for _, grant := range grants {
			if err := endRefreshGrant(ctx, stmts, grant, domain.AuthTokenRevokedReasonConfigUndone); err != nil {
				return err
			}
		}
		return revokeUndoneDelegations(ctx, stmts, projectID, version)
	})
}

// revokeUndoneDelegations revokes the delegations given under version with
// every delegation their chains lead to, reason config_undone at each root:
// a consent goes with its client's refresh grants and codes, an exchange's
// tokens are refused by the verifier.
func revokeUndoneDelegations(ctx context.Context, stmts AllStatements, projectID, version string) error {
	delegations, err := stmts.ListDelegationsByLoginConfigVersion(ctx, projectID, version)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	for _, delegation := range delegations {
		if err := revokeDelegationChain(ctx, stmts, projectID, delegation.ID, domain.DelegationRevokedReasonConfigUndone, now); err != nil {
			return err
		}
	}
	return nil
}

// emitSessionUndone records a session the undo ended, as a revoke records
// one: its tokens, then the session.
func emitSessionUndone(ctx context.Context, stmts AllStatements, session *domain.Session) error {
	sid := session.ID
	userID := stringValue(session.UserID)
	if err := audit.Emit(ctx, stmts, audit.EmitSpec{
		Type:       domain.EventTypeAuthTokenRevoked,
		Category:   domain.EventCategoryAuth,
		ProjectID:  session.ProjectID,
		EntityType: "token",
		UserID:     userID,
		SessionID:  &sid,
		Payload:    domain.AuthTokenRevokedPayload{Reason: domain.AuthTokenRevokedReasonConfigUndone},
	}); err != nil {
		return err
	}
	return audit.Emit(ctx, stmts, audit.EmitSpec{
		Type:       domain.EventTypeSessionDeleted,
		Category:   domain.EventCategorySession,
		ProjectID:  session.ProjectID,
		EntityType: "session",
		EntityID:   session.ID,
		UserID:     userID,
		SessionID:  &sid,
		Payload:    domain.SessionDeletedPayload{Reason: domain.SessionDeletedReasonConfigUndone},
	})
}
