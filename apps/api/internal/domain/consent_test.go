package domain

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

var neverSessionWrite = func(scope string) bool { return scope == "session.write" }

func TestRememberConsent(t *testing.T) {
	tests := []struct {
		name             string
		remembered       *Consent
		offered, granted []string
		scopes, declined []string
	}{
		{name: "first answer", offered: []string{"user.read", "user.write"}, granted: []string{"user.read"},
			scopes: []string{"user.read"}, declined: []string{"user.write"}},
		{name: "unticking declines", remembered: &Consent{Scopes: []string{"team.read", "user.read"}, Declined: []string{}},
			offered: []string{"team.read", "user.read"}, granted: []string{"user.read"},
			scopes: []string{"user.read"}, declined: []string{"team.read"}},
		{name: "asking for less changes no other answer", remembered: &Consent{Scopes: []string{"team.read", "user.read"}, Declined: []string{"user.write"}},
			offered: []string{"user.read"}, granted: []string{"user.read"},
			scopes: []string{"team.read", "user.read"}, declined: []string{"user.write"}},
		{name: "a declined scope ticked later is granted", remembered: &Consent{Scopes: []string{"user.read"}, Declined: []string{"user.write"}},
			offered: []string{"user.read", "user.write"}, granted: []string{"user.read", "user.write"},
			scopes: []string{"user.read", "user.write"}, declined: []string{}},
		{name: "a scope asked about every time is recorded too", offered: []string{"session.write", "user.read", "offline_access"}, granted: []string{"session.write", "user.read"},
			scopes: []string{"session.write", "user.read"}, declined: []string{"offline_access"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			scopes, declined := RememberConsent(tt.remembered, tt.offered, tt.granted)
			assert.Equal(t, tt.scopes, scopes)
			assert.Equal(t, tt.declined, declined)
		})
	}
}

func TestConsentWithdraws(t *testing.T) {
	// Expired, which its client's refresh grants need not be.
	consent := &Consent{Scopes: []string{"session.write", "user.read"}, Declined: []string{"user.delete"}}
	tests := []struct {
		name             string
		offered, granted []string
		want             bool
	}{
		{name: "the same answer", offered: []string{"user.read", "user.delete"}, granted: []string{"user.read"}},
		{name: "a granted scope unticked", offered: []string{"user.read", "user.write"}, granted: []string{"user.write"}, want: true},
		{name: "a granted scope asked about every time unticked", offered: []string{"session.write", "user.read"}, granted: []string{"user.read"}, want: true},
		{name: "a granted scope not offered", offered: []string{"user.write"}, granted: []string{"user.write"}},
		{name: "a scope never granted unticked", offered: []string{"user.read", "user.write"}, granted: []string{"user.read"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, consent.Withdraws(tt.offered, tt.granted))
		})
	}
	var none *Consent
	assert.False(t, none.Withdraws([]string{"user.read"}, nil))
}

func TestConsentAnswered(t *testing.T) {
	// session.write is recorded as granted, and still counts as no answer.
	consent := &Consent{Scopes: []string{"offline_access", "session.write", "user.read"}, Declined: []string{"user.delete"}}
	tests := []struct {
		name      string
		requested []string
		granted   []string
		ok        bool
	}{
		{name: "granted", requested: []string{"user.read", "offline_access"}, granted: []string{"user.read", "offline_access"}, ok: true},
		{name: "a declined scope is not issued", requested: []string{"user.read", "user.delete"}, granted: []string{"user.read"}, ok: true},
		{name: "a never-remembered scope is not issued", requested: []string{"user.read", "session.write"}, granted: []string{"user.read"}, ok: true},
		{name: "a scope not answered asks", requested: []string{"user.read", "team.read"}, ok: false},
		{name: "no API scope granted asks", requested: []string{"user.delete", "offline_access"}, ok: false},
		{name: "asking for less", requested: []string{"user.read"}, granted: []string{"user.read"}, ok: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			granted, ok := consent.Answered(tt.requested, neverSessionWrite)
			assert.Equal(t, tt.ok, ok)
			if tt.ok {
				assert.Equal(t, tt.granted, granted)
			}
		})
	}
	var none *Consent
	_, ok := none.Answered([]string{"user.read"}, nil)
	assert.False(t, ok)
}

func TestConsentLive(t *testing.T) {
	now := time.Now()
	consent := &Consent{ExpiresAt: now.Add(time.Hour)}
	assert.True(t, consent.Live(now))
	assert.False(t, consent.Live(now.Add(2*time.Hour)))
	var none *Consent
	assert.False(t, none.Live(now))
}
