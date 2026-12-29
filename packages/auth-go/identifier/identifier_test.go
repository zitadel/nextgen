package identifier_test

import (
	"encoding/json"
	"slices"
	"testing"

	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/internal/ids"
)

func TestKeepsTheTextOf(t *testing.T) {
	t.Parallel()
	for _, value := range []string{
		"https://acme.zitadel.cloud",
		"https://acme.zitadel.cloud/",
		"http://localhost:8080",
		"http://127.0.0.1",
		"http://[::1]:1",
	} {
		if got := string(identifier.ZitadelResourceURL(value)); got != value {
			t.Error(value, got)
		}
		if got := string(identifier.ZitadelIssuer(value)); got != value {
			t.Error(value, got)
		}
	}
}

func TestKeepsAnAtSignInThePath(t *testing.T) {
	t.Parallel()
	if got := string(identifier.ZitadelIssuer("https://a.example/@x")); got != "https://a.example/@x" {
		t.Error(got)
	}
	if got := string(identifier.ZitadelResourceURL("https://a.example/@x")); got != "https://a.example/@x" {
		t.Error(got)
	}
}

func TestKeepsTheSlashAsAnAudience(t *testing.T) {
	t.Parallel()
	got := identifier.ZitadelResourceURL("https://api.example.com/").Audience()
	if got != "https://api.example.com/" {
		t.Fatalf("got %q", got)
	}
}

func TestKeepsTheText(t *testing.T) {
	t.Parallel()
	if got := string(identifier.ZitadelAudience("abc/")); got != "abc/" {
		t.Error(got)
	}
}

func TestKeepsTheTextClientID(t *testing.T) {
	t.Parallel()
	if got := string(identifier.ZitadelClientID("abc/")); got != "abc/" {
		t.Error(got)
	}
}

func TestKeepsTheTextKeyID(t *testing.T) {
	t.Parallel()
	if got := string(identifier.ZitadelKeyID("abc/")); got != "abc/" {
		t.Error(got)
	}
}

func TestKeepsTheTextProjectID(t *testing.T) {
	t.Parallel()
	if got := string(identifier.ZitadelProjectID("abc/")); got != "abc/" {
		t.Error(got)
	}
}

func TestKeepsTheTextRole(t *testing.T) {
	t.Parallel()
	value := identifier.ZitadelRole("abc/")
	if string(value) != "abc/" || value == identifier.ZitadelRole("abc") {
		t.Error(value)
	}
	if raw, err := json.Marshal(value); err != nil || string(raw) != `"abc/"` {
		t.Error(string(raw), err)
	}
}

func TestKeepsTheTextScope(t *testing.T) {
	t.Parallel()
	value := identifier.ZitadelScope("abc/")
	if string(value) != "abc/" || value == identifier.ZitadelScope("abc") {
		t.Error(value)
	}
	if raw, err := json.Marshal(value); err != nil || string(raw) != `"abc/"` {
		t.Error(string(raw), err)
	}
}

func TestKeepsTheTextServerSessionID(t *testing.T) {
	t.Parallel()
	if got := string(identifier.ZitadelServerSessionID("abc/")); got != "abc/" {
		t.Error(got)
	}
}

func TestKeepsTheTextSessionID(t *testing.T) {
	t.Parallel()
	if got := string(identifier.ZitadelSessionID("abc/")); got != "abc/" {
		t.Error(got)
	}
}

func TestKeepsTheTextTeamID(t *testing.T) {
	t.Parallel()
	if got := string(identifier.ZitadelTeamID("abc/")); got != "abc/" {
		t.Error(got)
	}
}

func TestKeepsTheTextUserID(t *testing.T) {
	t.Parallel()
	if got := string(identifier.ZitadelUserID("abc/")); got != "abc/" {
		t.Error(got)
	}
}

func TestKeepsTheTextIdpID(t *testing.T) {
	t.Parallel()
	if got := string(identifier.ZitadelIdpID("123")); got != "123" {
		t.Error(got)
	}
}

func TestWritesBackTheScopesThatItRead(t *testing.T) {
	t.Parallel()
	scopes := ids.From[identifier.ZitadelScope]([]string{"a", "b"})
	if !slices.Equal(ids.Strings(scopes), []string{"a", "b"}) {
		t.Fatalf("got %v", scopes)
	}
}
