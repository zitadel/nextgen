package api

import (
	"encoding/json"
	"fmt"
	"slices"
	"sync"

	openapibundled "github.com/zitadel/nextgen/api/openapi/bundled"
)

// DeclaredScopes are the scopes the API's document declares for its bearer:
// every scope an operation can name, and so every scope a token issued for
// the API can be asked to carry. Read from the embedded document on the first
// call, since a server nobody asks such a token of never needs them.
var DeclaredScopes = sync.OnceValues(func() ([]string, error) {
	var document struct {
		Components struct {
			SecuritySchemes map[string]struct {
				Flows map[string]struct {
					Scopes map[string]string `json:"scopes"`
				} `json:"flows"`
			} `json:"securitySchemes"`
		} `json:"components"`
	}
	if err := json.NewDecoder(openapibundled.Reader()).Decode(&document); err != nil {
		return nil, fmt.Errorf("read the API document's scopes: %w", err)
	}
	var scopes []string
	for _, flow := range document.Components.SecuritySchemes["oauth2"].Flows {
		for scope := range flow.Scopes {
			if !slices.Contains(scopes, scope) {
				scopes = append(scopes, scope)
			}
		}
	}
	if len(scopes) == 0 {
		return nil, fmt.Errorf("the API document declares no scope for its bearer")
	}
	slices.Sort(scopes)
	return scopes, nil
})
