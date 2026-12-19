//go:build linux || darwin

package staged

import (
	"os"
	"os/exec"
	"syscall"
)

// Keep Git and its helpers in their own group so cancellation cannot signal vee.
func isolateGit(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		// The group can outlive its leader when a helper inherits an output pipe.
		if cmd.Process == nil {
			return os.ErrProcessDone
		}
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if err == syscall.ESRCH {
			return os.ErrProcessDone
		}
		if err != nil {
			return cmd.Process.Kill()
		}
		return nil
	}
}
