package postgres

import (
	"errors"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/dialect/idgen"
)

var managedIDs idgen.Generator = idgen.NewULID()

func ensureManagedID(id *string, prefix domain.ResourcePrefix) error {
	return idgen.Ensure(id, string(prefix), managedIDs)
}

func (s statements) NewManagedID(prefix string) (string, error) {
	return managedIDs.New(prefix)
}

// errNoCell refuses to mint a project id on a pool no cell was bound to: every
// project id names the cell of the server that minted it (ADR 103 §11).
var errNoCell = errors.New("the database pool has no cell: bind the server's cell before creating a project")

// ensureProjectID assigns a project id of cell, proj_<cell>_<ulid>, when *id
// is empty; a non-empty id is kept.
func ensureProjectID(id *string, cell string) error {
	if *id != "" {
		return nil
	}
	if cell == "" {
		return errNoCell
	}
	return ensureManagedID(id, domain.ProjectIDPrefix(cell))
}
