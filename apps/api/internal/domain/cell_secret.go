package domain

import "strings"

// CellSecretPrefix starts a project secret a cell issued (cell POC, Dec 2026):
// zsk_<cell>_<project>.<jwe>. The cell code and the project id are plain text
// so the edge can route the bearer to its cell by prefix alone, and so a cell
// that no longer holds the project can still say which project a secret was
// for. Neither grants anything: the JWE after them is the credential, sealed
// with a key only the issuing cell holds, so a secret whose prefix was changed
// fails to decrypt wherever it lands, and ParseAndValidateToken refuses one
// whose project differs from the JWE's own.
//
// The first secrets of the POC carried no project: zsk_<cell>_<jwe>. They
// still parse, with Project empty.
const CellSecretPrefix = "zsk_"

// CellSecret is a cell-issued secret taken apart.
type CellSecret struct {
	Cell string
	// Project is the project the prefix names; empty on a secret minted
	// before the project was part of it.
	Project string
	JWE     string
}

// SplitCellSecret splits a cell-issued secret into its cell code, its project
// and the JWE. ok is false, and the JWE the token unchanged, for any other
// bearer.
func SplitCellSecret(token string) (s CellSecret, ok bool) {
	rest, found := strings.CutPrefix(token, CellSecretPrefix)
	if !found {
		return CellSecret{JWE: token}, false
	}
	cell, rest, found := strings.Cut(rest, "_")
	if !found || !ValidCellCode(cell) || rest == "" {
		return CellSecret{JWE: token}, false
	}
	s = CellSecret{Cell: cell, JWE: rest}
	// A compact JWE starts with its base64url header and holds no "_" before
	// its first ".", while a project id starts with "proj_": that tells the
	// two shapes apart without a length or a version field.
	if project, jwe, found := strings.Cut(rest, "."); found && ValidCellSecretProject(project) {
		if jwe == "" {
			return CellSecret{JWE: token}, false
		}
		s.Project, s.JWE = project, jwe
	}
	return s, true
}

// ValidCellSecretProject reports whether s has the shape of a project id as
// a secret's prefix may carry it: "proj_" and a bounded body of URL-safe
// ASCII without ".". ADR 047 keeps the body opaque, so only the shape is
// checked; the payload decides which project the secret is for.
func ValidCellSecretProject(s string) bool {
	body, ok := strings.CutPrefix(s, string(PrefixProject)+"_")
	if !ok || body == "" || len(body) > 64 {
		return false
	}
	for _, r := range body {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '_' && r != '-' {
			return false
		}
	}
	return true
}

// ValidCellCode reports whether s has the shape of a cell code: 1 to 16
// lowercase ASCII letters and digits ("eu1", "us1").
func ValidCellCode(s string) bool {
	if s == "" || len(s) > 16 {
		return false
	}
	for _, r := range s {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') {
			return false
		}
	}
	return true
}
