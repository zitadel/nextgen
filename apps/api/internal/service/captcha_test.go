package service_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

func TestTurnstileVerifier(t *testing.T) {
	for name, tt := range map[string]struct {
		status int
		body   string
		want   error
	}{
		"a solved captcha":         {http.StatusOK, `{"success":true}`, nil},
		"a token it refuses":       {http.StatusOK, `{"success":false,"error-codes":["invalid-input-response"]}`, domain.ErrSignUpCaptchaRefused(nil)},
		"a token used before":      {http.StatusOK, `{"success":false,"error-codes":["timeout-or-duplicate"]}`, domain.ErrSignUpCaptchaRefused(nil)},
		"a secret key it refuses":  {http.StatusBadRequest, `{"success":false,"error-codes":["invalid-input-secret"]}`, domain.ErrSignUpCaptchaNotConfigured()},
		"its own fault":            {http.StatusOK, `{"success":false,"error-codes":["internal-error"]}`, domain.ErrInternal(nil)},
		"its own fault, by status": {http.StatusServiceUnavailable, `{"success":false}`, domain.ErrInternal(nil)},
		"an answer of a proxy":     {http.StatusBadGateway, `<html></html>`, domain.ErrInternal(nil)},
	} {
		t.Run(name, func(t *testing.T) {
			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = io.WriteString(w, tt.body)
			}))
			defer provider.Close()

			err := service.NewTurnstileVerifier(provider.Client(), provider.URL).Verify(t.Context(), domain.NewSecret("key"), "token", "")

			if tt.want == nil {
				assert.NoError(t, err)
				return
			}
			assert.ErrorIs(t, err, tt.want)
		})
	}
}
