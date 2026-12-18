package api

import (
	"encoding/base64"
	"encoding/json"
	"strings"

	"github.com/ogen-go/ogen/ogenerrors"

	"github.com/zitadel/nextgen/internal/domain"
)

// credentialKind is what a credential is, told from its shape and its
// unauthenticated header alone, before anything is looked up or decrypted
// (ADR 103 §5).
type credentialKind uint8

const (
	// credentialRefused is no credential of this server: refused with the
	// error classifyCredential returns.
	credentialRefused credentialKind = iota
	// credentialPlatformPAT is a personal access token (`zpat_…`), which
	// only the platform issues.
	credentialPlatformPAT
	// credentialPlatformAccessToken is a signed token the platform's issuer
	// names.
	credentialPlatformAccessToken
	// credentialPlatformSealed is a sealed token whose protected header
	// names the platform project: a console session or a platform secret.
	credentialPlatformSealed
	// credentialProjectSealed is a sealed token of the path's project, or,
	// on a path that names no project, of the project it names.
	credentialProjectSealed
)

// platform reports whether the platform answers for the credential: it is
// a person's of the platform, or the platform project's own. A cell asks the
// platform about it (ADR 103 §3); `all` and the platform check it here.
func (k credentialKind) platform() bool {
	return k == credentialPlatformPAT || k == credentialPlatformAccessToken || k == credentialPlatformSealed
}

// sealed reports whether the credential is a sealed token (a JWE) this
// server decrypts: one of a project's, or one of the platform project's.
func (k credentialKind) sealed() bool {
	return k == credentialPlatformSealed || k == credentialProjectSealed
}

// credentialSorter sorts credentials by ADR 103 §5's table. platformProjectID
// is the deployment's platform project and platformIssuer the `iss` of the
// tokens it signs; either empty means the deployment has none, and no
// credential is the platform's by it.
type credentialSorter struct {
	platformProjectID string
	platformIssuer    string
}

// classifyCredential sorts raw, the credential as the client sent it, for a
// request whose path names pathProject ("" when it names none), in this
// order:
//
//   - `zpat_…`: a platform PAT.
//   - `zs_<cell>_…`: a project secret of a cell's project: the prefix is
//     taken off, and must name the cell of the project the sealed token's
//     header names ([domain.CellSecretMatches]); anything else is refused,
//     401.
//   - three dot-separated parts, a signed token: its `iss`, read unverified
//     and only to route, is the platform's issuer: a platform access token;
//     any other issuer, or none: refused, 401.
//   - five parts, a sealed token: its protected header names the platform
//     project: a platform credential; another project than the path's: 403
//     auth.project_mismatch; the path's project, or any project on a path
//     that names none: the project's; no project (sealed before tokens
//     named one): the project's on the path of a project whose id names no
//     cell; refused, 401, on any other.
//   - anything else: refused, 401.
//
// Nothing is decrypted, verified or looked up: the header is trusted only to
// route. Whoever then checks the credential holds it to what it claimed here
// ([domain.ParseAndValidateToken], the access token's verifier).
func (c credentialSorter) classifyCredential(raw, pathProject string) (credentialKind, error) {
	if strings.HasPrefix(raw, domain.PersonalAccessTokenPrefix) {
		return credentialPlatformPAT, nil
	}
	cellID, raw, prefixed := domain.SplitCellSecret(raw)
	if prefixed && cellID == "" {
		return credentialRefused, ogenerrors.ErrSecurityRequirementIsNotSatisfied
	}
	switch strings.Count(raw, ".") {
	case 2:
		if prefixed {
			return credentialRefused, ogenerrors.ErrSecurityRequirementIsNotSatisfied
		}
		if c.platformIssuer != "" && unverifiedIssuer(raw) == c.platformIssuer {
			return credentialPlatformAccessToken, nil
		}
		return credentialRefused, ogenerrors.ErrSecurityRequirementIsNotSatisfied
	case 4:
		header, err := domain.DecodeJWEHeader(raw)
		if err != nil || !domain.CellSecretMatches(cellID, prefixed, header.Project) {
			return credentialRefused, ogenerrors.ErrSecurityRequirementIsNotSatisfied
		}
		if header.Project == "" {
			// Sealed by a release before tokens named their project: still
			// a project's on the path of a project from then, whose id names
			// no cell. Decrypting it holds it to such a project
			// ([domain.ParseAndValidateToken]), and the path to its own.
			if domain.LegacyProjectID(pathProject) {
				return credentialProjectSealed, nil
			}
			return credentialRefused, ogenerrors.ErrSecurityRequirementIsNotSatisfied
		}
		switch {
		case c.platformProjectID != "" && header.Project == c.platformProjectID:
			return credentialPlatformSealed, nil
		case pathProject != "" && header.Project != pathProject:
			return credentialRefused, domain.ErrAuthProjectMismatch()
		default:
			return credentialProjectSealed, nil
		}
	default:
		return credentialRefused, ogenerrors.ErrSecurityRequirementIsNotSatisfied
	}
}

// unverifiedIssuer is the `iss` of a signed token, read without verifying
// it, or "" when the token's claims do not decode.
func unverifiedIssuer(token string) string {
	_, rest, _ := strings.Cut(token, ".")
	claims, _, _ := strings.Cut(rest, ".")
	raw, err := base64.RawURLEncoding.DecodeString(claims)
	if err != nil {
		return ""
	}
	var payload struct {
		Issuer string `json:"iss"`
	}
	if json.Unmarshal(raw, &payload) != nil {
		return ""
	}
	return payload.Issuer
}
