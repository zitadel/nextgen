package domain

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestPrincipalStatusMemo(t *testing.T) {
	t.Parallel()
	assert.Nil(t, PrincipalStatusMemoFrom(context.Background()), "no memo outside a request")

	ctx := WithPrincipalStatusMemo(context.Background())
	memo := PrincipalStatusMemoFrom(ctx)
	other := PrincipalStatusMemoFrom(WithPrincipalStatusMemo(context.Background()))
	assert.NotSame(t, memo, other, "each request gets its own memo")

	_, known := memo.Lookup("p1", "u1")
	assert.False(t, known)
	memo.Store("p1", "u1", true)
	memo.Store("p1", "u2", false)
	active, known := memo.Lookup("p1", "u1")
	assert.True(t, known)
	assert.True(t, active)
	active, known = memo.Lookup("p1", "u2")
	assert.True(t, known)
	assert.False(t, active)
	_, known = memo.Lookup("p2", "u1")
	assert.False(t, known, "keyed by project and user")
	_, known = other.Lookup("p1", "u1")
	assert.False(t, known, "not shared between requests")
}

func TestPrincipalStatusMemoExpires(t *testing.T) {
	t.Parallel()
	memo := &PrincipalStatusMemo{}
	memo.Store("p1", "u1", true)
	memo.mu.Lock()
	st := memo.active[[2]string{"p1", "u1"}]
	st.at = time.Now().Add(-principalStatusMaxAge - time.Millisecond)
	memo.active[[2]string{"p1", "u1"}] = st
	memo.mu.Unlock()
	_, known := memo.Lookup("p1", "u1")
	assert.False(t, known, "an old answer is asked again")
}

func TestPrincipalStatusMemoConcurrent(t *testing.T) {
	t.Parallel()
	memo := &PrincipalStatusMemo{}
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			memo.Store("p", "u", true)
			_, _ = memo.Lookup("p", "u")
		}()
	}
	wg.Wait()
	active, known := memo.Lookup("p", "u")
	assert.True(t, known)
	assert.True(t, active)
}
