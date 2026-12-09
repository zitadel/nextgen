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
      # keep: the handler answers this with its own typed response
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
      # keep: the handler answers this with its own typed response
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
