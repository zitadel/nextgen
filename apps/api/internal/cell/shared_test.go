package cell

import "net/http"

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
