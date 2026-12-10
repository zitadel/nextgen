package service_test

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
)

// The context test vector of the receipt's context_sha256, shared with
// @zitadel/sdk-resource's verifyReceipt test: both sides must canonicalize
// a context (RFC 8785) to the same bytes, and number formatting and key
// order are where implementations drift.
const (
	receiptVectorContext   = `{"order_id":"ord_42","amount":600.5,"currency":"USD","approved":true,"tiny":0.000001,"huge":1e21,"small":1e-7,"note":"café ☕ \"q\"\n\u0001","€":1,"a":2,"😀":3,"～":4}`
	receiptVectorCanonical = `{"a":2,"amount":600.5,"approved":true,"currency":"USD","huge":1e+21,"note":"café ☕ \"q\"\n\u0001","order_id":"ord_42","small":1e-7,"tiny":0.000001,"€":1,"😀":3,"～":4}`
	receiptVectorSHA256    = "C0IZmaQUhPIuzGB0rhqW0OqTc9SAiJJl9gpE-BO4Xe4"
)

func TestContextSHA256_SharedVector(t *testing.T) {
	t.Parallel()
	for name, decode := range map[string]func([]byte, *map[string]any) error{
		// A context as the decision call reads it: numbers stay json.Number.
		"json.Number": func(raw []byte, v *map[string]any) error {
			d := json.NewDecoder(strings.NewReader(string(raw)))
			d.UseNumber()
			return d.Decode(v)
		},
		// A context as storage gives it back: numbers are float64.
		"float64": func(raw []byte, v *map[string]any) error { return json.Unmarshal(raw, v) },
	} {
		var context map[string]any
		require.NoError(t, decode([]byte(receiptVectorContext), &context), name)
		got, err := service.ContextSHA256(context)
		require.NoError(t, err, name)
		assert.Equal(t, receiptVectorSHA256, got, name)
	}
}

func TestContextSHA256_Numbers(t *testing.T) {
	t.Parallel()
	// ECMAScript Number.prototype.toString, which RFC 8785 §3.2.2.3 takes.
	for in, want := range map[float64]string{
		0: "0", -0.5: "-0.5", 1: "1", 100: "100", 1e20: "100000000000000000000", 1e21: "1e+21",
		1.5e300: "1.5e+300", 0.000001: "0.000001", 1e-7: "1e-7", 123.456: "123.456", 4.35: "4.35",
		-1e-300: "-1e-300", 9007199254740993: "9007199254740992",
	} {
		got, err := service.ContextSHA256(map[string]any{"n": in})
		require.NoError(t, err)
		other, err := service.ContextSHA256(map[string]any{"n": json.Number(want)})
		require.NoError(t, err)
		assert.Equal(t, other, got, "%v must write as %s", in, want)
	}
}

// receiptKeys signs with one Ed25519 key, as the project's token key.
func receiptKeys(t *testing.T) (*servicemocks.MockKeyService, ed25519.PublicKey) {
	t.Helper()
	public, private, err := ed25519.GenerateKey(nil)
	require.NoError(t, err)
	keys := servicemocks.NewMockKeyService(gomock.NewController(t))
	keys.EXPECT().GetProjectSigner(gomock.Any(), "proj_shop", domain.SigningKeyPurposeToken, gomock.Any()).DoAndReturn(
		func(_ context.Context, _ string, _ domain.SigningKeyPurpose, opts *jose.SignerOptions) (jose.Signer, error) {
			return jose.NewSigner(jose.SigningKey{Algorithm: jose.EdDSA, Key: jose.JSONWebKey{Key: private, KeyID: "key_1"}}, opts)
		}).AnyTimes()
	keys.EXPECT().GetProjectPublicSigningKeys(gomock.Any(), gomock.Any(), gomock.Any()).
		Return([]jose.JSONWebKey{{Key: public, KeyID: "key_1", Algorithm: string(jose.EdDSA), Use: "sig"}}, nil).AnyTimes()
	return keys, public
}

func receiptDecision(decide string) *domain.Decision {
	created := time.Date(2026, 12, 10, 3, 0, 0, 0, time.UTC)
	return &domain.Decision{
		ProjectID: "proj_shop",
		ID:        "dec_1",
		API:       "https://shop.example/mcp",
		Action:    "refund.create",
		Rule:      "small",
		Decision:  decide,
		Reason:    domain.DecisionReasonRule,
		Status:    domain.DecisionStatusAllowed,
		Context:   map[string]any{"amount": json.Number("500"), "order_id": "ord_42"},
		Resource:  "order:ord_42",
		Caller: domain.DecisionCallerChain{
			UserID: "user_ann", ClientID: "shop-agent", DelegationID: "dlg_1",
			Act: json.RawMessage(`{"sub":"shop-agent"}`), Grantor: "user_ann", Scopes: []string{"refunds.write"},
		},
		CreatedAt: created,
		UpdatedAt: created.Add(time.Minute),
		ExpiresAt: created.Add(domain.DecisionAllowTTL),
	}
}

// openReceipt checks a receipt's signature and header and returns its claims.
func openReceipt(t *testing.T, receipt string, key ed25519.PublicKey) map[string]any {
	t.Helper()
	parsed, err := jose.ParseSigned(receipt, []jose.SignatureAlgorithm{jose.EdDSA})
	require.NoError(t, err)
	require.Len(t, parsed.Signatures, 1)
	header := parsed.Signatures[0].Header
	assert.Equal(t, "key_1", header.KeyID)
	assert.Equal(t, service.DecisionReceiptType, header.ExtraHeaders[jose.HeaderType])
	payload, err := parsed.Verify(key)
	require.NoError(t, err)
	var claims map[string]any
	require.NoError(t, json.Unmarshal(payload, &claims))
	return claims
}

