package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"
)

// spawn starts the control plane and returns what waits for it to end. It
// stops with its launcher (the parent-death signal). Function sandboxes
// refuse some ways to start a process with EPERM (os/exec asks for a pidfd,
// which can mean clone3): spawn then forks plainly, without a pidfd, first
// with the parent-death signal and then without.
func spawn(self string, env []string) (func() error, error) {
	cmd := exec.Command(self)
	cmd.Env = env
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM}
	err := cmd.Start()
	if err == nil {
		return cmd.Wait, nil
	}
	if !errors.Is(err, syscall.EPERM) {
		return nil, err
	}
	for i, sys := range []*syscall.SysProcAttr{{Pdeathsig: syscall.SIGTERM}, nil} {
		pid, ferr := syscall.ForkExec(self, []string{self}, &syscall.ProcAttr{Env: env, Files: []uintptr{0, 1, 2}, Sys: sys})
		if ferr == nil {
			fmt.Fprintf(os.Stderr, "launcher: os/exec could not start the control plane (%v); a plain fork did (parent-death signal: %t)\n", err, i == 0)
			return func() error { return waitPid(pid) }, nil
		}
		err = errors.Join(err, ferr)
	}
	return nil, err
}

// waitPid waits for the process pid started and says how it ended.
func waitPid(pid int) error {
	var status syscall.WaitStatus
	for {
		_, err := syscall.Wait4(pid, &status, 0, nil)
		if errors.Is(err, syscall.EINTR) {
			continue
		}
		if err != nil {
			return err
		}
		break
	}
	if status.Exited() && status.ExitStatus() == 0 {
		return nil
	}
	if status.Signaled() {
		return fmt.Errorf("signal: %v", status.Signal())
	}
	return fmt.Errorf("exit status %d", status.ExitStatus())
}
