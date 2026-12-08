package main

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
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
	// platformLocalURLVar is where the lead's cell reaches the control plane
	// beside it (cell.Config.LocalPlatform).
	platformLocalURLVar = "NEXTGEN_PLATFORM_LOCAL_URL"
)

// isPlatformProcess reports whether this launcher is the control plane a
// lead's launcher started.
func isPlatformProcess() bool {
	return strings.TrimSpace(os.Getenv(launcherRoleVar)) == platformRole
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
	drop := map[string]bool{launcherRoleVar: true, platformLocalURLVar: true}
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
	cmd.Env = platformEnv(base)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("control plane %s: %w", strings.Join(args, " "), err)
	}
	return nil
}

// startPlatform starts the control plane beside the lead's cell, on a
// loopback port, and tells the cell where it is. The function ends with it:
// a control plane that stops takes its function down, which the platform
// starts again.
var startPlatform = func(base []string) error {
	port, err := freeLoopbackPort()
	if err != nil {
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(self)
	cmd.Env = platformEnv(base, "PORT="+port)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	endWithParent(cmd)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start the control plane: %w", err)
	}
	go func() {
		err := cmd.Wait()
		fmt.Fprintln(os.Stderr, "launcher: the control plane beside this cell stopped:", err)
		os.Exit(1)
	}()
	fmt.Fprintf(os.Stderr, "launcher: cell %s leads: the control plane runs beside it on 127.0.0.1:%s\n", cellID(), port)
	return os.Setenv(platformLocalURLVar, "http://127.0.0.1:"+port)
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
