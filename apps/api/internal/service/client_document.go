package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/zitadel/nextgen/internal/cache"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/httputil"
)

const (
	// ClientDocumentTimeout bounds one fetch of a client's document. The
	// authorization endpoint waits for it with a browser, and the token
	// endpoint with a client's backend that gives up after ten seconds.
	ClientDocumentTimeout = 5 * time.Second
	// A document is read again after clientDocumentTTL, or after what its
	// Cache-Control says, within these bounds: the lower one keeps a refresh
	// every five minutes from fetching every time, the upper one bounds how
	// long a redirect URI a client withdrew is still served.
	clientDocumentTTL    = time.Hour
	minClientDocumentTTL = 5 * time.Minute
	// MaxClientDocumentTTL is also how long the cache keeps an entry to
	// fall back on when its host does not answer.
	MaxClientDocumentTTL = 24 * time.Hour
	// maxClientDocumentFetches bounds the fetches in flight: anyone can
	// name a URL to fetch, at an endpoint that asks for no credential.
	maxClientDocumentFetches = 16
)

// CachedClientDocument is a document the server read, and until when it
// stands without being read again.
type CachedClientDocument struct {
	Document domain.ApplicationClientDocument
	FreshFor time.Time
	// Withdrawn marks a document its host answered for and no longer
	// serves as one. It stands in for removing the entry, so that no later
	// outage brings the document back. It is no remembered failure: the
	// document is fetched again on every request.
	Withdrawn bool
}

// ClientDocuments reads the client ID metadata documents clients present as
// their client ID (ADR 082 §9). Its HTTP client must be the hardened one:
// it fetches a URL an unknown caller chose.
type ClientDocuments struct {
	client *http.Client
	cache  cache.Cache[string, CachedClientDocument]
	slots  chan struct{}
	now    func() time.Time
}

// ErrClientDocumentGone is the parent of the [domain.ErrClientDocumentInvalid]
// of a document its host says is not there (404 or 410): the client withdrew
// it, where any other failure may be its host's fault and pass.
var ErrClientDocumentGone = errors.New("the client's metadata document is gone")

// NewClientDocuments builds the reader. client must refuse private
// addresses and follow no redirect (httputil.ClientConfig with MaxRedirects
// 0); documents is where a read document is kept.
func NewClientDocuments(client *http.Client, documents cache.Cache[string, CachedClientDocument]) *ClientDocuments {
	return &ClientDocuments{client: client, cache: documents, slots: make(chan struct{}, maxClientDocumentFetches), now: time.Now}
}

// Get returns the client the document at clientID describes. A document
// that cannot be used is [domain.ErrClientDocumentInvalid], and one whose
// host does not answer in time [domain.ErrClientDocumentUnavailable]. While
// an earlier read of the document is kept, a host that cannot be reached
// changes nothing. No failure is remembered: a client that fixes its
// document is served on its next request.
func (d *ClientDocuments) Get(ctx context.Context, clientID string) (_ domain.ApplicationClientDocument, err error) {
	ctx, end := startSpan(ctx, "ClientDocuments.Get")
	defer end(&err)

	kept, known := d.cache.Get(clientID)
	known = known && !kept.Withdrawn
	if known && d.now().Before(kept.FreshFor) {
		return kept.Document, nil
	}
	target, err := domain.ParseClientDocumentID(clientID)
	if err != nil {
		return domain.ApplicationClientDocument{}, domain.ErrClientDocumentInvalid(err.Error())
	}
	document, freshFor, answered, err := d.fetch(ctx, clientID, target)
	if err != nil {
		// The host is down, slow or out of reach, not the document gone:
		// what it said last still describes the client. Only an answer of
		// the host itself withdraws a document the server has read.
		if known && (!answered || errors.Is(err, domain.ErrClientDocumentUnavailable(""))) {
			return kept.Document, nil
		}
		// The host answered, and not with the document: what the server
		// kept is withdrawn, or an outage after this would serve it again.
		if known {
			d.cache.Add(clientID, CachedClientDocument{Withdrawn: true})
		}
		return domain.ApplicationClientDocument{}, err
	}
	d.cache.Add(clientID, CachedClientDocument{Document: document, FreshFor: d.now().Add(freshFor)})
	return document, nil
}

