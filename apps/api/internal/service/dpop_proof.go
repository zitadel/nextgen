package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/dpop"
)

// KeyBinding is the key a token request proved with a DPoP proof (RFC 9449),
// which its tokens are bound to. The zero value is no key: bearer tokens.
type KeyBinding struct {
	// Thumbprint names the key: `cnf.jkt` of the access token.
	Thumbprint string
	// RefreshToken says that the refresh token is bound to the key too. A
	// public client's is. A confidential client's is not: the client
	// authenticates on each refresh, and may change its key (RFC 9449 §5).
	RefreshToken bool
}

// refreshThumbprint is the key the refresh token is bound to, empty for none.
func (k KeyBinding) refreshThumbprint() string {
	if !k.RefreshToken {
		return ""
	}
	return k.Thumbprint
}

// proofIssuer stands for the issuer of every DPoP proof where the store keeps
// used JTIs by issuer. A client makes its proofs itself, and the issuers of
// identity assertions, which are kept there too, are URLs.
const proofIssuer = "dpop"

// DPoPProofService remembers the DPoP proofs token requests used.
type DPoPProofService struct {
	db StatementPool
}

func NewDPoPProofService(db StatementPool) *DPoPProofService {
	return &DPoPProofService{db: db}
}

// Use uses a checked proof up for the project's token endpoint, in a
// transaction of its own, so a proof is used once whatever happens after. It
// reports whether the proof was new: false is a replay.
func (s *DPoPProofService) Use(ctx context.Context, projectID string, proof dpop.Proof) (fresh bool, err error) {
	ctx, end := startSpan(ctx, "DPoPProofService.Use")
	defer end(&err)

	// Each client makes up its own IDs, so an ID is one key's. It is hashed
	// with the key's thumbprint, whose width is fixed, so text of any length
	// is stored in a fixed width.
	sum := sha256.Sum256([]byte(proof.Thumbprint + proof.ID))
	// Kept a skew longer than the proof lasts, for the clocks of other
	// instances.
	fresh, err = s.db.Statements().UseAssertionJTI(ctx, projectID, proofIssuer, hex.EncodeToString(sum[:]),
		proof.ExpiresAt.Add(domain.AssertionClockSkew), time.Now())
	if err != nil {
		return false, assertionGrantError(err, "failed to use the DPoP proof")
	}
	return fresh, nil
}
