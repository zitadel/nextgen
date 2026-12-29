package client_test

import (
	"strconv"
	"testing"
	"time"

	"go.zitadel.com/auth/client"
)

func TestGivesAValueOnceAndNotAfterItsLife(t *testing.T) {
	t.Parallel()
	s := client.NewMemoryTokenStore()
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

func filled(t *testing.T) *client.ZitadelMemoryTokenStore {
	t.Helper()
	s := client.NewMemoryTokenStore()
	s.PutOwned("bob", "other", []byte("1"), time.Minute)
	for i := range 100 {
		s.PutOwned("ada", "k"+strconv.Itoa(i), []byte("1"), time.Minute)
	}
	return s
}

func has(t *testing.T, s *client.ZitadelMemoryTokenStore, key string) bool {
	t.Helper()
	_, ok, _ := s.Get(t.Context(), key)
	return ok
}

func TestMemoryTokenStoreLimits(t *testing.T) {
	t.Parallel()
	t.Run("drops the oldest record of a user at the limit of the user", func(t *testing.T) {
		t.Parallel()
		s := filled(t)
		s.PutOwned("ada", "k100", []byte("1"), time.Minute)
		if has(t, s, "k0") || !has(t, s, "k1") || !has(t, s, "other") {
			t.Fatal("limit of the user")
		}
	})
	t.Run("drops nothing when a record is written again", func(t *testing.T) {
		t.Parallel()
		s := filled(t)
		s.PutOwned("ada", "k99", []byte("2"), time.Minute)
		if !has(t, s, "k0") {
			t.Fatal("written again")
		}
	})
	t.Run("frees the place of a taken record", func(t *testing.T) {
		t.Parallel()
		s := filled(t)
		_, _, _ = s.Take(t.Context(), "k50")
		s.PutOwned("ada", "k100", []byte("1"), time.Minute)
		if !has(t, s, "k0") {
			t.Fatal("taken")
		}
	})
	t.Run("drops the oldest record at the total limit", func(t *testing.T) {
		t.Parallel()
		s := client.NewMemoryTokenStore()
		for i := range 100_001 {
			_ = s.Put(t.Context(), "k"+strconv.Itoa(i), []byte("1"), time.Minute)
		}
		if has(t, s, "k0") || !has(t, s, "k1") {
			t.Fatal("total limit")
		}
	})
}
