package service_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/crypto"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
)

// newEvaluateService has a pool that fails the test on any use: a dry run
// reads and writes nothing.
func newEvaluateService(t *testing.T) *service.PolicyService {
	t.Helper()
	pool := servicemocks.NewMockPool(gomock.NewController(t))
	return service.NewPolicyService(service.NewPool(pool), mustPolicyEngine(t))
}

func evaluatePassword(config map[string]any, password string, selfService bool, history ...bool) service.EvaluatePolicyInput {
	return service.EvaluatePolicyInput{
		Name:        domain.PolicyPassword,
		Config:      config,
		PasswordSet: &service.PasswordSetEvaluation{Password: password, SelfService: selfService, HistoryMatches: history},
	}
}

func TestPolicyService_Evaluate(t *testing.T) {
	ctx := context.Background()
	violation := domain.ErrUserPasswordPolicyViolation(nil).Code
	for name, tc := range map[string]struct {
		in   service.EvaluatePolicyInput
		want service.PolicyDecision
	}{
		"allowed": {
			in:   evaluatePassword(map[string]any{"min_length": int64(12)}, "a-long-enough-one", true),
			want: service.PolicyDecision{Allowed: true},
		},
		"below the minimum": {
			in:   evaluatePassword(map[string]any{"min_length": int64(12)}, "short1", true),
			want: service.PolicyDecision{Code: violation, Violations: map[string]any{"min_length": int64(12)}},
		},
		"code points, not bytes": {
			// 13 code points, 14 bytes: counting bytes would let it through.
			in:   evaluatePassword(map[string]any{"min_length": int64(14)}, "Passwört12345", true),
			want: service.PolicyDecision{Code: violation, Violations: map[string]any{"min_length": int64(14)}},
		},
		"after NFC normalization": {
			// "o" plus a combining diaeresis is one code point once normalized.
			in:   evaluatePassword(map[string]any{"min_length": int64(14)}, "Passwört12345", true),
			want: service.PolicyDecision{Code: violation, Violations: map[string]any{"min_length": int64(14)}},
		},
		"empty is the live guard, whatever the policy": {
			in:   evaluatePassword(map[string]any{}, "", true),
			want: service.PolicyDecision{Code: domain.ErrUserPasswordEmpty().Code},
		},
		"over the server cap without a max_length": {
			in:   evaluatePassword(map[string]any{}, strings.Repeat("a", domain.MaxPasswordLength+1), true),
			want: service.PolicyDecision{Code: violation, Violations: map[string]any{"max_length": int64(domain.MaxPasswordLength)}},
		},
		"a kept password within the depth": {
			in:   evaluatePassword(map[string]any{"history_depth": int64(2)}, "reused", true, false, true),
			want: service.PolicyDecision{Code: violation, Violations: map[string]any{"history_depth": int64(2)}},
		},
		"a match beyond the depth does not count": {
			in:   evaluatePassword(map[string]any{"history_depth": int64(1)}, "reused", true, false, true),
			want: service.PolicyDecision{Allowed: true},
		},
		"an administrator's set skips the history": {
			in:   evaluatePassword(map[string]any{"history_depth": int64(2)}, "reused", false, true),
			want: service.PolicyDecision{Allowed: true},
		},
		"history off ignores the stated matches": {
			in:   evaluatePassword(map[string]any{}, "reused", true, true),
			want: service.PolicyDecision{Allowed: true},
		},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := newEvaluateService(t).Evaluate(ctx, tc.in)
			require.NoError(t, err)
			assert.Equal(t, tc.want, *got)
		})
	}
}

