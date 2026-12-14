package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const methodsFile = `get:
  operationId: getThing
  responses:
    '200':
      description: The thing.
    '404':
      description: Not found.
      content:
        application/json:
          schema:
            $ref: ../../components/error-details.yaml
    '409':
      x-zitadel-status-override: true
      description: Conflict.
      content:
        application/json:
          schema:
            $ref: conflict.yaml
    '429':
      description: Slow down.
    default:
      $ref: getThing-error-response.yaml

delete:
    operationId: deleteThing
    responses:
      '204':
        description: Gone.
      default:
        $ref: deleteThing-error-response.yaml
`

func TestSetErrorResponsesReplacesOnlyWhatItOwnsKeepingItsDescription(t *testing.T) {
	path := filepath.Join(t.TempDir(), "methods.yaml")
	if err := os.WriteFile(path, []byte(methodsFile), 0o644); err != nil {
		t.Fatal(err)
	}

	written := map[int]string{
		400: "getThing-bad-request.yaml",
		404: "getThing-not-found.yaml",
		500: "getThing-internal-server-error.yaml",
	}
	if err := setErrorResponses(path, "getThing", written, "../../components/error-response.yaml"); err != nil {
		t.Fatal(err)
	}

	got, _ := os.ReadFile(path)
	text := string(got)
	for _, want := range []string{
		"description: The thing.",
		"$ref: conflict.yaml",
		"description: Slow down.",
		"'400':\n      $ref: getThing-bad-request.yaml",
		"'404':\n      $ref: getThing-not-found.yaml\n      description: Not found.",
		"'500':\n      $ref: getThing-internal-server-error.yaml",
		"$ref: ../../components/error-response.yaml",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}
	for _, gone := range []string{"$ref: ../../components/error-details.yaml\n    '409'", "$ref: getThing-error-response.yaml"} {
		if strings.Contains(text, gone) {
			t.Errorf("still has %q in:\n%s", gone, text)
		}
	}
}

func TestSetErrorResponsesFollowsTheOperationsOwnIndent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "methods.yaml")
	if err := os.WriteFile(path, []byte(methodsFile), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := setErrorResponses(path, "deleteThing", map[int]string{401: "deleteThing-unauthorized.yaml"}, "../../components/error-response.yaml"); err != nil {
		t.Fatal(err)
	}

	got, _ := os.ReadFile(path)
	if !strings.Contains(string(got), "      '401':\n        $ref: deleteThing-unauthorized.yaml") {
		t.Errorf("entry not at the operation's indent:\n%s", got)
	}
}

func TestCustomizedStatusesNamesTheOnesLeftAlone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "methods.yaml")
	if err := os.WriteFile(path, []byte(methodsFile), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := customizedStatuses(path, "getThing")
	if err != nil {
		t.Fatal(err)
	}

	if _, kept := got[409]; !kept || len(got) != 1 {
		t.Errorf("got %v, want only 409", got)
	}
}

func TestCustomizedStatusesSaysWhichCodesAResponseAdmits(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"methods.yaml": `post:
  operationId: makeThing
  responses:
    '400':
      $ref: strict.yaml
    '409':
      x-zitadel-status-override: true
      content:
        application/json:
          schema:
            $ref: ../components/error-details.yaml
`,
		"strict.yaml": `content:
  application/json:
    schema:
      oneOf:
        - allOf:
            - $ref: ../components/error-details.yaml
            - properties:
                code:
                  const: thing.invalid
        - allOf:
            - $ref: ../components/error-details.yaml
            - properties:
                code:
                  const: req.invalid
`,
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	got, err := customizedStatuses(filepath.Join(dir, "methods.yaml"), "makeThing")
	if err != nil {
		t.Fatal(err)
	}

	strict := got[400]
	if !strict.admits("thing.invalid") || !strict.admits("req.invalid") || strict.admits("evt.invalid") {
		t.Errorf("a oneOf of fixed codes admits exactly those: %+v", strict)
	}
	if !got[409].admits("anything.at_all") {
		t.Errorf("the plain error body admits any code: %+v", got[409])
	}
}

