package oauth

import (
	"net/http"
	"net/url"

	"github.com/zitadel/nextgen/internal/domain"
)

// CLIClientID is the zitadel CLI's client ID on the platform issuer of a
// server whose public base is publicBase: the URL its client ID metadata
// document is served at (ADR 095 §5). The CLI builds the same URL from the
// issuer the server's metadata names.
func CLIClientID(publicBase *url.URL) string {
	return PlatformIssuer(publicBase) + domain.CLIClientDocumentPath
}

// cliClientDocument serves the CLI's document at its client ID, so the ID
// reads back as what it names. The server itself never fetches it: its
// client directory answers that ID from memory.
func cliClientDocument(clientID string) http.Handler {
	document := domain.CLIClientDocument(clientID)
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "public, max-age=3600")
		_, _ = w.Write(document)
	})
}
