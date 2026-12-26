package vectors_test

import (
	"testing"

	"go.zitadel.com/auth/internal/vectors"
)

func TestLoad(t *testing.T) {
	t.Parallel()
	var out struct{ Cases []struct{ Verifier string } }
	vectors.Load(t, "pkce.json", &out)
	if len(out.Cases) == 0 {
		t.Fatal("no cases")
	}
}
