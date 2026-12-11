//go:build unix

package github

import (
	"os"
	"os/exec"
	"syscall"
)

func setGHCancellation(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		// gh can block on a helper such as the macOS Keychain executable.
		// Signal its group so the helper stops along with gh.
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if err == syscall.ESRCH {
			return os.ErrProcessDone
		}
		return err
	}
}
