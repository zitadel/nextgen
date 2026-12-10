package email_test

import (
	"context"
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/email"
	"github.com/zitadel/nextgen/internal/email/emailtest"
	"github.com/zitadel/nextgen/internal/httputil"
)

// loopbackEgress is the egress policy with loopback allowed back, as an
// operator allows it for local development.
var loopbackEgress = httputil.ClientConfig{
	DenyList:  httputil.DefaultDenyList,
	AllowList: []string{"127.0.0.0/8"},
}

func message() email.Message {
	return email.Message{
		From:    "Shop <no-reply@shop.example>",
		To:      "ana@example.com",
		Subject: "123456 is your code",
		Text:    "code 123456",
		HTML:    "<p>code 123456</p>",
	}
}

func TestResendSendsTheMessage(t *testing.T) {
	var got struct {
		From    string   `json:"from"`
		To      []string `json:"to"`
		Subject string   `json:"subject"`
		HTML    string   `json:"html"`
		Text    string   `json:"text"`
	}
	var auth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/emails", r.URL.Path)
		auth = r.Header.Get("Authorization")
		require.NoError(t, json.NewDecoder(r.Body).Decode(&got))
		_, _ = io.WriteString(w, `{"id":"re_1"}`)
	}))
	defer server.Close()
	client, err := loopbackEgress.NewClient()
	require.NoError(t, err)

	err = email.Resend{Client: client, BaseURL: server.URL, APIKey: "re_key"}.Send(context.Background(), message())
	require.NoError(t, err)
	assert.Equal(t, "Bearer re_key", auth)
	assert.Equal(t, "Shop <no-reply@shop.example>", got.From)
	assert.Equal(t, []string{"ana@example.com"}, got.To)
	assert.Equal(t, "123456 is your code", got.Subject)
	assert.Equal(t, "code 123456", got.Text)
}

func TestResendRefusalNamesTheProvidersMessage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, `{"statusCode":403,"message":"The shop.example domain is not verified.","name":"validation_error"}`)
	}))
	defer server.Close()
	client, err := loopbackEgress.NewClient()
	require.NoError(t, err)

	err = email.Resend{Client: client, BaseURL: server.URL, APIKey: "re_key"}.Send(context.Background(), message())
	var refused *email.ProviderError
	require.ErrorAs(t, err, &refused)
	assert.Equal(t, 403, refused.Status)
	assert.Equal(t, "The shop.example domain is not verified.", refused.Detail)
}

func TestResendFollowsTheEgressPolicy(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("a denied address was reached")
	}))
	defer server.Close()
	client, err := httputil.ClientConfig{DenyList: httputil.DefaultDenyList}.NewClient()
	require.NoError(t, err)

	err = email.Resend{Client: client, BaseURL: server.URL, APIKey: "re_key"}.Send(context.Background(), message())
	var denied *httputil.AddressDeniedError
	assert.ErrorAs(t, err, &denied)
}

func TestSMTPDeliversWithAuth(t *testing.T) {
	server := emailtest.NewSMTPServer(t)
	dial, err := loopbackEgress.NewDialer()
	require.NoError(t, err)

	err = email.SMTP{Dial: dial, Host: server.Host, Port: server.Port, Username: "shop", Password: "s3cret"}.Send(context.Background(), message())
	require.NoError(t, err)

	received := server.Messages()
	require.Len(t, received, 1)
	assert.Equal(t, "shop:s3cret", received[0].Auth)
	assert.Equal(t, "no-reply@shop.example", received[0].From)
	assert.Equal(t, []string{"ana@example.com"}, received[0].To)
	subject, err := new(mime.WordDecoder).DecodeHeader(received[0].Message.Header.Get("Subject"))
	require.NoError(t, err)
	assert.Equal(t, "123456 is your code", subject)

	_, params, err := mime.ParseMediaType(received[0].Message.Header.Get("Content-Type"))
	require.NoError(t, err)
	parts := multipart.NewReader(received[0].Message.Body, params["boundary"])
	var bodies []string
	for {
		part, err := parts.NextPart()
		if err != nil {
			break
		}
		body, _ := io.ReadAll(part)
		bodies = append(bodies, part.Header.Get("Content-Type")+"|"+string(body))
	}
	assert.Equal(t, []string{"text/plain; charset=utf-8|code 123456", "text/html; charset=utf-8|<p>code 123456</p>"}, bodies)
}

func TestSMTPRefusalKeepsTheReplyCode(t *testing.T) {
	server := emailtest.NewSMTPServer(t)
	server.Reject = "550 sender refused"
	dial, err := loopbackEgress.NewDialer()
	require.NoError(t, err)

	err = email.SMTP{Dial: dial, Host: server.Host, Port: server.Port}.Send(context.Background(), message())
	var refused *email.ProviderError
	require.ErrorAs(t, err, &refused)
	assert.Equal(t, 550, refused.Status)
}

func TestSMTPFollowsTheEgressPolicy(t *testing.T) {
	server := emailtest.NewSMTPServer(t)
	dial, err := httputil.ClientConfig{DenyList: httputil.DefaultDenyList}.NewDialer()
	require.NoError(t, err)

	err = email.SMTP{Dial: dial, Host: server.Host, Port: server.Port}.Send(context.Background(), message())
	var denied *httputil.AddressDeniedError
	assert.ErrorAs(t, err, &denied)
	assert.Empty(t, server.Messages())
}

func TestMessageRefusesHeaderInjection(t *testing.T) {
	msg := message()
	msg.Subject = "hi\r\nBcc: someone@example.com"
	assert.Error(t, msg.Validate())
	msg = message()
	msg.To = "ana@example.com\r\nBcc: x@example.com"
	assert.Error(t, msg.Validate())
}

func TestRenderTemplates(t *testing.T) {
	subject, text, html, err := email.Render(email.TemplatePasswordReset, email.Content{Name: "Shop", Code: "042917", Minutes: 10})
	require.NoError(t, err)
	assert.Equal(t, "042917 is your code to reset your password", subject)
	assert.Contains(t, text, "042917")
	assert.Contains(t, html, "042917")

	_, _, html, err = email.Render(email.TemplateInvitation, email.Content{Name: "Shop", Link: `https://shop.example/accept?x="><script>`})
	require.NoError(t, err)
	assert.NotContains(t, html, "<script>")

	_, _, _, err = email.Render("nope", email.Content{})
	assert.Error(t, err)
}
