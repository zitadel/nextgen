package service_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/api/middleware"
	"github.com/zitadel/nextgen/internal/authz/appmodel"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/policy"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
	"github.com/zitadel/nextgen/internal/storage/database"
)

const shopAPI = "https://shop.example/mcp"

type fakeDecisionAPIs struct{ api *service.DecisionAPI }

func (f fakeDecisionAPIs) ResolveDecisionAPI(_ context.Context, projectID, identifier string) (*service.DecisionAPI, error) {
	if projectID != "proj_shop" || identifier != f.api.Identifier {
		return nil, domain.ErrApplicationNotFound()
	}
	return f.api, nil
}

type fakeDecisionClients struct{}

func (fakeDecisionClients) AuthenticateDecisionClient(_ context.Context, projectID, clientID, secret string) error {
	if projectID == "proj_shop" && secret == "secret-"+clientID {
		return nil
	}
	if secret == "outage" {
		return errors.New("dial tcp: connection refused")
	}
	return domain.ErrApplicationClientSecretInvalid()
}

type fakeDecisionTokens struct {
	token *service.DecisionToken
	err   error
}

func (f fakeDecisionTokens) VerifyDecisionToken(context.Context, string, string) (*service.DecisionToken, error) {
	return f.token, f.err
}

func refundAPI() *service.DecisionAPI {
	one := 1
	return &service.DecisionAPI{
		ApplicationID: "app_shop",
		RevisionID:    "apprev_1",
		Identifier:    shopAPI,
		Clients:       []string{"client_mcp"},
		Actions: []domain.DecisionAction{{
			Name:    "refund.create",
			Scope:   "refunds.write",
			Context: map[string]string{"amount": "number", "currency": "string", "order_id": "string"},
			Rules: []domain.DecisionRule{
				{Name: "small", When: "context.amount <= 500", Decide: "allow"},
				{Name: "medium", When: "context.amount <= 5000", Decide: "ask", Approvals: &one},
				{Name: "large", Decide: "deny"},
			},
		}},
	}
}

func agentToken() *service.DecisionToken {
	return &service.DecisionToken{
		Audience: []string{shopAPI},
		Caller: domain.DecisionCallerChain{
			UserID:       "user_alice",
			ClientID:     "client_agent",
			Act:          json.RawMessage(`{"sub":"client_agent"}`),
			DelegationID: "dlg_1",
			Grantor:      "user_alice",
			Scopes:       []string{"refunds.write"},
		},
	}
}

// signedToken is a token whose issuer names proj_shop; the fake verifier
// judges it, so only its shape matters.
func signedToken(t *testing.T, issuer string) string {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.EdDSA, Key: key}, (&jose.SignerOptions{}).WithType("at+jwt"))
	require.NoError(t, err)
	token, err := jwt.Signed(signer).Claims(jwt.Claims{Issuer: issuer, Subject: "user_alice"}).Serialize()
	require.NoError(t, err)
	return token
}

func newDecisionService(t *testing.T, tokens fakeDecisionTokens) (*service.DecisionService, *servicemocks.MockAllStatements) {
	t.Helper()
	return newDecisionServiceWith(t, tokens, refundAPI(), nil)
}

func newDecisionServiceWith(t *testing.T, tokens fakeDecisionTokens, api *service.DecisionAPI, relations service.DecisionRelations) (*service.DecisionService, *servicemocks.MockAllStatements) {
	t.Helper()
	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	stmts := servicemocks.NewMockAllStatements(ctrl)
	pool.EXPECT().Statements().Return(stmts).AnyTimes()
	stmts.EXPECT().NewManagedID(string(domain.PrefixDecision)).Return("dec_1", nil).AnyTimes()
	statementer := servicemocks.NewMockStatementer[service.AllStatements](ctrl)
	statementer.EXPECT().Statements().Return(stmts).AnyTimes()
	pool.EXPECT().Transaction(gomock.Any(), gomock.Any()).DoAndReturn(
		func(ctx context.Context, fn func(context.Context, service.Statementer[service.AllStatements]) error) error {
			return fn(ctx, statementer)
		}).AnyTimes()
	return service.NewDecisionService(service.NewPool(pool), fakeDecisionAPIs{api: api}, fakeDecisionClients{}, tokens, nil, relations), stmts
}

