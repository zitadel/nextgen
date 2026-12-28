package auth_test

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/config"
	"go.zitadel.com/auth/grant"
	"go.zitadel.com/auth/internal/vectors"
	"go.zitadel.com/auth/login"
	"go.zitadel.com/auth/proxy"
	"go.zitadel.com/auth/session"
)

const parityFile = "../auth-testdata/parity.json"

// publicNames lists the exported types, functions, constants and variables of
// each package, also of the nested modules.
func publicNames(t *testing.T) map[string][]string {
	t.Helper()
	names := map[string][]string{}
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if slices.Contains([]string{"internal", "spec", "examples", "testdata"}, d.Name()) {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		area := filepath.ToSlash(filepath.Dir(path))
		if area == "." {
			area = "auth"
		}
		add := func(name *ast.Ident) {
			if name.IsExported() {
				names[area] = append(names[area], name.Name)
			}
		}
		for _, declaration := range file.Decls {
			switch d := declaration.(type) {
			case *ast.FuncDecl:
				if d.Recv == nil {
					add(d.Name)
				}
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					switch s := spec.(type) {
					case *ast.TypeSpec:
						add(s.Name)
					case *ast.ValueSpec:
						for _, name := range s.Names {
							add(name)
						}
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, list := range names {
		slices.Sort(list)
	}
	return names
}

// The public names are those of parity.json. After a wanted change, run the
// test with PARITY_UPDATE=1.
func TestPublicNamesMatchParity(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile(parityFile)
	if err != nil {
		t.Fatal(err)
	}
	var file map[string]json.RawMessage
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	got := publicNames(t)
	if os.Getenv("PARITY_UPDATE") != "" {
		if file["go"], err = json.Marshal(got); err != nil {
			t.Fatal(err)
		}
		out, err := json.MarshalIndent(file, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(parityFile, append(out, '\n'), 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	want := map[string][]string{}
	if err := json.Unmarshal(file["go"], &want); err != nil {
		t.Fatal(err)
	}
	for area := range got {
		if !slices.Equal(got[area], want[area]) {
			t.Error("public names differ in", area)
		}
	}
	for area := range want {
		if _, ok := got[area]; !ok {
			t.Error("parity.json has an unknown area", area)
		}
	}
}

func TestSharedErrorCodesMatchTheVectors(t *testing.T) {
	t.Parallel()
	var parity struct{ Shared struct{ ErrorCodes []string } }
	raw, err := os.ReadFile(parityFile)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &parity); err != nil {
		t.Fatal(err)
	}
	var codes []string
	vectors.Each(t, "errors.json", "codes", func(_ *testing.T, c struct{ Code string }) {
		codes = append(codes, c.Code)
	})
	if !slices.Equal(codes, parity.Shared.ErrorCodes) {
		t.Fatal(parity.Shared.ErrorCodes)
	}
}

// The names that every library shares are those of the code.
func TestSharedNamesMatchParity(t *testing.T) {
	t.Parallel()
	var parity struct {
		Shared struct {
			Environment, Settings, Specs []string
			Routes, Cookies              map[string]string
		}
	}
	raw, err := os.ReadFile(parityFile)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &parity); err != nil {
		t.Fatal(err)
	}
	shared := parity.Shared

	source, err := os.ReadFile("config/config.go")
	if err != nil {
		t.Fatal(err)
	}
	environment := regexp.MustCompile(`ZITADEL_[A-Z_]*[A-Z]`).FindAllString(string(source), -1)
	slices.Sort(environment)
	want := slices.Sorted(slices.Values(shared.Environment))
	if !slices.Equal(slices.Compact(environment), want) {
		t.Error("environment", environment)
	}

	var settings []string
	for field := range reflect.TypeFor[config.ZitadelAuthConfig]().Fields() {
		if field.IsExported() {
			settings = append(settings, strings.ToLower(field.Name))
		}
	}
	var listed []string
	for _, name := range shared.Settings {
		listed = append(listed, strings.ToLower(name))
	}
	slices.Sort(settings)
	slices.Sort(listed)
	if !slices.Equal(settings, listed) {
		t.Error("settings", settings)
	}

	files, err := filepath.Glob("spec/*_test.go")
	if err != nil {
		t.Fatal(err)
	}
	var specs []string
	for _, file := range files {
		name := strings.TrimSuffix(filepath.Base(file), "_test.go")
		if name != "main" && name != "fixture" {
			specs = append(specs, name)
		}
	}
	if !slices.Equal(specs, slices.Sorted(slices.Values(shared.Specs))) {
		t.Error("specs", specs)
	}
	for name, path := range map[string]string{
		"login": auth.LoginPath, "logout": auth.LogoutPath, "logoutReturn": auth.LogoutReturnPath,
		"backChannelLogout": auth.BackChannelLogoutPath, "hostedProxy": proxy.Path,
	} {
		if shared.Routes[name] != path {
			t.Error("route", name, path)
		}
	}
	for name, cookie := range map[string]string{"session": session.CookieName, "attempt": login.AttemptName} {
		if shared.Cookies[name] != cookie {
			t.Error("cookie", name, cookie)
		}
	}
}

// The cookie vectors name the cookies and every purpose that the code seals.
func TestSharedCookieVectorsMatchTheCode(t *testing.T) {
	t.Parallel()
	var v struct {
		Names map[string]string
		// Purposes is data, not a list of cases.
		Purposes []string
	}
	vectors.Load(t, "cookie.json", &v)
	if v.Names["session"] != session.CookieName || v.Names["attempt"] != login.AttemptName {
		t.Error(v.Names)
	}
	declared := regexp.MustCompile(`(?m)\b\w*[Pp]urpose\s*=\s*"([^"]+)"`)
	var purposes []string
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		source, err := os.ReadFile(path)
		for _, found := range declared.FindAllStringSubmatch(string(source), -1) {
			purposes = append(purposes, found[1])
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(purposes)
	if !slices.Equal(slices.Compact(purposes), slices.Sorted(slices.Values(v.Purposes))) {
		t.Error("purposes", purposes)
	}
}

// No exported function, method or field names a type of an internal package,
// which a user could call but never write.
func TestNoPublicSignatureNamesAnInternalPackage(t *testing.T) {
	t.Parallel()
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if slices.Contains([]string{"internal", "spec", "examples", "testdata", "dist"}, d.Name()) {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		internal := map[string]bool{}
		for _, spec := range file.Imports {
			if name := strings.Trim(spec.Path.Value, `"`); strings.Contains(name, "/internal/") {
				internal[name[strings.LastIndex(name, "/")+1:]] = true
			}
		}
		check := func(name string, node ast.Node) {
			ast.Inspect(node, func(n ast.Node) bool {
				switch found := n.(type) {
				case *ast.Field:
					// An unexported field of a struct is not part of the surface.
					if len(found.Names) > 0 && !slices.ContainsFunc(found.Names, (*ast.Ident).IsExported) {
						return false
					}
				case *ast.SelectorExpr:
					if pkg, ok := found.X.(*ast.Ident); ok && internal[pkg.Name] {
						t.Error(path, name, "names", pkg.Name+"."+found.Sel.Name)
					}
				}
				return true
			})
		}
		for _, declaration := range file.Decls {
			switch d := declaration.(type) {
			case *ast.FuncDecl:
				if d.Name.IsExported() {
					if d.Type.Results != nil {
						check(d.Name.Name, d.Type.Results)
					}
					for _, param := range d.Type.Params.List {
						check(d.Name.Name, param.Type)
					}
				}
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					if s, ok := spec.(*ast.TypeSpec); ok && s.Name.IsExported() {
						check(s.Name.Name, s.Type)
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// The plumbing between the packages is no method that a user can call.
func TestThePlumbingIsNotExported(t *testing.T) {
	t.Parallel()
	for value, methods := range map[any][]string{
		&grant.ZitadelTokenClient{}: {"Post"},
		&session.ZitadelHostedSession{}: {"ProjectID", "ProjectSecret", "Timeout", "TrustsForwardedHeaders", "Origin",
			"Cookies", "Cookie", "CookieName", "Copy", "Retire", "SignOut", "Me"},
		&auth.ZitadelAuth{}: {"Services", "Parts", "AllowedPrivateHosts"},
	} {
		for _, method := range methods {
			if _, found := reflect.TypeOf(value).MethodByName(method); found {
				t.Errorf("%T.%s is exported", value, method)
			}
		}
	}
}
