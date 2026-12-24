//go:build postgres_integration || sqlite_integration

package cphttp_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zitadel/oidc/v3/pkg/op"

	"github.com/zitadel/nextgen/internal/cache"
	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/cell/assertion"
	"github.com/zitadel/nextgen/internal/cell/cphttp"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/dbtest"
	"github.com/zitadel/nextgen/internal/storage/events"
)

// database is one dialect the enrollment runs on; the build tags fill
// databases (open_*_test.go).
type database struct {
	name string
	open func(ctx context.Context) (dbtest.Pool, func(), error)
}

var databases []database

// recordingAuthority answers every question, and counts them: a credential
// in people stands for that person, refusedCredential is refused, and every
// other stands for user_1.
type recordingAuthority struct {
	asked  atomic.Int32
	people sync.Map
	// endpoint is the one the last question named.
	endpoint atomic.Value
}

// refusedCredential is the credential recordingAuthority refuses.
const refusedCredential = "zpat_refused"

func (a *recordingAuthority) Authorize(_ context.Context, req cell.AuthorizeRequest) (*cell.Answer, error) {
	a.asked.Add(1)
	a.endpoint.Store(req.Endpoint)
	if req.Credential == refusedCredential {
		return nil, cell.ErrRefused
	}
	userID := "user_1"
	if person, ok := a.people.Load(req.Credential); ok {
		userID = person.(string)
	}
	return &cell.Answer{Principal: cell.Principal{UserID: userID, Active: true, TokenType: "pat"}, Grants: []cell.Grant{}, ExpiresAt: time.Now().Add(10 * time.Second)}, nil
}

// platform is a platform serving /_cp/v1 over httptest, with a clock the
// test moves, and the cell side's stores beside it.
type platform struct {
	t         *testing.T
	db        *service.DB
	cells     *service.CellService
	authority *recordingAuthority
	server    *httptest.Server
	keys      service.KeyService
	projectID string
	offset    atomic.Int64
	// down makes the platform answer 502, as one that cannot be reached.
	down atomic.Bool
}

func (p *platform) now() time.Time { return time.Now().Add(time.Duration(p.offset.Load())) }

// advance moves the platform's clock.
func (p *platform) advance(d time.Duration) { p.offset.Add(int64(d)) }

func newPlatform(t *testing.T, d database) *platform {
	t.Helper()
	ctx := t.Context()
	pool, stop, err := d.open(ctx)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = pool.Close(context.Background())
		stop()
	})
	db := service.NewPool(pool)
	// Events of the cells go to a project of the test's own, as they go to
	// the platform project's.
	project := &domain.Project{Name: "platform-" + rand.Text(), Origins: []domain.Origin{}}
	require.NoError(t, db.Statements().CreateProject(ctx, project))
	t.Cleanup(func() { _, _ = db.Statements().DeleteProjectByID(context.Background(), project.ID) })

	material := make([]byte, domain.MasterKeySize)
	_, err = rand.Read(material)
	require.NoError(t, err)
	masterKey, err := domain.NewAESMasterKey("master-key", material, true)
	require.NoError(t, err)
	masterKeys, err := domain.NewMasterKeys([]domain.MasterKey{masterKey})
	require.NoError(t, err)

	p := &platform{t: t, db: db, authority: &recordingAuthority{}, projectID: project.ID}
	p.keys = service.NewKeyService(db, *masterKeys,
		cache.Disabled[service.CrypterCacheKey, op.Crypto]{},
		cache.Disabled[service.SigningKeyCacheKey, domain.SigningKey]{},
		cache.Disabled[service.SigningKeyCacheKey, []jose.JSONWebKey]{})
	p.cells = service.NewCellServiceWithClock(db, project.ID, p.now)
	handler := cphttp.PlatformHandler(cphttp.PlatformConfig{
		Authority: p.authority,
		Enroller:  p.cells,
		Verifier:  &assertion.Verifier{Store: p.cells, Now: p.now},
		// The platform's own cell is the test database's: every cell a
		// test adds is another, whose projects the platform holds only
		// placeholders of.
		Cells: service.NewCellCallService(db, project.ID, domain.DefaultCellID),
	})
	p.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p.down.Load() {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		handler.ServeHTTP(w, r)
	}))
	t.Cleanup(p.server.Close)
	return p
}

