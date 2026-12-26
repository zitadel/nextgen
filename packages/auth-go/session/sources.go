package session

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.zitadel.com/auth/config"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/internal/wire"
)

// CookieName is the session cookie over https. Over http on a loopback address
// it has no __Host- prefix.
const CookieName = "__Host-zitadel-session"

const (
	chunkSize = 4000
	maxChunks = 9
	purpose   = "session"
	idPurpose = "session-id"
)

// ZitadelCookieOption changes a session source that uses cookies.
type ZitadelCookieOption func(*cookieNames)

type cookieNames struct {
	name   string
	secure bool
}

// Insecure drops the __Host- prefix and the Secure attribute, for http on a
// loopback address only.
func Insecure() ZitadelCookieOption {
	return func(c *cookieNames) { c.name, c.secure = strings.TrimPrefix(CookieName, "__Host-"), false }
}

func names(opts []ZitadelCookieOption) cookieNames {
	c := cookieNames{name: CookieName, secure: true}
	for _, o := range opts {
		o(&c)
	}
	return c
}

func (c cookieNames) cookie(name, value string, maxAge int) *http.Cookie {
	return &http.Cookie{Name: name, Value: value, Path: "/", MaxAge: maxAge, Secure: c.secure, HttpOnly: true, SameSite: http.SameSiteLaxMode}
}

// expired reports whether the idle limit or the maximum life has passed.
func expired(s ZitadelUserSession, l config.ZitadelLifetime, now time.Time) bool {
	return !now.Before(s.CreatedAt.Add(l.Max)) || !now.Before(s.LastUsed.Add(l.Idle))
}

func maxAge(s ZitadelUserSession, l config.ZitadelLifetime, now time.Time) int {
	return max(1, int(s.CreatedAt.Add(l.Max).Sub(now)/time.Second))
}

// ZitadelCookieSession keeps the whole session in an encrypted cookie, split
// into at most 9 chunks when large.
type ZitadelCookieSession struct {
	sealer   credential.ZitadelSealer
	lifetime config.ZitadelLifetime
	clock    func() time.Time
	names    cookieNames
}

// NewCookie needs all its helpers.
func NewCookie(sealer credential.ZitadelSealer, lifetime config.ZitadelLifetime, clock func() time.Time, opts ...ZitadelCookieOption) (*ZitadelCookieSession, error) {
	if sealer.IsZero() {
		return nil, failure.ConfigInvalid("secrets")
	}
	if err := lifetime.Validate(); err != nil {
		return nil, err
	}
	return &ZitadelCookieSession{sealer: sealer, lifetime: lifetime, clock: clock, names: names(opts)}, nil
}

// Load reads the cookie. A cookie that cannot be opened or has ended counts as
// no session.
func (c *ZitadelCookieSession) Load(r *http.Request) (ZitadelUserSession, bool, error) {
	var value strings.Builder
	chunks := 0
	if one, err := r.Cookie(c.names.name); err == nil {
		value.WriteString(one.Value)
	} else {
		for i := 1; i <= maxChunks; i++ {
			part, err := r.Cookie(c.names.name + "." + strconv.Itoa(i))
			if err != nil {
				break
			}
			value.WriteString(part.Value)
			chunks = i
		}
	}
	if value.Len() == 0 {
		return ZitadelUserSession{}, false, nil
	}
	raw, err := c.sealer.Open(purpose, value.String())
	if err != nil {
		return ZitadelUserSession{}, false, nil
	}
	s, err := decode(raw, c.clock)
	if err != nil || expired(s, c.lifetime, c.clock()) {
		return ZitadelUserSession{}, false, nil
	}
	s.chunks, s.stored = chunks, true
	return s, true, nil
}

