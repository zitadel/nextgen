package api

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/api/middleware"
	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/cell/assertion"
	"github.com/zitadel/nextgen/internal/domain"
)

// oneCell is the platform's record of the cell us1: its key, and the project
// placed on it. No jti is a replay.
type oneCell struct {
	key     assertion.Key
	project string
}

func (c oneCell) PublicKey(_ context.Context, cellID, keyID string, _ time.Time) (ed25519.PublicKey, error) {
	if cellID != "us1" || keyID != c.key.ID {
		return nil, assertion.ErrUnknownKey
	}
	return c.key.Private.Public().(ed25519.PublicKey), nil
}

func (oneCell) UseJTI(context.Context, string, string, time.Time, time.Time) (bool, error) {
	return true, nil
}

func (c oneCell) ProjectCell(_ context.Context, projectID string) (string, error) {
	if projectID != c.project {
		return "eu1", nil
	}
	return "us1", nil
}

// The platform takes the client's address from a cell's word only once every
// check of the word has passed, and serves a word without one as before.
func TestAVouchedClientAddressIsTakenOnlyFromAVerifiedWord(t *testing.T) {
	t.Parallel()
	const (
		project = "proj_us1_01KWH1P4MYS7F0N9WD3P2E4YM5"
		moved   = "proj_us1_01KWH1P4MYS7F0N9WD3P2E4YM6"
		secret  = "zs_us1_secret"
		client  = "203.0.113.9"
		hop     = "198.51.100.7"
	)
	_, private, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	_, stranger, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	platform := oneCell{key: assertion.Key{ID: "kid", Private: private}, project: project}

	tests := []struct {
		name string
		// change changes the word before the cell signs it, tamper after.
		change, tamper func(*cell.Vouch)
		key            assertion.Key
		project        string
		// want is the address served; "" for a refusal.
		want string
	}{
		{name: "a verified word's address", want: client},
		{name: "an IPv6 address", change: func(v *cell.Vouch) { v.ClientAddress = "2001:db8::1" }, want: "2001:db8::1"},
		{name: "a word without an address", change: func(v *cell.Vouch) { v.ClientAddress = "" }, want: hop},
		{name: "a word whose address is none", change: func(v *cell.Vouch) { v.ClientAddress = "not-an-ip" }, want: hop},
		{name: "an address changed after the cell signed the word", tamper: func(v *cell.Vouch) { v.ClientAddress = "203.0.113.66" }},
		{name: "a word signed with another key", key: assertion.Key{ID: "kid", Private: stranger}},
		{name: "a word for another credential", change: func(v *cell.Vouch) { v.CredentialSHA256 = domain.HashSecret("another") }},
		{name: "a word for another project", change: func(v *cell.Vouch) { v.ProjectID = moved }},
		{name: "a word for no secret", change: func(v *cell.Vouch) { v.TokenType = domain.TokenTypeSessionToken.String() }},
		{name: "a word for an expired secret", change: func(v *cell.Vouch) { v.ExpiresAt = new(time.Now().Add(-time.Minute)) }},
		{name: "a project placed on another cell", change: func(v *cell.Vouch) { v.ProjectID = moved }, project: moved},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var served string
			handler := WithCellVouches(CellVouches{Verifier: &assertion.Verifier{Store: platform}, Cells: platform},
				middleware.WithUserAgentMiddleware(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
					ua, _ := middleware.UserAgentFromContext(r.Context())
					served = ua.IP
				})))

			vouch := cell.Vouch{
				CredentialSHA256: domain.HashSecret(secret), ProjectID: project,
				TokenType: domain.TokenTypeProjectToken.String(), ClientAddress: client,
			}
			if tt.change != nil {
				tt.change(&vouch)
			}
			signed, err := encodeVouch(vouch)
			require.NoError(t, err)
			key, path := platform.key, "/api/v1/projects/"+project+"/members"
			if tt.key.ID != "" {
				key = tt.key
			}
			if tt.project != "" {
				path = "/api/v1/projects/" + tt.project + "/members"
			}
			r := httptest.NewRequest(http.MethodGet, path, nil)
			r.RemoteAddr = hop + ":54321"
			r.Header.Set("Authorization", "Bearer "+secret)
			word, err := assertion.SignVouched(key, "us1", r.Method, assertion.Target(r.URL), nil, signed, time.Now())
			require.NoError(t, err)
			r.Header.Set(cell.AssertionHeader, word)
			if tt.tamper != nil {
				tt.tamper(&vouch)
				signed, err = encodeVouch(vouch)
				require.NoError(t, err)
			}
			r.Header.Set(cell.VouchHeader, signed)

			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			assert.Equal(t, tt.want, served)
			if tt.want == "" {
				assert.Equal(t, http.StatusUnauthorized, w.Code)
			}
		})
	}
}
