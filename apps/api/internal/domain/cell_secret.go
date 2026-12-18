package domain

import "strings"

// CellSecretPrefix starts a project secret or preview credential of a
// project that lives in a cell: zs_<cell>_<jwe>. The edge routes by it
// without decoding anything (a load balancer matches `Authorization` by
// prefix only), so a secret reaches its project's cell on the platform's
// paths it uses, such as the project's members (ADR 103 §5, §8). A sealed
// value never starts with it: a compact JWE starts with the base64url of
// `{"`, `eyJ`.
const CellSecretPrefix = "zs_"

// CellSecretTokenTypes are the token types whose sealed form carries the
// prefix: the credentials software sends as a bearer to the platform's
// access paths. Every other token reaches its cell by its path.
func cellSecretTokenType(t TokenType) bool {
	return t == TokenTypeProjectToken || t == TokenTypeProjectPreview
}

// withCellSecretPrefix puts the prefix of projectID's cell before sealed,
// when the token is a secret and its project lives in a cell; any other
// value is answered as it is. A project of the default cell, an `all`
// server's, sits behind no edge that routes by cell, so its secrets keep
// the shape they always had.
func withCellSecretPrefix(t TokenType, projectID, sealed string) string {
	if !cellSecretTokenType(t) {
		return sealed
	}
	cellID, ok := ProjectCell(projectID)
	if !ok || cellID == DefaultCellID {
		return sealed
	}
	return CellSecretPrefix + cellID + "_" + sealed
}

// SplitCellSecret takes the prefix off a bearer. prefixed says whether raw
// started with [CellSecretPrefix]; cellID is the cell it names, empty when
// the prefix is malformed, which the caller refuses. sealed is the rest, or
// raw itself without a prefix.
func SplitCellSecret(raw string) (cellID, sealed string, prefixed bool) {
	rest, prefixed := strings.CutPrefix(raw, CellSecretPrefix)
	if !prefixed {
		return "", raw, false
	}
	cellID, sealed, found := strings.Cut(rest, "_")
	if !found || !ValidCellID(cellID) || sealed == "" {
		return "", raw, true
	}
	return cellID, sealed, true
}

// CellSecretMatches reports whether a bearer's prefix, as [SplitCellSecret]
// read it, agrees with the project its protected header names: a prefixed
// bearer must name that project's cell. A bearer without the prefix
// matches any project, so a secret minted before the prefix keeps working
// wherever its path routes it.
func CellSecretMatches(cellID string, prefixed bool, headerProject string) bool {
	if !prefixed {
		return true
	}
	projectCell, ok := ProjectCell(headerProject)
	return ok && cellID != "" && cellID == projectCell
}
