// Package errorstatus reads, from the source of internal/api, the HTTP status
// code the server answers each error code with, so the spec can list every
// error under the status it is sent with.
package errorstatus

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// httpStatusByName resolves the net/http constant names the error mapping
// uses. A name missing here fails the read rather than being guessed.
var httpStatusByName = map[string]int{
	"StatusBadRequest":            http.StatusBadRequest,
	"StatusUnauthorized":          http.StatusUnauthorized,
	"StatusForbidden":             http.StatusForbidden,
	"StatusNotFound":              http.StatusNotFound,
	"StatusMethodNotAllowed":      http.StatusMethodNotAllowed,
	"StatusConflict":              http.StatusConflict,
	"StatusGone":                  http.StatusGone,
	"StatusPreconditionFailed":    http.StatusPreconditionFailed,
	"StatusMisdirectedRequest":    http.StatusMisdirectedRequest,
	"StatusRequestEntityTooLarge": http.StatusRequestEntityTooLarge,
	"StatusUnprocessableEntity":   http.StatusUnprocessableEntity,
	"StatusTooManyRequests":       http.StatusTooManyRequests,
	"StatusInternalServerError":   http.StatusInternalServerError,
	"StatusNotImplemented":        http.StatusNotImplemented,
	"StatusServiceUnavailable":    http.StatusServiceUnavailable,
}

// Read returns the HTTP status code the server answers each error code with.
// It reads every function in internalAPIPath that maps an error to its
// response, and in it every `switch` on an error's code and every `if` that
// compares an error's code. codeOf maps a domain constructor
// ("domain.ErrProjectNotFound") to its error code.
//
// A code that no mapping names is not in the result: it reaches a mapping's
// default branch, which answers 500, and For applies that.
//
// Read fails, naming each place, when a mapping names a code it cannot
// resolve, answers a code with a status it cannot read, or answers one code
// with two statuses. A mapping the generator cannot follow is then caught when
// it is written, not by a client that gets a status the spec never named.
func Read(internalAPIPath string, codeOf map[string]string) (map[string]int, error) {
	fset := token.NewFileSet()
	paths, err := filepath.Glob(filepath.Join(internalAPIPath, "*.go"))
	if err != nil {
		return nil, err
	}
	var files []*ast.File
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return nil, err
		}
		files = append(files, file)
	}

	r := reader{
		fset:     fset,
		codeOf:   codeOf,
		values:   packageValues(files),
		statuses: map[string]int{},
	}
	for _, file := range files {
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil || !mapsErrors(fn) {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch stmt := n.(type) {
				case *ast.SwitchStmt:
					r.readSwitch(stmt)
				case *ast.IfStmt:
					r.readIf(stmt)
				}
				return true
			})
		}
	}

	if len(r.problems) > 0 {
		sort.Strings(r.problems)
		return nil, fmt.Errorf("cannot read the HTTP status code of every error:\n  %s",
			strings.Join(r.problems, "\n  "))
	}
	return r.statuses, nil
}

// For is the HTTP status code the server answers code with: the one a mapping
// names, or 500, which every mapping's default branch answers.
func For(statuses map[string]int, code string) int {
	if status, ok := statuses[code]; ok {
		return status
	}
	return http.StatusInternalServerError
}

type reader struct {
	fset     *token.FileSet
	codeOf   map[string]string
	values   map[string]ast.Expr
	statuses map[string]int
	problems []string
}

// mapsErrors reports whether fn turns an error into its response: it returns
// a status code, directly or inside the generated response type.
func mapsErrors(fn *ast.FuncDecl) bool {
	if fn.Type.Results == nil {
		return false
	}
	for _, field := range fn.Type.Results.List {
		if strings.Contains(exprString(field.Type), "StatusCode") {
			return true
		}
		for _, name := range field.Names {
			if name.Name == "status" {
				return true
			}
		}
	}
	return false
}

func (r *reader) readSwitch(sw *ast.SwitchStmt) {
	tagged := sw.Tag != nil
	if tagged && !isCodeSelector(sw.Tag) {
		return
	}
	for _, stmt := range sw.Body.List {
		clause := stmt.(*ast.CaseClause)
		if clause.List == nil {
			continue
		}
		var codes []ast.Expr
		routes := false
		for _, expr := range clause.List {
			if tagged {
				codes = append(codes, expr)
				continue
			}
			if isPrefixRoute(expr) {
				routes = true
				continue
			}
			if compared := comparedCode(expr); compared != nil {
				codes = append(codes, compared)
			}
		}
		if routes || len(codes) == 0 {
			continue
		}
		r.assign(codes, clause.Body, clause.Pos())
	}
}

func (r *reader) readIf(stmt *ast.IfStmt) {
	var codes []ast.Expr
	ast.Inspect(stmt.Cond, func(n ast.Node) bool {
		if bin, ok := n.(*ast.BinaryExpr); ok {
			if compared := comparedCode(bin); compared != nil {
				codes = append(codes, compared)
				return false
			}
		}
		return true
	})
	if len(codes) == 0 {
		return
	}
	r.assign(codes, stmt.Body.List, stmt.Pos())
}

