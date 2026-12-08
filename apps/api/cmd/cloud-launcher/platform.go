package main

import (
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// One function per region (vercel.json): each cell's function serves its
// cell, and the lead's (NEXTGEN_PLATFORM_LEAD) also runs the control plane,
// beside the cell, as a second process of the same launcher. The lead is a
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
	// platformLocalURLVar is where the lead's cell reaches the control plane
	// beside it (cell.Config.LocalPlatform).
	platformLocalURLVar = "NEXTGEN_PLATFORM_LOCAL_URL"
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
	drop := map[string]bool{launcherRoleVar: true, platformLocalURLVar: true, platformLeadVar: true}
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

// startPlatform starts the control plane beside the lead's cell, on a
// loopback port, and tells the cell where it is. A control plane that stops
// is started again on the same port, waiting longer each time it stops soon
// after starting; the cell keeps serving its own traffic meanwhile and
// answers the control plane's with 502 until it is back.
var startPlatform = func(base []string) error {
	port, err := freeLoopbackPort()
	if err != nil {
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	env := platformEnv(base, "PORT="+port, "NEXTGEN_SERVER_DATA_DIR="+platformDataDir(base))
	start := func() (*exec.Cmd, error) {
		cmd := exec.Command(self)
		cmd.Env = env
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		endWithParent(cmd)
		return cmd, cmd.Start()
	}
	cmd, err := start()
	if err != nil {
		return fmt.Errorf("start the control plane: %w", err)
	}
	go keepPlatform(cmd, start)
	fmt.Fprintf(os.Stderr, "launcher: cell %s leads: the control plane runs beside it on 127.0.0.1:%s\n", cellID(), port)
	return os.Setenv(platformLocalURLVar, "http://127.0.0.1:"+port)
}

// keepPlatform waits for the control plane and starts it again when it
// stops: after 1 s, doubling up to 30 s while it keeps stopping within a
// minute of its start.
func keepPlatform(cmd *exec.Cmd, start func() (*exec.Cmd, error)) {
	backoff := time.Second
	for {
		started := time.Now()
		err := cmd.Wait()
		if time.Since(started) > time.Minute {
			backoff = time.Second
		}
		fmt.Fprintf(os.Stderr, "launcher: the control plane beside this cell stopped (%v); starting it again in %s\n", err, backoff)
		time.Sleep(backoff)
		backoff = min(backoff*2, 30*time.Second)
		for {
			next, err := start()
			if err == nil {
				cmd = next
				break
			}
			fmt.Fprintf(os.Stderr, "launcher: start the control plane: %v; trying again in %s\n", err, backoff)
			time.Sleep(backoff)
			backoff = min(backoff*2, 30*time.Second)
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

// freeLoopbackPort is a loopback port nothing listens on now.
func freeLoopbackPort() (string, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	defer l.Close()
	return strconv.Itoa(l.Addr().(*net.TCPAddr).Port), nil
}
