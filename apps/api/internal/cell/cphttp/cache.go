package cphttp

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/zitadel/nextgen/internal/cell"
)

// What a cell keeps of the platform's answers, and how long it waits for one
// (ADR 104 §6).
const (
	// AnswerFor is how long an answer is used without asking again: a
	// revocation takes effect on a cell within it.
	AnswerFor = 10 * time.Second
	// RefusalFor is how long a refusal is repeated without asking again,
	// and how long an answer that gives no grant on its project is kept: a
	// claim, or a role given, makes that answer wrong at once.
	RefusalFor = time.Second
	// StaleFor is how old an answer may be and still serve a read while the
	// platform cannot be reached.
	StaleFor = 60 * time.Second
	// AskWithin is how long a cell waits for the platform's answer before
	// the request gets 503 platform.unavailable.
	AskWithin = 800 * time.Millisecond
	// maxCached bounds the entries the cache holds; past it, entries no
	// longer of use are dropped, then the oldest.
	maxCached = 10_000
)

// entry is one cached answer, or refusal.
type entry struct {
	answer *cell.Answer
	// refusal is the platform's "no", repeated until fresh.
	refusal error
	// fetched is when the platform answered.
	fetched time.Time
	// fresh is until when the entry answers without asking.
	fresh time.Time
	// stale is until when an answer may serve a read the platform cannot
	// answer; never past the credential's expiry. Zero for a refusal.
	stale time.Time
}

// answerCache keeps the platform's answers in memory, keyed by an HMAC
// of the credential, the project and the endpoint. Time ends an entry:
// revocations take effect when it ends. The cell drops a project's entries
// itself when it changes who holds the project (forgetProject).
type answerCache struct {
	mu      sync.Mutex
	entries map[string]entry
	flight  singleflight.Group
}

func newAnswerCache() *answerCache {
	return &answerCache{entries: make(map[string]entry)}
}

// cacheKeySecret keys the credential's MAC in cacheKey. It is this
// process's own and never leaves it, so a key read from memory cannot be
// checked against a guessed credential elsewhere.
var cacheKeySecret = func() []byte {
	secret := make([]byte, 32)
	// crypto/rand.Read does not fail (it crashes the program instead).
	_, _ = rand.Read(secret)
	return secret
}()

// cacheKey is the key of a question: an HMAC-SHA256 of the credential under
// cacheKeySecret, never the credential itself, and what the answer depends
// on besides (the project and the endpoint, since a token issued for MCP is
// taken only there). The client's address is not part of it: it informs
// the platform, it does not change its answer.
func cacheKey(req cell.AuthorizeRequest) string {
	mac := hmac.New(sha256.New, cacheKeySecret)
	mac.Write([]byte(req.Credential))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil)) + "\x00" + req.ProjectID + "\x00" + string(req.Endpoint)
}

func (c *answerCache) get(key string) (entry, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[key]
	return e, ok
}

func (c *answerCache) put(key string, e entry, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.entries) >= maxCached {
		c.evictLocked(now)
	}
	c.entries[key] = e
}

func (c *answerCache) drop(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.entries, key)
}

// forgetProject drops every entry about projectID, whoever's credential it
// was for.
func (c *answerCache) forgetProject(projectID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for key := range c.entries {
		if keyProject(key) == projectID {
			delete(c.entries, key)
		}
	}
}

// keyProject is the project of a cacheKey.
func keyProject(key string) string {
	_, rest, _ := strings.Cut(key, "\x00")
	project, _, _ := strings.Cut(rest, "\x00")
	return project
}

// ForgetProject drops what the cell keeps of the platform's answers about
// projectID, so the next request about it asks the platform again. A cell
// calls it once it learns that the team holding the project changed, as a
// completed claim does: the answers it kept from before name no grant on
// the project. Without a cache it does nothing.
func (c *Client) ForgetProject(projectID string) {
	if c.cache != nil && projectID != "" {
		c.cache.forgetProject(projectID)
	}
}

// evictLocked drops the entries that serve nothing any more, and, while the
// cache is still full, the ones fetched longest ago.
func (c *answerCache) evictLocked(now time.Time) {
	for key, e := range c.entries {
		if !now.Before(e.fresh) && !now.Before(e.stale) {
			delete(c.entries, key)
		}
	}
	for len(c.entries) >= maxCached {
		var oldest string
		var at time.Time
		for key, e := range c.entries {
			if oldest == "" || e.fetched.Before(at) {
				oldest, at = key, e.fetched
			}
		}
		delete(c.entries, oldest)
	}
}