// Save seals the session into one cookie or several chunks, and clears the
// parts that are no longer used.
func (c *ZitadelCookieSession) Save(_ context.Context, s ZitadelUserSession) ([]*http.Cookie, error) {
	raw, err := encode(s)
	if err != nil {
		return nil, failure.New(failure.CodeSessionTooLarge, failure.Cause(err))
	}
	value, err := c.sealer.Seal(purpose, raw)
	if err != nil {
		return nil, err
	}
	age := maxAge(s, c.lifetime, c.clock())
	var out []*http.Cookie
	used := 0
	if len(value) <= chunkSize {
		out = append(out, c.names.cookie(c.names.name, value, age))
	} else {
		if len(value) > chunkSize*maxChunks {
			return nil, failure.New(failure.CodeSessionTooLarge)
		}
		for i := 0; i*chunkSize < len(value); i++ {
			used = i + 1
			part := value[i*chunkSize : min(len(value), (i+1)*chunkSize)]
			out = append(out, c.names.cookie(c.names.name+"."+strconv.Itoa(used), part, age))
		}
		out = append(out, c.names.cookie(c.names.name, "", -1))
	}
	for i := used + 1; i <= s.chunks; i++ {
		out = append(out, c.names.cookie(c.names.name+"."+strconv.Itoa(i), "", -1))
	}
	return out, nil
}

// End clears the cookie and its chunks.
func (c *ZitadelCookieSession) End(_ context.Context, s ZitadelUserSession) ([]*http.Cookie, error) {
	out := []*http.Cookie{c.names.cookie(c.names.name, "", -1)}
	for i := 1; i <= s.chunks; i++ {
		out = append(out, c.names.cookie(c.names.name+"."+strconv.Itoa(i), "", -1))
	}
	return out, nil
}

// ZitadelUserSessionRecord is the stored form of a session. The data is sealed,
// so the store never sees a token.
type ZitadelUserSessionRecord struct {
	ID              identifier.ZitadelSessionID
	UserID          identifier.ZitadelUserID
	ServerSessionID identifier.ZitadelServerSessionID
	// Data is the sealed session.
	Data string
	// ExpiresAt is when the store can delete the record.
	ExpiresAt time.Time
}

// ZitadelUserSessionStore is the own store of the developer.
type ZitadelUserSessionStore interface {
	Create(ctx context.Context, record ZitadelUserSessionRecord) error
	Read(ctx context.Context, id identifier.ZitadelSessionID) (record ZitadelUserSessionRecord, found bool, err error)
	// UpdateIfPresent never creates a deleted session again.
	UpdateIfPresent(ctx context.Context, record ZitadelUserSessionRecord) (updated bool, err error)
	Delete(ctx context.Context, id identifier.ZitadelSessionID) error
}

// ZitadelSessionIndex finds and deletes sessions for back-channel logout.
type ZitadelSessionIndex interface {
	DeleteByUser(ctx context.Context, id identifier.ZitadelUserID) error
	DeleteByServerSession(ctx context.Context, id identifier.ZitadelServerSessionID) error
}

// ZitadelStoredSession keeps sessions in an own store. The cookie holds only
// the sealed session ID.
type ZitadelStoredSession struct {
	store    ZitadelUserSessionStore
	sealer   credential.ZitadelSealer
	lifetime config.ZitadelLifetime
	clock    func() time.Time
	names    cookieNames
}

// NewStored needs all its helpers.
func NewStored(store ZitadelUserSessionStore, sealer credential.ZitadelSealer, lifetime config.ZitadelLifetime, clock func() time.Time, opts ...ZitadelCookieOption) (*ZitadelStoredSession, error) {
	if store == nil {
		return nil, failure.ConfigInvalid("store")
	}
	if sealer.IsZero() {
		return nil, failure.ConfigInvalid("secrets")
	}
	if err := lifetime.Validate(); err != nil {
		return nil, err
	}
	return &ZitadelStoredSession{store: store, sealer: sealer, lifetime: lifetime, clock: clock, names: names(opts)}, nil
}

