// Package vectors reads the test data that all the libraries share, for the
// tests of this module and of its nested modules.
package vectors

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// root is the folder of this module.
func root() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..")
}

// Load reads testdata/vectors/name into out. It is for single values: read the
// lists of cases with Each or One, which record the cases that pass.
func Load(t testing.TB, name string, out any) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root(), "..", "auth-testdata", "vectors", name))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		t.Fatal(err)
	}
}

// Each runs every case of the list at section, such as "loginPaths.valid", as a
// subtest, and records the cases that pass.
func Each[T any](t *testing.T, file, section string, check func(t *testing.T, one T)) {
	t.Helper()
	ids, cases := list(t, file, section)
	for i, raw := range cases {
		run(t, file, section, ids[i], raw, check)
	}
}

// One is Each for the case with this id: its name, else its index.
func One[T any](t *testing.T, file, section, id string, check func(t *testing.T, one T)) {
	t.Helper()
	ids, cases := list(t, file, section)
	for i, raw := range cases {
		if ids[i] == id {
			run(t, file, section, id, raw, check)
			return
		}
	}
	t.Fatalf("no case %s#%s/%s", file, section, id)
}

func list(t testing.TB, file, section string) (ids []string, cases []json.RawMessage) {
	t.Helper()
	var raw json.RawMessage
	Load(t, file, &raw)
	for key := range strings.SplitSeq(section, ".") {
		var object map[string]json.RawMessage
		if err := json.Unmarshal(raw, &object); err != nil {
			t.Fatal(file, section, err)
		}
		raw = object[key]
	}
	if err := json.Unmarshal(raw, &cases); err != nil || len(cases) == 0 {
		t.Fatal("no cases in ", file, "#", section, " ", err)
	}
	for i, one := range cases {
		var named struct{ Name *string }
		id := strconv.Itoa(i)
		if json.Unmarshal(one, &named) == nil && named.Name != nil {
			id = *named.Name
		}
		ids = append(ids, id)
	}
	return ids, cases
}

func run[T any](t *testing.T, file, section, id string, raw json.RawMessage, check func(t *testing.T, one T)) {
	t.Helper()
	t.Run(id, func(t *testing.T) {
		var one T
		if err := json.Unmarshal(raw, &one); err != nil {
			t.Fatal(err)
		}
		// A cleanup runs after the parallel subtests of the case.
		t.Cleanup(func() {
			if !t.Failed() && !t.Skipped() {
				record(t, file+"#"+section+"/"+id)
			}
		})
		check(t, one)
	})
}

// record appends one line in one write, because the packages run in parallel.
func record(t testing.TB, line string) {
	t.Helper()
	folder := filepath.Join(root(), "test-output")
	if err := os.MkdirAll(folder, 0o750); err != nil {
		t.Fatal(err)
	}
	out, err := os.OpenFile(filepath.Join(folder, "vectors.txt"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, err = out.WriteString(line + "\n")
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		t.Fatal(err)
	}
}
