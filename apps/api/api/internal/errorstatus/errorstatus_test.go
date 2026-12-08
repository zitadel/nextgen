package errorstatus_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/zitadel/nextgen/api/internal/errorstatus"
)

const tables = `package api

import "net/http"

var codeGone = domain.ErrGone().Code

func thingErrorResponse(err domain.Error) *Response {
	switch err.Code {
	case domain.ErrNotFound().Code:
		return errorResponseWithStatusCode(http.StatusNotFound, err)
	case codeGone:
		return errorResponseWithDetails(err, http.StatusGone)
	case "literal.conflict":
		return errorResponseWithStatusCode(http.StatusConflict, err)
	default:
		return internalErrorResponse(err)
	}
}

func untagged(e domain.Error) *Response {
	switch {
	case e.Code == domain.ErrInvalid().Code:
		return errorResponseWithStatusCode(http.StatusBadRequest, e)
	}
	return nil
}
`

func write(t *testing.T, src string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "thing.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestReadResolvesEachWayATableNamesACode(t *testing.T) {
	codeOf := map[string]string{
		"domain.ErrNotFound": "thing.not_found",
		"domain.ErrGone":     "thing.gone",
		"domain.ErrInvalid":  "thing.invalid",
	}

	got, err := errorstatus.Read(write(t, tables), codeOf)
	if err != nil {
		t.Fatal(err)
	}

	want := map[string]int{
		"thing.not_found":  404,
		"thing.gone":       410,
		"literal.conflict": 409,
		"thing.invalid":    400,
	}
	for code, status := range want {
		if got[code] != status {
			t.Errorf("%s: got %d, want %d", code, got[code], status)
		}
	}
}

func TestReadLeavesOutACodeNoTableLists(t *testing.T) {
	got, err := errorstatus.Read(write(t, tables), map[string]string{"domain.ErrOther": "thing.other"})
	if err != nil {
		t.Fatal(err)
	}

	if _, ok := got["thing.other"]; ok {
		t.Error("a code no table lists must be absent, so the caller applies the 500 default")
	}
}

func TestReadRefusesACodeUnderTwoStatuses(t *testing.T) {
	src := `package api

func a(err domain.Error) *Response {
	switch err.Code {
	case "x.y":
		return errorResponseWithStatusCode(http.StatusNotFound, err)
	}
	return nil
}

func b(err domain.Error) *Response {
	switch err.Code {
	case "x.y":
		return errorResponseWithStatusCode(http.StatusConflict, err)
	}
	return nil
}
`
	if _, err := errorstatus.Read(write(t, src), nil); err == nil {
		t.Fatal("expected a conflict error")
	}
}
