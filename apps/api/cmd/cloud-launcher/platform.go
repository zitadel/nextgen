package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"

	"github.com/zitadel/nextgen/cmd/server"
)

// One function per region (vercel.json): each cell's function serves its
// cell, and the lead's (NEXTGEN_PLATFORM_LEAD) also runs the control plane,
// beside the cell, in the same process (cmd/server's Beside). The lead is a
// setting, not a build: moving it to another region (after the control
// plane's database moved its writer there) is a change of the variable and
// a redeploy.
const (
	// platformLeadVar names the cell whose function runs the control plane.
	platformLeadVar = "NEXTGEN_PLATFORM_LEAD"
	// defaultPlatformLead is the lead when the deployment names none.
	defaultPlatformLead = "eu1"
	// launcherRoleVar=platform makes a launcher the control plane whatever
	// cell its build is stamped with: the process the lead's launcher starts.
	launcherRoleVar = "NEXTGEN_LAUNCHER_ROLE"
	platformRole    = "platform"
	// platformAloneRole: the lead's function of a deployment that has not
	// set the lead's cell up runs the control plane alone, as the server
	// did before cells.
	platformAloneRole = "platform-alone"
)

// isPlatformProcess reports whether this launcher is the control plane a
// lead's launcher started.
func isPlatformProcess() bool {
	role := strings.TrimSpace(os.Getenv(launcherRoleVar))
	return role == platformRole || role == platformAloneRole
}

// besideCell reports whether this launcher is the control plane a lead's
// launcher started beside its cell, sharing its function.
func besideCell() bool {
	return strings.TrimSpace(os.Getenv(launcherRoleVar)) == platformRole
}

// validLead is a cell id the lead can name: it becomes a path segment.
var validLead = regexp.MustCompile(`^[a-z][a-z0-9]{0,15}$`)

// checkLead refuses a lead that is no cell id.
func checkLead() error {
	if !validLead.MatchString(platformLead()) {
		return fmt.Errorf("%s=%q is not a cell id", platformLeadVar, platformLead())
	}
	return nil
}

// settleCell is applyCell, except that the lead's function of a deployment
// that has not set the lead's cell up becomes the control plane alone, as
// the server was before cells (a deployment without cells).
func settleCell() error {
	err := applyCell()
	if errors.Is(err, errCellNotProvisioned) && regional() && cellID() == platformLead() {
		fmt.Fprintf(os.Stderr, "launcher: cell %s is not set up and leads: running the control plane alone\n", cellID())
		if err = runAlone(); err == nil {
			err = applyCell()
		}
	}
	return err
}

// runAlone makes this launcher the control plane alone, when it is the
// lead's and the deployment has not set the lead's cell up.
func runAlone() error {
	if err := os.Setenv(platformLeadVar, platformLead()); err != nil {
		return err
	}
	return os.Setenv(launcherRoleVar, platformAloneRole)
}

// platformLead is the deployment's lead cell.
func platformLead() string {
	if v := strings.TrimSpace(os.Getenv(platformLeadVar)); v != "" {
		return v
	}
	return defaultPlatformLead
}

// regional reports whether this launcher is a cell's function of a
// deployment without a control plane of its own: a build stamped with its
// cell (vercel.json's cell services), not the control plane it starts.
func regional() bool {
	return strings.TrimSpace(buildCell) != "" && !isPlatformProcess()
}

// leadsPlatform reports whether this launcher's function also runs the
// control plane.
func leadsPlatform() bool {
	return regional() && cellID() == platformLead()
}

// platformEnv is the environment of the control plane a lead starts: the
// deployment's own, as the launcher found it (before applyCell pointed it
// at the cell's databases), with the role and extra set.
func platformEnv(base []string, extra ...string) []string {
	drop := map[string]bool{launcherRoleVar: true, platformLeadVar: true}
	for _, kv := range extra {
		k, _, _ := strings.Cut(kv, "=")
		drop[k] = true
	}
	env := make([]string, 0, len(base)+len(extra)+1)
	for _, kv := range base {
		if k, _, _ := strings.Cut(kv, "="); !drop[k] {
			env = append(env, kv)
		}
	}
	env = append(env, launcherRoleVar+"="+platformRole)
	return append(env, extra...)
}

// runPlatformStep runs a build step (migrate, seed) for the control plane's
// database, as the control plane's own process, before the cell's.
var runPlatformStep = func(base []string, args []string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(self, args...)
	cmd.Env = platformEnv(base, "NEXTGEN_SERVER_DATA_DIR="+platformDataDir(base))
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("control plane %s: %w", strings.Join(args, " "), err)
	}
	return nil
}

