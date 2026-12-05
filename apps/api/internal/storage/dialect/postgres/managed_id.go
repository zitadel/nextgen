package postgres

import (
	"os"
	"strings"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/region"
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

// ensureProjectID is [ensureManagedID] for a row made in a project: on a
// multi-region database its id carries the project's home region, so the
// row is placed there (see package region).
func ensureProjectID(id *string, prefix domain.ResourcePrefix, projectID string) error {
	if *id != "" {
		return nil
	}
	newID, err := managedIDs.NewIn(string(prefix), region.CodeOfProject(projectID))
	if err != nil {
		return err
	}
	*id = newID
	return nil
}

func (s statements) NewManagedID(prefix string) (string, error) {
	return managedIDs.New(prefix)
}

// ensureProjectRegionID mints a new project's id in its home region, the
// database's primary region when it names none.
func ensureProjectRegionID(project *domain.Project) error {
	if project.ID != "" {
		return nil
	}
	code := ""
	if r, ok := region.ByName(project.HomeRegion); ok {
		code = r.Code
	} else if r, ok := region.Primary(); ok {
		code = r.Code
	}
	id, err := managedIDs.NewIn(string(domain.PrefixProject), code)
	if err != nil {
		return err
	}
	project.ID = id
	return nil
}
