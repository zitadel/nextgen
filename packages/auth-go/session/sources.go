package session

import (
	"container/list"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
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
	"go.zitadel.com/auth/internal/bridge"
	"go.zitadel.com/auth/internal/fail"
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
		return nil, fail.ConfigInvalid("secrets")
	}
	if err := lifetime.Validate(); err != nil {
		return nil, err
	}
	return &ZitadelCookieSession{sealer: sealer, lifetime: lifetime, clock: clock, names: names(opts)}, nil
}

// Load reads the cookie. A cookie that cannot be opened or has ended counts as
// no session.
func (c *ZitadelCookieSession) Load(r *http.Request) (ZitadelUserSession, bool, error) {
	s, ok := c.open(r)
	if !ok || expired(s, c.lifetime, c.clock()) {
		return ZitadelUserSession{}, false, nil
	}
	return s, true, nil
}

// lapsed returns the cookies that clear the session of the request when its idle
// or maximum lifetime has passed. A cookie that cannot be opened is not cleared.
func (c *ZitadelCookieSession) lapsed(ctx context.Context, r *http.Request) []*http.Cookie {
	s, ok := c.open(r)
	if !ok || !expired(s, c.lifetime, c.clock()) {
		return nil
	}
	cookies, _ := c.End(ctx, s)
	return cookies
}

// open reads and opens the session in the cookie or its chunks, whatever its age.
func (c *ZitadelCookieSession) open(r *http.Request) (ZitadelUserSession, bool) {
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
		return ZitadelUserSession{}, false
	}
	raw, err := c.sealer.Open(purpose, value.String())
	if err != nil {
		return ZitadelUserSession{}, false
	}
	s, err := decode(raw, c.clock)
	if err != nil {
		return ZitadelUserSession{}, false
	}
	s.chunks, s.stored = chunks, true
	return s, true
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
	// A new login cannot know what an earlier one left in the browser, so it
	// clears all.
	last := s.chunks
	if !s.stored {
		last = maxChunks
	}
	for i := used + 1; i <= last; i++ {
		out = append(out, c.names.cookie(c.names.name+"."+strconv.Itoa(i), "", -1))
	}
	return out, nil
}

