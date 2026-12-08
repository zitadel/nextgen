package main

import (
	"crypto/hmac"
	"fmt"
	"os"

	"github.com/zitadel/nextgen/internal/cell"
)

// A region's own secrets (docs/runbooks/cloud.md, "Secrets per region").
// Each cell's function reads its master key, its hop key and its login to
// the control plane's writer from variables named for its cell, and falls
// back to the deployment's shared ones where the cell has none:
//
//   - CLOUD_<CELL>_MASTER_KEY_PEM_B64 and CLOUD_<CELL>_MASTER_KEY_ID, with
//     CLOUD_<CELL>_MASTER_KEY_PREVIOUS_PEM_B64 and
//     CLOUD_<CELL>_MASTER_KEY_PREVIOUS_ID during a rotation, are the cell's
//     master key in place of MASTER_KEY_*. They go as a set: a cell that has
//     its own key takes nothing of the shared one, so its previous key is the
//     one it names or none. Moving a cell from the shared key to its own is a
//     rotation: the shared key becomes the cell's previous one until the
//     server has re-wrapped the cell's project keys.
//   - CLOUD_<CELL>_HOP_KEY is the cell's own hop key (NEXTGEN_CELL_HOP_KEY),
//     derived from the hop secret, which only the control plane needs: with
//     it a cell verifies what the control plane signs for it and signs what
//     it asks the control plane, and can sign nothing for another cell.
//   - CLOUD_<CELL>_PLATFORM_PRIMARY_DSN is the cell's login to the control
//     plane's writer, in place of NEXTGEN_CELL_PLATFORM_PRIMARY_DSN.
//     CLOUD_<CELL>_DATABASE_URL, CLOUD_<CELL>_MIGRATOR_DATABASE_URL and
//     CLOUD_<CELL>_PLATFORM_DSN were the cell's own before (applyCell).
//
// The control plane a lead's function runs beside its cell, and the read
// side of every other region's, start from the deployment's environment as
// it came, so they keep the shared values: those are the platform's.
//
// Names alone are no boundary: where one environment feeds every region's
// function, as the services of one Vercel project share theirs, each
// function still receives every region's values. They are what lets each
// region's environment hold only its own, and the lead's hold the
// platform's and its cell's side by side.

// regionMasterKey maps a cell's master key variables onto the ones parseServing reads.
var regionMasterKey = []struct{ shared, suffix string }{
	{"MASTER_KEY_PEM_B64", "_MASTER_KEY_PEM_B64"},
	{"MASTER_KEY_ID", "_MASTER_KEY_ID"},
	{"MASTER_KEY_PREVIOUS_PEM_B64", "_MASTER_KEY_PREVIOUS_PEM_B64"},
	{"MASTER_KEY_PREVIOUS_ID", "_MASTER_KEY_PREVIOUS_ID"},
}

const hopKeyVar = "NEXTGEN_CELL_HOP_KEY"

// applyRegionSecrets points the cell (CLOUD_<upper>_...) at its own
// secrets where the deployment names them for it.
func applyRegionSecrets(id, upper string) error {
	prefix := "CLOUD_" + upper
	own := os.Getenv(prefix+"_MASTER_KEY_PEM_B64") != ""
	for _, k := range regionMasterKey {
		v := os.Getenv(prefix + k.suffix)
		if !own {
			if v != "" {
				return fmt.Errorf("%s%s is set without %s_MASTER_KEY_PEM_B64: a cell's own master key goes as a set", prefix, k.suffix, prefix)
			}
			continue
		}
		if v == "" {
			if k.shared == "MASTER_KEY_ID" {
				return fmt.Errorf("%s_MASTER_KEY_PEM_B64 needs %s_MASTER_KEY_ID", prefix, prefix)
			}
			// No previous key of the cell's: not the shared one either.
			if err := os.Unsetenv(k.shared); err != nil {
				return err
			}
			continue
		}
		if err := os.Setenv(k.shared, v); err != nil {
			return err
		}
	}
	if v := os.Getenv(prefix + "_HOP_KEY"); v != "" {
		if err := os.Setenv(hopKeyVar, v); err != nil {
			return err
		}
	}
	if err := checkHopKey(id, upper); err != nil {
		return err
	}
	if v := os.Getenv(prefix + "_PLATFORM_PRIMARY_DSN"); v != "" {
		if err := os.Setenv("NEXTGEN_CELL_PLATFORM_PRIMARY_DSN", v); err != nil {
			return err
		}
	}
	return nil
}

// checkHopKey refuses a cell whose own hop key is not the one the hop
// secret derives for it, where the environment has both: every hop the
// control plane signs for the cell would fail to verify, and the build
// would pass a function that refuses them all.
func checkHopKey(id, upper string) error {
	raw := os.Getenv(hopKeyVar)
	if raw == "" {
		return nil
	}
	key, err := cell.DecodeHopKey(raw)
	if err != nil {
		return fmt.Errorf("%s: %w", hopKeyVar, err)
	}
	secret := os.Getenv("NEXTGEN_CELL_HOP_SECRET")
	if secret == "" {
		return nil
	}
	if !hmac.Equal(key, cell.DeriveHopKey([]byte(secret), id)) {
		return fmt.Errorf("CLOUD_%s_HOP_KEY (or %s) is not the key NEXTGEN_CELL_HOP_SECRET derives for cell %s", upper, hopKeyVar, id)
	}
	return nil
}