// A dry run knows the project's hashing method, so it refuses what a real
// password set in that project would.
func TestPolicyService_EvaluateKnowsTheHashingMethod(t *testing.T) {
	hasher, err := (&crypto.HashConfig{
		Hasher: crypto.HasherConfig{Algorithm: crypto.HashNameBcrypt, Params: map[string]any{"cost": 4}},
	}).NewHasher()
	require.NoError(t, err)
	svc := service.NewPolicyService(service.NewPool(servicemocks.NewMockPool(gomock.NewController(t))), mustPolicyEngine(t),
		service.WithPolicyProjectHashers(service.FixedProjectHasherResolver{Hasher: hasher}))
	config := map[string]any{"max_length": int64(200)}

	for password, want := range map[string]map[string]any{
		strings.Repeat("a", 72):  nil,
		strings.Repeat("a", 200): {"max_length": int64(72)},
		strings.Repeat("ü", 37):  {"max_bytes": int64(72)},
	} {
		got, err := svc.Evaluate(t.Context(), evaluatePassword(config, password, true))
		require.NoError(t, err)
		assert.Equal(t, want == nil, got.Allowed)
		assert.Equal(t, want, got.Violations)
	}
}

// A dry run of the client admission policy answers what the OAuth server
// would for a client that presents the client ID, without fetching anything.
func TestPolicyService_EvaluateClientAdmit(t *testing.T) {
	ctx := context.Background()
	evaluate := func(config map[string]any, clientID string) service.EvaluatePolicyInput {
		return service.EvaluatePolicyInput{
			Name:        domain.PolicyClientAdmission,
			Config:      config,
			ClientAdmit: &service.ClientAdmitEvaluation{ClientID: clientID},
		}
	}
	named := map[string]any{"document_hosts": []string{"client.example.com"}}
	for name, tc := range map[string]struct {
		in   service.EvaluatePolicyInput
		want service.PolicyDecision
	}{
		"a host the policy names": {
			in:   evaluate(named, "https://client.example.com/oauth/client-metadata.json"),
			want: service.PolicyDecision{Allowed: true},
		},
		"a host the policy does not name": {
			in:   evaluate(named, "https://other.example.com/oauth/client-metadata.json"),
			want: service.PolicyDecision{Code: domain.ErrClientDocumentNotAdmitted().Code},
		},
		"a policy that sets nothing": {
			in:   evaluate(map[string]any{}, "https://other.example.com/oauth/client-metadata.json"),
			want: service.PolicyDecision{Allowed: true},
		},
		"a policy that names no host": {
			in:   evaluate(map[string]any{"document_hosts": []string{}}, "https://client.example.com/oauth/client-metadata.json"),
			want: service.PolicyDecision{Code: domain.ErrClientDocumentNotAdmitted().Code},
		},
		"a client ID that is no document URL": {
			in:   evaluate(named, "http://client.example.com/oauth/client-metadata.json"),
			want: service.PolicyDecision{Code: domain.ErrClientDocumentInvalid("").Code},
		},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := newEvaluateService(t).Evaluate(ctx, tc.in)
			require.NoError(t, err)
			assert.Equal(t, tc.want, *got)
		})
	}

	// An entry that is no host is refused as a publish refuses it.
	_, err := newEvaluateService(t).Evaluate(ctx, evaluate(map[string]any{"document_hosts": []string{"https://client.example.com"}}, "https://client.example.com/x"))
	assert.ErrorIs(t, err, domain.ErrPolicyInvalid(nil, nil))
}

