package mcpauth_test

import (
	"testing"
	"time"

	mcpauth "go.zitadel.com/auth/mcp"
)

func TestMemoryTokenStore(t *testing.T) {
	t.Parallel()
	s := mcpauth.NewMemoryTokenStore()
	_ = s.Put(t.Context(), "a", []byte("1"), time.Minute)
	_ = s.Put(t.Context(), "old", []byte("1"), -time.Second)
	if v, ok, _ := s.Get(t.Context(), "a"); !ok || string(v) != "1" {
		t.Fatal("get")
	}
	if _, ok, _ := s.Get(t.Context(), "old"); ok {
		t.Fatal("expired")
	}
	if _, ok, _ := s.Take(t.Context(), "a"); !ok {
		t.Fatal("take")
	}
	if _, ok, _ := s.Take(t.Context(), "a"); ok {
		t.Fatal("taken twice")
	}
}
