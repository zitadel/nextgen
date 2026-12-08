package main

import (
	"os/exec"
	"syscall"
)

// endWithParent stops the control plane when its launcher dies.
func endWithParent(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM}
}