// End clears the cookie and its chunks.
func (c *ZitadelCookieSession) End(_ context.Context, _ ZitadelUserSession) ([]*http.Cookie, error) {
	out := []*http.Cookie{c.names.cookie(c.names.name, "", -1)}
	// Every part, so that a part of an earlier login cannot come back.
	for i := 1; i <= maxChunks; i++ {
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
		return nil, fail.ConfigInvalid("store")
	}
	if sealer.IsZero() {
		return nil, fail.ConfigInvalid("secrets")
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
	return fail.StoreUnavailable(err)
}

// Load reads the session that the cookie names.
func (s *ZitadelStoredSession) Load(r *http.Request) (ZitadelUserSession, bool, error) {
	id, ok := s.cookieID(r)
	if !ok {
		return ZitadelUserSession{}, false, nil
	}
	return s.reload(r.Context(), id)
}

// lapsed deletes the record of the session of the request when its idle or
// maximum lifetime has passed, and returns the cookies that clear it.
func (s *ZitadelStoredSession) lapsed(ctx context.Context, r *http.Request) []*http.Cookie {
	id, ok := s.cookieID(r)
	if !ok {
		return nil
	}
	session, found, err := s.fetch(ctx, id)
	if err != nil || !found || !expired(session, s.lifetime, s.clock()) {
		return nil
	}
	cookies, err := s.End(ctx, session)
	if err != nil {
		return []*http.Cookie{s.names.cookie(s.names.name, "", -1)}
	}
	return cookies
}

// cookieID opens the session ID that the cookie of the request holds.
func (s *ZitadelStoredSession) cookieID(r *http.Request) (identifier.ZitadelSessionID, bool) {
	cookie, err := r.Cookie(s.names.name)
	if err != nil {
		return "", false
	}
	id, err := s.sealer.Open(idPurpose, cookie.Value)
	if err != nil {
		return "", false
	}
	return identifier.ZitadelSessionID(id), true
}

func (s *ZitadelStoredSession) reload(ctx context.Context, id identifier.ZitadelSessionID) (ZitadelUserSession, bool, error) {
	session, found, err := s.fetch(ctx, id)
	if err != nil || !found || expired(session, s.lifetime, s.clock()) {
		return ZitadelUserSession{}, false, err
	}
	session.stored = true
	return session, true, nil
}

// fetch reads the record of the session, whatever its age.
func (s *ZitadelStoredSession) fetch(ctx context.Context, id identifier.ZitadelSessionID) (ZitadelUserSession, bool, error) {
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
	if err != nil || session.ID != id {
		return ZitadelUserSession{}, false, nil
	}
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

// ZitadelMemoryStore is a store and index for tests and development. The memory store keeps at most 100 records per user and 100000 in total; when a limit is reached, the oldest record is dropped.
type ZitadelMemoryStore struct {
	mu      sync.Mutex
	records map[identifier.ZitadelSessionID]memoryRecord
	users   map[identifier.ZitadelUserID]*list.List
	order   list.List
}

const (
	memoryPerUser = 100
	memoryTotal   = 100000
)

// memoryRecord is a record with its places in the order of creation and in the
// records of its user.
type memoryRecord struct {
	record ZitadelUserSessionRecord
	order  *list.Element
	user   *list.Element
}

// NewMemoryStore builds an empty store.
func NewMemoryStore() *ZitadelMemoryStore {
	return &ZitadelMemoryStore{
		records: map[identifier.ZitadelSessionID]memoryRecord{},
		users:   map[identifier.ZitadelUserID]*list.List{},
	}
}

// Create adds a record. It first removes a record with the same ID. A user who
// holds the limit of records loses the oldest one, and so does the store when
// it holds the total limit. Create never refuses a record.
func (m *ZitadelMemoryStore) Create(_ context.Context, r ZitadelUserSessionRecord) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.remove(r.ID)
	if l := m.users[r.UserID]; l != nil && l.Len() >= memoryPerUser {
		m.remove(l.Front().Value.(identifier.ZitadelSessionID))
	}
	if m.order.Len() >= memoryTotal {
		m.remove(m.order.Front().Value.(identifier.ZitadelSessionID))
	}
	m.records[r.ID] = memoryRecord{record: r, order: m.order.PushBack(r.ID), user: m.link(r.UserID, r.ID)}
	return nil
}

// Read returns a record.
func (m *ZitadelMemoryStore) Read(_ context.Context, id identifier.ZitadelSessionID) (ZitadelUserSessionRecord, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	entry, ok := m.records[id]
	return entry.record, ok, nil
}

// UpdateIfPresent replaces an existing record and keeps its place in the order
// of creation.
func (m *ZitadelMemoryStore) UpdateIfPresent(_ context.Context, r ZitadelUserSessionRecord) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	entry, ok := m.records[r.ID]
	if !ok {
		return false, nil
	}
	if entry.record.UserID != r.UserID {
		m.unlink(entry.record.UserID, entry.user)
		entry.user = m.link(r.UserID, r.ID)
	}
	entry.record = r
	m.records[r.ID] = entry
	return true, nil
}

// Delete removes a record.
func (m *ZitadelMemoryStore) Delete(_ context.Context, id identifier.ZitadelSessionID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.remove(id)
	return nil
}

func (m *ZitadelMemoryStore) remove(id identifier.ZitadelSessionID) {
	entry, ok := m.records[id]
	if !ok {
		return
	}
	delete(m.records, id)
	m.order.Remove(entry.order)
	m.unlink(entry.record.UserID, entry.user)
}

func (m *ZitadelMemoryStore) link(user identifier.ZitadelUserID, id identifier.ZitadelSessionID) *list.Element {
	if m.users[user] == nil {
		m.users[user] = list.New()
	}
	return m.users[user].PushBack(id)
}

func (m *ZitadelMemoryStore) unlink(user identifier.ZitadelUserID, e *list.Element) {
	l := m.users[user]
	l.Remove(e)
	if l.Len() == 0 {
		delete(m.users, user)
	}
}

