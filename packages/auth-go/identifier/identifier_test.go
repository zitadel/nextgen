package identifier_test

import (
	"slices"
	"testing"

	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/internal/ids"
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
	scopes := ids.From[identifier.ZitadelScope]([]string{"a", "b"})
	if !slices.Equal(ids.Strings(scopes), []string{"a", "b"}) {
		t.Fatalf("got %v", scopes)
	}
}
