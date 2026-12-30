package zotel

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"strconv"
	"time"
)

// defaultExportTimeout is OpenTelemetry's default for OTEL_EXPORTER_OTLP_TIMEOUT.
const defaultExportTimeout = 10 * time.Second

// exportClient is the HTTP client of an OTLP HTTP exporter: an ordinary
// client, as ADR 061 keeps operator-configured endpoints, that sends an
// export again, once, on a fresh connection when the one it reused is dead.
//
// On Vercel the instance pauses between requests, and the backend or the
// network drops the exporter's idle connection meanwhile. The first export
// after the pause writes into that connection and fails with a broken pipe
// or a reset, which the exporters do not retry (only temporary errors), so
// the batch was lost: on a quiet deployment, most of them.
//
// The exporters time a request out with their own client's Timeout, which a
// client of our own replaces, so it takes the same value from the same
// variables (OTEL_EXPORTER_OTLP_<SIGNAL>_TIMEOUT, else
// OTEL_EXPORTER_OTLP_TIMEOUT, in milliseconds).
func exportClient(signal string) *http.Client {
	//egress:allow operator-configured telemetry sink, not user-injectable (ADR 061)
	return &http.Client{
		Transport: &freshRetry{next: exportTransport()},
		Timeout:   exportTimeout(signal),
	}
}

// exportTransport is the transport the exporters build for themselves.
func exportTransport() *http.Transport {
	//egress:allow operator-configured telemetry sink, not user-injectable (ADR 061)
	return &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		//egress:allow operator-configured telemetry sink, not user-injectable (ADR 061)
		DialContext: (&net.Dialer{
			Timeout:   30 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}
}

// socketScheme marks an exporter endpoint that is a Unix socket's path.
const socketScheme = "unix://"

// socketClient is exportClient for a collector that listens on a Unix socket,
// as the one Vercel runs beside a daemon does. Whatever host a request names,
// it dials the socket.
func socketClient(signal, path string) *http.Client {
	transport := exportTransport()
	transport.Proxy = nil
	transport.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
		//egress:allow operator-configured telemetry sink, not user-injectable (ADR 061)
		return (&net.Dialer{Timeout: 30 * time.Second}).DialContext(ctx, "unix", path)
	}
	//egress:allow operator-configured telemetry sink, not user-injectable (ADR 061)
	return &http.Client{
		Transport: &freshRetry{next: transport},
		Timeout:   exportTimeout(signal),
	}
}

func exportTimeout(signal string) time.Duration {
	for _, key := range []string{"OTEL_EXPORTER_OTLP_" + signal + "_TIMEOUT", "OTEL_EXPORTER_OTLP_TIMEOUT"} {
		if ms, err := strconv.Atoi(os.Getenv(key)); err == nil && ms > 0 {
			return time.Duration(ms) * time.Millisecond
		}
	}
	return defaultExportTimeout
}

// freshRetry sends a request again, once, when it fails without a response
// and its body can be read again (the exporters set GetBody), after closing
// the idle connections so the retry dials a new one. A request whose context
// ended is not sent again.
type freshRetry struct {
	next *http.Transport
}

func (t *freshRetry) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.next.RoundTrip(req)
	if err == nil || req.GetBody == nil || req.Context().Err() != nil ||
		errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return resp, err
	}
	body, bodyErr := req.GetBody()
	if bodyErr != nil {
		return nil, err
	}
	t.next.CloseIdleConnections()
	retry := req.Clone(req.Context())
	retry.Body = body
	return t.next.RoundTrip(retry)
}

// CloseIdleConnections lets the client's CloseIdleConnections reach the
// transport, as the exporters' shutdown expects.
func (t *freshRetry) CloseIdleConnections() {
	t.next.CloseIdleConnections()
}
