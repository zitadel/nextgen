package cell

import (
	"bytes"
	"net/http"
	"strings"
	"time"
)

// A cell that does not lead runs the control plane's handlers over its
// region's copy of the control plane's database (Runtime.SetPlatformReader)
// and answers a read it would have sent the lead itself: a region says yes
// itself and asks the lead before it says no. The copy cannot tell "not
// arrived yet" from "does not exist", so an answer that refuses (401, 403,
// 404) or fails (5xx) is not given: the lead answers. A caller that just
// wrote, a program (Authorization) and a stream read the lead too. The reader
// writes nothing to the copy: the request event of a read it answers goes to
// the lead through this cell's Outbox.

// PlatformReadHeader names, on an answer the control plane's read side gave
// from a region's copy, the cell whose copy it was.
const PlatformReadHeader = "X-Zitadel-Platform-Read"

// freshCookieName marks a caller whose write the lead just took.
const freshCookieName = "zitadel_fresh"

// freshFor is how long a caller's reads go to the lead after its write: the
// staleness fuse's bound on a copy that is still read (staleSwitch).
const freshFor = staleSwitch

// maxReadAnswer bounds an answer the reader gives: a larger one is the
// lead's to stream.
const maxReadAnswer = 4 << 20

// leadOnlyKey marks a request the copy already refused: the lead answers.
type leadOnlyKey struct{}

// readsHere reports whether this cell's reader answers r instead of the lead.
func readsHere(r *http.Request, cfg Config) bool {
	if !reads(r) {
		return false
	}
	if cfg.platformReader() == nil || r.Context().Value(leadOnlyKey{}) != nil {
		return false
	}
	// A stream is the lead's: the answer here is read whole first.
	if isMCPPath(r.URL.Path) || r.Header.Get("Upgrade") != "" || strings.Contains(r.Header.Get("Accept"), "text/event-stream") {
		return false
	}
	if c, err := r.Cookie(freshCookieName); err == nil && c.Value != "" {
		return false
	}
	// A program reads back what it wrote, and has no cookie to say so.
	if r.Header.Get("Authorization") != "" {
		return false
	}
	pf := cfg.platform()
	if pf == nil {
		return false
	}
	src := pf.Source(r.Context())
	return src.CopyOK && !src.Primary && !src.FailClosed
}

// reads reports whether r only reads: a GET, a HEAD, or a query that takes
// its filter in a POST body.
func reads(r *http.Request) bool {
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		return true
	}
	rest, ok := strings.CutPrefix(r.URL.Path, apiPrefix+"/")
	return ok && readOnlyWrite(r.Method, "/"+rest)
}

// wroteToPlatform reports whether r changed something on the control plane.
func wroteToPlatform(r *http.Request, status int) bool {
	if r.Method == http.MethodOptions || reads(r) {
		return false
	}
	return status < http.StatusBadRequest
}

// freshCookie is the cookie that sends a caller's reads to the lead for
// freshFor after its write.
func freshCookie(r *http.Request) string {
	return (&http.Cookie{
		Name:     freshCookieName,
		Value:    "1",
		Path:     "/",
		MaxAge:   int(freshFor / time.Second),
		HttpOnly: true,
		Secure:   r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https"),
		SameSite: http.SameSiteLaxMode,
	}).String()
}

// readAnswer holds the reader's answer until it is known to be one the
// caller gets.
type readAnswer struct {
	header   http.Header
	status   int
	body     bytes.Buffer
	overflow bool
	// anonymous: the request carried no credential, so a 401 is final.
	anonymous bool
}

func (a *readAnswer) Header() http.Header { return a.header }

func (a *readAnswer) WriteHeader(code int) {
	if a.status == 0 {
		a.status = code
	}
}

func (a *readAnswer) Write(b []byte) (int, error) {
	if a.status == 0 {
		a.status = http.StatusOK
	}
	if a.overflow || a.body.Len()+len(b) > maxReadAnswer {
		a.overflow = true
		return len(b), nil
	}
	return a.body.Write(b)
}

// final reports whether the answer is the caller's: the copy said yes, or
// said what the lead would say too.
func (a *readAnswer) final() bool {
	if a.status == 0 {
		a.status = http.StatusOK
	}
	if a.overflow {
		return false
	}
	return RegionAnswers(a.status) || a.status == http.StatusUnauthorized && a.anonymous
}

// RegionAnswers reports whether an answer of this status from a region's
// copy is given to the caller. A refusal (401, 403, 404) or a failure (5xx)
// is the lead's to give: the copy cannot tell what has not arrived from what
// does not exist. The read side records a request event only for an answer
// that is given; the lead records the request it then answers.
func RegionAnswers(status int) bool {
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound:
		return false
	}
	return status < http.StatusInternalServerError
}

// anonymous reports whether r carries no credential: no Authorization
// header (readsHere sends those to the lead) and no cookie.
func anonymous(r *http.Request) bool {
	return r.Header.Get("Authorization") == "" && len(r.Header.Values("Cookie")) == 0
}

// writeTo gives the held answer to w.
func (a *readAnswer) writeTo(w http.ResponseWriter) {
	copyAnswerHeaders(w.Header(), a.header)
	w.WriteHeader(a.status)
	_, _ = w.Write(a.body.Bytes())
}
