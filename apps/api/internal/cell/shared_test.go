package cell

import (
	"context"
	"net/http"
	"time"
)

// The helpers below give a test's Config the state a Runtime would hold.

func sharedOf(c Config) Config {
	if c.s == nil {
		c.s = &shared{}
	}
	return c
}

func withPersonOf(c Config, f PersonOf) Config {
	c = sharedOf(c)
	c.s.personOf = f
	return c
}

func withClaims(c Config, a ClaimAnswerer) Config {
	c = sharedOf(c)
	c.s.claims = a
	return c
}

func withLocal(c Config, h http.Handler) Config {
	c = sharedOf(c)
	c.s.local = h
	return c
}

// probe reads the primary, then the copy: the state both give.
func (p *Platform) probe(ctx context.Context) platformState {
	p.storePrimary(p.readBeat(ctx, p.primaryPool, primaryProbeTimeout))
	return p.probeReplica(ctx)
}

// allow is decide for a credential: true only for ConfirmAsk.
func (c *confirmer) allow(key string, now time.Time) bool {
	return c.decide(ConfirmCredential, "", key, now) == ConfirmAsk
}
