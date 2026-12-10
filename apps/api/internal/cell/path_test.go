package cell

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCutPathPrefix(t *testing.T) {
	for _, tc := range []struct {
		path, rest   string
		under, local bool
	}{
		{"/eu1", "/", true, true},
		{"/eu1/", "/", true, true},
		{"/eu1/api/v1/projects", "/api/v1/projects", true, true},
		{"/eu1//evil.example/x", "//evil.example/x", true, false},
		{`/eu1/\evil.example/x`, `/\evil.example/x`, true, false},
		{"/eu10/api", "/eu10/api", false, false},
		{"/us1/api", "/us1/api", false, false},
		{"/", "/", false, false},
	} {
		rest, under, local := cutPathPrefix(tc.path, "/eu1")
		assert.Equal(t, tc.under, under, tc.path)
		assert.Equal(t, tc.local, local, tc.path)
		if under {
			assert.Equal(t, tc.rest, rest, tc.path)
		}
	}
}

// TestAStrippedPathStaysLocal: wherever a prefix is cut off a request's
// path, a rest that starts with "//" or "/\" is refused before anything
// serves it, since it would read as another origin in a redirect.
func TestAStrippedPathStaysLocal(t *testing.T) {
	served := false
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { served = true })
	for name, h := range map[string]http.Handler{
		"cell":           wrap(Config{Self: "eu1", Secret: []byte("hop-secret")}, next),
		"control plane":  &controlPlane{cfg: Config{Cells: []string{"eu1"}, Secret: []byte("hop-secret")}, next: next},
		"platform alone": platformAlone(Config{Lead: "eu1", Secret: []byte("hop-secret")}, next),
	} {
		prefix := "/eu1"
		if name == "control plane" {
			prefix = "/cp"
		}
		for _, rest := range []string{"//evil.example/x", `/\evil.example/x`} {
			served = false
			r := httptest.NewRequest(http.MethodGet, "https://app.example/", nil)
			r.URL.Path = prefix + rest
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			assert.Equal(t, http.StatusBadRequest, w.Code, name+" "+rest)
			assert.False(t, served, name+" "+rest)
		}
	}

	// Alone in the lead's function, both prefixes come off, and the rest
	// after the second one is checked too.
	h := platformAlone(Config{Lead: "eu1", Secret: []byte("hop-secret")}, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		served = true
		assert.Equal(t, "/api/v1/platform/me", r.URL.Path)
		assert.Equal(t, "/api/v1/platform/me", r.RequestURI)
	}))
	for _, path := range []string{"/eu1/cp/api/v1/platform/me", "/cp/api/v1/platform/me", "/eu1/api/v1/platform/me"} {
		served = false
		r := httptest.NewRequest(http.MethodGet, "https://app.example"+path, nil)
		h.ServeHTTP(httptest.NewRecorder(), r)
		assert.True(t, served, path)
	}
	served = false
	r := httptest.NewRequest(http.MethodGet, "https://app.example/", nil)
	r.URL.Path = "/eu1/cp//evil.example/x"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.False(t, served)
}

// TestAStrippedPathKeepsItsEscapes: an id that holds an escaped "/" (a
// schema's URL) stays one segment when a cell's, the control plane's or the
// lead's prefix comes off, as every relay sends it under one.
func TestAStrippedPathKeepsItsEscapes(t *testing.T) {
	const id = "/api/v1/projects/proj_us/schemas/https%3A%2F%2Fexample.com%2Fs"
	for name, c := range map[string]struct {
		h      func(http.Handler) http.Handler
		prefix string
	}{
		"cell": {func(next http.Handler) http.Handler { return wrap(Config{Self: "us1"}, next) }, "/us1"},
		"control plane": {func(next http.Handler) http.Handler {
			return &controlPlane{cfg: Config{Cells: []string{"eu1"}}, next: next}
		}, "/cp"},
		"platform alone": {func(next http.Handler) http.Handler { return platformAlone(Config{Lead: "us1"}, next) }, "/us1/cp"},
	} {
		var seen string
		mux := http.NewServeMux()
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			seen = r.URL.EscapedPath()
			assert.Equal(t, r.URL.RequestURI(), r.RequestURI, name)
		})
		rec := httptest.NewRecorder()
		c.h(mux).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, c.prefix+id, nil))
		assert.Equal(t, http.StatusOK, rec.Code, name)
		assert.Equal(t, id, seen, name)
	}
}

func TestLogTextHasNoLineBreaks(t *testing.T) {
	assert.Equal(t, "proj_1forged line", logText("proj_1\r\nforged line"))
	assert.Equal(t, "proj_1", logText("proj_1"))
}
