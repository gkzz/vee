//go:build !unix

package github

import "os/exec"

// Keep CommandContext's direct-process cancellation on non-Unix systems.
func setGHCancellation(*exec.Cmd) {}