func refundRequest(t *testing.T, amount any) service.DecisionRequest {
	return service.DecisionRequest{
		ClientID:     "client_mcp",
		ClientSecret: "secret-client_mcp",
		Token:        signedToken(t, "https://shop.example/oauth/proj_shop"),
		API:          shopAPI,
		Action:       "refund.create",
		Context:      map[string]any{"amount": amount, "currency": "USD", "order_id": "ord_42"},
		Resource:     "order:ord_42",
	}
}

func TestDecisionService_Refund(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		amount   any
		decision string
		rule     string
		status   domain.DecisionStatus
		event    domain.EventType
	}{
		{amount: json.Number("500"), decision: "allow", rule: "small", status: domain.DecisionStatusAllowed, event: domain.EventTypeAuthzDecisionAllowed},
		{amount: json.Number("600"), decision: "ask", rule: "medium", status: domain.DecisionStatusPending, event: domain.EventTypeAuthzDecisionAsked},
		{amount: json.Number("6000"), decision: "deny", rule: "large", status: domain.DecisionStatusDenied, event: domain.EventTypeAuthzDecisionDenied},
	} {
		svc, stmts := newDecisionService(t, fakeDecisionTokens{token: agentToken()})
		var stored *domain.Decision
		stmts.EXPECT().CreateDecision(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, d *domain.Decision) error {
			assert.Equal(t, "dec_1", d.ID, "the id is minted before the transaction, to name the chain")
			if d.Decision == domain.DecideAsk {
				d.ApprovalID = "apv_1"
			}
			stored = d
			return nil
		})
		var event *domain.Event
		stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, ev *domain.Event) error {
			event = ev
			return nil
		})

		// The request carries a correlation, as every API request does.
		got, err := svc.RequestDecision(middleware.WithCorrelation(t.Context()), refundRequest(t, tt.amount))
		require.NoError(t, err)
		assert.Equal(t, tt.decision, got.Decision)
		assert.Equal(t, tt.rule, got.Rule)
		assert.Equal(t, tt.status, got.Status)
		assert.Equal(t, "proj_shop", stored.ProjectID)
		assert.Equal(t, "apprev_1", stored.ApplicationRevisionID)
		assert.Equal(t, "client_agent", stored.Caller.ClientID)
		assert.Equal(t, tt.event, event.EventType)
		assert.Equal(t, domain.EventCategoryAuthz, event.Category)
		assert.Equal(t, "dlg_1", event.DelegationID)
		assert.Equal(t, "user_alice", event.Grantor)
		assert.Equal(t, "exchanged", event.DelegationType, "as auth.token.issued said for the caller's token")
		require.NotNil(t, event.CorrelationID)
		assert.Equal(t, "dec_1", *event.CorrelationID)
		var payload domain.AuthzDecisionPayload
		require.NoError(t, json.Unmarshal(event.Payload, &payload))
		assert.Equal(t, "apprev_1", payload.ApplicationRevisionID)
		assert.Equal(t, "ord_42", payload.Context["order_id"])
		if tt.decision == "ask" {
			assert.Equal(t, 1, got.ApprovalsRequired)
			assert.Equal(t, "apv_1", payload.ApprovalID)
		}
	}
}

