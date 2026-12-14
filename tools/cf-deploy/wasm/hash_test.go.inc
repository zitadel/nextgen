package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/zitadel/nextgen/internal/crypto"
)

func TestProjectPolicy(t *testing.T) {
	argon := crypto.HasherConfig{Algorithm: crypto.HashNameArgon2id, Params: map[string]any{"time": 3, "memory": 65536, "threads": 4}}
	bcrypt := crypto.HasherConfig{Algorithm: crypto.HashNameBcrypt, Params: map[string]any{"cost": 10}}
	config := crypto.HashConfig{Hasher: argon, Verifiers: []crypto.HashName{crypto.HashNameArgon2, crypto.HashNameBcrypt}}
	const testValue = "synthetic-verification-only"
	invoke := func(project *crypto.HasherConfig, op, target, encoded, state string) string {
		t.Helper()
		b, err := json.Marshal(map[string]any{"Config": config, "Project": project, "Op": op, "Target": target, "Encoded": encoded})
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest("POST", "/hash", bytes.NewReader(b))
		response := httptest.NewRecorder()
		handle(response, req)
		var result struct{ State, Value string }
		if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &result) != nil || result.State != state || strings.Contains(response.Body.String(), testValue) {
			t.Fatalf("unexpected %d state %q for %s", response.Code, result.State, op)
		}
		return result.Value
	}
	argonHash := invoke(nil, "hash", testValue, "", "ok")
	if !strings.Contains(argonHash, "m=65536,t=3,p=4") {
		t.Fatal("lost Argon2id parameters")
	}
	invoke(nil, "verify", testValue, argonHash, "ok")
	invoke(nil, "verify", "wrong", argonHash, "mismatch")
	b := invoke(&bcrypt, "upgrade", testValue, argonHash, "ok")
	if !strings.HasPrefix(b, "$2") || !strings.Contains(b, "$10$") {
		t.Fatal("missing bcrypt upgrade")
	}
	invoke(&bcrypt, "verify", testValue, b, "ok")
	invoke(&bcrypt, "verify", "wrong", b, "mismatch")
	if invoke(&bcrypt, "upgrade", testValue, b, "ok") != "" {
		t.Fatal("rewrote unchanged hash")
	}
	a := invoke(nil, "upgrade", testValue, b, "ok")
	if !strings.HasPrefix(a, "$argon2id$") {
		t.Fatal("missing Argon2id upgrade")
	}
	invoke(&bcrypt, "hash", strings.Repeat("a", 73), "", "long")
}
