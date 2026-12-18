package assertion

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/zitadel/nextgen/internal/cell"
)

// maxSignedBody bounds the body a Transport reads to sign.
const maxSignedBody = 1 << 20

// KeySource gives the key a cell signs with now.
type KeySource interface {
	SigningKey(ctx context.Context) (Key, error)
}

// Transport signs every request it sends for the cell CellID with the key
// Keys gives, then sends it with Base.
type Transport struct {
	CellID string
	Keys   KeySource
	// Base sends the signed request; http.DefaultTransport when nil.
	Base http.RoundTripper
	// Now is the clock; time.Now when nil.
	Now func() time.Time
}

// RoundTrip implements [http.RoundTripper]. It does not change req: it signs
// a clone, whose body it has read.
func (t *Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	var body []byte
	if req.Body != nil && req.Body != http.NoBody {
		read, err := io.ReadAll(io.LimitReader(req.Body, maxSignedBody+1))
		_ = req.Body.Close()
		if err != nil {
			return nil, fmt.Errorf("assertion: read the body to sign: %w", err)
		}
		if len(read) > maxSignedBody {
			return nil, errors.New("assertion: the body is too large to sign")
		}
		body = read
	}
	key, err := t.Keys.SigningKey(req.Context())
	if err != nil {
		return nil, fmt.Errorf("assertion: the cell's signing key: %w", err)
	}
	now := time.Now()
	if t.Now != nil {
		now = t.Now()
	}
	signed, err := SignVouched(key, t.CellID, req.Method, Target(req.URL), body, req.Header.Get(cell.VouchHeader), now)
	if err != nil {
		return nil, err
	}
	out := req.Clone(req.Context())
	out.Header.Set(cell.AssertionHeader, signed)
	if body != nil {
		out.Body = io.NopCloser(bytes.NewReader(body))
		out.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(body)), nil }
		out.ContentLength = int64(len(body))
	}
	base := t.Base
	if base == nil {
		//egress:allow operator-configured platform URL a cell calls, not user-injectable (ADR 061, ADR 103)
		base = http.DefaultTransport
	}
	return base.RoundTrip(out)
}
