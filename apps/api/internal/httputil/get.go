package httputil

import (
	"context"
	"fmt"
	"io"
	"net/http"
	neturl "net/url"
)

type StatusError struct {
	StatusCode int
	Body       []byte
}

// Error quotes the start of the body only: errors are logged, and the body is
// as long as the other server makes it.
func (e *StatusError) Error() string {
	return fmt.Sprintf("HTTP error: %d: %.500s", e.StatusCode, e.Body)
}

type ContentTypeError struct {
	accept string
	got    string
}

func (e *ContentTypeError) Error() string {
	return fmt.Sprintf("unexpected content type: %s, expected %s", e.got, e.accept)
}

func Get(ctx context.Context, url string, client *http.Client, acceptContentType string) ([]byte, error) {
	const (
		contentType = "Content-Type"
	)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set(contentType, acceptContentType)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		// Redirects may have moved the request: carry the URL this response
		// actually came from, the way client.Do itself reports failures, so
		// callers can attribute a mid-body failure to the right hop.
		if resp.Request != nil && resp.Request.URL != nil {
			return nil, &neturl.Error{Op: "Read", URL: resp.Request.URL.String(), Err: err}
		}
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, &StatusError{
			StatusCode: resp.StatusCode,
			Body:       body,
		}
	}
	contentTypeHeader := resp.Header.Get(contentType)
	if contentTypeHeader != acceptContentType {
		return nil, &ContentTypeError{
			accept: acceptContentType,
			got:    contentTypeHeader,
		}
	}

	return body, err
}
