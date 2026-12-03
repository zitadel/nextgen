package postgres

import (
	"os"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/dialect/idgen"
)

var managedIDs = newManagedIDs()

// newManagedIDs returns the ID generator, carrying the region code in
// ZITADEL_ID_REGION when set (CockroachDB POC, see [idgen.ULID.SetRegion]).
func newManagedIDs() *idgen.ULID {
	g := idgen.NewULID()
	if err := g.SetRegion(os.Getenv("ZITADEL_ID_REGION")); err != nil {
		panic(err)
	}
	return g
}

// SetIDRegion sets the region code new IDs carry; see [idgen.ULID.SetRegion].
func SetIDRegion(code string) error {
	return managedIDs.SetRegion(code)
}

func ensureManagedID(id *string, prefix domain.ResourcePrefix) error {
	return idgen.Ensure(id, string(prefix), managedIDs)
}

func (s statements) NewManagedID(prefix string) (string, error) {
	return managedIDs.New(prefix)
}
