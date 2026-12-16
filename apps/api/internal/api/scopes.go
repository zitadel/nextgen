package api

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"

	openapibundled "github.com/zitadel/nextgen/api/openapi/bundled"
	api "github.com/zitadel/nextgen/internal/api/generated"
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

// PersonScopes are the scopes a token issued for a person can be used for:
// those named by the operations that take such a token. A client that asks
// for every scope the MCP endpoint lists asks for these, so the list holds
// none a person's token could never use.
var PersonScopes = sync.OnceValues(func() ([]string, error) {
	var document struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	if err := json.NewDecoder(openapibundled.Reader()).Decode(&document); err != nil {
		return nil, fmt.Errorf("read the API document's operations: %w", err)
	}
	var scopes []string
	for _, item := range document.Paths {
		for _, raw := range item {
			var operation struct {
				OperationID string                `json:"operationId"`
				Security    []map[string][]string `json:"security"`
			}
			// What is not an operation, such as a path's shared parameters,
			// does not decode as one or names no operation.
			if json.Unmarshal(raw, &operation) != nil || operation.OperationID == "" {
				continue
			}
			name, admitted := personOperation(operation.OperationID)
			if !admitted {
				continue
			}
			for _, requirement := range operation.Security {
				named := requirement["oauth2"]
				// A project read is read with project.read ([projectReads]).
				if projectReads[name] && slices.Contains(named, scopeProjectWrite) {
					named = append(slices.Clone(named), scopeProjectRead)
				}
				// A release is built, and a configuration applied, with the
				// scope of each kind its bundle holds, which the handler
				// checks ([buildKindScopes]).
				if (name == api.BuildReleaseOperation || name == api.SetConfigurationOperation) && len(named) > 0 {
					named = append(slices.Clone(named), buildKindScopes...)
				}
				for _, scope := range named {
					if !slices.Contains(scopes, scope) {
						scopes = append(scopes, scope)
					}
				}
			}
		}
	}
	if len(scopes) == 0 {
		return nil, fmt.Errorf("no operation that takes a person's token names a scope")
	}
	slices.Sort(scopes)
	return scopes, nil
})

// SecretScopes are the scopes named by the operations marked
// `x-zitadel-returns-secret` or `x-zitadel-takes-secret`: a consent never
// remembers them, so a remembered consent never issues one without the
// person seeing the step (ADR 082, amendment of 2026-12-02; ADR 094 §5).
var SecretScopes = sync.OnceValues(func() ([]string, error) {
	var document struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	if err := json.NewDecoder(openapibundled.Reader()).Decode(&document); err != nil {
		return nil, fmt.Errorf("read the API document's operations: %w", err)
	}
	scopes := []string{}
	for _, item := range document.Paths {
		for _, raw := range item {
			var operation struct {
				OperationID   string                `json:"operationId"`
				ReturnsSecret bool                  `json:"x-zitadel-returns-secret"`
				TakesSecret   bool                  `json:"x-zitadel-takes-secret"`
				Security      []map[string][]string `json:"security"`
			}
			if json.Unmarshal(raw, &operation) != nil || operation.OperationID == "" || !(operation.ReturnsSecret || operation.TakesSecret) {
				continue
			}
			for _, requirement := range operation.Security {
				for _, scope := range requirement["oauth2"] {
					if !slices.Contains(scopes, scope) {
						scopes = append(scopes, scope)
					}
				}
			}
		}
	}
	slices.Sort(scopes)
	return scopes, nil
})

// notAsserted are read scopes a token issued on an identity assertion never
// holds: who runs the deployment (platform.read, ADR 098 §3) is read only by
// a person who signed in.
var notAsserted = []string{"platform.read"}

// AssertionScopes are the scopes a token issued on an identity assertion
// (ID-JAG) for Zitadel's MCP endpoint may hold: the read scopes of
// [PersonScopes], those ending in `.read`, without any of [SecretScopes] or
// notAsserted. No
// person signed in for such a token, so it reads and changes nothing more;
// changes wait for an approval a person gives.
var AssertionScopes = sync.OnceValues(func() ([]string, error) {
	person, err := PersonScopes()
	if err != nil {
		return nil, err
	}
	secret, err := SecretScopes()
	if err != nil {
		return nil, err
	}
	var scopes []string
	for _, scope := range person {
		if strings.HasSuffix(scope, ".read") && !slices.Contains(secret, scope) && !slices.Contains(notAsserted, scope) {
			scopes = append(scopes, scope)
		}
	}
	if len(scopes) == 0 {
		return nil, fmt.Errorf("no read scope is open to a person's token")
	}
	return scopes, nil
})
