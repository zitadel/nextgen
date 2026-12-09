package domain

import "strings"

// CellSecretPrefix starts a project secret a cell issued:
// zsk_<project>.<jwe>. The project id is plain text so whichever server
// receives the secret finds the project's cell in its copy of the
// placements, and so a cell that no longer holds the project can still say
// which project a secret was for. It grants nothing: the JWE after it is the
// credential, sealed with a key only the issuing cell holds, so a secret
// whose prefix was changed fails to decrypt wherever it lands, and
// ParseAndValidateToken refuses one whose project differs from the JWE's own.
const CellSecretPrefix = "zsk_"

// CellSecret is a cell-issued secret taken apart.
type CellSecret struct {
	Project string
	JWE     string
}

// SplitCellSecret splits a cell-issued secret into its project and the JWE.
// ok is false, and the JWE the token unchanged, for any other bearer.
func SplitCellSecret(token string) (s CellSecret, ok bool) {
	rest, found := strings.CutPrefix(token, CellSecretPrefix)
	if !found {
		return CellSecret{JWE: token}, false
	}
	project, jwe, found := strings.Cut(rest, ".")
	if !found || jwe == "" || !ValidCellSecretProject(project) {
		return CellSecret{JWE: token}, false
	}
	return CellSecret{Project: project, JWE: jwe}, true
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
