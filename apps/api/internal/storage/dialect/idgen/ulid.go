package idgen

import (
	"crypto/rand"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/oklog/ulid/v2"
)

// ULID produces time-sortable, prefixed IDs (Postgres). Concurrent-safe.
type ULID struct {
	mu      sync.Mutex
	entropy *ulid.MonotonicEntropy
	now     func() time.Time
	region  atomic.Uint32
}

// crockford is the alphabet of a ULID's string form.
const crockford = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// RegionCodeIndex is where in the 26 characters of a ULID the region code
// sits: the first character of its random part.
const RegionCodeIndex = 10

// SetRegion makes every later ID carry code, one character of the ULID
// alphabet, in place of the first random character (CockroachDB POC). A
// regional table derives the home region of a row from it, so a lookup by
// ID goes to one region and needs no uniqueness check in the others. The ID
// keeps its form and 75 random bits. An empty code turns it off.
func (g *ULID) SetRegion(code string) error {
	if code == "" {
		g.region.Store(0)
		return nil
	}
	if len(code) != 1 || !strings.Contains(crockford, code) {
		return fmt.Errorf("idgen: region code %q is not one character of %q", code, crockford)
	}
	g.region.Store(uint32(code[0]))
	return nil
}

// NewULID returns a [ULID] generator using crypto/rand entropy.
func NewULID() *ULID {
	return &ULID{
		entropy: ulid.Monotonic(rand.Reader, 0),
		now:     time.Now,
	}
}

// Region returns the code set by [ULID.SetRegion], or "".
func (g *ULID) Region() string {
	if code := g.region.Load(); code != 0 {
		return string(rune(code))
	}
	return ""
}

// New implements [Generator].
func (g *ULID) New(prefix string) (string, error) {
	return g.NewIn(prefix, "")
}

// NewIn is [ULID.New] with code, one character of the ULID alphabet, in
// place of the code set by [ULID.SetRegion]: the ID of a row that belongs in
// another region than the one this process serves. An empty code is the one
// set by [ULID.SetRegion].
func (g *ULID) NewIn(prefix, code string) (string, error) {
	if code != "" && (len(code) != 1 || !strings.Contains(crockford, code)) {
		return "", fmt.Errorf("idgen: region code %q is not one character of %q", code, crockford)
	}
	prefix, err := normalizePrefix(prefix)
	if err != nil {
		return "", err
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	id, err := ulid.New(ulid.Timestamp(g.now()), g.entropy)
	if err != nil {
		return "", err
	}
	str := id.String()
	if code == "" {
		code = g.Region()
	}
	if code != "" {
		str = str[:RegionCodeIndex] + code + str[RegionCodeIndex+1:]
	}
	return prefix + "_" + str, nil
}