// addCell adds a pending cell as a platform admin would, and returns its id
// and join token.
func (p *platform) addCell() (string, string) {
	p.t.Helper()
	cellID := "t" + strings.ToLower(rand.Text()[:10])
	c, token, err := p.cells.Create(p.t.Context(), cellID, "us", "https://"+cellID+".example.com")
	require.NoError(p.t, err)
	assert.Equal(p.t, cell.CellPending, c.State)
	return cellID, token
}

func (p *platform) state(cellID string) cell.CellState {
	p.t.Helper()
	c, err := p.db.Statements().GetCell(p.t.Context(), cellID)
	require.NoError(p.t, err)
	return c.State
}

// join enrolls cellID with token, as the cell does at start.
func (p *platform) join(cellID, token string) *service.CellKeyService {
	p.t.Helper()
	keys := service.NewCellKeyService(p.db, p.keys, cellID)
	require.NoError(p.t, cphttp.Join(p.t.Context(), p.server.Client(), p.server.URL, cellID, token, keys))
	return keys
}

// rawJoin sends a join of its own.
func (p *platform) rawJoin(cellID, token string, public ed25519.PublicKey) (int, string) {
	p.t.Helper()
	body, err := json.Marshal(cell.JoinRequest{CellID: cellID, JoinToken: token, PublicKey: public})
	require.NoError(p.t, err)
	return p.send(http.MethodPost, cell.PathJoin, body, "")
}

// send sends a request with the assertion given, none when empty.
func (p *platform) send(method, path string, body []byte, signed string) (int, string) {
	p.t.Helper()
	req, err := http.NewRequestWithContext(p.t.Context(), method, p.server.URL+path, bytes.NewReader(body))
	require.NoError(p.t, err)
	if signed != "" {
		req.Header.Set(cell.AssertionHeader, signed)
	}
	resp, err := p.server.Client().Do(req)
	require.NoError(p.t, err)
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(raw)
}

// authorize asks /_cp/v1/authorize signed with key at the platform's now.
func (p *platform) authorize(cellID string, key assertion.Key) (int, string) {
	p.t.Helper()
	body := []byte(`{"credential":"zpat_x","endpoint":"api"}`)
	signed, err := assertion.Sign(key, cellID, http.MethodPost, cell.PathAuthorize, body, p.now())
	require.NoError(p.t, err)
	return p.send(http.MethodPost, cell.PathAuthorize, body, signed)
}

func newPublicKey(t *testing.T) ed25519.PublicKey {
	t.Helper()
	public, _, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	return public
}

// capture remembers the last request a cell sent.
type capture struct {
	mu     sync.Mutex
	header http.Header
	body   []byte
	base   http.RoundTripper
}

func (c *capture) RoundTrip(req *http.Request) (*http.Response, error) {
	body, _ := io.ReadAll(req.Body)
	c.mu.Lock()
	c.header, c.body = req.Header.Clone(), body
	c.mu.Unlock()
	req.Body = io.NopCloser(bytes.NewReader(body))
	return c.base.RoundTrip(req)
}

