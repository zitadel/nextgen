package main

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"

	"github.com/zitadel/nextgen/internal/cell"
)

// buildCell names the project cell this launcher serves (internal/cell), stamped in by build-launcher.sh from NEXTGEN_CELL: on
// Vercel every service of a project shares its environment, so the build is
// what tells them apart. Empty for the control plane, for every build outside
// the cloud, and for an image a container platform runs as any cell.
var buildCell string

// cellID is the cell this launcher serves: the stamped one, else
// NEXTGEN_CELL_ID at runtime, so one image serves every cell where each
// service has its own environment (Cloud Run).
func cellID() string {
	// The control plane a lead's launcher starts serves no cell.
	if isPlatformProcess() {
		return ""
	}
	if id := strings.TrimSpace(buildCell); id != "" {
		return id
	}
	return strings.TrimSpace(os.Getenv("NEXTGEN_CELL_ID"))
}

// applyCell points a cell build at its own databases: CLOUD_<CELL>_DATABASE_URL
// and CLOUD_<CELL>_MIGRATOR_DATABASE_URL replace the deployment's
// CLOUD_DATABASE_URL and CLOUD_MIGRATOR_DATABASE_URL for migrate, seed and
// serve alike, and the server learns it is that cell.
//
// A cell named at runtime may instead set CLOUD_DATABASE_URL and
// CLOUD_MIGRATOR_DATABASE_URL itself, its service's environment being its own.
func applyCell() error {
	id := cellID()
	if id == "" {
		return nil
	}
	upper := strings.ToUpper(id)
	if notProvisioned(id) {
		return errCellNotProvisioned
	}
	for target, source := range map[string]string{
		databaseURLVar:         "CLOUD_" + upper + "_DATABASE_URL",
		migratorDatabaseURLVar: "CLOUD_" + upper + "_MIGRATOR_DATABASE_URL",
	} {
		v := os.Getenv(source)
		if v == "" && buildCell == "" {
			continue
		}
		if v == "" {
			return fmt.Errorf("cell %s: %s is not set", id, source)
		}
		if err := os.Setenv(target, v); err != nil {
			return err
		}
	}
	// CLOUD_<CELL>_PLATFORM_DSN is the
	// cell's region's copy of the control plane's database, which the
	// services of one Vercel project cannot each name under the server's
	// own variable. A service with its own environment sets
	// NEXTGEN_CELL_PLATFORM_DSN directly.
	if v := os.Getenv("CLOUD_" + upper + "_PLATFORM_DSN"); v != "" {
		if err := os.Setenv("NEXTGEN_CELL_PLATFORM_DSN", v); err != nil {
			return err
		}
	}
	if err := applyRegionSecrets(id, upper); err != nil {
		return fmt.Errorf("cell %s: %w", id, err)
	}
	if err := os.Setenv("NEXTGEN_CELL_ID", id); err != nil {
		return err
	}
	// Each cell's function knows the lead, whose function runs the
	// control plane: the others send it what is the control plane's.
	if regional() {
		if err := checkLead(); err != nil {
			return err
		}
		if err := os.Setenv(platformLeadVar, platformLead()); err != nil {
			return err
		}
	}
	// A cell places no projects in other cells.
	return os.Unsetenv("NEXTGEN_CELLS")
}

// setCellDirectory names the database of the control plane's cell tables:
// its project directory, heartbeat and epoch (internal/cell). It is the
// deployment's database: the migrator URL for launcher migrate (which creates
// the tables) and the serving URL for the function. Nothing outside a cell
// deployment.
//
// A cell deployment also runs a transaction a writer change broke once more
// (NEXTGEN_POSTGRES_TRANSACTION_REPLAY, internal/storage/dialect/postgres):
// its databases switch writers across regions. The callbacks of the
// transactions it serves are meant to act only on the database; one that
// does more must not run under a cell deployment.
func setCellDirectory(dsn string) error {
	if cellID() == "" && os.Getenv("NEXTGEN_CELLS") == "" {
		return nil
	}
	if err := setDefault(transactionReplayVar, "on"); err != nil {
		return err
	}
	return os.Setenv("NEXTGEN_CELL_DIRECTORY_DSN", dsn)
}

// transactionReplayVar is postgres.TransactionReplayEnv.
const transactionReplayVar = "NEXTGEN_POSTGRES_TRANSACTION_REPLAY"

// errCellNotProvisioned: this build is a cell the deployment has not set up
// yet. All services of a Vercel project build on every push, so a cell added
// to vercel.json before its databases exist would fail every deployment.
var errCellNotProvisioned = errors.New("cell not provisioned")

// notProvisioned reports whether a stamped cell has neither database
// configured and the deployment's cell list (NEXTGEN_CELLS, which the
// control plane places projects by) does not name it: nothing can be in it,
// so its build skips migrate and seed and it answers 503. A cell the list
// names still fails without its databases, as before.
func notProvisioned(id string) bool {
	if strings.TrimSpace(buildCell) == "" {
		return false
	}
	upper := strings.ToUpper(id)
	if os.Getenv("CLOUD_"+upper+"_DATABASE_URL") != "" || os.Getenv("CLOUD_"+upper+"_MIGRATOR_DATABASE_URL") != "" {
		return false
	}
	var cells []string
	for _, c := range strings.Split(os.Getenv("NEXTGEN_CELLS"), ",") {
		cells = append(cells, strings.TrimSpace(c))
	}
	return !slices.Contains(cells, id)
}

// serveNotProvisioned answers every request of a cell that is not set up
// with 503 and the API's error envelope.
func serveNotProvisioned(id string) error {
	port := os.Getenv("PORT")
	if port == "" {
		port = defaultPort
	}
	// One function per region: this region's callers still reach the
	// control plane, through the lead's function.
	if regional() && checkLead() == nil {
		if err := os.Setenv(platformLeadVar, platformLead()); err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "launcher: sending everything to the control plane in %s's function\n", platformLead())
		return http.ListenAndServe(":"+port, cell.New(cell.FromEnv()).ForwardToPlatform())
	}
	body := cell.PublicErrorJSON("cell.not_provisioned", fmt.Sprintf("cell %s is not set up in this deployment", id))
	return http.ListenAndServe(":"+port, notProvisionedHandler(string(body)))
}

func notProvisionedHandler(body string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(body))
	})
}
