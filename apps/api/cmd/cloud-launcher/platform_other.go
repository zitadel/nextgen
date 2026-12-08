//go:build !linux

package main

import (
	"os"
	"os/exec"
)

// spawn starts the control plane and returns what waits for it to end. Only
// Linux, where the cloud runs, ties a child's life to its parent's; elsewhere
// the control plane outlives a killed launcher.
func spawn(self string, env []string) (func() error, error) {
	cmd := exec.Command(self)
	cmd.Env = env
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return cmd.Wait, nil
}