func TestDecisionService_DeniesWithoutScopeOrDelegation(t *testing.T) {
	t.Parallel()
	noScope := agentToken()
	noScope.Caller.Scopes = []string{"orders.read"}
	ended := agentToken()
	ended.DelegationEnded = true
	for reason, token := range map[domain.DecisionReason]*service.DecisionToken{
		domain.DecisionReasonScope:      noScope,
		domain.DecisionReasonDelegation: ended,
	} {
		svc, stmts := newDecisionService(t, fakeDecisionTokens{token: token})
		stmts.EXPECT().CreateDecision(gomock.Any(), gomock.Any()).Return(nil)
		stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).Return(nil)
		got, err := svc.RequestDecision(t.Context(), refundRequest(t, 10))
		require.NoError(t, err)
		assert.Equal(t, domain.DecideDeny, got.Decision)
		assert.Equal(t, reason, got.Reason)
		assert.Empty(t, got.Rule)
	}
}

func TestDecisionService_Refuses(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		mutate func(*service.DecisionRequest)
		tokens fakeDecisionTokens
		want   error
	}{
		"wrong secret": {mutate: func(r *service.DecisionRequest) { r.ClientSecret = "nope" }, want: domain.ErrDecisionClientUnauthorized()},
		"not the API's client": {mutate: func(r *service.DecisionRequest) {
			r.ClientID, r.ClientSecret = "client_web", "secret-client_web"
		}, want: domain.ErrDecisionClientUnauthorized()},
		"unknown api":    {mutate: func(r *service.DecisionRequest) { r.API = "https://other.example" }, want: domain.ErrDecisionInvalid("")},
		"unknown action": {mutate: func(r *service.DecisionRequest) { r.Action = "refund.delete" }, want: domain.ErrDecisionInvalid("")},
		"bad context":    {mutate: func(r *service.DecisionRequest) { r.Context["note"] = "x" }, want: domain.ErrDecisionInvalid("")},
		"wrong type":     {mutate: func(r *service.DecisionRequest) { r.Context["amount"] = "600" }, want: domain.ErrDecisionInvalid("")},
		"no project issuer": {mutate: func(r *service.DecisionRequest) {
			r.Token = signedToken(t, "https://shop.example/somewhere")
		}, want: domain.ErrDecisionTokenInvalid()},
		"not a jwt":           {mutate: func(r *service.DecisionRequest) { r.Token = "opaque" }, want: domain.ErrDecisionTokenInvalid()},
		"revoked token":       {tokens: fakeDecisionTokens{err: domain.ErrTokenRevoked()}, want: domain.ErrDecisionTokenInvalid()},
		"another api's token": {tokens: fakeDecisionTokens{token: &service.DecisionToken{Audience: []string{"https://other.example"}}}, want: domain.ErrDecisionInvalid("")},
	}
	for name, tt := range cases {
		tokens := tt.tokens
		if tokens.token == nil && tokens.err == nil {
			tokens.token = agentToken()
		}
		svc, _ := newDecisionService(t, tokens)
		req := refundRequest(t, json.Number("600"))
		if tt.mutate != nil {
			tt.mutate(&req)
		}
		_, err := svc.RequestDecision(t.Context(), req)
		assert.ErrorIs(t, err, tt.want, name)
	}
}

func allowedDecision() *domain.Decision {
	return &domain.Decision{
		ProjectID: "proj_shop", ID: "dec_1", API: shopAPI, ApplicationID: "app_shop", AskedBy: "client_mcp", Action: "refund.create",
		Decision: domain.DecideAllow, Status: domain.DecisionStatusAllowed, ExpiresAt: time.Now().Add(time.Minute),
		Caller: agentToken().Caller,
	}
}

func TestDecisionService_ReportOutcome(t *testing.T) {
	t.Parallel()
	svc, stmts := newDecisionService(t, fakeDecisionTokens{})
	stmts.EXPECT().GetDecision(gomock.Any(), "dec_1").Return(allowedDecision(), nil)
	stmts.EXPECT().UpdateDecision(gomock.Any(), gomock.Any(), domain.DecisionStatusAllowed, domain.ApprovalStatus("")).
		DoAndReturn(func(_ context.Context, d *domain.Decision, _ domain.DecisionStatus, _ domain.ApprovalStatus) error {
			assert.Equal(t, domain.DecisionStatusSucceeded, d.Status)
			return nil
		})
	var event *domain.Event
	stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, ev *domain.Event) error {
		event = ev
		return nil
	})
	got, err := svc.ReportOutcome(t.Context(), "client_mcp", "secret-client_mcp", "dec_1", "succeeded", json.RawMessage(`{"refund_id":"re_9"}`))
	require.NoError(t, err)
	assert.Equal(t, domain.DecisionStatusSucceeded, got.Status)
	assert.Equal(t, domain.EventTypeAuthzOutcomeReported, event.EventType)
	assert.JSONEq(t, `{"outcome":"succeeded","detail":{"refund_id":"re_9"}}`, string(event.Payload))
}

