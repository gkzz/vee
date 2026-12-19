package staged

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// All copies of the staged reader share one budget. Git commands run serially.
type readBudget struct {
	deadline                        time.Time
	stdout, manifests, blob, stderr int
	usedOutput, usedManifests       int
}

func stagedBudget() *readBudget {
	return &readBudget{deadline: time.Now().Add(10 * time.Second), stdout: 64 << 20, manifests: 8 << 20, blob: 1 << 20, stderr: 64 << 10}
}

func (g gitReader) check(operation string) error {
	if err := g.ctx.Err(); err != nil {
		return fmt.Errorf("%s: %s: %w", g.phase, operation, err)
	}
	if !time.Now().Before(g.budget.deadline) {
		return fmt.Errorf("%s: %s: staged comparison exceeded 10s: %w", g.phase, operation, context.DeadlineExceeded)
	}
	return nil
}

type limitedOutput struct {
	data      strings.Builder
	remaining int
	resource  string
	limit     int
	cancel    context.CancelCauseFunc
}

func (w *limitedOutput) Write(p []byte) (int, error) {
	if len(p) > w.remaining {
		err := fmt.Errorf("%s limit of %d bytes exceeded", w.resource, w.limit)
		w.cancel(err)
		return 0, err
	}
	w.remaining -= len(p)
	return w.data.Write(p)
}

func (g gitReader) runBounded(ctx context.Context, cancel context.CancelCauseFunc, cmd *exec.Cmd, operation string) (string, error) {
	b := g.budget
	out := &limitedOutput{remaining: b.stdout - b.usedOutput, resource: "Git stdout", limit: b.stdout, cancel: cancel}
	if operation == "cat-file" {
		if b.blob < out.remaining {
			out.remaining, out.resource, out.limit = b.blob, "manifest blob", b.blob
		}
		if left := b.manifests - b.usedManifests; left < out.remaining {
			out.remaining, out.resource, out.limit = left, "combined manifest", b.manifests
		}
	}
	diag := &limitedOutput{remaining: b.stderr, resource: "Git stderr", limit: b.stderr, cancel: cancel}
	err := runWithPipeTimeout(cmd, out, diag)
	b.usedOutput += out.data.Len()
	if operation == "cat-file" {
		b.usedManifests += out.data.Len()
	}
	if failure := g.check("git " + operation); failure != nil {
		return "", failure
	}
	if cause := context.Cause(ctx); cause != nil {
		return "", fmt.Errorf("%s: git %s: %w", g.phase, operation, cause)
	}
	if err != nil {
		return "", fmt.Errorf("%s: git %s: %w: %s", g.phase, operation, err, diag.data.String())
	}
	return out.data.String(), nil
}

// Cmd.Wait hides ErrWaitDelay behind a nonzero exit status. Own the pipes so
// a stalled reader cannot turn a failed HEAD lookup into unborn-HEAD recovery.
func runWithPipeTimeout(cmd *exec.Cmd, out, diag *limitedOutput) error {
	stdout, stdoutWriter, err := os.Pipe()
	if err != nil {
		return err
	}
	defer stdout.Close()
	stderr, stderrWriter, err := os.Pipe()
	if err != nil {
		stdoutWriter.Close()
		return err
	}
	defer stderr.Close()
	cmd.Stdout, cmd.Stderr = stdoutWriter, stderrWriter

	var readers sync.WaitGroup
	drain := func(dst *limitedOutput, src *os.File) {
		if _, err := io.Copy(dst, src); err != nil && !errors.Is(err, os.ErrClosed) {
			dst.cancel(err)
		}
	}
	readers.Go(func() { drain(out, stdout) })
	readers.Go(func() { drain(diag, stderr) })
	isolateGit(cmd)
	runErr := cmd.Run()
	stdoutWriter.Close()
	stderrWriter.Close()

	// A helper can hold either pipe open after Git exits.
	const delay = 250 * time.Millisecond
	cleanupDone := make(chan struct{})
	timer := time.AfterFunc(delay, func() {
		_ = cmd.Cancel()
		stdout.Close()
		stderr.Close()
		close(cleanupDone)
	})
	readers.Wait()
	if !timer.Stop() {
		<-cleanupDone
		return fmt.Errorf("output pipes still open after %s: %w", delay, exec.ErrWaitDelay)
	}
	return runErr
}
