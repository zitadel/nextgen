//go:build postgres_integration || sqlite_integration

package helpers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/httputil"
	"github.com/zitadel/nextgen/internal/service"
)

// TestEgress is the egress policy of the server under test: the shipped deny
// list with loopback allowed back, as an operator allows it for local
// development, so a test's own Resend or SMTP server is reachable.
var TestEgress = httputil.ClientConfig{
	DenyList:  httputil.DefaultDenyList,
	AllowList: []string{"127.0.0.0/8", "localhost"},
}

// ResendMessage is one message the fake Resend API took.
type ResendMessage struct {
	APIKey  string
	From    string   `json:"from"`
	To      []string `json:"to"`
	Subject string   `json:"subject"`
	Text    string   `json:"text"`
	HTML    string   `json:"html"`
}

// FakeResend stands in for Resend's API. Tests share it, so each names its
// own API key and reads only the messages sent with it.
type FakeResend struct {
	URL      string
	mu       sync.Mutex
	messages []ResendMessage
}

var (
	fakeResendOnce sync.Once
	fakeResend     *FakeResend
)

// Resend returns the fake Resend API the server under test sends to. An API
// key starting with "refuse" is answered 403.
func Resend() *FakeResend {
	fakeResendOnce.Do(func() {
		f := &FakeResend{}
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := r.Header.Get("Authorization")
			var m ResendMessage
			if err := json.NewDecoder(r.Body).Decode(&m); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			m.APIKey = key[len("Bearer "):]
			if len(m.APIKey) >= 6 && m.APIKey[:6] == "refuse" {
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte(`{"statusCode":403,"message":"The domain is not verified."}`))
				return
			}
			f.mu.Lock()
			f.messages = append(f.messages, m)
			f.mu.Unlock()
			_, _ = w.Write([]byte(`{"id":"re_test"}`))
		}))
		f.URL = server.URL
		fakeResend = f
	})
	return fakeResend
}

// Messages returns what was sent with apiKey.
func (f *FakeResend) Messages(apiKey string) []ResendMessage {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []ResendMessage
	for _, m := range f.messages {
		if m.APIKey == apiKey {
			out = append(out, m)
		}
	}
	return out
}

// EnsureMailer is the server's mailer: it sends to [Resend] and to any SMTP
// server on loopback.
func (h *Harness) EnsureMailer(t testing.TB) *service.Mailer {
	t.Helper()
	h.mailer.mutex.Lock()
	defer h.mailer.mutex.Unlock()

	if h.mailer.value == nil {
		mailer, err := service.NewMailer(h.EnsureServiceDB(t), h.EnsureLiveConfigService(t), h.EnsureVariableService(t), service.MailerConfig{
			Egress:            TestEgress,
			ResendBaseURL:     Resend().URL,
			PlatformProjectID: h.platformProjectID(t),
		})
		require.NoError(t, err)
		h.mailer.value = mailer
	}
	return h.mailer.value
}