func (m *ZitadelMemoryStore) deleteIf(match func(ZitadelUserSessionRecord) bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, entry := range m.records {
		if match(entry.record) {
			m.remove(id)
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
	serverCookie = "zitadel_session"
	hostedCookie = "__Host-" + serverCookie
	csrfHeader   = "X-Zitadel-CSRF"
)

// The answers of another project are remembered, so that the server is asked
// once for them.
const (
	foreignFor = 5 * time.Minute
	foreignMax = 1024
)

type foreignTokens struct {
	mu    sync.Mutex
	until map[[sha256.Size]byte]time.Time
}

func (f *foreignTokens) knows(token string, now time.Time) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return now.Before(f.until[sha256.Sum256([]byte(token))])
}

func (f *foreignTokens) remember(token string, now time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for key, until := range f.until {
		if len(f.until) < foreignMax && now.Before(until) {
			break
		}
		delete(f.until, key)
	}
	f.until[sha256.Sum256([]byte(token))] = now.Add(foreignFor)
}

// ZitadelHostedSession reads the session of the Zitadel web components. The
// session lives at ZITADEL, and the cookie holds its token.
type ZitadelHostedSession struct {
	projectID identifier.ZitadelProjectID
	secret    credential.ZitadelSecret
	client    *http.Client
	clock     func() time.Time
	server    *url.URL
	foreign   *foreignTokens
	// insecure is the choice for one fixed address of the application.
	insecure   bool
	perRequest bool
	trust      bool
	timeout    time.Duration
}

// NewHosted needs the project, its secret, the client and the clock. The
// address of the server comes from ForServer, which auth.New calls with the
// issuer.
func NewHosted(projectID identifier.ZitadelProjectID, secret credential.ZitadelSecret, client *http.Client, clock func() time.Time) (*ZitadelHostedSession, error) {
	switch {
	case projectID == "":
		return nil, fail.ConfigInvalid("projectId")
	case secret.IsZero():
		return nil, fail.ConfigInvalid("projectSecret")
	case client == nil:
		return nil, fail.ConfigInvalid("httpClient")
	}
	return &ZitadelHostedSession{projectID: projectID, secret: secret, client: client, clock: clock,
		timeout: config.DefaultProxyTimeout, foreign: &foreignTokens{until: map[[sha256.Size]byte]time.Time{}}}, nil
}

// ForServer returns a copy that asks this server. With insecure the cookie has
// no __Host- prefix.
func (h *ZitadelHostedSession) ForServer(server *url.URL, insecure bool) *ZitadelHostedSession {
	c := *h
	c.server, c.insecure = server, insecure
	return &c
}

// ZitadelHostedOption changes a hosted session.
type ZitadelHostedOption func(*ZitadelHostedSession)

// PerRequestOrigin reads the address of the application, and with it the cookie
// name, from each request. Use it without a fixed redirect address.
func PerRequestOrigin() ZitadelHostedOption {
	return func(h *ZitadelHostedSession) { h.perRequest = true }
}

// TrustForwardedHeaders reads the address from X-Forwarded-Host and -Proto.
func TrustForwardedHeaders() ZitadelHostedOption {
	return func(h *ZitadelHostedSession) { h.trust = true }
}

// CallTimeout limits each call to ZITADEL. The default is five seconds.
func CallTimeout(d time.Duration) ZitadelHostedOption {
	return func(h *ZitadelHostedSession) { h.timeout = d }
}

// With returns a copy with the options.
func (h *ZitadelHostedSession) With(opts ...ZitadelHostedOption) *ZitadelHostedSession {
	c := *h
	for _, o := range opts {
		o(&c)
	}
	return &c
}

func first(header http.Header, name string) string {
	value, _, _ := strings.Cut(header.Get(name), ",")
	return strings.TrimSpace(value)
}

// origin is the scheme and host under which the browser reached the
// application.
func (h *ZitadelHostedSession) origin(r *http.Request) (scheme, host string) {
	scheme, host = "http", r.Host
	if r.TLS != nil {
		scheme = "https"
	}
	if h.trust {
		if v := first(r.Header, "X-Forwarded-Proto"); v != "" {
			scheme = strings.ToLower(v)
		}
		if v := first(r.Header, "X-Forwarded-Host"); v != "" {
			host = v
		}
	}
	return scheme, host
}

// secure is false only over plain http on a loopback address.
func (h *ZitadelHostedSession) secure(r *http.Request) bool {
	if !h.perRequest || r == nil {
		return !h.insecure
	}
	scheme, host := h.origin(r)
	return scheme != "http" || !wire.Loopback((&url.URL{Host: host}).Hostname())
}

// escapeName keeps A-Z, a-z, 0-9, _ and -, and percent-encodes every other
// byte, so that any project ID gives a cookie name.
func escapeName(value string) string {
	var out strings.Builder
	for _, b := range []byte(value) {
		if b == '_' || b == '-' || b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' {
			out.WriteByte(b)
		} else {
			fmt.Fprintf(&out, "%%%02X", b)
		}
	}
	return out.String()
}

