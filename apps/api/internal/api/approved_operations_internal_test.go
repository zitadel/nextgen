package api

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	openapibundled "github.com/zitadel/nextgen/api/openapi/bundled"
	apigen "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
)

// Every operation the security handler refuses to a token issued on an
// identity assertion lists that refusal among its answers, and no other
// operation's refusal is the security handler's: the spec's generator keeps
// its own list of these operations, and this holds the two together.
func TestApprovedOperationsAnswerApprovalRequired(t *testing.T) {
	t.Parallel()
	var doc struct {
		Paths      map[string]map[string]json.RawMessage `json:"paths"`
		Components struct {
			Responses map[string]json.RawMessage `json:"responses"`
		} `json:"components"`
	}
	require.NoError(t, json.NewDecoder(openapibundled.Reader()).Decode(&doc))
	code := domain.ErrAuthApprovalRequired().Code
	listed := map[apigen.OperationName]bool{}
	for _, item := range doc.Paths {
		for _, raw := range item {
			var operation struct {
				OperationID string `json:"operationId"`
				Responses   map[string]struct {
					Ref string `json:"$ref"`
				} `json:"responses"`
			}
			if json.Unmarshal(raw, &operation) != nil || operation.OperationID == "" {
				continue
			}
			answers := string(raw)
			for _, response := range operation.Responses {
				if name, ok := strings.CutPrefix(response.Ref, "#/components/responses/"); ok {
					answers += string(doc.Components.Responses[name])
				}
			}
			if strings.Contains(answers, `"`+code+`"`) {
				listed[operationName(operation.OperationID)] = true
			}
		}
	}
	for operation := range approvedOperations {
		if !userBoundSessionOperations[operation] {
			continue // a person's token never reaches it
		}
		assert.True(t, listed[operation], "%s refuses an asserted token but its answers do not list %s", operation, code)
	}
	for operation := range listed {
		if approvedOperations[operation] {
			continue
		}
		// The handlers that guard the platform's own sign-in raise it too.
		assert.Contains(t, []apigen.OperationName{apigen.ApplyLoginConfigOperation, apigen.UndoLoginConfigOperation, apigen.RemoveProjectOriginOperation}, operation,
			"%s lists %s, which nothing raises for it", operation, code)
	}
}