// A dry run of the authentication policy returns the failed rule for the
// operation in the request, and the code only for the handoff: a token
// refresh and a session read have no refusal yet.
func TestPolicyService_EvaluateAuthentication(t *testing.T) {
	ctx := context.Background()
	evaluate := func(config map[string]any, operation string, checks ...domain.AuthCheck) service.EvaluatePolicyInput {
		return service.EvaluatePolicyInput{
			Name:           domain.PolicyAuthentication,
			Config:         config,
			Authentication: &service.AuthenticationEvaluation{Operation: operation, Checks: checks},
		}
	}
	required := map[string]any{"mfa_enforced": true}
	denied := service.PolicyDecision{Violations: map[string]any{"mfa": true}}
	for name, tc := range map[string]struct {
		in   service.EvaluatePolicyInput
		want service.PolicyDecision
	}{
		"a password alone at a handoff": {
			in:   evaluate(required, "auth.attempt.hand_off", &domain.AuthFactorPassword{}),
			want: service.PolicyDecision{Code: domain.ErrAuthAttemptUnmetAuthenticationRequirements().Code, Violations: denied.Violations},
		},
		"an identifier alone at a handoff": {
			in:   evaluate(required, "auth.attempt.hand_off", &domain.AuthFactorUser{}),
			want: denied,
		},
		"no checks at a handoff": {
			in:   evaluate(required, "auth.attempt.hand_off"),
			want: denied,
		},
		"an external sign-in alone at a handoff": {
			in:   evaluate(required, "auth.attempt.hand_off", &domain.AuthFactorSSO{}),
			want: service.PolicyDecision{Code: domain.ErrAuthAttemptUnmetAuthenticationRequirements().Code, Violations: denied.Violations},
		},
		"a password alone at a token refresh": {
			in:   evaluate(required, "token.refresh", &domain.AuthFactorPassword{}),
			want: denied,
		},
		"a password alone at a session read": {
			in:   evaluate(required, "session.read", &domain.AuthFactorPassword{}),
			want: denied,
		},
		"a passkey with user verification": {
			in:   evaluate(required, "auth.attempt.hand_off", &domain.AuthFactorPasskey{UserVerified: true}),
			want: service.PolicyDecision{Allowed: true},
		},
		"a policy that sets nothing": {
			in:   evaluate(map[string]any{}, "auth.attempt.hand_off", &domain.AuthFactorPassword{}),
			want: service.PolicyDecision{Allowed: true},
		},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := newEvaluateService(t).Evaluate(ctx, tc.in)
			require.NoError(t, err)
			assert.Equal(t, tc.want, *got)
		})
	}

	// The handler admits only the operations the template lists.
	_, err := newEvaluateService(t).Evaluate(ctx, evaluate(required, "user.create"))
	assert.ErrorIs(t, err, domain.ErrInternal(nil))
}

// The config is checked as a publish checks it, so a dry run of an invalid
// config is refused the same way, not evaluated.
func TestPolicyService_EvaluateChecksTheConfigLikeAPublish(t *testing.T) {
	ctx := context.Background()
	for name, in := range map[string]service.EvaluatePolicyInput{
		"settings that contradict each other":   evaluatePassword(map[string]any{"min_length": int64(20), "max_length": int64(10)}, "x", true),
		"a value outside the template's bounds": evaluatePassword(map[string]any{"min_length": int64(65)}, "x", true),
		"an unknown setting":                    evaluatePassword(map[string]any{"min_lenght": int64(12)}, "x", true),
		"no config":                             evaluatePassword(nil, "x", true),
		"an unknown operation":                  {Name: "unknown", Config: map[string]any{}},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := newEvaluateService(t).Evaluate(ctx, in)
			assert.ErrorIs(t, err, domain.ErrPolicyInvalid(nil, nil))
		})
	}
}

// Every operation with a template has a dry run: a template that lands
// without its case in Evaluate fails here rather than refusing every request.
func TestPolicyService_EvaluateCoversEveryTemplate(t *testing.T) {
	engine := mustPolicyEngine(t)
	for _, operation := range engine.Names() {
		t.Run(operation, func(t *testing.T) {
			in := service.EvaluatePolicyInput{Name: operation, Config: map[string]any{}}
			switch operation {
			case domain.PolicyPassword:
				in.PasswordSet = &service.PasswordSetEvaluation{Password: "x", SelfService: true}
			case domain.PolicySignUp:
				in.UserCreate = &service.UserCreateEvaluation{SolvedChallenge: domain.SignupGateProvider}
			case domain.PolicyClientAdmission:
				in.ClientAdmit = &service.ClientAdmitEvaluation{ClientID: "https://client.example.com/oauth/client-metadata.json"}
			case domain.PolicyAuthentication:
				in.Authentication = &service.AuthenticationEvaluation{Operation: "auth.attempt.hand_off"}
			case domain.PolicyFactorEnrollment:
				// The evaluate request has no branch for the policy yet.
				_, err := newEvaluateService(t).Evaluate(context.Background(), in)
				require.ErrorIs(t, err, domain.ErrPolicyInvalid(nil, nil))
				assert.ErrorContains(t, err, "no dry run for policy "+operation)
				return
			default:
				t.Fatalf("no dry run input for %s: add its case to Evaluate and here", operation)
			}
			_, err := newEvaluateService(t).Evaluate(context.Background(), in)
			require.NoError(t, err)
		})
	}
}
