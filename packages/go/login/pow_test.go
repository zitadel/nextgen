package login

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.zitadel.com/zitadel/v5/api"
)

// The sign-up gate's reference vectors are the server's own, one per profile
// level, and the last of them hides its solution behind the final counter the
// level allows: a trial bound that is one too small fails there and nowhere
// else. They live in the monorepo beside the server, so outside it (a
// consumer's `go test` over the module cache) the test skips; inside it a
// missing file fails.
func TestSolvePoWAgainstReferenceVectors(t *testing.T) {
	t.Parallel()
	serverModule := filepath.Join("..", "..", "..", "apps", "api")
	if _, err := os.Stat(filepath.Join(serverModule, "go.mod")); err != nil {
		t.Skipf("outside the monorepo (%v): no vectors to check against", err)
	}
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "design", "flowengine", "testdata", "pow-v1-vectors.json"))
	require.NoError(t, err)

	var file struct {
		Vectors []struct {
			Name   string `json:"name"`
			Proof  string `json:"proof"`
			Public struct {
				Protocol    string `json:"protocol"`
				ChallengeID string `json:"challenge_id"`
				ProfileID   string `json:"profile_id"`
				Salt        string `json:"salt"`
				Nonce       string `json:"nonce"`
				KeyPrefix   string `json:"key_prefix"`
			} `json:"public"`
		} `json:"vectors"`
	}
	require.NoError(t, json.Unmarshal(raw, &file))
	require.NotEmpty(t, file.Vectors)

	for _, v := range file.Vectors {
		t.Run(v.Name, func(t *testing.T) {
			t.Parallel()
			proof, err := solvePoW(api.PowChallenge{
				Protocol:    v.Public.Protocol,
				ChallengeID: v.Public.ChallengeID,
				ProfileID:   v.Public.ProfileID,
				Salt:        v.Public.Salt,
				Nonce:       v.Public.Nonce,
				KeyPrefix:   v.Public.KeyPrefix,
			})
			require.NoError(t, err)
			// Compare the decoded proof: the server reads it as JSON, so key
			// order is not the contract.
			var got, want map[string]string
			require.NoError(t, json.Unmarshal([]byte(proof), &got))
			require.NoError(t, json.Unmarshal([]byte(v.Proof), &want))
			assert.Equal(t, want, got)
		})
	}
}

func TestSolvePoWRefusesWhatItCannotSolve(t *testing.T) {
	t.Parallel()
	valid := api.PowChallenge{
		Protocol:    powProtocol,
		ChallengeID: "chl_1",
		ProfileID:   "pbkdf2_sha256_5000_l1",
		Salt:        "101112131415161718191a1b1c1d1e1f",
		Nonce:       "a1a2a3a4a5a6a7a8a9aaabacadaeafb0",
		KeyPrefix:   "ffffffffffffffffffffffffffffffff",
	}

	t.Run("unknown protocol", func(t *testing.T) {
		t.Parallel()
		c := valid
		c.Protocol = "something_else"
		_, err := solvePoW(c)
		assert.ErrorContains(t, err, "unknown protocol")
	})

	t.Run("unsupported profile", func(t *testing.T) {
		t.Parallel()
		c := valid
		c.ProfileID = "pbkdf2_sha256_5000_l9"
		_, err := solvePoW(c)
		assert.ErrorContains(t, err, "unsupported profile", "a profile added later must fail, not be solved at the wrong cost")
	})

	t.Run("no solution", func(t *testing.T) {
		t.Parallel()
		_, err := solvePoW(valid)
		assert.ErrorContains(t, err, "no solution")
	})
}

func TestSolveGates(t *testing.T) {
	t.Parallel()

	t.Run("a gate that only announces itself carries no puzzle", func(t *testing.T) {
		t.Parallel()
		proofs, err := solveGates(api.FlowStepGates{"signup_pow": {Kind: "captcha", Provider: "zitadel_pow"}})
		require.NoError(t, err)
		assert.Nil(t, proofs, "nothing to prove until a step read issues the challenge")
	})

	t.Run("no gates", func(t *testing.T) {
		t.Parallel()
		proofs, err := solveGates(nil)
		require.NoError(t, err)
		assert.Nil(t, proofs)
	})
}