// Index returns the session index of the store, or nil.
func (s *ZitadelStoredSession) Index() ZitadelSessionIndex {
	index, _ := s.store.(ZitadelSessionIndex)
	return index
}

func storeError(err error) error {
	if failure.CodeOf(err) != "" {
		return err
	}
	return failure.StoreUnavailable(err)
}

// Load reads the session that the cookie names.
func (s *ZitadelStoredSession) Load(r *http.Request) (ZitadelUserSession, bool, error) {
	cookie, err := r.Cookie(s.names.name)
	if err != nil {
		return ZitadelUserSession{}, false, nil
	}
	id, err := s.sealer.Open(idPurpose, cookie.Value)
	if err != nil {
		return ZitadelUserSession{}, false, nil
	}
	return s.reload(r.Context(), identifier.ZitadelSessionID(id))
}

func (s *ZitadelStoredSession) reload(ctx context.Context, id identifier.ZitadelSessionID) (ZitadelUserSession, bool, error) {
	record, found, err := s.store.Read(ctx, id)
	if err != nil {
		return ZitadelUserSession{}, false, storeError(err)
	}
	if !found {
		return ZitadelUserSession{}, false, nil
	}
	raw, err := s.sealer.Open(purpose, record.Data)
	if err != nil {
		return ZitadelUserSession{}, false, nil
	}
	session, err := decode(raw, s.clock)
	// The record must belong to the ID, so that a store mix-up ends the session.
	if err != nil || session.ID != id || expired(session, s.lifetime, s.clock()) {
		return ZitadelUserSession{}, false, nil
	}
	session.stored = true
	return session, true, nil
}

// Save creates a new session or updates an existing one. A session that the
// store no longer holds gives login_required.
func (s *ZitadelStoredSession) Save(ctx context.Context, session ZitadelUserSession) ([]*http.Cookie, error) {
	raw, err := encode(session)
	if err != nil {
		return nil, failure.New(failure.CodeSessionTooLarge, failure.Cause(err))
	}
	data, err := s.sealer.Seal(purpose, raw)
	if err != nil {
		return nil, err
	}
	record := ZitadelUserSessionRecord{
		ID: session.ID, UserID: session.UserID, ServerSessionID: session.ServerSessionID,
		Data: data, ExpiresAt: session.CreatedAt.Add(s.lifetime.Max),
	}
	if session.stored {
		updated, err := s.store.UpdateIfPresent(ctx, record)
		if err != nil {
			return nil, storeError(err)
		}
		if !updated {
			return nil, failure.New(failure.CodeLoginRequired)
		}
	} else if err := s.store.Create(ctx, record); err != nil {
		return nil, storeError(err)
	}
	id, err := s.sealer.Seal(idPurpose, []byte(session.ID))
	if err != nil {
		return nil, err
	}
	return []*http.Cookie{s.names.cookie(s.names.name, id, maxAge(session, s.lifetime, s.clock()))}, nil
}

// End deletes the record and clears the cookie.
func (s *ZitadelStoredSession) End(ctx context.Context, session ZitadelUserSession) ([]*http.Cookie, error) {
	if err := s.store.Delete(ctx, session.ID); err != nil {
		return nil, storeError(err)
	}
	return []*http.Cookie{s.names.cookie(s.names.name, "", -1)}, nil
}

// ZitadelMemoryStore is a store and index for tests and development.
type ZitadelMemoryStore struct {
	mu      sync.Mutex
	records map[identifier.ZitadelSessionID]ZitadelUserSessionRecord
}

// NewMemoryStore builds an empty store.
func NewMemoryStore() *ZitadelMemoryStore {
	return &ZitadelMemoryStore{records: map[identifier.ZitadelSessionID]ZitadelUserSessionRecord{}}
}

// Create adds a record.
func (m *ZitadelMemoryStore) Create(_ context.Context, r ZitadelUserSessionRecord) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.records[r.ID] = r
	return nil
}

