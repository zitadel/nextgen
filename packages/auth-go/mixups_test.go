package auth_test

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"path/filepath"
	"strings"
	"testing"
)

// Each file in testdata/mixups mixes up two types. It must not compile, and the
// first line names the error.
func TestTypesRefuseAMixUp(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob("testdata/mixups/*.go")
	if err != nil || len(files) != 3 {
		t.Fatal(files, err)
	}
	for _, name := range files {
		set := token.NewFileSet()
		file, err := parser.ParseFile(set, name, nil, parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		want := strings.TrimPrefix(file.Comments[0].List[0].Text, "// error: ")
		config := types.Config{Importer: importer.ForCompiler(set, "source", nil)}
		if _, err := config.Check("main", set, []*ast.File{file}, nil); err == nil || !strings.Contains(err.Error(), want) {
			t.Error(name, err)
		}
	}
}
