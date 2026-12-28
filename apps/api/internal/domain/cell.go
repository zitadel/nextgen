package domain

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/zitadel/nextgen/internal/cell"
)

// DefaultCellID is the cell of a server whose configuration names none: an
// `all` server, which holds every project it has (ADR 103 §11).
const DefaultCellID = "local"

// cellIDPattern is the shape of a cell id: short, lowercase, letters and
// digits only. It never holds `_`, which separates the parts of a project id.
var cellIDPattern = regexp.MustCompile(`^[a-z][a-z0-9]{1,15}$`)

// ValidCellID reports whether id has the shape of a cell id.
func ValidCellID(id string) bool {
	return cellIDPattern.MatchString(id)
}

// ProjectIDPrefix is the prefix the ids of projects a server of cell
// cellID mints start with: proj_<cell>, so a minted id is proj_<cell>_<ulid>.
func ProjectIDPrefix(cellID string) ResourcePrefix {
	return ResourcePrefix(PrefixProject.IDPrefix(cellID))
}

// ProjectCell reads the cell of a project id, proj_<cell>_<ulid> (ADR 103
// §11). ok is false for an id that names no cell: the platform project's,
// which belongs to the platform and never to a cell, and any id of another
// shape.
func ProjectCell(id string) (cellID string, ok bool) {
	rest, found := strings.CutPrefix(id, string(PrefixProject)+"_")
	if !found {
		return "", false
	}
	cellID, body, found := strings.Cut(rest, "_")
	if !found || body == "" || strings.Contains(body, "_") || !ValidCellID(cellID) {
		return "", false
	}
	return cellID, true
}

// ProjectPlace is where a project id belongs, seen from one server.
type ProjectPlace int

const (
	// ProjectHere: the id names this server's cell, or it is the platform
	// project's, which no cell check applies to, or, on a server of the
	// default cell, it is an id a release before cells minted
	// (LegacyProjectID).
	ProjectHere ProjectPlace = iota
	// ProjectElsewhere: the id names another cell.
	ProjectElsewhere
	// ProjectNowhere: the id names no cell, so no server holds it.
	ProjectNowhere
)

// PlaceProject says where the project id belongs for a server of cell self,
// and the cell the id names. It reads the id alone, before any lookup.
func PlaceProject(id, self string) (ProjectPlace, string) {
	if id == PlatformProjectID {
		return ProjectHere, ""
	}
	cellID, ok := ProjectCell(id)
	switch {
	case !ok && self == DefaultCellID && LegacyProjectID(id):
		return ProjectHere, ""
	case !ok:
		return ProjectNowhere, ""
	case cellID != self:
		return ProjectElsewhere, cellID
	}
	return ProjectHere, cellID
}

// ErrCellIDMismatch refuses a start whose configured cell is not the one the
// database was first started with: a database never changes its cell, since
// every project id in it names that cell.
func ErrCellIDMismatch(configured, stored string) Error {
	return newError(cell.ErrCodeCellMismatch, "the configured cell is not the database's", nil, nil).
		WithMessage(fmt.Sprintf("NEXTGEN_CELL_ID is %q, but the database belongs to cell %q: a database never changes its cell, so start it with NEXTGEN_CELL_ID=%s", configured, stored, stored))
}

// ProjectRegistryEntry is a project as the registry of projects records it
// (ADR 103 §1): which cell holds it, which team holds it, and what the
// platform shows of it without asking the cell.
type ProjectRegistryEntry struct {
	ProjectID string
	CellID    string
	// HoldingTeamID is the team that holds the project, empty while none
	// does: a project created before sign-in, until it is claimed.
	HoldingTeamID string
	Name          string
	// Origins are the project's origins, each a pattern and its kind, in
	// the project's order.
	Origins   []Origin
	CreatedAt time.Time
	UpdatedAt time.Time
	// ClaimedAt is when a team came to hold the project, nil while none does.
	ClaimedAt *time.Time
}

// NewProjectRegistryEntry is the registry's entry for project, which is
// stored and carries its cell. It holds no team yet.
func NewProjectRegistryEntry(project *Project) (*ProjectRegistryEntry, error) {
	cellID, ok := ProjectCell(project.ID)
	if !ok {
		return nil, ErrInternal(fmt.Errorf("project %q names no cell", project.ID)).WithMessage("the project's id names no cell")
	}
	return &ProjectRegistryEntry{
		ProjectID: project.ID,
		CellID:    cellID,
		Name:      project.Name,
		Origins:   RegistryOrigins(OriginPatterns(project.Origins), OriginKinds(project.Origins)),
		CreatedAt: project.CreatedAt,
		UpdatedAt: project.UpdatedAt,
	}, nil
}

