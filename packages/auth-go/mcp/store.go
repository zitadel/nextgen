package mcpauth

import (
	"context"
	"slices"
	"sync"
	"time"
)

// ZitadelTokenStore keeps the login attempts and tokens of the MCP client. The
// values are sealed when secrets are configured. Take must be atomic.
type ZitadelTokenStore interface {
	Get(ctx context.Context, key string) (value []byte, found bool, err error)
	Put(ctx context.Context, key string, value []byte, life time.Duration) error
	Take(ctx context.Context, key string) (value []byte, found bool, err error)
}

const maxStored = 10000

type stored struct {
	value []byte
	until time.Time
}

// ZitadelMemoryTokenStore keeps everything in memory. It is lost on restart.
type ZitadelMemoryTokenStore struct {
	mu      sync.Mutex
	entries map[string]stored
}

// NewMemoryTokenStore returns an empty store.
func NewMemoryTokenStore() *ZitadelMemoryTokenStore {
	return &ZitadelMemoryTokenStore{entries: map[string]stored{}}
}

// Get implements ZitadelTokenStore.
func (s *ZitadelMemoryTokenStore) Get(_ context.Context, key string) ([]byte, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.entries[key]
	if !ok || time.Now().After(e.until) {
		return nil, false, nil
	}
	return slices.Clone(e.value), true, nil
}

// Put implements ZitadelTokenStore.
func (s *ZitadelMemoryTokenStore) Put(_ context.Context, key string, value []byte, life time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.entries) >= maxStored {
		now := time.Now()
		for k, e := range s.entries {
			if now.After(e.until) {
				delete(s.entries, k)
			}
		}
		for k := range s.entries {
			if len(s.entries) < maxStored {
				break
			}
			delete(s.entries, k)
		}
	}
	s.entries[key] = stored{slices.Clone(value), time.Now().Add(life)}
	return nil
}

// Take implements ZitadelTokenStore.
func (s *ZitadelMemoryTokenStore) Take(ctx context.Context, key string) ([]byte, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.entries[key]
	delete(s.entries, key)
	if !ok || time.Now().After(e.until) {
		return nil, false, nil
	}
	return e.value, true, nil
}

var _ ZitadelTokenStore = (*ZitadelMemoryTokenStore)(nil)