// Read returns a record.
func (m *ZitadelMemoryStore) Read(_ context.Context, id identifier.ZitadelSessionID) (ZitadelUserSessionRecord, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.records[id]
	return r, ok, nil
}

// UpdateIfPresent replaces an existing record.
func (m *ZitadelMemoryStore) UpdateIfPresent(_ context.Context, r ZitadelUserSessionRecord) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.records[r.ID]; !ok {
		return false, nil
	}
	m.records[r.ID] = r
	return true, nil
}

// Delete removes a record.
func (m *ZitadelMemoryStore) Delete(_ context.Context, id identifier.ZitadelSessionID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.records, id)
	return nil
}

func (m *ZitadelMemoryStore) deleteIf(match func(ZitadelUserSessionRecord) bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, r := range m.records {
		if match(r) {
			delete(m.records, id)
		}
	}
}

// DeleteByUser ends every session of the user.
func (m *ZitadelMemoryStore) DeleteByUser(_ context.Context, id identifier.ZitadelUserID) error {
	m.deleteIf(func(r ZitadelUserSessionRecord) bool { return r.UserID == id })
	return nil
}

// DeleteByServerSession ends the sessions of one ZITADEL session.
func (m *ZitadelMemoryStore) DeleteByServerSession(_ context.Context, id identifier.ZitadelServerSessionID) error {
	m.deleteIf(func(r ZitadelUserSessionRecord) bool { return r.ServerSessionID == id })
	return nil
}

// The cookie names of the hosted session.
const (
	hostedCookie = "__Host-zitadel_session"
	csrfHeader   = "X-Zitadel-CSRF"
)

// ZitadelHostedSession reads the session of the Zitadel web components. The
// session lives at ZITADEL, and the cookie holds its token.
type ZitadelHostedSession struct {
	projectID identifier.ZitadelProjectID
	secret    credential.ZitadelSecret
	client    *http.Client
	clock     func() time.Time
	server    *url.URL
	names     cookieNames
}

// NewHosted needs the project, its secret, the client and the clock. The
// address of the server comes from ForServer, which auth.New calls with the
// issuer.
func NewHosted(projectID identifier.ZitadelProjectID, secret credential.ZitadelSecret, client *http.Client, clock func() time.Time) (*ZitadelHostedSession, error) {
	switch {
	case projectID == "":
		return nil, failure.ConfigInvalid("projectId")
	case secret.IsZero():
		return nil, failure.ConfigInvalid("projectSecret")
	case client == nil:
		return nil, failure.ConfigInvalid("httpClient")
	}
	return &ZitadelHostedSession{projectID: projectID, secret: secret, client: client, clock: clock,
		names: cookieNames{name: hostedCookie + "_" + string(projectID), secure: true}}, nil
}

// ForServer returns a copy that asks this server. With insecure the cookie has
// no __Host- prefix.
func (h *ZitadelHostedSession) ForServer(server *url.URL, insecure bool) *ZitadelHostedSession {
	c := *h
	c.server = server
	if insecure {
		c.names = cookieNames{name: strings.TrimPrefix(h.names.name, "__Host-")}
	}
	return &c
}

// ProjectID is the project of the application.
func (h *ZitadelHostedSession) ProjectID() identifier.ZitadelProjectID { return h.projectID }

// ProjectSecret is the secret that the proxy adds to the exchange call.
func (h *ZitadelHostedSession) ProjectSecret() credential.ZitadelSecret { return h.secret }

// CookieName is the name of the cookie of the application.
func (h *ZitadelHostedSession) CookieName() string { return h.names.name }

func (h *ZitadelHostedSession) call(ctx context.Context, method, path, token string, header http.Header) (wire.Response, error) {
	if h.server == nil {
		return wire.Response{}, failure.ConfigInvalid("server")
	}
	address := h.server.JoinPath("api/v1/projects", url.PathEscape(string(h.projectID)), path)
	req, err := http.NewRequestWithContext(ctx, method, address.String(), nil)
	if err != nil {
		return wire.Response{}, failure.ConfigInvalid("server", failure.Cause(err))
	}
	if header != nil {
		req.Header = header
	}
	req.AddCookie(&http.Cookie{Name: hostedCookie, Value: token})
	return wire.Do(ctx, h.client, 10*time.Second, req)
}

