package service

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPasskeysRunOn(t *testing.T) {
	t.Parallel()
	for origin, want := range map[string]bool{
		"https://shop.example.com":      true,
		"https://shop.example.com:8443": true,
		"http://shop.example.com:3000":  false,
		"http://localhost:3000":         true,
		"http://shop.localhost:3000":    true,
		"http://127.0.0.1:3000":         false,
		"http://[::1]:3000":             false,
		"https://192.0.2.10":            false,
		"https://[2001:db8::1]":         false,
	} {
		t.Run(origin, func(t *testing.T) {
			t.Parallel()
			parsed, err := url.Parse(origin)
			require.NoError(t, err)
			assert.Equal(t, want, passkeysRunOn(parsed))
		})
	}
}