func TestDecisionService_ReportOutcomeConflicts(t *testing.T) {
	t.Parallel()
	expired := allowedDecision()
	expired.ExpiresAt = time.Now().Add(-time.Second)
	denied := allowedDecision()
	denied.Status = domain.DecisionStatusDenied
	for name, d := range map[string]*domain.Decision{"expired": expired, "denied": denied} {
		svc, stmts := newDecisionService(t, fakeDecisionTokens{})
		stmts.EXPECT().GetDecision(gomock.Any(), "dec_1").Return(d, nil)
		_, err := svc.ReportOutcome(t.Context(), "client_mcp", "secret-client_mcp", "dec_1", "failed", nil)
		assert.ErrorIs(t, err, domain.ErrDecisionConflict(""), name)
	}
	// A report that loses the race to another report answers what won.
	svc, stmts := newDecisionService(t, fakeDecisionTokens{})
	won := allowedDecision()
	won.Status = domain.DecisionStatusFailed
	stmts.EXPECT().GetDecision(gomock.Any(), "dec_1").Return(allowedDecision(), nil)
	stmts.EXPECT().UpdateDecision(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(database.NewNoRowFoundError(nil))
	stmts.EXPECT().GetDecision(gomock.Any(), "dec_1").Return(won, nil)
	_, err := svc.ReportOutcome(t.Context(), "client_mcp", "secret-client_mcp", "dec_1", "succeeded", nil)
	assert.ErrorIs(t, err, domain.ErrDecisionConflict(""))
}

func TestDecisionService_GetDecisionForStrangers(t *testing.T) {
	t.Parallel()
	svc, stmts := newDecisionService(t, fakeDecisionTokens{})
	stmts.EXPECT().GetDecision(gomock.Any(), "dec_1").Return(allowedDecision(), nil).AnyTimes()
	_, err := svc.GetDecision(t.Context(), "client_mcp", "wrong", "dec_1")
	assert.ErrorIs(t, err, domain.ErrDecisionClientUnauthorized())
	_, err = svc.GetDecision(t.Context(), "client_web", "secret-client_web", "dec_1")
	assert.ErrorIs(t, err, domain.ErrDecisionNotFound())
	_, err = svc.GetDecision(t.Context(), "client_mcp", "secret-client_mcp", "user_1")
	assert.ErrorIs(t, err, domain.ErrDecisionNotFound())
	// A client taken off the API no longer reads the decisions it asked for.
	askedByOld := allowedDecision()
	askedByOld.AskedBy = "client_old"
	svc, stmts = newDecisionService(t, fakeDecisionTokens{})
	stmts.EXPECT().GetDecision(gomock.Any(), "dec_3").Return(askedByOld, nil)
	_, err = svc.GetDecision(t.Context(), "client_old", "secret-client_old", "dec_3")
	assert.ErrorIs(t, err, domain.ErrDecisionNotFound())
	// An outage while checking the secret is no bad credential.
	svc, stmts = newDecisionService(t, fakeDecisionTokens{})
	stmts.EXPECT().GetDecision(gomock.Any(), "dec_1").Return(allowedDecision(), nil)
	_, err = svc.GetDecision(t.Context(), "client_mcp", "outage", "dec_1")
	require.Error(t, err)
	assert.NotErrorIs(t, err, domain.ErrDecisionClientUnauthorized())
	assert.True(t, domain.IsServerFault(err))

	// An allowed decision past its expiry reads unknown before the job runs.
	lapsed := allowedDecision()
	lapsed.ExpiresAt = time.Now().Add(-time.Second)
	svc, stmts = newDecisionService(t, fakeDecisionTokens{})
	stmts.EXPECT().GetDecision(gomock.Any(), "dec_2").Return(lapsed, nil)
	got, err := svc.GetDecision(t.Context(), "client_mcp", "secret-client_mcp", "dec_2")
	require.NoError(t, err)
	assert.Equal(t, domain.DecisionStatusUnknown, got.Status)
}

func TestDecisionsLapse(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	pool := servicemocks.NewMockPool(ctrl)
	stmts := servicemocks.NewMockAllStatements(ctrl)
	statementer := servicemocks.NewMockStatementer[service.AllStatements](ctrl)
	statementer.EXPECT().Statements().Return(stmts).AnyTimes()
	pool.EXPECT().Transaction(gomock.Any(), gomock.Any()).DoAndReturn(
		func(ctx context.Context, fn func(context.Context, service.Statementer[service.AllStatements]) error) error {
			return fn(ctx, statementer)
		}).AnyTimes()
	allowed := allowedDecision()
	allowed.ExpiresAt = time.Now().Add(-time.Minute)
	pending := allowedDecision()
	pending.ID, pending.Decision, pending.Status = "dec_2", domain.DecideAsk, domain.DecisionStatusPending
	pending.ApprovalID, pending.ApprovalStatus = "apv_2", domain.ApprovalStatusPending
	pending.ExpiresAt = time.Now().Add(-time.Minute)
	stmts.EXPECT().ListLapsedDecisions(gomock.Any(), domain.DecisionStatusAllowed, gomock.Any(), gomock.Any()).Return([]*domain.Decision{allowed}, nil)
	stmts.EXPECT().ListLapsedDecisions(gomock.Any(), domain.DecisionStatusPending, gomock.Any(), gomock.Any()).Return([]*domain.Decision{pending}, nil)
	stmts.EXPECT().UpdateDecision(gomock.Any(), allowed, domain.DecisionStatusAllowed, domain.ApprovalStatus("")).Return(nil)
	stmts.EXPECT().UpdateDecision(gomock.Any(), pending, domain.DecisionStatusPending, domain.ApprovalStatusPending).Return(nil)
	var types []domain.EventType
	var chains []string
	stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, ev *domain.Event) error {
		types = append(types, ev.EventType)
		require.NotNil(t, ev.CorrelationID, "the job writes into the decision's chain")
		chains = append(chains, *ev.CorrelationID)
		require.NotNil(t, ev.ActorType)
		assert.Equal(t, domain.EventActorTypeSystem, *ev.ActorType)
		return nil
	}).Times(2)

	require.NoError(t, service.NewDecisionsLapse(service.NewPool(pool)).Perform(t.Context()))
	assert.Equal(t, domain.DecisionStatusUnknown, allowed.Status)
	assert.Equal(t, domain.DecisionStatusExpired, pending.Status)
	assert.Equal(t, domain.ApprovalStatusExpired, pending.ApprovalStatus)
	assert.Equal(t, []domain.EventType{domain.EventTypeAuthzOutcomeUnknown, domain.EventTypeAuthzApprovalClosed}, types)
	assert.Equal(t, []string{allowed.ID, "dec_2"}, chains)
}

