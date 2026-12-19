//go:build !linux && !darwin

package staged

import "os/exec"

// Keep CommandContext's direct process cancellation on other platforms.
func isolateGit(cmd *exec.Cmd) {}
