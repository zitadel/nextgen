package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"text/template"
)

func TestSameCodesMatchesExactlyTheSharedSetInAnyOrder(t *testing.T) {
	for name, tc := range map[string]struct {
		codes []ErrorCode
		want  []string
		same  bool
	}{
		"the shared code alone": {
			codes: []ErrorCode{{Code: "req.invalid"}},
			want:  []string{"req.invalid"},
			same:  true,
		},
		"the shared code beside a domain one": {
			codes: []ErrorCode{{Code: "req.invalid"}, {Code: "proj.name_invalid"}},
			want:  []string{"req.invalid"},
		},
		"another code than the shared one": {
			codes: []ErrorCode{{Code: "proj.name_invalid"}},
			want:  []string{"req.invalid"},
		},
		"a status with no shared response": {
			codes: []ErrorCode{{Code: "proj.not_found"}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			if got := sameCodes(tc.codes, tc.want); got != tc.same {
				t.Errorf("got %v, want %v", got, tc.same)
			}
		})
	}
}

func TestWriteSharedResponsesWritesOneGeneratedFilePerSharedStatus(t *testing.T) {
	base := t.TempDir()
	tmpl := template.Must(template.New("default").
		Funcs(template.FuncMap{"yamlScalar": yamlScalar}).
		Parse(defaultResponseTemplate))
	errorMapping := map[string]errorInfo{}
	for _, codes := range sharedResponses {
		for _, code := range codes {
			errorMapping["domain.Err"+code] = errorInfo{code: code, message: "message of " + code}
		}
	}

	writeSharedResponses(tmpl, errorMapping, base)

	for status, codes := range sharedResponses {
		content, err := os.ReadFile(filepath.Join(base, sharedResponsesDir, sharedResponseName(status)))
		if err != nil {
			t.Fatalf("%d: %v", status, err)
		}
		text := string(content)
		if !strings.HasPrefix(text, generatedHeader) {
			t.Errorf("%d: no generated header:\n%s", status, text)
		}
		for _, code := range codes {
			ref := "../schemas/errors/" + strings.ReplaceAll(code, ".", "-") + ".yaml"
			if !strings.Contains(text, ref) {
				t.Errorf("%d: does not reference %s:\n%s", status, ref, text)
			}
		}
	}
}

func TestRestoreMethodsFilesPutsBackWhatTheSnapshotRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "methods.yaml")
	if err := os.WriteFile(path, []byte("original\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	originals := snapshotMethodsFiles([]endpointOperation{{operationID: "getThing", yamlPath: path}})
	if err := os.WriteFile(path, []byte("placeholder\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	restoreMethodsFiles(originals)

	got, _ := os.ReadFile(path)
	if string(got) != "original\n" {
		t.Errorf("got %q, want the original back", got)
	}
}

func TestUnlistedErrorNamesEveryResponseThatDoesNotAdmitACode(t *testing.T) {
	err := unlistedError(map[string][]string{
		"verifySignIn 429":      {"sign_in.rate_limited"},
		"createDeployment 400": {"var.document_too_deep", "evt.invalid", "evt.invalid"},
	})

	want := "2 hand-written responses do not admit every error the server sends with their status:\n" +
		"   createDeployment 400: evt.invalid, var.document_too_deep\n" +
		"   verifySignIn 429: sign_in.rate_limited"
	if err == nil || err.Error() != want {
		t.Errorf("got %v, want %q", err, want)
	}
}

func TestUnlistedErrorIsNilWhenEveryCodeIsAdmitted(t *testing.T) {
	if err := unlistedError(map[string][]string{}); err != nil {
		t.Errorf("got %v", err)
	}
}

func TestResponseStatusPrefersTheOperationsOwnStatus(t *testing.T) {
	statuses := map[string]int{"conn.endpoints_partial": 500}

	if got := responseStatus(statuses, "publishConnection", "conn.endpoints_partial"); got != 400 {
		t.Errorf("publishConnection: got %d, want 400", got)
	}
	if got := responseStatus(statuses, "verifySignIn", "conn.endpoints_partial"); got != 500 {
		t.Errorf("verifySignIn: got %d, want 500", got)
	}
}

func TestGenerationFailsOnAHandWrittenResponseThatOmitsACode(t *testing.T) {
	if dir := os.Getenv("GEN_UNLISTED_DIR"); dir != "" {
		tmpl := template.Must(template.New("default").
			Funcs(template.FuncMap{"yamlScalar": yamlScalar}).
			Parse(defaultResponseTemplate))
		errorMapping := map[string]errorInfo{}
		for _, codes := range sharedResponses {
			for _, code := range codes {
				errorMapping["domain.Err"+code] = errorInfo{code: code, message: code}
			}
		}
		for _, errFunc := range transportErrors {
			errorMapping[errFunc] = errorInfo{code: "req.invalid", message: "invalid"}
		}
		endpoints := []endpointOperation{{operationID: "makeThing", yamlPath: filepath.Join(dir, "methods.yaml")}}
		writeErrorResponses(endpoints, tmpl, errorMapping, map[string]int{"req.invalid": 400}, dir, false,
			func(endpointOperation) []string { return nil })
		return
	}

	dir := t.TempDir()
	methods := `post:
  operationId: makeThing
  responses:
    '400':
      content:
        application/json:
          schema:
            allOf:
              - $ref: ../components/error-details.yaml
              - properties:
                  code:
                    const: thing.invalid
`
	if err := os.WriteFile(filepath.Join(dir, "methods.yaml"), []byte(methods), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestGenerationFailsOnAHandWrittenResponseThatOmitsACode$")
	cmd.Env = append(os.Environ(), "GEN_UNLISTED_DIR="+dir)

	out, err := cmd.CombinedOutput()

	if err == nil || !strings.Contains(string(out), "makeThing 400: req.invalid") {
		t.Errorf("got %v:\n%s", err, out)
	}
}
