//go:build linux || darwin

package staged

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestGitHelperCleanup(t *testing.T) {
	for _, mode := range []string{"held pipe", "overflow", "cancellation"} {
		t.Run(mode, func(t *testing.T) {
			t.Chdir(t.TempDir())
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			b := stagedBudget()
			b.stdout = 1
			script := "sleep 5 &\necho $! >helper.pid\n"
			switch mode {
			case "held pipe":
				script += "exit 1"
			case "overflow":
				script += "printf xx; wait"
			case "cancellation":
				script += "wait"
				timer := time.AfterFunc(200*time.Millisecond, cancel)
				defer timer.Stop()
			}
			fakeGit(t, script)
			g := gitReader{ctx: ctx, budget: b, phase: "capture"}
			if _, err := g.read("ls-files"); err == nil {
				t.Fatal("expected Git failure")
			}
			data, err := os.ReadFile("helper.pid")
			if err != nil {
				t.Fatal(err)
			}
			pid := strings.TrimSpace(string(data))
			// The system may take time to reap an orphan after it stops.
			until := time.Now().Add(500 * time.Millisecond)
			for {
				state, err := exec.Command("ps", "-o", "stat=", "-p", pid).Output()
				if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() == 1 && len(state) == 0 {
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				if strings.HasPrefix(strings.TrimSpace(string(state)), "Z") {
					return
				}
				if time.Now().After(until) {
					t.Fatalf("Git helper %s still running (%s)", pid, state)
				}
				time.Sleep(10 * time.Millisecond)
			}
		})
	}
}
