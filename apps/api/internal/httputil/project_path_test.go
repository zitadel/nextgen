package httputil_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/zitadel/nextgen/internal/httputil"
)

func TestProjectOfPath(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		path, prefix, want string
		ok                 bool
	}{
		{path: "/api/v1/projects/proj_1", prefix: "/api/v1", want: "proj_1", ok: true},
		{path: "/api/v1/projects/proj_1/users/user_1", prefix: "/api/v1", want: "proj_1", ok: true},
		{path: "/projects/proj_1/flows", want: "proj_1", ok: true},
		{path: "/api/v1/projects", prefix: "/api/v1"},
		{path: "/api/v1/projects/", prefix: "/api/v1"},
		{path: "/api/v1/projects/query", prefix: "/api/v1"},
		{path: "/api/v1/projects/query/users/user_1", prefix: "/api/v1", want: "query", ok: true},
		{path: "/api/v1/projects/query/users/query", prefix: "/api/v1", want: "query", ok: true},
		{path: "/api/v1/projects/query/", prefix: "/api/v1", want: "query", ok: true},
		{path: "/api/v1/platform/users", prefix: "/api/v1"},
		{path: "/projects/proj_1", prefix: "/api/v1"},
	} {
		got, ok := httputil.ProjectOfPath(tt.path, tt.prefix)
		assert.Equal(t, tt.want, got, tt.path)
		assert.Equal(t, tt.ok, ok, tt.path)
	}
}
