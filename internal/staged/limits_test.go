//go:build unix

package staged

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gkzz/vee/internal/custommanager"
	"github.com/gkzz/vee/internal/diff"
)

func fakeGit(t *testing.T, script string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte("#!/bin/sh\n"+script+"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestDiscoveryStderrLimit(t *testing.T) {
	fakeGit(t, "dd if=/dev/zero bs=65537 count=1 >&2 2>/dev/null; echo /")
	_, err := ReadChanges(t.Context(), diff.Options{}, nil)
	if err == nil || !strings.Contains(err.Error(), "stderr") {
		t.Fatalf("expected stderr overflow during discovery, got %v", err)
	}
}

func TestByteLimits(t *testing.T) {
	for _, resource := range []string{"stdout", "stderr", "manifest blob", "combined manifest"} {
		t.Run(resource, func(t *testing.T) {
			fakeGit(t, `printf '%s' "$DATA"; printf '%s' "$DIAG" >&2`)
			for _, n := range []int{3, 4, 5} {
				b := stagedBudget()
				switch resource {
				case "stdout":
					b.stdout = 6
				case "stderr":
					b.stderr = 4
				case "manifest blob":
					b.blob = 4
				case "combined manifest":
					b.manifests = 6
				}
				g := gitReader{ctx: t.Context(), budget: b, phase: "comparison"}
				t.Setenv("DATA", "ab")
				t.Setenv("DIAG", "ab")
				if _, err := g.readBlob("first"); err != nil {
					t.Fatal(err)
				}
				t.Setenv("DATA", strings.Repeat("x", n))
				t.Setenv("DIAG", strings.Repeat("y", n))
				got, err := g.readBlob("second")
				if n <= 4 {
					if err != nil || got != os.Getenv("DATA") {
						t.Fatalf("size %d: %q %v", n, got, err)
					}
				} else if got != "" || err == nil || !strings.Contains(err.Error(), resource) {
					t.Fatalf("expected %s overflow, got %q %v", resource, got, err)
				}
			}
		})
	}
}

func TestRevalidationSharesBudget(t *testing.T) {
	fakeGit(t, `case "$7" in
 rev-parse) printf a ;;
 ls-files) printf '100644 abc 0\tgo.mod\000' ;;
 esac`)
	b := stagedBudget()
	g := gitReader{ctx: t.Context(), budget: b, phase: "capture"}
	snap, err := g.capture()
	if err != nil {
		t.Fatal(err)
	}
	// A complete-looking index record followed by one excess byte must fail.
	b.stdout = 2 * b.usedOutput
	fakeGit(t, `case "$7" in
 rev-parse) printf a ;;
 ls-files) printf '100644 abc 0\tgo.mod\000x' ;;
 esac`)
	issue := (Changes{reader: g, snapshot: snap}).RevalidationIssue()
	for _, part := range []string{"snapshot_revalidation_failed", "ls-files", "stdout"} {
		if !strings.Contains(issue, part) {
			t.Fatal(issue)
		}
	}
}

func TestResourceFailureSkipsFallback(t *testing.T) {
	t.Chdir(t.TempDir())
	fakeGit(t, `echo "$7" >>calls; printf ab; exit 1`)
	b := stagedBudget()
	b.stdout = 1
	g := gitReader{ctx: t.Context(), budget: b, phase: "capture"}
	_, err := g.capture()
	calls, _ := os.ReadFile("calls")
	if err == nil || !strings.Contains(err.Error(), "stdout") || string(calls) != "rev-parse\n" {
		t.Fatalf("%v calls %q", err, calls)
	}
}

func TestStoppedGit(t *testing.T) {
	t.Run("held pipe after failed HEAD lookup", func(t *testing.T) {
		t.Chdir(t.TempDir())
		fakeGit(t, `echo "$7" >>calls
 if [ "$7" = rev-parse ]; then
   sleep 2 &
   exit 1
 fi
 exit 0`)
		g := gitReader{ctx: t.Context(), budget: stagedBudget(), phase: "capture"}
		start := time.Now()
		_, err := g.capture()
		calls, readErr := os.ReadFile("calls")
		if readErr != nil || string(calls) != "rev-parse\n" || !errors.Is(err, exec.ErrWaitDelay) || time.Since(start) > 1500*time.Millisecond {
			t.Fatalf("after %s: %v, calls %q (read error %v)", time.Since(start), err, calls, readErr)
		}
	})

	for _, mode := range []string{"timeout", "caller deadline", "cancel", "held pipe"} {
		t.Run(mode, func(t *testing.T) {
			b := stagedBudget()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			fakeGit(t, "exec sleep 4")
			want := context.DeadlineExceeded
			switch mode {
			case "timeout":
				b.deadline = time.Now().Add(100 * time.Millisecond)
			case "caller deadline":
				var stop context.CancelFunc
				ctx, stop = context.WithTimeout(ctx, 100*time.Millisecond)
				defer stop()
			case "cancel":
				timer := time.AfterFunc(100*time.Millisecond, cancel)
				defer timer.Stop()
				want = context.Canceled
			case "held pipe":
				fakeGit(t, "sleep 2 &\nexit 0")
				want = exec.ErrWaitDelay
			}
			start := time.Now()
			g := gitReader{ctx: ctx, budget: b, phase: "capture"}
			_, err := g.read("ls-files")
			if !errors.Is(err, want) || time.Since(start) > 1500*time.Millisecond {
				t.Fatalf("%s after %s: %v", mode, time.Since(start), err)
			}
		})
	}
}

func TestSkippedCustomInputsPreserveManifestBudget(t *testing.T) {
	fakeGit(t, `
case "$8:$9" in
  -s:large) echo 81 ;;
  -s:*) echo 64 ;;
  blob:v*) printf 'module m\nrequire example.org/lib %s\n' "$9" ;;
  blob:*) printf '%064d' 0 ;;
  *) exit 1 ;;
esac`)
	managers, err := custommanager.Compile([]custommanager.Rule{{
		Name: "tool", CustomType: "regex", FilePattern: "^tool[12]$", MatchPattern: "v(?P<version>[0-9]+)",
	}})
	if err != nil {
		t.Fatal(err)
	}
	before := diff.Inventory{
		"tool1":  {ID: "first", Regular: true},
		"tool2":  {ID: "second", Regular: true},
		"go.mod": {ID: "v1.0.0", Regular: true},
	}
	after := diff.Inventory{
		"tool1":  {ID: "large", Regular: true},
		"tool2":  {ID: "third", Regular: true},
		"go.mod": {ID: "v1.1.0", Regular: true},
	}
	b := stagedBudget()
	b.blob, b.manifests, b.usedManifests = 80, 160, 40
	g := gitReader{ctx: t.Context(), budget: b, phase: "comparison"}
	plan := diff.Prepare(diff.Options{CustomManagers: managers})
	paths := []string{"tool1", "tool2", "go.mod"}
	got, err := plan.CompareWithPreflight(before, after, paths, g.readBlob, g.customBlobsFit)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range paths[:2] {
		if gaps := got.ComparisonIssues[path]; len(gaps) != 1 || !strings.Contains(gaps[0].Message, "input limit exceeded") {
			t.Fatalf("%s: unexpected issues %v", path, gaps)
		}
	}
	if len(got.Requirements) != 1 || len(got.Custom) != 0 {
		t.Fatalf("unexpected changes %+v", got)
	}
}
