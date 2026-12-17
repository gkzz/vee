//go:build unix

package github

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gkzz/vee/internal/testutil"
)

func TestAuthenticatedClientCancellationStopsGHDescendants(t *testing.T) {
	t.Setenv("GH_TOKEN", "")
	t.Setenv("GITHUB_TOKEN", "")
	tempDir := t.TempDir()
	startedPath := filepath.Join(tempDir, "helper-started")
	finishedPath := filepath.Join(tempDir, "helper-finished")
	payload, err := json.Marshal(struct {
		Marker  string `json:"marker"`
		Started string `json:"started"`
	}{finishedPath, startedPath})
	if err != nil {
		t.Fatal(err)
	}
	testutil.InstallFakeGH(t, "descendant-wait", string(payload))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	result := make(chan error, 1)
	go func() {
		_, err := NewClient(Authenticated, "").credentials(ctx)
		result <- err
	}()

	waitForFile(t, startedPath, 2*time.Second)
	cancel()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("credential lookup error = %v, want context.Canceled", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("credential lookup did not return after cancellation")
	}

	time.Sleep(650 * time.Millisecond)
	if _, err := os.Stat(finishedPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("helper completed a side effect after cancellation, stat error = %v", err)
	}
}

func waitForFile(t *testing.T, path string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); err == nil {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", filepath.Base(path))
}