func (h *ZitadelHostedSession) cookieNames(secure bool) (own, shared string) {
	shared = serverCookie
	if secure {
		shared = hostedCookie
	}
	return shared + "_" + escapeName(string(h.projectID)), shared
}

// cookies are the names of the session cookie of the application and of the
// cookie of the server, for one request.
func (h *ZitadelHostedSession) cookies(r *http.Request) (own, shared string) {
	return h.cookieNames(h.secure(r))
}

// cookieName is the name of the cookie of the application at its fixed address.
func (h *ZitadelHostedSession) cookieName() string {
	own, _ := h.cookieNames(!h.insecure)
	return own
}

// cookie builds a session cookie of one request. A negative maxAge clears it,
// and zero keeps it for the browser session.
func (h *ZitadelHostedSession) cookie(r *http.Request, name, value string, maxAge int) *http.Cookie {
	return &http.Cookie{Name: name, Value: value, Path: "/", MaxAge: maxAge, Secure: h.secure(r), HttpOnly: true, SameSite: http.SameSiteLaxMode}
}

func (h *ZitadelHostedSession) call(ctx context.Context, method, path, token string, header http.Header) (wire.Response, error) {
	if h.server == nil {
		return wire.Response{}, fail.ConfigInvalid("server")
	}
	address := h.server.JoinPath("api/v1/projects", url.PathEscape(string(h.projectID)), path)
	req, err := http.NewRequestWithContext(ctx, method, address.String(), nil)
	if err != nil {
		return wire.Response{}, fail.ConfigInvalid("server", failure.Cause(err))
	}
	if header != nil {
		req.Header = header
	}
	req.AddCookie(&http.Cookie{Name: hostedCookie, Value: token})
	return wire.Do(ctx, h.client, h.timeout, req)
}

type verdict int

const (
	undecided verdict = iota
	live
	anonymous
	refused
)

type hostedAnswer struct {
	SessionID string `json:"session_id"`
	ProjectID string `json:"project_id"`
	UserID    string `json:"user_id"`
	ExpiresAt string `json:"expires_at"`
	User      struct {
		Identifier         string `json:"identifier"`
		IdentifierProperty string `json:"identifier_property"`
		Display            string `json:"display"`
	} `json:"user"`
}

func errorCode(body []byte) string {
	var answer struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(body, &answer)
	return answer.Code
}

// judge reads the answer of GET sessions/me.
func (h *ZitadelHostedSession) judge(token string, res wire.Response) (hostedAnswer, verdict) {
	var answer hostedAnswer
	switch {
	case res.Status == http.StatusUnauthorized,
		res.Status == http.StatusNotFound && errorCode(res.Body) == "sess.not_found":
		return answer, refused
	case res.Status == http.StatusForbidden && errorCode(res.Body) == "sess.project_mismatch":
		h.foreign.remember(token, h.clock())
		return answer, anonymous
	case res.Status != http.StatusOK || json.Unmarshal(res.Body, &answer) != nil:
		return hostedAnswer{}, undecided
	case answer.ProjectID != string(h.projectID):
		h.foreign.remember(token, h.clock())
		return answer, anonymous
	}
	if expires, err := time.Parse(time.RFC3339, answer.ExpiresAt); answer.UserID == "" || err == nil && !h.clock().Before(expires) {
		return answer, anonymous
	}
	return answer, live
}

func (h *ZitadelHostedSession) lifetimeOf(answer hostedAnswer) int {
	expires, err := time.Parse(time.RFC3339, answer.ExpiresAt)
	if err != nil {
		return 0
	}
	return max(1, int(expires.Sub(h.clock())/time.Second))
}

// stored is the token of the request: the one of the cookie of the application,
// else the one of the cookie of the server.
func (h *ZitadelHostedSession) stored(r *http.Request) (name, token string, shared bool) {
	own, server := h.cookies(r)
	if c, err := r.Cookie(own); err == nil && c.Value != "" {
		return own, c.Value, false
	}
	if c, err := r.Cookie(server); err == nil && c.Value != "" {
		return server, c.Value, true
	}
	return "", "", false
}