// fakeRelations holds can_refund on order:ord_42 for user_alice and the
// agent itself, and records whom it was asked about.
type fakeRelations struct {
	noModel bool
	outage  error
	asked   *[]string
}

func (f fakeRelations) DecisionChecker(context.Context, string) (service.RelationAllower, error) {
	if f.outage != nil {
		return nil, f.outage
	}
	if f.noModel {
		return nil, nil
	}
	return f, nil
}

func (f fakeRelations) Allowed(_ context.Context, subject appmodel.Subject, relation string, object appmodel.Ref) (bool, error) {
	*f.asked = append(*f.asked, subject.String())
	if relation != "can_refund" {
		return false, fmt.Errorf("%w: type %q declares no relation %q", policy.ErrDecisionRelation, object.Type, relation)
	}
	return object.String() == "order:ord_42" && (subject.ID == "user_alice" || subject.ID == "client_agent"), nil
}

func relationRefundAPI(when string) *service.DecisionAPI {
	api := refundAPI()
	api.Actions[0].Rules = []domain.DecisionRule{
		{Name: "holder", When: when, Decide: "allow"},
		{Name: "rest", Decide: "deny"},
	}
	return api
}

func TestDecisionService_Allowed(t *testing.T) {
	t.Parallel()
	ownToken := agentToken()
	ownToken.Caller = domain.DecisionCallerChain{ClientID: "client_agent", Scopes: []string{"refunds.write"}}
	for name, tt := range map[string]struct {
		token   *service.DecisionToken
		orderID string
		subject string
		allowed bool
	}{
		"the user acted for":  {token: agentToken(), orderID: "ord_42", subject: "user:user_alice", allowed: true},
		"an agent as itself":  {token: ownToken, orderID: "ord_42", subject: "client:client_agent", allowed: true},
		"a relation not held": {token: agentToken(), orderID: "ord_7", subject: "user:user_alice"},
	} {
		var asked []string
		svc, stmts := newDecisionServiceWith(t, fakeDecisionTokens{token: tt.token},
			relationRefundAPI(`allowed("can_refund", "order:" + context.order_id)`), fakeRelations{asked: &asked})
		stmts.EXPECT().CreateDecision(gomock.Any(), gomock.Any()).Return(nil)
		var event *domain.Event
		stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, ev *domain.Event) error {
			event = ev
			return nil
		})
		req := refundRequest(t, json.Number("10"))
		req.Context["order_id"] = tt.orderID
		got, err := svc.RequestDecision(t.Context(), req)
		require.NoError(t, err, name)
		assert.Equal(t, []string{tt.subject}, asked, name)
		var payload domain.AuthzDecisionPayload
		require.NoError(t, json.Unmarshal(event.Payload, &payload))
		assert.Equal(t, []domain.AuthzRelationCheck{{
			Relation: "can_refund", Object: "order:" + tt.orderID, Subject: tt.subject, Allowed: tt.allowed,
		}}, payload.Relations, name)
		if tt.allowed {
			assert.Equal(t, "holder", got.Rule, name)
		} else {
			assert.Equal(t, "rest", got.Rule, name)
		}
	}
}