// platformBeside is the control plane a cell's function runs beside its
// cell: the control plane itself in the lead's function, its read side
// (prepareReader) in every other that has the region's copy of the control
// plane's database, nil where there is neither.
var platformBeside *server.Beside

// platformReadsVar says where a region's platform reads are answered:
// "lead" sends them all to the lead, as before a region answered any;
// anything else, or unset, answers them in the region from its copy.
const platformReadsVar = "NEXTGEN_PLATFORM_READS"

// platformCopyDSN is the region's copy of the control plane's database, as
// the deployment names it for this cell (applyCell), or "" when it names
// none or keeps platform reads on the lead.
func platformCopyDSN() string {
	if strings.EqualFold(strings.TrimSpace(os.Getenv(platformReadsVar)), "lead") {
		return ""
	}
	if v := os.Getenv("CLOUD_" + strings.ToUpper(cellID()) + "_PLATFORM_DSN"); v != "" {
		return v
	}
	return os.Getenv("NEXTGEN_CELL_PLATFORM_DSN")
}

// readsPlatform reports whether this launcher's function answers platform
// reads itself: a cell's function that is not the lead's and has the
// region's copy of the control plane's database.
func readsPlatform() bool {
	return regional() && cellID() != platformLead() && platformCopyDSN() != ""
}

// servingArgs reports whether the launcher was asked to serve, not to run a
// build step.
func servingArgs(args []string) bool {
	return len(args) == 0 || !slices.Contains([]string{"migrate", "seed", "drop-preview"}, args[0])
}

// prepareBeside renders the control plane's configuration as a server of
// its own would get it (the deployment's environment as it came, with the
// control plane's role and data directory), then puts the environment back
// for the cell's.
func prepareBeside(start []string) (*server.Beside, error) {
	defer setEnviron(start)
	setEnviron(platformEnv(start, "NEXTGEN_SERVER_DATA_DIR="+platformDataDir(start)))
	args, err := prepareServer(nil)
	if err != nil {
		return nil, err
	}
	i := slices.Index(args, "--config")
	if i < 0 || i+1 >= len(args) {
		return nil, fmt.Errorf("no configuration rendered for the control plane: %v", args)
	}
	fmt.Fprintf(os.Stderr, "launcher: cell %s leads: the control plane runs beside it in this process\n", platformLead())
	return &server.Beside{ConfigPath: args[i+1], Env: os.Environ()}, nil
}

// prepareReader renders the control plane's configuration for its read side
// in a region that is not the lead's: the deployment's environment as it
// came, as prepareBeside takes it, with the region's copy as its database.
// A preview's branch database is swapped in as for every database URL. The
// server starts nothing there that writes (cmd/server's Beside.Reader).
func prepareReader(start []string, copyDSN string) (*server.Beside, error) {
	defer setEnviron(start)
	setEnviron(platformEnv(start,
		"NEXTGEN_SERVER_DATA_DIR="+platformDataDir(start),
		databaseURLVar+"="+copyDSN,
	))
	args, err := prepareServer(nil)
	if err != nil {
		return nil, err
	}
	i := slices.Index(args, "--config")
	if i < 0 || i+1 >= len(args) {
		return nil, fmt.Errorf("no configuration rendered for the control plane's read side: %v", args)
	}
	fmt.Fprintf(os.Stderr, "launcher: cell %s answers platform reads from its region's copy; cell %s leads\n", cellID(), platformLead())
	return &server.Beside{ConfigPath: args[i+1], Env: os.Environ(), Reader: true}, nil
}

// setEnviron makes env the process's environment.
func setEnviron(env []string) {
	os.Clearenv()
	for _, kv := range env {
		if k, v, ok := strings.Cut(kv, "="); ok && k != "" {
			_ = os.Setenv(k, v)
		}
	}
}

// platformDataDir is the control plane's own data directory, beside the
// cell's: each process writes its config there.
func platformDataDir(base []string) string {
	dir := defaultDataDir
	for _, kv := range base {
		if v, ok := strings.CutPrefix(kv, "NEXTGEN_SERVER_DATA_DIR="); ok && strings.TrimSpace(v) != "" {
			dir = strings.TrimRight(strings.TrimSpace(v), "/")
		}
	}
	return dir + "-platform"
}