func TestDecisionReceipts_Sign(t *testing.T) {
	t.Parallel()
	keys, public := receiptKeys(t)
	receipts := service.NewDecisionReceipts(keys, func(projectID string) string {
		return "https://zitadel.example/oauth/" + projectID
	})

	t.Run("an allow records the decision, its window and a hash of its context", func(t *testing.T) {
		t.Parallel()
		decision := receiptDecision(domain.DecideAllow)
		receipt, err := receipts.Sign(t.Context(), decision, nil)
		require.NoError(t, err)
		claims := openReceipt(t, receipt, public)
		digest, err := service.ContextSHA256(decision.Context)
		require.NoError(t, err)
		assert.Equal(t, map[string]any{
			"iss": "https://zitadel.example/oauth/proj_shop", "aud": "https://shop.example/mcp", "jti": "dec_1",
			"action": "refund.create", "decision": "allow", "rule": "small", "reason": "rule",
			"caller": map[string]any{
				"user_id": "user_ann", "client_id": "shop-agent", "delegation_id": "dlg_1",
				"act": map[string]any{"sub": "shop-agent"},
			},
			"resource": "order:ord_42", "context_sha256": digest, "approvals": []any{},
			"iat": float64(decision.CreatedAt.Unix()), "valid_until": float64(decision.ExpiresAt.Unix()),
		}, claims, "no exp, sub or scope: a record, not a credential")
	})

	t.Run("every read of one decision signs the same claims", func(t *testing.T) {
		t.Parallel()
		decision := receiptDecision(domain.DecideAllow)
		first, err := receipts.Sign(t.Context(), decision, nil)
		require.NoError(t, err)
		// Read back later, with the outcome reported and numbers as storage gives them.
		decision.Status, decision.UpdatedAt = domain.DecisionStatusSucceeded, decision.UpdatedAt.Add(time.Hour)
		decision.Context = map[string]any{"amount": float64(500), "order_id": "ord_42"}
		second, err := receipts.Sign(t.Context(), decision, nil)
		require.NoError(t, err)
		assert.Equal(t, openReceipt(t, first, public), openReceipt(t, second, public))
	})

	t.Run("a deny has no window", func(t *testing.T) {
		t.Parallel()
		decision := receiptDecision(domain.DecideDeny)
		decision.Status = domain.DecisionStatusDenied
		receipt, err := receipts.Sign(t.Context(), decision, nil)
		require.NoError(t, err)
		claims := openReceipt(t, receipt, public)
		assert.Equal(t, "deny", claims["decision"])
		assert.NotContains(t, claims, "valid_until")
	})

	t.Run("an open ask has none", func(t *testing.T) {
		t.Parallel()
		decision := receiptDecision(domain.DecideAsk)
		decision.Status, decision.ApprovalID, decision.ApprovalStatus = domain.DecisionStatusPending, "apv_1", domain.ApprovalStatusPending
		receipt, err := receipts.Sign(t.Context(), decision, nil)
		require.NoError(t, err)
		assert.Empty(t, receipt)
	})

	t.Run("an ask records what it came to, answered when it closed", func(t *testing.T) {
		t.Parallel()
		answeredAt := receiptDecision(domain.DecideAsk).CreatedAt.Add(10 * time.Minute)
		answers := []*domain.ApprovalAnswer{{
			ApproverID: "user_bob", Answer: domain.ApprovalAnswerApprove, Method: domain.ApprovalMethodPasskey, CreatedAt: answeredAt,
		}}
		for _, tt := range []struct {
			status   domain.ApprovalStatus
			answers  []*domain.ApprovalAnswer
			decision string
			iat      func(d *domain.Decision) int64
		}{
			{domain.ApprovalStatusGranted, answers, "allow", func(*domain.Decision) int64 { return answeredAt.Unix() }},
			{domain.ApprovalStatusDeclined, []*domain.ApprovalAnswer{{
				ApproverID: "user_bob", Answer: domain.ApprovalAnswerDecline, Method: domain.ApprovalMethodSSO, CreatedAt: answeredAt,
			}}, "deny", func(*domain.Decision) int64 { return answeredAt.Unix() }},
			{domain.ApprovalStatusExpired, nil, "deny", func(d *domain.Decision) int64 { return d.ExpiresAt.Unix() }},
		} {
			decision := receiptDecision(domain.DecideAsk)
			decision.ApprovalID, decision.ApprovalStatus = "apv_1", tt.status
			receipt, err := receipts.Sign(t.Context(), decision, tt.answers)
			require.NoError(t, err)
			claims := openReceipt(t, receipt, public)
			assert.Equal(t, tt.decision, claims["decision"], tt.status)
			assert.Equal(t, float64(tt.iat(decision)), claims["iat"], tt.status)
			assert.Len(t, claims["approvals"], len(tt.answers), tt.status)
		}
	})

	t.Run("no token verifier takes a receipt", func(t *testing.T) {
		t.Parallel()
		receipt, err := receipts.Sign(t.Context(), receiptDecision(domain.DecideAllow), nil)
		require.NoError(t, err)
		pool := servicemocks.NewMockPool(gomock.NewController(t))
		_, err = service.NewAccessTokenVerifier(keys, pool, "proj_shop", "https://zitadel.example/oauth/proj_shop").Verify(t.Context(), receipt)
		require.ErrorIs(t, err, domain.ErrInvalidToken(), "the platform API's verifier")
		_, err = service.NewProjectDecisionTokens(keys, service.NewPool(pool)).VerifyDecisionToken(t.Context(), "proj_shop", receipt)
		require.ErrorIs(t, err, domain.ErrInvalidToken(), "the project's verifier, behind decisions, approvals and exchanges")
	})
}
