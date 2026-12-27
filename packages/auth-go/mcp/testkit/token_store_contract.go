package testkit

import (
	"context"
	"crypto/rand"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	mcpauth "go.zitadel.com/auth/mcp"
)

// TestTokenStore is the contract of mcpauth.ZitadelTokenStore.
func TestTokenStore(t *testing.T, newStore func(t *testing.T) mcpauth.ZitadelTokenStore) {
	t.Run("a value is read, replaced and taken once", func(t *testing.T) {
		s, key, ctx := newStore(t), "contract:"+rand.Text(), t.Context()
		if _, found, err := s.Get(ctx, key); found || err != nil {
			t.Fatal(found, err)
		}
		for _, value := range []string{"one", "two"} {
			if err := s.Put(ctx, key, []byte(value), time.Minute); err != nil {
				t.Fatal(err)
			}
			if got, found, err := s.Get(ctx, key); !found || err != nil || string(got) != value {
				t.Fatal(string(got), found, err)
			}
		}
		if got, found, err := s.Take(ctx, key); !found || err != nil || string(got) != "two" {
			t.Fatal(string(got), found, err)
		}
		if _, found, err := s.Get(ctx, key); found || err != nil {
			t.Fatal("still there", err)
		}
	})
	t.Run("a value expires", func(t *testing.T) {
		s, key := newStore(t), "contract:"+rand.Text()
		if err := s.Put(t.Context(), key, []byte("v"), time.Second); err != nil {
			t.Fatal(err)
		}
		time.Sleep(1100 * time.Millisecond)
		if _, found, err := s.Get(t.Context(), key); found || err != nil {
			t.Fatal(found, err)
		}
	})
	t.Run("one of 1000 parallel takes wins", func(t *testing.T) {
		s, key := newStore(t), "contract:"+rand.Text()
		if err := s.Put(t.Context(), key, []byte("v"), time.Minute); err != nil {
			t.Fatal(err)
		}
		var taken atomic.Int32
		var wg sync.WaitGroup
		for range 1000 {
			wg.Go(func() {
				_, found, err := s.Take(context.Background(), key)
				if err != nil {
					t.Error(err)
				}
				if found {
					taken.Add(1)
				}
			})
		}
		wg.Wait()
		if taken.Load() != 1 {
			t.Fatal(taken.Load())
		}
	})
}
