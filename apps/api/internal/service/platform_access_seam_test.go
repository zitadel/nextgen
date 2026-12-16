package service_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/service"
)

// platformAccessFile is the one file of the service package that reads or
// writes what a platform user or team holds on a customer project (ADR 102
// §4): the platform-side access store.
const platformAccessFile = "platform_access.go"

// TestOnlyThePlatformAccessStoreCallsItsStatements holds the seam of ADR 102
// §4: a call of a PlatformAccessStatements method, or of the revoke of every
// role a principal holds, from any other file of the service package fails
// it. With cells a project's access is served by the platform, so code a cell
// runs must go through service.PlatformAccess, which a cell can back with a
// call to the platform.
//
// The storage guard on CreateAuthzAssignment holds the other half: it refuses
// a role of a platform user or team on a customer project, so a write that
// bypasses the store fails at runtime, where this test can not see it.
func TestOnlyThePlatformAccessStoreCallsItsStatements(t *testing.T) {
	t.Parallel()

	guarded := map[string]bool{"RevokeAuthzAssignmentsByPrincipal": true}
	statements := reflect.TypeFor[service.PlatformAccessStatements]()
	for method := range statements.Methods() {
		guarded[method.Name] = true
	}
	require.Contains(t, guarded, "CreatePlatformGrant")
	require.Contains(t, guarded, "ListMyProjects")

	entries, err := os.ReadDir(".")
	require.NoError(t, err)
	fset := token.NewFileSet()
	checked := 0
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") || name == platformAccessFile {
			continue
		}
		file, err := parser.ParseFile(fset, name, nil, 0)
		require.NoError(t, err)
		checked++
		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || !guarded[sel.Sel.Name] {
				return true
			}
			assert.Failf(t, "access outside the platform-side store",
				"%s calls %s; a platform principal's access goes through PlatformAccess in %s",
				fset.Position(call.Pos()), sel.Sel.Name, platformAccessFile)
			return true
		})
	}
	require.NotZero(t, checked)
}
