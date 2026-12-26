//go:build postgres_integration || sqlite_integration

package helpers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

const (
	// TurnstileSecret is the only secret key the harness's captcha provider
	// knows.
	TurnstileSecret = "test-turnstile-secret"
	// TurnstileToken starts every token that provider accepts, once.
	TurnstileToken = "human-"
)

// NewSignInService builds the sign-in an application's own server makes, in a
// deployment with this root account. Its captcha tokens are checked by a
// stand-in for Cloudflare that spends them.
func (h *Harness) NewSignInService(t testing.TB, root domain.RootAccount) service.SignInService {
	t.Helper()
	var mutex sync.Mutex
	spent := map[string]bool{}
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mutex.Lock()
		defer mutex.Unlock()
		answer := map[string]any{"success": true}
		token := r.PostFormValue("response")
		switch {
		case r.PostFormValue("secret") != TurnstileSecret:
			answer = map[string]any{"error-codes": []string{"invalid-input-secret"}}
		case !strings.HasPrefix(token, TurnstileToken):
			answer = map[string]any{"error-codes": []string{"invalid-input-response"}}
		case spent[token]:
			answer = map[string]any{"error-codes": []string{"timeout-or-duplicate"}}
		}
		spent[token] = true
		_ = json.NewEncoder(w).Encode(answer)
	}))
	return service.NewSignInService(service.SignInDeps{
		DB:          h.EnsureServiceDB(t),
		Attempts:    h.EnsureAuthAttemptService(t),
		Sessions:    h.EnsureSessionService(t),
		Users:       h.EnsureUserService(t),
		Schemas:     h.EnsureSchemaStore(t),
		Hashers:     h.EnsureProjectHashers(t),
		Passwords:   h.EnsurePasswordPolicy(t),
		SignUps:     h.EnsureUserCreatePolicy(t),
		ProofOfWork: service.NewSignupProtection(h.EnsureServiceDB(t), h.EnsureKeyService(t), h.EnsureUserCreatePolicy(t)),
		Variables:   h.EnsureVariableService(t),
		Keys:        h.EnsureKeyService(t),
		Turnstile:   service.NewTurnstileVerifier(provider.Client(), provider.URL),

		IDPConnections: h.EnsureIDPConnectionService(t),
		HTTPClient:     h.EnsureHttpClient(t),

		AuthRequests: service.NewSignInAuthRequests(
			service.NewAuthRequestService(h.EnsureServiceDB(t), h.EnsureKeyService(t)),
			h.EnsureClientDirectory(t), h.EnsureServiceDB(t), nil),
		Requirements: h.newAuthenticationPolicy(t),
		Root:         root,
	})
}
