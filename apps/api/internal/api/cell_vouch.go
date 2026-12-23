package api

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/ogen-go/ogen/uri"

	"github.com/zitadel/nextgen/api/client"
	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/cell/assertion"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/httputil"
	"github.com/zitadel/nextgen/internal/instrumentation/errlog"
)

// A secret of a project is sealed with the project's keys, which never leave
// the project's cell: only the cell can open it. A project's access (role
// assignments, members, invitations) is the platform's (ADR 103 §4). So a
// secret that manages its project's access reaches the platform through its
// cell: the router sends the request to the cell (cellSecretOnPlatformPath),
// the cell opens the secret and forwards the request to the platform with
// its word for it ([cell.Vouch]), signed with its key; the platform serves it
// as from that secret, holding what a project's own secret holds on it
// (domain.NewSKProjProjectSetupAssignment). The platform's own cell does the
// same, so its projects work as every other cell's.

// maxForwardedBody bounds the body a cell forwards, which its assertion
// signs (assertion.Transport reads at most 1 MiB).
const maxForwardedBody = 1 << 20

// PlatformForwarder sends a request the cell took for a secret of its own
// project on to the platform (cphttp.Client.Forward).
type PlatformForwarder interface {
	Forward(ctx context.Context, r *http.Request, body []byte, vouch string) (*http.Response, error)
}

// SecretAccessForwarder serves, on a cell, a project's access paths for a
// secret of the project: it opens the secret with s's verifiers and forwards
// the request to platform with the cell's word for it. Any other credential
// is the platform's to check, and is answered 421 naming the platform.
func SecretAccessForwarder(s *SecurityHandler, platform PlatformForwarder) http.Handler {
	return secretAccessForwarder{security: s, platform: platform}
}

type secretAccessForwarder struct {
	security *SecurityHandler
	platform PlatformForwarder
}

