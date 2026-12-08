package cell

import (
	"encoding/json"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	openapibundled "github.com/zitadel/nextgen/api/openapi/bundled"
)

// TestControlPlanePathsMatchTheSpec holds the router to the spec: the
// control plane serves exactly the operations marked x-zitadel-control-plane,
// and a cell every other one under /api/v1/projects/{project_id}.
func TestControlPlanePathsMatchTheSpec(t *testing.T) {
	var doc struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	require.NoError(t, json.NewDecoder(openapibundled.Reader()).Decode(&doc))

	const project = "proj_01M97AR369CZ7DE2926434HH4H"
	param := regexp.MustCompile(`\{[a-z_]+\}`)
	marked := 0
	for path, item := range doc.Paths {
		for method, raw := range item {
			switch method {
			case "get", "put", "post", "delete", "patch":
			default:
				continue
			}
			var op struct {
				OperationID  string `json:"operationId"`
				ControlPlane bool   `json:"x-zitadel-control-plane"`
			}
			require.NoError(t, json.Unmarshal(raw, &op), path)
			concrete := param.ReplaceAllStringFunc(path, func(p string) string {
				if p == "{project_id}" {
					return project
				}
				return "x_1"
			})
			if op.ControlPlane {
				marked++
			}
			assert.Equal(t, op.ControlPlane, isPlatformPath(apiPrefix+concrete),
				"%s (%s %s): x-zitadel-control-plane says %v", op.OperationID, method, path, op.ControlPlane)
			if _, ok := cellProjectOf(concrete); ok {
				assert.False(t, op.ControlPlane, "%s is the control plane's but a cell would serve it", op.OperationID)
			}
		}
	}
	assert.NotZero(t, marked, "no operation is marked x-zitadel-control-plane")
}
