package service

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestClientSecretWriters keeps the writes that store a client secret the ones
// TestApplicationService_ClientSecretsPerClient runs. The one-day rule of
// domain.LiveApplicationClientSecrets ends a secret a day after a newer one,
// so a write that stored a second secret without a rotation that keeps the
// first would end the first a day later. A new writer joins that test first.
func TestClientSecretWriters(t *testing.T) {
	// The module root: every package of the server can reach the statements.
	writers := callers(t, "../..", "CreateApplicationClientSecret")
	if want := []string{"internal/service.storeClientSecrets"}; !slices.Equal(writers, want) {
		t.Errorf("CreateApplicationClientSecret is called by %v, want only %v", writers, want)
	}
	paths := callers(t, ".", "storeClientSecrets")
	want := []string{
		".RotateClientSecret",
		".createRegistered",
		".replayIdempotencyKey",
		".reviseRegistered",
	}
	if !slices.Equal(paths, want) {
		t.Errorf("storeClientSecrets is called by %v, want %v", paths, want)
	}
}

// callers returns, sorted, "<dir>.<func>" for each function outside tests
// under root that calls a function or method named name.
func callers(t *testing.T, root, name string) []string {
	t.Helper()
	var found []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != root && (d.Name() == "testdata" || d.Name() == "node_modules" || strings.HasPrefix(d.Name(), ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil || !bytes.Contains(src, []byte(name)) {
			return err
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, src, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		dir, err := filepath.Rel(root, filepath.Dir(path))
		if err != nil {
			return err
		}
		if dir == "." {
			dir = ""
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				switch f := call.Fun.(type) {
				case *ast.Ident:
					ok = f.Name == name
				case *ast.SelectorExpr:
					ok = f.Sel.Name == name
				default:
					ok = false
				}
				if ok {
					found = append(found, filepath.ToSlash(dir)+"."+fn.Name.Name)
				}
				return true
			})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(found)
	return slices.Compact(found)
}
