package policy

import (
	"encoding/json"
	"net/http"
)

// ZitadelServerCard describes a server before a client connects (SEP-2127, a
// draft). It never lists tools, prompts or resources.
type ZitadelServerCard struct {
	Name        string
	Version     string
	Description string
	Title       string
	WebsiteURL  string
	Repository  map[string]string
	Icons       []map[string]string
}

// protocolVersions are the versions that the SDK serves.
var protocolVersions = []string{"2026-07-28", "2025-11-25", "2025-06-18"}

func document(value any, contentType string, valid bool) http.Handler {
	body, err := json.Marshal(value)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !valid || err != nil {
			http.Error(w, "the server card is incomplete", http.StatusInternalServerError)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Cache-Control", "public, max-age=3600")
		_, _ = w.Write(body)
	})
}

func (g *ZitadelMCPEndpoint) cardURL() string {
	return g.address.Scheme + "://" + g.address.Host + g.address.Path + "/server-card"
}

// ServerCard serves the card of this server. Mount it at the path of the
// endpoint plus /server-card. A card without name, version or description
// answers 500.
func (g *ZitadelMCPEndpoint) ServerCard(card ZitadelServerCard) http.Handler {
	value := map[string]any{
		"name": card.Name, "version": card.Version, "description": card.Description,
		"remotes": []map[string]any{{
			"type": "streamable-http", "url": string(g.options.url), "supportedProtocolVersions": protocolVersions,
		}},
	}
	for key, text := range map[string]string{"title": card.Title, "websiteUrl": card.WebsiteURL} {
		if text != "" {
			value[key] = text
		}
	}
	if card.Repository != nil {
		value["repository"] = card.Repository
	}
	if card.Icons != nil {
		value["icons"] = card.Icons
	}
	return document(value, "application/json", card.Name != "" && card.Version != "" && card.Description != "")
}

// AICatalog serves /.well-known/ai-catalog.json of the domain. Without cards it
// lists the card of this server.
func (g *ZitadelMCPEndpoint) AICatalog(cards ...string) http.Handler {
	if len(cards) == 0 {
		cards = []string{g.cardURL()}
	}
	entries := make([]map[string]string, len(cards))
	for i, card := range cards {
		entries[i] = map[string]string{"identifier": card, "mediaType": "application/mcp-server-card+json", "url": card}
	}
	return document(map[string]any{"specVersion": "1.0", "entries": entries}, "application/ai-catalog+json", true)
}