// cachedAuthorize is Authorize with the cache: a fresh entry answers; else
// the platform is asked (once for every caller asking the same at the same
// time), and its answer or refusal kept. When it cannot answer, a read gets
// an answer at most StaleFor old, and everything else the error. A question
// marked [cell.WithAskAgain] is not answered from the cache, but its answer
// is kept there.
//
// TODO(ADR 104 §5, ADR 078): a per-client-address limit belongs in front of
// the platform call; the server has no limiter to reuse yet (ADR 078: the
// server enforces no limit), so none is applied here.
func (c *Client) cachedAuthorize(ctx context.Context, req cell.AuthorizeRequest) (*cell.Answer, error) {
	key := cacheKey(req)
	flight := key
	if cell.IsAskAgain(ctx) {
		// Not the flight of an ordinary question, which may have been asked
		// before what this one asks about happened.
		flight = "again " + key
	} else if e, ok := c.cache.get(key); ok && c.now().Before(e.fresh) {
		if e.refusal != nil {
			return nil, e.refusal
		}
		return cachedAnswer(e), nil
	}

	// One question for every caller asking the same: the first caller's
	// deadline does not end the others' wait, the timeout does.
	asked := context.WithoutCancel(ctx)
	result, err, _ := c.cache.flight.Do(flight, func() (any, error) {
		answer, err := c.ask(asked, req)
		now := c.now()
		switch {
		case err == nil:
			if e, keep := answerEntry(answer, req.Credential, req.ProjectID != "", now); keep {
				c.cache.put(key, e, now)
			} else {
				c.cache.drop(key)
			}
		case errors.Is(err, cell.ErrRefused):
			// A refusal replaces an answer: a revoked credential is not
			// served stale either.
			c.cache.put(key, entry{refusal: err, fetched: now, fresh: now.Add(RefusalFor)}, now)
		}
		return answer, err
	})
	if err == nil {
		return cloneAnswer(result.(*cell.Answer)), nil
	}
	if errors.Is(err, cell.ErrRefused) || !cell.IsReadOnly(ctx) {
		return nil, err
	}
	// The platform could not answer: a read may be served with what it
	// answered at most StaleFor ago (ADR 104 §6).
	if e, ok := c.cache.get(key); ok && e.refusal == nil && c.now().Before(e.stale) {
		return cachedAnswer(e), nil
	}
	return nil, err
}

// cachedAnswer is a copy of e's answer that says it came from the cache.
func cachedAnswer(e entry) *cell.Answer {
	answer := cloneAnswer(e.answer)
	answer.Cached = true
	return answer
}

// answerEntry is the entry for answer, got at now: fresh for AnswerFor, never
// past the answer's ExpiresAt or the credential's expiry, and usable for a
// read until StaleFor, never past the credential's expiry. An answer about a
// project that gives no grant on it is fresh for RefusalFor only: it says
// "no access" as a refusal does, and a claim or a role given ends it. keep
// is false for an answer that is not to be kept at all.
//
// The expiries are the platform's wall-clock times: what is left of each,
// read on this server's wall clock when the answer came, bounds the entry on
// the cache's clock.
func answerEntry(answer *cell.Answer, credential string, onProject bool, now time.Time) (entry, bool) {
	e := entry{answer: cloneAnswer(answer), fetched: now, fresh: now.Add(AnswerFor), stale: now.Add(StaleFor)}
	if onProject && len(answer.Grants) == 0 {
		e.fresh = now.Add(RefusalFor)
	}
	wall := time.Now()
	if !answer.ExpiresAt.IsZero() {
		if at := now.Add(answer.ExpiresAt.Sub(wall)); at.Before(e.fresh) {
			e.fresh = at
		}
	}
	for _, expires := range []*time.Time{answer.CredentialExpiresAt, signedTokenExpiry(credential)} {
		if expires == nil {
			continue
		}
		at := now.Add(expires.Sub(wall))
		if at.Before(e.fresh) {
			e.fresh = at
		}
		if at.Before(e.stale) {
			e.stale = at
		}
	}
	return e, now.Before(e.fresh)
}

// signedTokenExpiry is the exp of a signed token (three parts), read
// without verifying it: the platform verified it, and the cell only bounds
// how long it keeps the answer. Nil for any other credential.
func signedTokenExpiry(credential string) *time.Time {
	parts := strings.Split(credential, ".")
	if len(parts) != 3 {
		return nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil
	}
	var claims struct {
		Exp json.Number `json:"exp"`
	}
	if json.Unmarshal(raw, &claims) != nil || claims.Exp == "" {
		return nil
	}
	seconds, err := claims.Exp.Int64()
	if err != nil {
		return nil
	}
	at := time.Unix(seconds, 0)
	return &at
}

// cloneAnswer copies answer, so no caller changes what the cache holds.
func cloneAnswer(answer *cell.Answer) *cell.Answer {
	if answer == nil {
		return nil
	}
	clone := *answer
	clone.Principal.Scopes = append([]string(nil), answer.Principal.Scopes...)
	clone.Grants = append([]cell.Grant{}, answer.Grants...)
	return &clone
}