func TestSetErrorResponsesKeepsRangesAndTrailingComments(t *testing.T) {
	path := filepath.Join(t.TempDir(), "methods.yaml")
	src := `get:
  operationId: getLive
  responses:
    '200':
      description: Live.
    '4XX':
      description: The request was rejected.
      content:
        application/json:
          schema:
            $ref: ../../components/error-details.yaml
    default:
      $ref: getLive-error-response.yaml
    # the last word on this operation
`
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := setErrorResponses(path, "getLive", map[int]string{500: "errors/getLive-internal-server-error.yaml"}, "../../components/error-details.yaml"); err != nil {
		t.Fatal(err)
	}

	got, _ := os.ReadFile(path)
	for _, want := range []string{"'4XX':\n      description: The request was rejected.", "# the last word on this operation", "'500':\n      $ref: errors/getLive-internal-server-error.yaml"} {
		if !strings.Contains(string(got), want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}

func TestRemoveStaleErrorResponsesDeletesOnlyGeneratedFilesItDidNotWrite(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, errorsDir), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"getThing-error-response.yaml":       generatedHeader + "\n",
		"errors/getThing-not-found.yaml":     generatedHeader + "\n",
		"errors/getThing-conflict.yaml":      generatedHeader + "\n",
		"errors/getThing-gone.yaml":          "description: written by hand\n",
		"errors/getThingAgain-conflict.yaml": generatedHeader + "\n",
		"getThing-conflict-handwritten.yaml": "description: written by hand\n",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	removeStaleErrorResponses(dir, "getThing", map[int]string{404: "errors/getThing-not-found.yaml"})

	for name, kept := range map[string]bool{
		"getThing-error-response.yaml":       false,
		"errors/getThing-not-found.yaml":     true,
		"errors/getThing-conflict.yaml":      false,
		"errors/getThing-gone.yaml":          true,
		"errors/getThingAgain-conflict.yaml": true,
		"getThing-conflict-handwritten.yaml": true,
	} {
		_, err := os.Stat(filepath.Join(dir, name))
		if exists := err == nil; exists != kept {
			t.Errorf("%s: exists %v, want %v", name, exists, kept)
		}
	}
}

func TestGeneratedFileTellsTheGeneratorsOutputFromHandWrittenFiles(t *testing.T) {
	dir := t.TempDir()
	shared := filepath.Join(dir, "components", "responses")
	if err := os.MkdirAll(shared, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(shared, "too-many-requests.yaml"), []byte("description: by hand\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(shared, "bad-request-response.yaml"), []byte(generatedHeader+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	for ref, want := range map[string]bool{
		"components/responses/too-many-requests.yaml":    false,
		"components/responses/bad-request-response.yaml": true,
		"errors/getThing-not-found.yaml":                 true,
		"getThing-error-response.yaml":                   true,
		"conflict.yaml":                                  false,
	} {
		if got := generatedFile(dir, "getThing", ref); got != want {
			t.Errorf("%s: got %v, want %v", ref, got, want)
		}
	}
}

func TestCustomizedStatusesRefusesAnOverrideOnAGeneratedReference(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, errorsDir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, errorsDir, "getThing-not-found.yaml"), []byte(generatedHeader+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	src := `get:
  operationId: getThing
  responses:
    '404':
      $ref: errors/getThing-not-found.yaml
      x-zitadel-status-override: true
`
	path := filepath.Join(dir, "methods.yaml")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := customizedStatuses(path, "getThing"); err == nil {
		t.Fatal("expected a refusal for an override on a generated reference")
	}
}

func TestSetErrorResponsesRefusesToDropHandWrittenExamples(t *testing.T) {
	src := `get:
  operationId: getThing
  responses:
    '403':
      description: Refused.
      content:
        application/json:
          schema:
            $ref: ../../components/error-details.yaml
          examples:
            refused:
              value:
                code: thing.refused
`
	path := filepath.Join(t.TempDir(), "methods.yaml")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	err := setErrorResponses(path, "getThing", map[int]string{403: "errors/getThing-forbidden.yaml"}, "../../components/error-details.yaml")
	if err == nil {
		t.Fatal("expected a refusal to replace an entry with hand-written examples")
	}
}

func TestOperationResponsesRefusesAnEntryItCannotRead(t *testing.T) {
	for name, line := range map[string]string{
		"a flow-style entry":            "    '404': {$ref: errors/getThing-not-found.yaml}",
		"a key with a trailing comment": "    '404': # not found",
	} {
		t.Run(name, func(t *testing.T) {
			lines := strings.Split("get:\n  operationId: getThing\n  responses:\n"+line+"\n", "\n")
			if _, _, _, _, err := operationResponses(lines, "getThing"); err == nil {
				t.Fatal("expected a refusal")
			}
		})
	}
}

func TestOperationResponsesIgnoresAnOperationIDNamedInALink(t *testing.T) {
	src := `get:
  operationId: getThing
  responses:
    '200':
      description: The thing.
post:
  operationId: makeThing
  responses:
    '201':
      description: Made.
      links:
        theThing:
          operationId: getThing
`
	start, _, _, _, err := operationResponses(strings.Split(src, "\n"), "getThing")
	if err != nil {
		t.Fatal(err)
	}
	if start != 2 {
		t.Errorf("got the responses at line %d, want those of getThing at line 2", start)
	}
}

func TestSetErrorCodeListsReplacesTheListOnAHandWrittenResponse(t *testing.T) {
	path := filepath.Join(t.TempDir(), "methods.yaml")
	if err := os.WriteFile(path, []byte(methodsFile), 0o644); err != nil {
		t.Fatal(err)
	}
	set := func(codes map[int][]string) string {
		t.Helper()
		if err := setErrorCodeLists(path, "getThing", codes); err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(got)
	}

	set(map[int][]string{409: {"thing.old"}})
	text := set(map[int][]string{409: {"thing.taken", "thing.in_use"}})
	want := "'409':\n      x-zitadel-error-codes:\n        - thing.in_use\n        - thing.taken\n      x-zitadel-status-override: true"
	if !strings.Contains(text, want) || strings.Contains(text, "thing.old") {
		t.Errorf("want %q in:\n%s", want, text)
	}
	custom, err := customizedStatuses(path, "getThing")
	if err != nil {
		t.Fatal(err)
	}
	if custom[409].codes["thing.taken"] {
		t.Error("the list counts as what the response's schema admits")
	}
	if text := set(nil); text != methodsFile {
		t.Errorf("want the file as written, got:\n%s", text)
	}
}