func (f secretAccessForwarder) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	fail := func(err error) {
		errlog.Log(ctx, err)
		writeErrorResponse(ctx, w, errorResponse(err))
	}
	projectID, _ := PathProject(ctx)
	raw, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || projectID == "" {
		writeMisdirected(w, r, SidePlatform)
		return
	}
	kind, err := f.security.credentialSorter().classifyCredential(raw, projectID)
	if err != nil {
		if errors.Is(err, domain.ErrAuthProjectMismatch()) {
			fail(err)
			return
		}
		writeMisdirected(w, r, SidePlatform)
		return
	}
	if kind != credentialProjectSealed {
		writeMisdirected(w, r, SidePlatform)
		return
	}
	payload, err := f.security.tokenService.IntrospectToken(ctx, raw)
	if err != nil {
		if err := introspectionFailure(err); domain.IsServerFault(err) {
			fail(err)
			return
		}
		fail(domain.ErrAuthUnauthorized(err))
		return
	}
	if !payload.Type.IsProjectSecret() {
		fail(domain.ErrAuthUnauthorized(nil))
		return
	}
	if payload.ProjectID != projectID {
		fail(domain.ErrAuthProjectMismatch())
		return
	}
	// The call is recorded here, among the events of the secret's own project,
	// which only its cell holds; the platform records none of it
	// (WithCellVouches).
	ctx = withActorFromToken(ctx, payload)
	body, err := io.ReadAll(io.LimitReader(r.Body, maxForwardedBody+1))
	if err != nil || len(body) > maxForwardedBody {
		fail(domain.ErrRequestInvalid().WithMessage("The request's body cannot be read, or is larger than 1 MiB."))
		return
	}
	vouch, err := encodeVouch(cell.Vouch{
		CredentialSHA256: domain.HashSecret(raw),
		ProjectID:        payload.ProjectID,
		TokenID:          payload.TokenID,
		TokenType:        payload.Type.String(),
		Scopes:           payload.Scope,
		ExpiresAt:        payload.ExpiresAt,
	})
	if err != nil {
		fail(domain.ErrInternal(err))
		return
	}
	resp, err := f.platform.Forward(ctx, r, body, vouch)
	if err != nil {
		fail(err)
		return
	}
	defer resp.Body.Close()
	for name, values := range resp.Header {
		// The request keeps the id this server gave it, which its event has.
		if hopByHop(name) || http.CanonicalHeaderKey(name) == "X-Request-Id" {
			continue
		}
		for _, v := range values {
			w.Header().Add(name, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

// hopByHop reports whether name is a header of one connection (RFC 9110
// §7.6.1), which a forwarded answer does not carry on.
func hopByHop(name string) bool {
	switch http.CanonicalHeaderKey(name) {
	case "Connection", "Keep-Alive", "Proxy-Connection", "Transfer-Encoding", "Upgrade", "Te", "Trailer":
		return true
	}
	return false
}

func encodeVouch(v cell.Vouch) (string, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

func decodeVouch(header string) (*cell.Vouch, error) {
	raw, err := base64.RawURLEncoding.DecodeString(header)
	if err != nil {
		return nil, err
	}
	var v cell.Vouch
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, err
	}
	return &v, nil
}

// ProjectCells answers which cell a project is placed on
// (service.CellCallService.ProjectCell).
type ProjectCells interface {
	ProjectCell(ctx context.Context, projectID string) (string, error)
}

// CellVouches is what the platform checks a cell's word for a secret with:
// the cells' assertions, and where each project is placed.
type CellVouches struct {
	Verifier *assertion.Verifier
	Cells    ProjectCells
	// Now is the clock; time.Now when nil.
	Now func() time.Time
}

// WithCellVouches serves, on the platform, a request a cell forwarded with
// its word for the secret it carries ([cell.VouchHeader]) as from that
// secret, once it checked that the cell signed that very request and word,
// that the project is placed on that cell, and that the word is for the
// bearer the request carries, on one of the project's access paths. The cell
// records the call, so the platform writes no request.api event of it. A
// request with a word that fails any check is refused 401; one without a
// word is served as it is.
func WithCellVouches(v CellVouches, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := r.Header.Get(cell.VouchHeader)
		if header == "" {
			next.ServeHTTP(w, r)
			return
		}
		ctx := r.Context()
		refuse := func(why string) {
			err := domain.ErrAuthUnauthorized(nil).WithMessage("The platform does not take the cell's word for the secret: " + why + ".")
			errlog.Log(ctx, err)
			writeErrorResponse(ctx, w, errorResponse(err))
		}
		projectID, ok := vouchedProjectPath(r)
		if !ok {
			refuse("a cell vouches for a secret on its project's access paths only")
			return
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, maxForwardedBody+1))
		if err != nil || len(body) > maxForwardedBody {
			refuse("the body cannot be read")
			return
		}
		verified, err := v.Verifier.VerifyVouched(ctx, r.Header.Get(cell.AssertionHeader), r.Method, assertion.Target(r.URL), body, header)
		if errors.Is(err, assertion.ErrRefused) {
			refuse("the cell's assertion is refused")
			return
		}
		if err != nil {
			err = domain.ErrInternal(err).WithMessage("the platform could not check the cell's assertion")
			errlog.Log(ctx, err)
			writeErrorResponse(ctx, w, errorResponse(err))
			return
		}
		vouch, err := decodeVouch(header)
		if err != nil {
			refuse("the word cannot be read")
			return
		}
		raw, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		tokenType, typeErr := domain.TokenTypeString(vouch.TokenType)
		now := time.Now()
		if v.Now != nil {
			now = v.Now()
		}
		switch {
		case raw == "" || subtle.ConstantTimeCompare([]byte(domain.HashSecret(raw)), []byte(vouch.CredentialSHA256)) != 1:
			refuse("the word is for another credential")
			return
		case vouch.ProjectID != projectID:
			refuse("the word is for another project")
			return
		case typeErr != nil || !tokenType.IsProjectSecret():
			refuse("the word is for no secret")
			return
		case vouch.ExpiresAt != nil && !now.Before(*vouch.ExpiresAt):
			refuse("the secret has expired")
			return
		}
		placed, err := v.Cells.ProjectCell(ctx, projectID)
		if err != nil {
			errlog.Log(ctx, err)
			writeErrorResponse(ctx, w, errorResponse(err))
			return
		}
		if placed != verified.CellID {
			refuse("the project is not placed on the cell")
			return
		}
		secret := &domain.Token{
			ProjectID: vouch.ProjectID,
			TokenID:   vouch.TokenID,
			Type:      tokenType,
			Scope:     vouch.Scopes,
			ExpiresAt: vouch.ExpiresAt,
		}
		ctx = withVerifiedBearer(ctx, &verifiedBearer{raw: raw, secret: secret, vouchedBy: verified.CellID})
		r = r.WithContext(audit.WithRequestRecordedElsewhere(ctx))
		r.Body = io.NopCloser(bytes.NewReader(body))
		next.ServeHTTP(w, r)
	})
}

// vouchedProjectPath is the project whose access path r is on, the only
// paths a cell's word is taken on.
func vouchedProjectPath(r *http.Request) (string, bool) {
	path := r.URL.EscapedPath()
	if normalized, ok := uri.NormalizeEscapedPath(path); ok {
		path = normalized
	}
	rest := path
	if after, ok := strings.CutPrefix(path, client.PathPrefix); ok && (after == "" || after[0] == '/') {
		rest = after
	}
	id, ok := httputil.ProjectOfPath(rest, "")
	if !ok || !isProjectAccessPath(strings.TrimPrefix(rest, "/projects/"+id)) {
		return "", false
	}
	return id, true
}

// vouchedSecretGrants is what a secret a cell vouched for holds on its
// project: what every project's secret holds on it from its creation
// (domain.NewSKProjProjectSetupAssignment), a row of the cell's own, which
// the platform does not have.
func vouchedSecretGrants(projectID string) *domain.AuthzGrantSet {
	return &domain.AuthzGrantSet{
		ProjectID: projectID,
		Active:    true,
		Grants:    []domain.AuthzGrant{{Relation: domain.ProjectRoleAdmin, Path: domain.AuthzGrantPathDirect}},
	}
}