// probe asks ZITADEL about the session of the request. It gives a cookie to set
// when the session is copied from the cookie of the server or when it is
// refused, and server_unavailable when nothing could be decided.
func (h *ZitadelHostedSession) probe(r *http.Request) (ZitadelUserSession, bool, []*http.Cookie, error) {
	var none ZitadelUserSession
	name, value, shared := h.stored(r)
	if value == "" || h.foreign.knows(value, h.clock()) {
		return none, false, nil, nil
	}
	token, err := credential.NewAccessToken(value)
	if err != nil {
		return none, false, nil, nil
	}
	res, err := h.call(r.Context(), http.MethodGet, "sessions/me", value, nil)
	if err != nil {
		if errors.Is(err, failure.CodeConfigInvalid) {
			return none, false, nil, err
		}
		return none, false, nil, failure.New(failure.CodeServerUnavailable, failure.Cause(err))
	}
	answer, decided := h.judge(value, res)
	switch decided {
	case undecided:
		return none, false, nil, failure.New(failure.CodeServerUnavailable, failure.Cause(fmt.Errorf("status %d", res.Status)))
	case refused:
		return none, false, []*http.Cookie{h.cookie(r, name, "", -1)}, nil
	case anonymous:
		return none, false, nil, nil
	}
	s := ZitadelUserSession{
		ID: identifier.ZitadelSessionID(answer.SessionID), UserID: identifier.ZitadelUserID(answer.UserID),
		ServerSessionID: identifier.ZitadelServerSessionID(answer.SessionID),
		Identifier:      answer.User.Identifier, IdentifierProperty: answer.User.IdentifierProperty, Display: answer.User.Display,
		stored: true, clock: h.clock,
	}
	s.Tokens.AccessToken = token
	s.Tokens.ExpiresAt, _ = time.Parse(time.RFC3339, answer.ExpiresAt)
	var cookies []*http.Cookie
	if shared {
		own, _ := h.cookies(r)
		cookies = []*http.Cookie{h.cookie(r, own, value, h.lifetimeOf(answer))}
	}
	return s, true, cookies, nil
}

// Load asks ZITADEL about the session of the request.
func (h *ZitadelHostedSession) Load(r *http.Request) (ZitadelUserSession, bool, error) {
	s, found, _, err := h.probe(r)
	return s, found, err
}

// copyCookie is the cookie of the application for a session that the cookie of
// the server holds, from the answer of GET sessions/me. It is nil when the
// answer signs in no user of this project.
func (h *ZitadelHostedSession) copyCookie(r *http.Request, token string, res wire.Response) *http.Cookie {
	answer, decided := h.judge(token, res)
	if decided != live {
		return nil
	}
	own, _ := h.cookies(r)
	return h.cookie(r, own, token, h.lifetimeOf(answer))
}

// retire reports whether the cookie of the server must be cleared when the
// application signs a user in or out: it holds a session of this project, which
// a sign-out also ends, or a dead one. A session of another project, and one
// that the server says nothing about, stays.
func (h *ZitadelHostedSession) retire(ctx context.Context, token string, signOut bool) bool {
	if isJWT(token) {
		return false
	}
	res, err := h.call(ctx, http.MethodGet, "sessions/me", token, nil)
	if err != nil {
		return false
	}
	switch res.Status {
	case http.StatusUnauthorized:
		return true
	case http.StatusNotFound, http.StatusForbidden:
		return errorCode(res.Body) == "sess.not_found"
	}
	var answer hostedAnswer
	if res.Status != http.StatusOK || json.Unmarshal(res.Body, &answer) != nil || answer.ProjectID != string(h.projectID) {
		return false
	}
	if signOut {
		// The browser drops the cookie also when the server does not answer.
		_ = h.revoke(ctx, token)
	}
	return true
}

