package service

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
)

// ProjectDecisionTokens verifies the token a decision is asked about with
// the project's own issuers (docs/design/api/agent-authority.md §3): a
// user's token, one an agent got for a user by exchange, or a client's own.
type ProjectDecisionTokens struct {
	tokens *projectTokenVerifier
}

// NewProjectDecisionTokens verifies with the project's signing keys and
// reads sessions, grants and delegations from db.
func NewProjectDecisionTokens(keys KeyService, db StatementPool) *ProjectDecisionTokens {
	return &ProjectDecisionTokens{tokens: &projectTokenVerifier{keys: keys, db: db, now: time.Now}}
}

var _ DecisionTokenVerifier = (*ProjectDecisionTokens)(nil)

// VerifyDecisionToken implements [DecisionTokenVerifier]. A token whose
// delegation was revoked or expired since is no refusal: the decision
// denies it with the reason delegation, and records who asked.
func (t *ProjectDecisionTokens) VerifyDecisionToken(ctx context.Context, projectID, token string) (_ *DecisionToken, err error) {
	ctx, end := startSpan(ctx, "ProjectDecisionTokens.VerifyDecisionToken")
	defer end(&err)

	verified, _, err := t.tokens.verify(ctx, projectID, token)
	ended := errors.Is(err, domain.ErrDelegationNotActive())
	if err != nil && !ended {
		return nil, err
	}
	caller := domain.DecisionCallerChain{
		UserID:       verified.UserID,
		ClientID:     verified.ClientID,
		DelegationID: verified.DelegationID,
		Grantor:      verified.Grantor,
		Scopes:       verified.Scopes,
	}
	if verified.Actor != nil {
		act, err := json.Marshal(verified.Actor)
		if err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to record who acts")
		}
		caller.Act = act
	}
	return &DecisionToken{Audience: verified.Audience, Caller: caller, DelegationEnded: ended}, nil
}

// ProjectApprovers reads who answers an approval from the access token the
// approval page holds: a token of the project's issuer, for the user signed
// in, through the approval page's own client (docs/design/api/agent-
// authority.md §4).
type ProjectApprovers struct {
	tokens  *projectTokenVerifier
	clients func(projectID string) []string
}

// NewProjectApprovers verifies with the project's signing keys and reads the
// session the token stands in from db. clients names the clients of a
// project whose tokens may answer: the approval page's. A token of any other
// client is refused, so an agent that holds a user's token cannot answer
// for them.
func NewProjectApprovers(keys KeyService, db StatementPool, clients func(projectID string) []string) *ProjectApprovers {
	return &ProjectApprovers{tokens: &projectTokenVerifier{keys: keys, db: db, now: time.Now}, clients: clients}
}

var _ ApproverAuthenticator = (*ProjectApprovers)(nil)

// AuthenticateApprover implements [ApproverAuthenticator]: the user the
// token is for, and the newest check of its session that counts for an
// approval, a passkey with user verification or the company's identity
// provider. A token that acts for someone, a client's own, or one whose
// session ended answers no approval.
func (a *ProjectApprovers) AuthenticateApprover(ctx context.Context, projectID, token string) (_ *Approver, err error) {
	ctx, end := startSpan(ctx, "ProjectApprovers.AuthenticateApprover")
	defer end(&err)

	verified, session, err := a.tokens.verify(ctx, projectID, token)
	if err != nil {
		return nil, err
	}
	if verified.UserID == "" || verified.Delegated() || !slices.Contains(a.clients(projectID), verified.ClientID) {
		return nil, domain.ErrInvalidToken()
	}
	if session == nil {
		return nil, domain.ErrTokenRevoked()
	}
	approver := &Approver{UserID: verified.UserID}
	approver.Method, approver.CheckedAt = approvalCheck(session.Factors)
	return approver, nil
}

// approvalCheck is the newest factor of a session that counts for an
// approval, and when it was verified.
func approvalCheck(factors []domain.AuthFactor) (method string, at time.Time) {
	for _, factor := range factors {
		var m string
		switch f := factor.(type) {
		case *domain.AuthFactorPasskey:
			if f.UserVerified {
				m = domain.ApprovalMethodPasskey
			}
		case *domain.AuthFactorPasskeyRegistration:
			if f.UserVerified {
				m = domain.ApprovalMethodPasskey
			}
		case *domain.AuthFactorSSO:
			m = domain.ApprovalMethodSSO
		}
		if m != "" && factor.GetLastVerifiedAt().After(at) {
			method, at = m, factor.GetLastVerifiedAt()
		}
	}
	return method, at
}