// fetch reads the document once: one GET that follows no redirect, answered
// with 200 and JSON of at most [domain.MaxClientDocumentBytes], within
// [ClientDocumentTimeout]. answered reports whether the host answered at
// all: a failure before that says nothing about the document.
func (d *ClientDocuments) fetch(ctx context.Context, clientID string, target *url.URL) (_ domain.ApplicationClientDocument, _ time.Duration, answered bool, _ error) {
	none := domain.ApplicationClientDocument{}
	ctx, cancel := context.WithTimeout(ctx, ClientDocumentTimeout)
	defer cancel()
	select {
	case d.slots <- struct{}{}:
		defer func() { <-d.slots }()
	case <-ctx.Done():
		return none, 0, false, domain.ErrClientDocumentUnavailable("too many client metadata documents are being fetched")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return none, 0, false, domain.ErrClientDocumentInvalid("the client_id is not a URL")
	}
	request.Header.Set("Accept", "application/json")
	response, err := d.client.Do(request)
	if err != nil {
		// The client refuses these itself, after the host answered: a
		// redirect, or a body announced as too large. That is the host's
		// answer, so no earlier read of the document outlasts it.
		switch {
		case errors.Is(err, httputil.ErrTooManyRedirects), errors.Is(err, httputil.ErrHTTPSDowngrade),
			errors.Is(err, httputil.ErrInvalidRedirectTarget), errors.Is(err, httputil.ErrCrossOriginRedirectWithBody):
			return none, 0, true, domain.ErrClientDocumentInvalid("the document's host answered with a redirect").WithParent(err)
		case errors.Is(err, httputil.ErrResponseTooLarge):
			return none, 0, true, domain.ErrClientDocumentInvalid(fmt.Sprintf("the document is larger than %d bytes", domain.MaxClientDocumentBytes)).WithParent(err)
		}
		return none, 0, false, fetchFailure(err)
	}
	defer response.Body.Close()
	switch {
	case response.StatusCode == http.StatusOK:
	// The host says it may answer later.
	case response.StatusCode >= http.StatusInternalServerError, response.StatusCode == http.StatusTooManyRequests:
		return none, 0, true, domain.ErrClientDocumentUnavailable(fmt.Sprintf("the document's host answered %d", response.StatusCode))
	case response.StatusCode == http.StatusNotFound, response.StatusCode == http.StatusGone:
		return none, 0, true, domain.ErrClientDocumentInvalid(fmt.Sprintf("the document's host answered %d, not 200", response.StatusCode)).WithParent(ErrClientDocumentGone)
	// A redirect too: the document is at the client_id or nowhere.
	default:
		return none, 0, true, domain.ErrClientDocumentInvalid(fmt.Sprintf("the document's host answered %d, not 200", response.StatusCode))
	}
	if mediaType, _, err := mime.ParseMediaType(response.Header.Get("Content-Type")); err != nil ||
		(mediaType != "application/json" && !strings.HasSuffix(mediaType, "+json")) {
		return none, 0, true, domain.ErrClientDocumentInvalid("the document is not served as JSON")
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, domain.MaxClientDocumentBytes+1))
	if err != nil {
		return none, 0, true, fetchFailure(err)
	}
	if len(body) > domain.MaxClientDocumentBytes {
		return none, 0, true, domain.ErrClientDocumentInvalid(fmt.Sprintf("the document is larger than %d bytes", domain.MaxClientDocumentBytes))
	}
	document, err := domain.ParseClientDocument(clientID, body)
	if err != nil {
		return none, 0, true, domain.ErrClientDocumentInvalid(err.Error())
	}
	return document, clientDocumentFreshness(response.Header), true, nil
}

// fetchFailure says whether a failed fetch may pass. A host that did not
// answer in time may answer later, and so may one the network did not
// reach: a refused or reset connection, a name server that failed. A client
// must not read either as its own refusal and drop its grant. Anything else
// is the URL's own: an address the server does not fetch from, a name that
// does not exist, a redirect, a certificate that does not verify. The cause
// stays in the log: it can name an address inside the server's network.
func fetchFailure(err error) error {
	if timeout, ok := errors.AsType[net.Error](err); (ok && timeout.Timeout()) || errors.Is(err, context.DeadlineExceeded) {
		return domain.ErrClientDocumentUnavailable("the document's host did not answer in time").WithParent(err)
	}
	if _, denied := errors.AsType[*httputil.AddressDeniedError](err); denied {
		return domain.ErrClientDocumentInvalid("the document could not be fetched from the client_id").WithParent(err)
	}
	if lookup, ok := errors.AsType[*net.DNSError](err); ok {
		if lookup.IsNotFound {
			return domain.ErrClientDocumentInvalid("the document could not be fetched from the client_id").WithParent(err)
		}
		return domain.ErrClientDocumentUnavailable("the document's host could not be reached").WithParent(err)
	}
	// A connection the host refused, reset or closed early.
	if _, ok := errors.AsType[*net.OpError](err); ok || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return domain.ErrClientDocumentUnavailable("the document's host could not be reached").WithParent(err)
	}
	return domain.ErrClientDocumentInvalid("the document could not be fetched from the client_id").WithParent(err)
}

// clientDocumentFreshness is how long a document stands: the max-age of
// its Cache-Control within the server's bounds, or clientDocumentTTL. A
// host that asks not to be cached is read again after the lower bound all
// the same, since every token request reads the client.
func clientDocumentFreshness(header http.Header) time.Duration {
	freshness := clientDocumentTTL
	for directive := range strings.SplitSeq(header.Get("Cache-Control"), ",") {
		name, value, _ := strings.Cut(strings.TrimSpace(directive), "=")
		switch strings.ToLower(name) {
		// Wherever it stands among the directives.
		case "no-store", "no-cache":
			return minClientDocumentTTL
		case "max-age":
			seconds, err := strconv.ParseInt(strings.Trim(value, `"`), 10, 32)
			if err != nil {
				continue
			}
			freshness = min(max(time.Duration(seconds)*time.Second, minClientDocumentTTL), MaxClientDocumentTTL)
		}
	}
	return freshness
}
