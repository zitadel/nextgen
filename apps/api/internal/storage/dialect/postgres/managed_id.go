package postgres

import (
	"os"
	"strings"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/dialect/idgen"
)

var managedIDs = newManagedIDs()

// newManagedIDs returns the ID generator, carrying a region code when one is
// configured (CockroachDB POC, see [idgen.ULID.SetRegion]).
func newManagedIDs() *idgen.ULID {
	g := idgen.NewULID()
	if err := g.SetRegion(idRegionCode()); err != nil {
		panic(err)
	}
	return g
}

// idRegionCode is ZITADEL_ID_REGION, or else the code ZITADEL_ID_REGIONS
// ("fra1=E,iad1=N") gives the Vercel region this function runs in.
func idRegionCode() string {
	if code := os.Getenv("ZITADEL_ID_REGION"); code != "" {
		return code
	}
	here := os.Getenv("VERCEL_REGION")
	for _, pair := range strings.Split(os.Getenv("ZITADEL_ID_REGIONS"), ",") {
		if region, code, ok := strings.Cut(strings.TrimSpace(pair), "="); ok && region == here {
			return code
		}
	}
	return ""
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
