package identifier_test

import (
	"slices"
	"testing"

	"go.zitadel.com/auth/identifier"
)

func TestResourceURLAudienceKeepsText(t *testing.T) {
	t.Parallel()
	got := identifier.ZitadelResourceURL("https://api.example.com/").Audience()
	if got != "https://api.example.com/" {
		t.Fatalf("got %q", got)
	}
}

func TestStringsAndFromRoundTrip(t *testing.T) {
	t.Parallel()
	scopes := identifier.From[identifier.ZitadelScope]([]string{"a", "b"})
	if !slices.Equal(identifier.Strings(scopes), []string{"a", "b"}) {
		t.Fatalf("got %v", scopes)
	}
}