func TestEnrollment(t *testing.T) {
	require.NotEmpty(t, databases)
	for _, d := range databases {
		t.Run(d.name, func(t *testing.T) {
			p := newPlatform(t, d)

			t.Run("a cell joins and signs a call the platform accepts", func(t *testing.T) {
				cellID, token := p.addCell()
				keys := p.join(cellID, token)
				assert.Equal(t, cell.CellActive, p.state(cellID))
				joined, err := keys.HasKey(t.Context())
				require.NoError(t, err)
				assert.True(t, joined)
				// A cell that joined does not join again.
				require.NoError(t, cphttp.Join(t.Context(), p.server.Client(), p.server.URL, cellID, "", keys))

				recorder := &capture{base: p.server.Client().Transport}
				client := cphttp.NewClient(p.server.URL, cphttp.NewSignedClient(cellID, keys, recorder))
				before := p.authority.asked.Load()
				answer, err := client.Authorize(t.Context(), cell.AuthorizeRequest{Credential: "zpat_x", Endpoint: cell.EndpointAPI})
				require.NoError(t, err)
				assert.Equal(t, "user_1", answer.Principal.UserID)
				assert.Equal(t, before+1, p.authority.asked.Load())

				// The same call again, its assertion replayed, is refused.
				status, body := p.send(http.MethodPost, cell.PathAuthorize, recorder.body, recorder.header.Get(cell.AssertionHeader))
				assert.Equal(t, http.StatusUnauthorized, status, body)
				assert.Contains(t, body, cell.ErrCodeAssertionRefused)
				// A changed body, path or method under its assertion is too.
				fresh := func() string {
					_, err := client.Authorize(t.Context(), cell.AuthorizeRequest{Credential: "zpat_x", Endpoint: cell.EndpointAPI})
					require.NoError(t, err)
					return recorder.header.Get(cell.AssertionHeader)
				}
				status, _ = p.send(http.MethodPost, cell.PathAuthorize, []byte(`{"credential":"zpat_y","endpoint":"api"}`), fresh())
				assert.Equal(t, http.StatusUnauthorized, status, "changed body")
				status, _ = p.send(http.MethodPost, "/_cp/v1/events", recorder.body, fresh())
				assert.Equal(t, http.StatusUnauthorized, status, "changed path")
				status, _ = p.send(http.MethodPut, cell.PathAuthorize, recorder.body, fresh())
				assert.Equal(t, http.StatusUnauthorized, status, "changed method")
				assert.Equal(t, before+4, p.authority.asked.Load(), "no refused call reached the authority: the four accepted ones did")

				// The join and the call are the platform project's events.
				page, err := p.db.Statements().ListEvents(t.Context(), events.ListOptions(p.projectID, 100))
				require.NoError(t, err)
				seen := map[domain.EventType]bool{}
				for _, ev := range page.Items {
					if ev.EntityID != nil && *ev.EntityID == cellID {
						seen[ev.EventType] = true
					}
				}
				assert.True(t, seen[domain.EventTypeCellCreated], "cell.created")
				assert.True(t, seen[domain.EventTypeCellJoined], "cell.joined")
			})

			t.Run("an unsigned call is refused, and the client never takes it for a refused credential", func(t *testing.T) {
				before := p.authority.asked.Load()
				_, err := cphttp.NewClient(p.server.URL, p.server.Client()).Authorize(t.Context(), cell.AuthorizeRequest{Credential: "zpat_x", Endpoint: cell.EndpointAPI})
				require.Error(t, err)
				assert.NotErrorIs(t, err, cell.ErrRefused)
				assert.Equal(t, before, p.authority.asked.Load())
			})

			t.Run("a join token works once", func(t *testing.T) {
				cellID, token := p.addCell()
				status, body := p.rawJoin(cellID, "zcjt_wrong", newPublicKey(t))
				assert.Equal(t, http.StatusUnauthorized, status, body)
				assert.Contains(t, body, cell.ErrCodeJoinRefused)
				assert.Equal(t, cell.CellPending, p.state(cellID), "a wrong token changes nothing")

				first := newPublicKey(t)
				status, body = p.rawJoin(cellID, token, first)
				require.Equal(t, http.StatusOK, status, body)
				assert.Contains(t, body, `"state":"active"`)
				// The same join again is answered as it was: the cell lost the answer.
				status, body = p.rawJoin(cellID, token, first)
				assert.Equal(t, http.StatusOK, status, body)
				// The token with another key is refused.
				status, body = p.rawJoin(cellID, token, newPublicKey(t))
				assert.Equal(t, http.StatusUnauthorized, status, body)
				assert.Contains(t, body, cell.ErrCodeJoinRefused)
				// A cell joining with a reused token through Join learns so.
				err := cphttp.Join(t.Context(), p.server.Client(), p.server.URL, cellID, token, service.NewCellKeyService(p.db, p.keys, cellID+"x"))
				assert.ErrorIs(t, err, cell.ErrJoinRefused)
			})

			t.Run("an expired join token is refused", func(t *testing.T) {
				cellID, token := p.addCell()
				p.advance(domain.CellJoinTokenTTL + time.Second)
				t.Cleanup(func() { p.advance(-domain.CellJoinTokenTTL - time.Second) })
				status, body := p.rawJoin(cellID, token, newPublicKey(t))
				assert.Equal(t, http.StatusUnauthorized, status, body)
				assert.Equal(t, cell.CellPending, p.state(cellID))
			})

			t.Run("a pending cell's join token joins no other cell", func(t *testing.T) {
				cellID, _ := p.addCell()
				_, otherToken := p.addCell()
				status, body := p.rawJoin(cellID, otherToken, newPublicKey(t))
				assert.Equal(t, http.StatusUnauthorized, status, body)
			})

			t.Run("a cell rotates its key, and the old one works until it retires", func(t *testing.T) {
				cellID, token := p.addCell()
				keys := p.join(cellID, token)
				old, err := keys.SigningKey(t.Context())
				require.NoError(t, err)

				signed := cphttp.NewSignedClient(cellID, keys, p.server.Client().Transport)
				require.NoError(t, cphttp.RotateKey(t.Context(), signed, p.server.URL, cellID, keys, time.Minute))
				current, err := keys.SigningKey(t.Context())
				require.NoError(t, err)
				assert.NotEqual(t, old.ID, current.ID)

				_, err = cphttp.NewClient(p.server.URL, signed).Authorize(t.Context(), cell.AuthorizeRequest{Credential: "zpat_x", Endpoint: cell.EndpointAPI})
				require.NoError(t, err, "the new key signs")
				status, body := p.authorize(cellID, old)
				assert.Equal(t, http.StatusOK, status, "the old key works until it retires: %s", body)

				p.advance(2 * time.Minute)
				t.Cleanup(func() { p.advance(-2 * time.Minute) })
				status, body = p.authorize(cellID, old)
				assert.Equal(t, http.StatusUnauthorized, status, "a retired key: %s", body)
				status, body = p.authorize(cellID, current)
				assert.Equal(t, http.StatusOK, status, body)

				// A cell adds keys only to itself.
				other, otherToken := p.addCell()
				p.join(other, otherToken)
				rotate, err := json.Marshal(cell.RotateKeyRequest{PublicKey: newPublicKey(t), RetireAfter: p.now().Add(time.Minute)})
				require.NoError(t, err)
				path := strings.Replace(cell.PathRotateKey, "{cell_id}", other, 1)
				signedRotate, err := assertion.Sign(current, cellID, http.MethodPost, path, rotate, p.now())
				require.NoError(t, err)
				status, body = p.send(http.MethodPost, path, rotate, signedRotate)
				assert.Equal(t, http.StatusForbidden, status, body)
			})

			t.Run("an unknown key and a retired cell are refused", func(t *testing.T) {
				cellID, token := p.addCell()
				keys := p.join(cellID, token)
				key, err := keys.SigningKey(t.Context())
				require.NoError(t, err)

				_, private, err := ed25519.GenerateKey(rand.Reader)
				require.NoError(t, err)
				status, body := p.authorize(cellID, assertion.Key{ID: "unknown", Private: private})
				assert.Equal(t, http.StatusUnauthorized, status, body)
				status, body = p.authorize(cellID, assertion.Key{ID: key.ID, Private: private})
				assert.Equal(t, http.StatusUnauthorized, status, "another key under the cell's kid: %s", body)

				moved, err := p.db.Statements().SetCellState(t.Context(), cellID, cell.CellActive, cell.CellRetired, time.Now())
				require.NoError(t, err)
				require.True(t, moved)
				status, body = p.authorize(cellID, key)
				assert.Equal(t, http.StatusUnauthorized, status, "a retired cell: %s", body)
			})

			t.Run("assertions out of their time are refused", func(t *testing.T) {
				cellID, token := p.addCell()
				keys := p.join(cellID, token)
				key, err := keys.SigningKey(t.Context())
				require.NoError(t, err)
				body := []byte(`{"credential":"zpat_x","endpoint":"api"}`)
				claims := assertion.Claims{
					Issuer: cellID, Audience: assertion.Audience, ID: rand.Text(), Method: http.MethodPost,
					Path: cell.PathAuthorize, BodySHA256: assertion.BodyHash(body),
				}
				expired := claims
				expired.IssuedAt, expired.Expiry = p.now().Add(-2*time.Minute).Unix(), p.now().Add(-time.Minute).Unix()
				tooLong := claims
				tooLong.IssuedAt, tooLong.Expiry = p.now().Unix(), p.now().Add(5*time.Minute).Unix()
				otherAudience := claims
				otherAudience.IssuedAt, otherAudience.Expiry, otherAudience.Audience = p.now().Unix(), p.now().Add(time.Minute).Unix(), "eu1"
				for name, c := range map[string]assertion.Claims{"expired": expired, "too long-lived": tooLong, "wrong audience": otherAudience} {
					signed, err := assertion.SignClaims(key, c)
					require.NoError(t, err)
					status, answer := p.send(http.MethodPost, cell.PathAuthorize, body, signed)
					assert.Equal(t, http.StatusUnauthorized, status, "%s: %s", name, answer)
				}
			})
		})
	}
}
