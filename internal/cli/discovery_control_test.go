//go:build unix

package cli

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gkzz/vee/internal/report"
)

// Use the same generated histories for a production comparison. Measure
// command and record counts separately to avoid timing the shell wrapper.
func TestDiscoveryProductionControl(t *testing.T) {
	if os.Getenv("VEE_DISCOVERY_CONTROL") != "1" {
		t.Skip("set VEE_DISCOVERY_CONTROL=1 to run the production control")
	}
	for _, workload := range discoveryWorkloads() {
		t.Run(strings.ReplaceAll(workload.name, " ", "_"), func(t *testing.T) {
			repo := makeDiscoveryRepository(t, workload)
			t.Chdir(repo.dir)
			realGit, err := exec.LookPath("git")
			if err != nil {
				t.Fatal(err)
			}
			metricsDir := t.TempDir()
			callLog := filepath.Join(metricsDir, "calls")
			rowLog := filepath.Join(metricsDir, "rows")
			blobLog := filepath.Join(metricsDir, "blobs")
			beforeIndex, err := os.ReadFile(filepath.Join(repo.dir, ".git", "index"))
			if err != nil {
				t.Fatal(err)
			}
			beforeStatus := discoveryControlStatus(t, realGit, repo.dir)
			type sample struct {
				elapsed time.Duration
				calls   int
				rows    int
				blobs   int
			}
			samples := make([]sample, 0, 15)
			for range 15 {
				runtime.GC()
				started := time.Now()
				var out, diag strings.Builder
				code := Run(context.Background(), []string{"diff", repo.base + "..." + repo.target, "--mise-lock-expanded", "--json"}, &out, &diag)
				elapsed := time.Since(started)
				reportValue, parseErr := report.ReadJSON([]byte(out.String()))
				if parseErr != nil || reportValue.SchemaVersion != 3 || (code != 0 && code != 1) {
					t.Fatalf("production diff failed: exit=%d report=%q stderr=%q parse=%v", code, out.String(), diag.String(), parseErr)
				}
				samples = append(samples, sample{elapsed: elapsed})
			}
			slices.SortFunc(samples, func(a, b sample) int {
				if a.elapsed < b.elapsed {
					return -1
				}
				if a.elapsed > b.elapsed {
					return 1
				}
				return 0
			})
			median := samples[len(samples)/2]

			// Count subprocesses and records in one separate run. The wrapper is
			// deliberately absent from all 15 timing samples.
			wrapperDir := filepath.Join(metricsDir, "bin")
			if err := os.Mkdir(wrapperDir, 0700); err != nil {
				t.Fatal(err)
			}
			wrapper := "#!/bin/sh\n" +
				"printf '%s\\n' \"$*\" >> \"$VEE_GIT_CALL_LOG\"\n" +
				"case \" $* \" in *' ls-tree '*)\n" +
				" out=$(mktemp) || exit 1\n" +
				" \"$VEE_REAL_GIT\" \"$@\" >\"$out\"\n rc=$?\n" +
				" tr -cd '\\000' <\"$out\" | wc -c >> \"$VEE_GIT_ROW_LOG\"\n" +
				" cat \"$out\"; rm -f \"$out\"; exit $rc ;;\n" +
				"esac\n" +
				"case \" $* \" in *' cat-file blob '*) printf '1\\n' >> \"$VEE_GIT_BLOB_LOG\" ;; esac\n" +
				"exec \"$VEE_REAL_GIT\" \"$@\"\n"
			wrapperPath := filepath.Join(wrapperDir, "git")
			if err := os.WriteFile(wrapperPath, []byte(wrapper), 0700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("VEE_REAL_GIT", realGit)
			t.Setenv("VEE_GIT_CALL_LOG", callLog)
			t.Setenv("VEE_GIT_ROW_LOG", rowLog)
			t.Setenv("VEE_GIT_BLOB_LOG", blobLog)
			t.Setenv("PATH", wrapperDir+string(os.PathListSeparator)+os.Getenv("PATH"))
			for _, file := range []string{callLog, rowLog, blobLog} {
				if err := os.WriteFile(file, nil, 0600); err != nil {
					t.Fatal(err)
				}
			}
			var out, diag strings.Builder
			code := Run(context.Background(), []string{"diff", repo.base + "..." + repo.target, "--mise-lock-expanded", "--json"}, &out, &diag)
			reportValue, parseErr := report.ReadJSON([]byte(out.String()))
			if parseErr != nil || reportValue.SchemaVersion != 3 || (code != 0 && code != 1) {
				t.Fatalf("counting run failed: exit=%d report=%q stderr=%q parse=%v", code, out.String(), diag.String(), parseErr)
			}
			median.calls, err = discoveryControlLines(callLog)
			if err != nil {
				t.Fatal(err)
			}
			median.rows, err = discoveryControlSum(rowLog)
			if err != nil {
				t.Fatal(err)
			}
			median.blobs, err = discoveryControlSum(blobLog)
			if err != nil {
				t.Fatal(err)
			}
			if median.rows != 32+4*workload.generatedPairs {
				t.Fatalf("unexpected inventory size %d", median.rows)
			}
			t.Logf("CONTROL workload=%q timing_iterations=15 median=%s uninstrumented=true count_runs=1 git_calls=%d ls_tree_rows=%d cat_file_blobs=%d", workload.name, median.elapsed, median.calls, median.rows, median.blobs)

			afterIndex, err := os.ReadFile(filepath.Join(repo.dir, ".git", "index"))
			if err != nil {
				t.Fatal(err)
			}
			afterStatus := discoveryControlStatus(t, realGit, repo.dir)
			if !slices.Equal(beforeIndex, afterIndex) || beforeStatus != afterStatus {
				t.Fatalf("comparison mutated repository state: index_equal=%t before_status=%q after_status=%q", slices.Equal(beforeIndex, afterIndex), beforeStatus, afterStatus)
			}
		})
	}
}

func discoveryControlStatus(t *testing.T, realGit, dir string) string {
	t.Helper()
	cmd := exec.Command(realGit, "-C", dir, "-c", "core.hooksPath=/dev/null", "status", "--porcelain=v1")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git status: %v", err)
	}
	return string(out)
}

func discoveryControlLines(file string) (int, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return 0, err
	}
	if len(data) == 0 {
		return 0, nil
	}
	return strings.Count(string(data), "\n"), nil
}

func discoveryControlSum(file string) (int, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return 0, err
	}
	total := 0
	for _, line := range strings.Fields(string(data)) {
		value, err := strconv.Atoi(line)
		if err != nil {
			return 0, err
		}
		total += value
	}
	return total, nil
}
