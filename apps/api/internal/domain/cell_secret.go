package domain

import "strings"

// CellSecretPrefix starts a project secret a cell issued (cell POC, Dec 2026):
// zsk_<cell>_<jwe>. The cell code is plain text so the edge can route the
// bearer to its cell by prefix alone; it grants nothing. The JWE after it is
// the credential, sealed with a key only the issuing cell holds, so a secret
// whose prefix was changed fails to decrypt wherever it lands.
const CellSecretPrefix = "zsk_"

// SplitCellSecret splits a cell-issued secret into its cell code and the JWE.
// ok is false, and jwe the token unchanged, for any other bearer.
func SplitCellSecret(token string) (cell, jwe string, ok bool) {
	rest, found := strings.CutPrefix(token, CellSecretPrefix)
	if !found {
		return "", token, false
	}
	cell, jwe, found = strings.Cut(rest, "_")
	if !found || !ValidCellCode(cell) || jwe == "" {
		return "", token, false
	}
	return cell, jwe, true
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
