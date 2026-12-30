package oauth

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"time"

	"github.com/zitadel/oidc/v3/pkg/oidc"

	"github.com/zitadel/nextgen/internal/dpop"
	"github.com/zitadel/nextgen/internal/service"
)

// ProofStore remembers the DPoP proofs of token requests:
// [service.DPoPProofService].
type ProofStore interface {
	// Use uses a checked proof up, and reports whether it was new: false is a
	// replay.
	Use(ctx context.Context, projectID string, proof dpop.Proof) (bool, error)
}

// provenKey is the key a token request proves with a DPoP proof (RFC 9449
// §5), which its tokens are bound to: none for a request without a proof. A
// broken proof refuses the request, so a client that asked for bound tokens
// never gets bearer tokens instead (ADR 082, amendment of 2026-12-22). public
// says whether the client holds no secret, so that its refresh token is bound
// too.
//
// It uses the proof up, so a grant calls it last before it issues.
func (s opServer) provenKey(ctx context.Context, header http.Header, projectID string, platform, public bool) (service.KeyBinding, error) {
	proofs := header.Values(oidc.DPoPHeader)
	if len(proofs) == 0 {
		return service.KeyBinding{}, nil
	}
	// The endpoint the issuer's metadata names, not the URL of the request,
	// which a proxy may have changed.
	token := s.endpoints.Token(projectID, platform)
	if issuer, ok := IssuerFromContext(ctx); ok {
		token = s.endpoints.For(issuer).Token
	}
	endpoint, err := url.Parse(token)
	if err != nil {
		return service.KeyBinding{}, oidc.ErrServerError().WithParent(err)
	}
	proof, err := dpop.Check(dpop.Request{Proofs: proofs, Method: http.MethodPost, URL: endpoint}, s.proofWindow, time.Now())
	if refusal, ok := errors.AsType[*dpop.Error](err); ok {
		return service.KeyBinding{}, (&oidc.Error{ErrorType: invalidProof}).WithDescription("%s", refusal.Description).WithParent(err)
	}
	if err != nil {
		return service.KeyBinding{}, oidc.ErrServerError().WithParent(err)
	}
	fresh, err := s.proofs.Use(ctx, projectID, proof)
	if err != nil {
		return service.KeyBinding{}, unavailableOr(err)
	}
	if !fresh {
		return service.KeyBinding{}, (&oidc.Error{ErrorType: invalidProof}).WithDescription("the proof was used before")
	}
	return service.KeyBinding{Thumbprint: proof.Thumbprint, RefreshToken: public}, nil
}

// invalidProof is the error of a refused proof (RFC 9449 §5).
const invalidProof = dpop.CodeInvalidProof
