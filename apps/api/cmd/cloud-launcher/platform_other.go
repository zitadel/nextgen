//go:build !linux

package main

import "os/exec"

// endWithParent: only Linux, where the cloud runs, can tie a child's life to
// its parent's; elsewhere the control plane outlives a killed launcher.
func endWithParent(*exec.Cmd) {}