// OriginPatterns are the patterns of origins, in their order.
func OriginPatterns(origins []Origin) []string {
	patterns := make([]string, len(origins))
	for i, origin := range origins {
		patterns[i] = origin.Pattern
	}
	return patterns
}

// OriginKinds are the kinds of origins, in their order: what the registry
// stores beside [OriginPatterns].
func OriginKinds(origins []Origin) []string {
	kinds := make([]string, len(origins))
	for i, origin := range origins {
		kinds[i] = string(origin.Kind)
	}
	return kinds
}

// RegistryOrigins zips a registry entry's stored patterns and kinds back
// into origins. A pattern without a kind, stored before kinds were, is a
// primary origin.
func RegistryOrigins(patterns, kinds []string) []Origin {
	origins := make([]Origin, len(patterns))
	for i, pattern := range patterns {
		kind := OriginKindPrimary
		if i < len(kinds) && kinds[i] != "" {
			kind = OriginKind(kinds[i])
		}
		origins[i] = Origin{Pattern: pattern, Kind: kind}
	}
	return origins
}

// ErrCellMisdirected answers a request this server does not serve because
// another one does (ADR 103 §8): a project path whose id names another cell,
// read from the id before any lookup, or, in a deployment with cells, a path
// of the other side (the platform's on a cell). Its details say who serves
// it ([MisdirectedDetails]). 421 Misdirected Request: the edge sends it
// elsewhere; a server never relays.
func ErrCellMisdirected() Error {
	return newError("cell.misdirected", "The request reached a server that does not serve it: send it where its details say.", nil, nil)
}

// Who serves a misdirected request ([MisdirectedDetails.ServedBy]).
const (
	ServedByCell     = "cell"
	ServedByPlatform = "platform"
)

// MisdirectedDetails are the details of [ErrCellMisdirected]: who serves the
// request, ServedByPlatform or ServedByCell, and, for a cell, its id.
type MisdirectedDetails struct {
	ServedBy string `json:"served_by"`
	CellID   string `json:"cell_id,omitempty"`
}

// ErrProjectOfAnotherCell is [ErrCellMisdirected] for a project whose id
// names cellID.
func ErrProjectOfAnotherCell(cellID string) Error {
	return ErrCellMisdirected().
		WithMessage("This project is served by the cell " + cellID + ", which its id names: send the request there.").
		WithDetails(MisdirectedDetails{ServedBy: ServedByCell, CellID: cellID})
}

// ErrSearchOfAnotherCell is [ErrProjectOfAnotherCell] for a search naming
// projectID in its query, on a path no cell serves: the project is searched
// at its own path, which the edge routes to cellID.
func ErrSearchOfAnotherCell(cellID, projectID string) Error {
	return ErrCellMisdirected().
		WithMessage("This project is served by the cell " + cellID + ", which its id names, and is searched at its own path: send the same body to POST /projects/" + projectID + "/search (searchProject).").
		WithDetails(MisdirectedDetails{ServedBy: ServedByCell, CellID: cellID})
}

// ErrSecretOfAnotherCell is [ErrCellMisdirected] for a project secret that
// lists or searches its own project, which cellID holds. prefixed says
// whether the secret starts with its cell ([CellSecretPrefix]): the edge
// routes only such a one, and any secret of the project takes the prefix.
func ErrSecretOfAnotherCell(cellID string, prefixed bool) Error {
	message := "This secret's project is served by the cell " + cellID + ", which alone can open it: send the request there."
	if !prefixed {
		message = "This secret's project is served by the cell " + cellID + ", and the secret does not start with its cell, so the request was not sent there. Put " +
			CellSecretPrefix + cellID + "_ in front of the secret, and use it like that from now on."
	}
	return ErrCellMisdirected().
		WithMessage(message).
		WithDetails(MisdirectedDetails{ServedBy: ServedByCell, CellID: cellID})
}

// ErrServedByPlatform is [ErrCellMisdirected] for a path only the platform
// serves, sent to a cell.
func ErrServedByPlatform() Error {
	return ErrCellMisdirected().
		WithMessage("This path is served by the platform, not by a cell: send the request there.").
		WithDetails(MisdirectedDetails{ServedBy: ServedByPlatform})
}

// LegacyProjectID reports whether id is a project id a release before cells
// minted, proj_<ulid>, with no cell in it. Such projects are in the
// database of an `all` server that was upgraded, whose cell is the default
// one (ADR 103 §8): that server holds them, and only that one. A deployment
// with cells starts from an empty database, so none of its servers holds
// one.
func LegacyProjectID(id string) bool {
	body, ok := strings.CutPrefix(id, string(PrefixProject)+"_")
	return ok && len(body) == 26 && !strings.Contains(body, "_")
}
