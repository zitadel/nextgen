package errorstatus_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/zitadel/nextgen/api/internal/errorstatus"
)

// mappings is the error mapping of a small API package, written each way the
// server's own mappings are: a switch on the code, a code held in a variable, a
// literal code, a tagless switch, an `if` on the code, and a route to another
// mapping by prefix.
const mappings = `package api

import "net/http"

var codeGone = domain.ErrGone().Code

func errorResponse(e domain.Error) *ErrorDetailsStatusCode {
	switch {
	case e.Code == domain.ErrInvalid().Code:
		return errorResponseWithStatusCode(http.StatusBadRequest, e)
	case strings.HasPrefix(e.Code, "thing."):
		return thingErrorResponse(e)
	default:
		return internalErrorResponse(e)
	}
}

func thingErrorResponse(err domain.Error) *ErrorDetailsStatusCode {
	switch err.Code {
	case domain.ErrNotFound().Code:
		return errorResponseWithStatusCode(http.StatusNotFound, err)
	case codeGone:
		return errorResponseWithDetails(err, http.StatusGone)
	case "thing.conflict":
		return errorResponseWithStatusCode(http.StatusConflict, err)
	default:
		return internalErrorResponse(err)
	}
}

func apiError(err error) (status int, logged domain.Error) {
	if hasDomain && logged.Code == domain.ErrRefused().Code {
		return http.StatusForbidden, logged
	}
	return 0, logged
}
`

// codes names the error code of each constructor the mappings use.
var codes = map[string]string{
	"domain.ErrInvalid":  "req.invalid",
	"domain.ErrNotFound": "thing.not_found",
	"domain.ErrGone":     "thing.gone",
	"domain.ErrRefused":  "auth.refused",
}

func write(t *testing.T, src string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "errors.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestReadResolvesEachWayAMappingNamesACode(t *testing.T) {
	got, err := errorstatus.Read(write(t, mappings), codes)
	if err != nil {
		t.Fatal(err)
	}

	want := map[string]int{
		"req.invalid":     400,
		"thing.not_found": 404,
		"thing.gone":      410,
		"thing.conflict":  409,
		"auth.refused":    403,
	}
	for code, status := range want {
		if got[code] != status {
			t.Errorf("%s: got %d, want %d", code, got[code], status)
		}
	}
}

func TestForAnswersACodeNoMappingNamesWithTheDefault500(t *testing.T) {
	got, err := errorstatus.Read(write(t, mappings), codes)
	if err != nil {
		t.Fatal(err)
	}

	if status := errorstatus.For(got, "thing.other"); status != 500 {
		t.Errorf("got %d, want 500", status)
	}
}

func TestReadRefusesACodeItCannotResolve(t *testing.T) {
	src := `package api

func thingErrorResponse(err domain.Error) *ErrorDetailsStatusCode {
	switch err.Code {
	case someHelper():
		return errorResponseWithStatusCode(http.StatusNotFound, err)
	}
	return nil
}
`
	if _, err := errorstatus.Read(write(t, src), codes); err == nil {
		t.Fatal("expected a refusal for a case the reader cannot resolve")
	}
}

func TestReadRefusesAStatusItCannotRead(t *testing.T) {
	src := `package api

func thingErrorResponse(err domain.Error) *ErrorDetailsStatusCode {
	switch err.Code {
	case domain.ErrNotFound().Code:
		return errorResponseWithStatusCode(statusFor(err), err)
	}
	return nil
}
`
	if _, err := errorstatus.Read(write(t, src), codes); err == nil {
		t.Fatal("expected a refusal for a status the reader cannot read")
	}
}

func TestReadRefusesACodeUnderTwoStatuses(t *testing.T) {
	src := `package api

func a(err domain.Error) *ErrorDetailsStatusCode {
	switch err.Code {
	case "x.y":
		return errorResponseWithStatusCode(http.StatusNotFound, err)
	}
	return nil
}

func b(err domain.Error) *ErrorDetailsStatusCode {
	switch err.Code {
	case "x.y":
		return errorResponseWithStatusCode(http.StatusConflict, err)
	}
	return nil
}
`
	if _, err := errorstatus.Read(write(t, src), nil); err == nil {
		t.Fatal("expected a refusal for one code under two statuses")
	}
}

func TestReadIgnoresFunctionsThatDoNotMapErrors(t *testing.T) {
	src := `package api

func describe(err domain.Error) string {
	switch err.Code {
	case someHelper():
		return "anything"
	}
	return ""
}
`
	if _, err := errorstatus.Read(write(t, src), nil); err != nil {
		t.Fatalf("a function that returns no status is not a mapping: %v", err)
	}
}