// Load asks ZITADEL about the session of the cookie.
func (h *ZitadelHostedSession) Load(r *http.Request) (ZitadelUserSession, bool, error) {
	cookie, err := r.Cookie(h.names.name)
	if err != nil {
		return ZitadelUserSession{}, false, nil
	}
	res, err := h.call(r.Context(), http.MethodGet, "sessions/me", cookie.Value, nil)
	if err != nil {
		return ZitadelUserSession{}, false, err
	}
	if res.Status == http.StatusUnauthorized || res.Status == http.StatusForbidden || res.Status == http.StatusNotFound {
		return ZitadelUserSession{}, false, nil
	}
	var answer struct {
		SessionID string    `json:"session_id"`
		ProjectID string    `json:"project_id"`
		UserID    string    `json:"user_id"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	if err := wire.JSON(res, &answer); err != nil {
		return ZitadelUserSession{}, false, err
	}
	// A session of another project does not count.
	if answer.ProjectID != string(h.projectID) || answer.UserID == "" ||
		(!answer.ExpiresAt.IsZero() && !h.clock().Before(answer.ExpiresAt)) {
		return ZitadelUserSession{}, false, nil
	}
	token, err := credential.NewAccessToken(cookie.Value)
	if err != nil {
		return ZitadelUserSession{}, false, nil
	}
	s := ZitadelUserSession{
		ID: identifier.ZitadelSessionID(answer.SessionID), UserID: identifier.ZitadelUserID(answer.UserID),
		ServerSessionID: identifier.ZitadelServerSessionID(answer.SessionID), stored: true, clock: h.clock,
	}
	s.Tokens.AccessToken, s.Tokens.ExpiresAt = token, answer.ExpiresAt
	return s, true, nil
}

// Save changes nothing, because ZITADEL holds the session.
func (h *ZitadelHostedSession) Save(context.Context, ZitadelUserSession) ([]*http.Cookie, error) {
	return nil, nil
}

// End ends the session at ZITADEL and clears the cookie.
func (h *ZitadelHostedSession) End(ctx context.Context, s ZitadelUserSession) ([]*http.Cookie, error) {
	clear := []*http.Cookie{h.names.cookie(h.names.name, "", -1)}
	token := s.Tokens.AccessToken.Reveal()
	if token == "" {
		return clear, nil
	}
	res, err := h.call(ctx, http.MethodGet, "sessions/me/csrf", token, nil)
	if err != nil {
		return nil, err
	}
	if res.Status == http.StatusUnauthorized {
		return clear, nil
	}
	var csrf struct {
		Token string `json:"csrf_token"`
	}
	if err := wire.JSON(res, &csrf); err != nil {
		return nil, err
	}
	res, err = h.call(ctx, http.MethodDelete, "sessions/me", token, http.Header{csrfHeader: {csrf.Token}})
	if err != nil {
		return nil, err
	}
	if res.Status >= 300 && res.Status != http.StatusUnauthorized && res.Status != http.StatusNotFound {
		return nil, wire.Refused(res)
	}
	return clear, nil
}

var (
	_ ZitadelUserSessionSource = (*ZitadelCookieSession)(nil)
	_ ZitadelUserSessionSource = (*ZitadelStoredSession)(nil)
	_ ZitadelUserSessionSource = (*ZitadelHostedSession)(nil)
	_ ZitadelUserSessionStore  = (*ZitadelMemoryStore)(nil)
	_ ZitadelSessionIndex      = (*ZitadelMemoryStore)(nil)
	_ reloader                 = (*ZitadelStoredSession)(nil)
)