// isJWT reports whether a token has the form of a JWT: a header with an
// algorithm, then two more parts.
func isJWT(token string) bool {
	parts := strings.Split(token, ".")
	if len(parts) < 3 {
		return false
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	var header struct {
		Alg string `json:"alg"`
	}
	return err == nil && json.Unmarshal(raw, &header) == nil && header.Alg != ""
}

// revoke ends a session at ZITADEL. A sign-out needs the CSRF token.
func (h *ZitadelHostedSession) revoke(ctx context.Context, token string) error {
	res, err := h.call(ctx, http.MethodGet, "sessions/me/csrf", token, nil)
	if err != nil {
		return err
	}
	if res.Status == http.StatusUnauthorized {
		return nil
	}
	var csrf struct {
		Token string `json:"csrf_token"`
	}
	if err := wire.JSON(res, &csrf); err != nil {
		return err
	}
	res, err = h.call(ctx, http.MethodDelete, "sessions/me", token, http.Header{csrfHeader: {csrf.Token}})
	if err != nil {
		return err
	}
	if res.Status >= 300 && res.Status != http.StatusUnauthorized && res.Status != http.StatusNotFound {
		return wire.Refused(res)
	}
	return nil
}

// signOut ends the session of the request and returns the cookies to clear,
// also the one of the server when it holds a session of this project. The
// cookies are cleared also when ZITADEL does not answer.
func (h *ZitadelHostedSession) signOut(r *http.Request) []*http.Cookie {
	own, server := h.cookies(r)
	var cookies []*http.Cookie
	if c, err := r.Cookie(own); err == nil && c.Value != "" {
		_ = h.revoke(r.Context(), c.Value)
		cookies = append(cookies, h.cookie(r, own, "", -1))
	}
	if c, err := r.Cookie(server); err == nil && c.Value != "" && h.retire(r.Context(), c.Value, true) {
		cookies = append(cookies, h.cookie(r, server, "", -1))
	}
	return cookies
}

// Save changes nothing, because ZITADEL holds the session.
func (h *ZitadelHostedSession) Save(context.Context, ZitadelUserSession) ([]*http.Cookie, error) {
	return nil, nil
}

// End ends the session at ZITADEL and clears the cookie.
func (h *ZitadelHostedSession) End(ctx context.Context, s ZitadelUserSession) ([]*http.Cookie, error) {
	name := h.cookieName()
	clear := []*http.Cookie{h.cookie(nil, name, "", -1)}
	if token := s.Tokens.AccessToken.Reveal(); token != "" {
		if err := h.revoke(ctx, token); err != nil {
			return nil, err
		}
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

func init() {
	bridge.ForeignSession = func(userSession, sessions any) bool {
		s, _ := userSession.(ZitadelUserSession)
		return s.owner != nil && sessions != s.owner
	}
	bridge.SessionsHost = func(sessions any, r *http.Request) (string, bool) {
		s, _ := sessions.(*ZitadelSessions)
		if s == nil {
			return "", false
		}
		h, ok := s.source.(*ZitadelHostedSession)
		if !ok {
			return "", false
		}
		_, host := h.origin(r)
		return host, true
	}
	bridge.Hosted = func(hosted any) bridge.HostedSession {
		h, _ := hosted.(*ZitadelHostedSession)
		return hostedView{h}
	}
}

type hostedView struct{ h *ZitadelHostedSession }

func (v hostedView) ProjectID() identifier.ZitadelProjectID  { return v.h.projectID }
func (v hostedView) ProjectSecret() credential.ZitadelSecret { return v.h.secret }
func (v hostedView) Timeout() time.Duration                  { return v.h.timeout }
func (v hostedView) TrustsForwardedHeaders() bool            { return v.h.trust }
func (v hostedView) Origin(r *http.Request) (string, string) { return v.h.origin(r) }
func (v hostedView) Cookies(r *http.Request) (string, string) {
	return v.h.cookies(r)
}
func (v hostedView) Cookie(r *http.Request, name, value string, maxAge int) *http.Cookie {
	return v.h.cookie(r, name, value, maxAge)
}
func (v hostedView) Copy(r *http.Request, token string, status int, body []byte) *http.Cookie {
	return v.h.copyCookie(r, token, wire.Response{Status: status, Body: body})
}
func (v hostedView) Retire(ctx context.Context, token string, signOut bool) bool {
	return v.h.retire(ctx, token, signOut)
}
func (v hostedView) SignOut(r *http.Request) []*http.Cookie { return v.h.signOut(r) }
func (v hostedView) Me(userSession any) (any, bool) {
	s, _ := userSession.(ZitadelUserSession)
	return v.h.me(s)
}
