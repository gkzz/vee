//go:build unix

package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"
)

const showStdinInterruptHelperEnv = "VEE_TEST_SHOW_STDIN_INTERRUPT_HELPER"

func TestShowStdinInterrupt(t *testing.T) {
	if os.Getenv(showStdinInterruptHelperEnv) == "1" {
		os.Exit(run([]string{"show", "-"}))
	}

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestShowStdinInterrupt$")
	cmd.Env = append(os.Environ(), showStdinInterruptHelperEnv+"=1")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}

	// Write more than the pipe can buffer, then leave it open. The child
	// must have started reading before we interrupt it. The context also
	// bounds the write if the child stops reading.
	_, writeErr := stdin.Write(bytes.Repeat([]byte{' '}, 8<<20))
	if writeErr == nil {
		err = cmd.Process.Signal(os.Interrupt)
	}
	if writeErr != nil || err != nil {
		cancel()
	}
	waitErr := cmd.Wait()
	if writeErr != nil {
		t.Fatalf("write stdin: %v", writeErr)
	}
	if err != nil {
		t.Fatalf("send SIGINT: %v", err)
	}
	exitErr, ok := waitErr.(*exec.ExitError)
	if !ok {
		t.Fatalf("child wait error = %v, want SIGINT", waitErr)
	}
	status, ok := exitErr.Sys().(syscall.WaitStatus)
	if !ok || !status.Signaled() || status.Signal() != syscall.SIGINT {
		t.Fatalf("child wait status = %v, want SIGINT", exitErr.Sys())
	}
}