func TestDecisionService_AllowedFailsClosed(t *testing.T) {
	t.Parallel()
	outage := errors.New("dial tcp: connection refused")
	for name, tt := range map[string]struct {
		when      string
		relations service.DecisionRelations
		want      error
	}{
		"no server checker": {when: `allowed("can_refund", "order:" + context.order_id)`, want: domain.ErrDecisionInvalid("")},
		"no model":          {when: `allowed("can_refund", "order:" + context.order_id)`, relations: fakeRelations{noModel: true}, want: domain.ErrDecisionInvalid("")},
		"not the model's":   {when: `!allowed("can_return", "order:" + context.order_id)`, relations: fakeRelations{asked: new([]string)}, want: domain.ErrDecisionInvalid("")},
		"malformed object":  {when: `allowed("can_refund", context.order_id)`, relations: fakeRelations{asked: new([]string)}, want: domain.ErrDecisionInvalid("")},
		"an outage":         {when: `allowed("can_refund", "order:" + context.order_id)`, relations: fakeRelations{outage: outage}, want: outage},
	} {
		svc, _ := newDecisionServiceWith(t, fakeDecisionTokens{token: agentToken()}, relationRefundAPI(tt.when), tt.relations)
		_, err := svc.RequestDecision(t.Context(), refundRequest(t, json.Number("10")))
		assert.ErrorIs(t, err, tt.want, name)
	}
}