// assign records the status body answers each of codes with.
func (r *reader) assign(codes []ast.Expr, body []ast.Stmt, pos token.Pos) {
	where := r.fset.Position(pos)
	status, delegates := clauseStatus(body)
	if delegates {
		return
	}
	for _, expr := range codes {
		code, ok := r.resolve(expr)
		if !ok {
			r.problems = append(r.problems, fmt.Sprintf("%s: cannot tell which error code %s is", where, exprString(expr)))
			continue
		}
		if status == 0 {
			r.problems = append(r.problems, fmt.Sprintf("%s: cannot read the HTTP status code %s is answered with", where, code))
			continue
		}
		if previous, seen := r.statuses[code]; seen && previous != status {
			r.problems = append(r.problems, fmt.Sprintf("%s: %s is answered with %d here and %d elsewhere", where, code, status, previous))
			continue
		}
		r.statuses[code] = status
	}
}

// resolve turns an expression naming an error code into the code.
func (r *reader) resolve(expr ast.Expr) (string, bool) {
	switch x := expr.(type) {
	case *ast.BasicLit:
		s, err := strconv.Unquote(x.Value)
		return s, err == nil
	case *ast.Ident:
		if value, ok := r.values[x.Name]; ok {
			return r.resolve(value)
		}
	case *ast.SelectorExpr:
		if x.Sel.Name != "Code" {
			return "", false
		}
		call, ok := x.X.(*ast.CallExpr)
		if !ok {
			return "", false
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return "", false
		}
		code, ok := r.codeOf["domain."+sel.Sel.Name]
		return code, ok
	}
	return "", false
}

// clauseStatus reads the status a branch answers with: the first http.Status*
// constant in it, or 500 for internalErrorResponse. delegates is true when the
// branch hands the error to another mapping instead, which is read on its own.
func clauseStatus(body []ast.Stmt) (status int, delegates bool) {
	for _, stmt := range body {
		ast.Inspect(stmt, func(n ast.Node) bool {
			if status != 0 {
				return false
			}
			switch x := n.(type) {
			case *ast.CallExpr:
				if id, ok := x.Fun.(*ast.Ident); ok {
					if id.Name == "internalErrorResponse" {
						status = http.StatusInternalServerError
					} else if strings.HasSuffix(id.Name, "ErrorResponse") && id.Name != "errorResponseWithStatusCode" {
						delegates = true
					}
				}
			case *ast.SelectorExpr:
				if pkg, ok := x.X.(*ast.Ident); ok && pkg.Name == "http" && strings.HasPrefix(x.Sel.Name, "Status") {
					status = httpStatusByName[x.Sel.Name]
				}
			}
			return true
		})
	}
	if status != 0 {
		delegates = false
	}
	return status, delegates
}

// comparedCode returns the right-hand side of `x.Code == expr`, or nil.
func comparedCode(expr ast.Expr) ast.Expr {
	bin, ok := expr.(*ast.BinaryExpr)
	if !ok || bin.Op != token.EQL {
		return nil
	}
	if isCodeSelector(bin.X) {
		return bin.Y
	}
	if isCodeSelector(bin.Y) {
		return bin.X
	}
	return nil
}

func isCodeSelector(expr ast.Expr) bool {
	sel, ok := expr.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Code" {
		return false
	}
	_, isIdent := sel.X.(*ast.Ident)
	return isIdent
}

func isPrefixRoute(expr ast.Expr) bool {
	call, ok := expr.(*ast.CallExpr)
	if !ok {
		return false
	}
	return exprString(call.Fun) == "strings.HasPrefix"
}

// packageValues collects the package-level constants and variables, so a
// mapping may name a code through one (`codeFlowNotFound`).
func packageValues(files []*ast.File) map[string]ast.Expr {
	values := map[string]ast.Expr{}
	for _, file := range files {
		for _, decl := range file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || (gen.Tok != token.CONST && gen.Tok != token.VAR) {
				continue
			}
			for _, spec := range gen.Specs {
				vs, ok := spec.(*ast.ValueSpec)
				if !ok {
					continue
				}
				for i, name := range vs.Names {
					if i < len(vs.Values) {
						values[name.Name] = vs.Values[i]
					}
				}
			}
		}
	}
	return values
}

func exprString(expr ast.Expr) string {
	switch x := expr.(type) {
	case *ast.Ident:
		return x.Name
	case *ast.SelectorExpr:
		return exprString(x.X) + "." + x.Sel.Name
	case *ast.StarExpr:
		return "*" + exprString(x.X)
	case *ast.CallExpr:
		return exprString(x.Fun) + "(…)"
	}
	return fmt.Sprintf("%T", expr)
}
