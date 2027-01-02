package client

import (
	"container/list"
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

const (
	maxStored        = 100_000
	maxStoredPerUser = 100
)

type stored struct {
	key   string
	owner string
	value []byte
	until time.Time
}

// ZitadelMemoryTokenStore keeps everything in memory. It is lost on restart. It
// keeps at most 100 records per user and 100000 in total; when a limit is
// reached, the oldest record is dropped.
type ZitadelMemoryTokenStore struct {
	mu      sync.Mutex
	order   *list.List
	entries map[string]*list.Element
	byUser  map[string][]string
}

// NewMemoryTokenStore returns an empty store.
func NewMemoryTokenStore() *ZitadelMemoryTokenStore {
	return &ZitadelMemoryTokenStore{order: list.New(), entries: map[string]*list.Element{}, byUser: map[string][]string{}}
}

// Get implements ZitadelTokenStore.
func (s *ZitadelMemoryTokenStore) Get(_ context.Context, key string) ([]byte, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	element, ok := s.entries[key]
	if !ok {
		return nil, false, nil
	}
	e := element.Value.(stored)
	if time.Now().After(e.until) {
		s.remove(key)
		return nil, false, nil
	}
	return slices.Clone(e.value), true, nil
}

// Put implements ZitadelTokenStore.
func (s *ZitadelMemoryTokenStore) Put(_ context.Context, key string, value []byte, life time.Duration) error {
	s.insert("", key, value, life)
	return nil
}

// Take implements ZitadelTokenStore.
func (s *ZitadelMemoryTokenStore) Take(_ context.Context, key string) ([]byte, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	element, ok := s.entries[key]
	if !ok {
		return nil, false, nil
	}
	e := element.Value.(stored)
	s.remove(key)
	if time.Now().After(e.until) {
		return nil, false, nil
	}
	return e.value, true, nil
}

func (s *ZitadelMemoryTokenStore) insert(owner, key string, value []byte, life time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.remove(key)
	if owned := s.byUser[owner]; owner != "" && len(owned) >= maxStoredPerUser {
		s.remove(owned[0])
	}
	if len(s.entries) >= maxStored {
		s.remove(s.order.Front().Value.(stored).key)
	}
	s.entries[key] = s.order.PushBack(stored{key, owner, slices.Clone(value), time.Now().Add(life)})
	if owner != "" {
		s.byUser[owner] = append(s.byUser[owner], key)
	}
}

func (s *ZitadelMemoryTokenStore) remove(key string) {
	element, ok := s.entries[key]
	if !ok {
		return
	}
	owner := s.order.Remove(element).(stored).owner
	delete(s.entries, key)
	if owner == "" {
		return
	}
	owned := slices.DeleteFunc(s.byUser[owner], func(other string) bool { return other == key })
	if len(owned) == 0 {
		delete(s.byUser, owner)
		return
	}
	s.byUser[owner] = owned
}

var _ ZitadelTokenStore = (*ZitadelMemoryTokenStore)(nil)
