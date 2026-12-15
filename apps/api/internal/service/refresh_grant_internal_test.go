package service

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/zitadel/nextgen/internal/domain"
)

// A grant ends after its idle window or at its absolute lifetime, whichever
// comes first, and never with its session (ADR 082, amendment of 2026-12-03).
func TestRefreshExpiry(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name    string
		givenAt time.Time
		want    time.Time
	}{
		{name: "a new grant lasts its idle window", givenAt: now, want: now.Add(domain.RefreshGrantIdleTTL)},
		{name: "a rotation renews the idle window", givenAt: now.Add(-40 * 24 * time.Hour), want: now.Add(domain.RefreshGrantIdleTTL)},
		{
			name:    "the absolute lifetime cuts the idle window short",
			givenAt: now.Add(-80 * 24 * time.Hour),
			want:    now.Add(-80 * 24 * time.Hour).Add(domain.RefreshGrantAbsoluteTTL),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, refreshExpiry(tt.givenAt, now))
		})
	}
}
