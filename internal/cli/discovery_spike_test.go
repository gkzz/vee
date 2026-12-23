package cli

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path"
	"runtime"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"
)

// This test-only prototype compares three discovery strategies on identical
// committed Git snapshots. It does not participate in vee's production path.
func TestDiscoverySpikePrototype(t *testing.T) {
	if os.Getenv("VEE_DISCOVERY_SPIKE") != "1" {
		t.Skip("set VEE_DISCOVERY_SPIKE=1 to run the discovery experiment")
	}
	for _, workload := range discoveryWorkloads() {

		t.Run(strings.ReplaceAll(workload.name, " ", "_"), func(t *testing.T) {
			repo := makeDiscoveryRepository(t, workload)
			results := make([]discoveryMeasurement, 0, 3)
			for _, strategy := range []string{"known-pairs", "changed-paths", "full-inventory"} {
				measurements := make([]discoveryMeasurement, 0, 15)
				for range 15 {
					measurements = append(measurements, runDiscoveryStrategy(repo, strategy))
				}
				slices.SortFunc(measurements, func(a, b discoveryMeasurement) int {
					if a.elapsed < b.elapsed {
						return -1
					}
					if a.elapsed > b.elapsed {
						return 1
					}
					return 0
				})
				median := measurements[len(measurements)/2]
				results = append(results, median)
			}
			for _, measurement := range results {
				t.Logf("RESULT workload=%q strategy=%s median=%s git_calls=%d files=%d blobs=%d alloc_bytes=%d pairs=%q", workload.name, measurement.strategy, measurement.elapsed, measurement.gitCalls, measurement.files, measurement.blobs, measurement.allocBytes, strings.Join(measurement.pairs, ";"))
			}
			if got, want := results[1].pairs, results[2].pairs; !slices.Equal(got, want) {
				t.Errorf("changed-paths and full-inventory disagree: changed-paths=%q full-inventory=%q", got, want)
			}
			if workload.name == "single changed lockfile" {
				want := ".config/mise/config.toml -> .config/mise/mise.lock"
				for _, measurement := range results {
					if !slices.Contains(measurement.pairs, want) {
						t.Errorf("%s missed the existing fixed pair %q: %q", measurement.strategy, want, measurement.pairs)
					}
				}
			}
			if workload.name == "multiple independent pairs" {
				for _, measurement := range results {
					if measurement.strategy == "known-pairs" {
						continue
					}
					for _, want := range []string{
						"AMBIGUOUS mise.lock <- .mise.toml, mise.toml",
						"packages/api/mise.toml -> packages/api/mise.lock",
						"packages/web/mise.toml -> packages/web/mise.lock",
						"mise.production.toml -> mise.production.lock",
						"ORPHAN orphan/mise.lock",
					} {
						if !slices.Contains(measurement.pairs, want) {
							t.Errorf("%s missed expected candidate %q: %q", measurement.strategy, want, measurement.pairs)
						}
					}
				}
			}
			if workload.name == "many manifests with few changes" {
				want := []string{
					"packages/pkg-0000/mise.toml -> packages/pkg-0000/mise.lock",
					"packages/pkg-1499/mise.toml -> packages/pkg-1499/mise.lock",
				}
				for _, measurement := range results[1:] {
					if !slices.Equal(measurement.pairs, want) {
						t.Errorf("%s returned unexpected Sparse candidates: got=%q want=%q", measurement.strategy, measurement.pairs, want)
					}
				}
			}
		})
	}
}

func TestMakeDiscoveryRepositoryIgnoresGitIndexEnvironment(t *testing.T) {
	indexRepo := testAddedRepository(t)
	indexFile := path.Join(indexRepo, ".git", "index")
	before, err := os.ReadFile(indexFile)
	if err != nil {
		t.Fatal(err)
	}

	t.Setenv("GIT_INDEX_FILE", indexFile)
	makeDiscoveryRepository(t, discoveryWorkload{name: "index isolation", changes: []string{".config/mise/mise.lock"}})
	after, err := os.ReadFile(indexFile)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(after, before) {
		t.Fatal("discovery fixture changed the caller's Git index")
	}
}

type discoveryWorkload struct {
	name           string
	generatedPairs int
	changes        []string
}

type discoveryRepo struct {
	dir, base, target string
}

type discoveryMeasurement struct {
	strategy   string
	elapsed    time.Duration
	gitCalls   int
	files      int
	blobs      int
	allocBytes uint64
	pairs      []string
}

func makeDiscoveryRepository(t *testing.T, workload discoveryWorkload) discoveryRepo {
	t.Helper()
	isolateTestGit(t)
	dir := t.TempDir()
	callGit := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "core.hooksPath=/dev/null"}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	callGit("init", "-q")
	files := map[string]string{
		"mise.toml":                "[tools]\nnode='22'\n",
		".mise.toml":               "[tools]\npython='3.12'\n",
		"mise.lock":                "lockfile_version=4\n",
		".config/mise/config.toml": "[tools]\nnode='22'\n",
		".config/mise/mise.lock":   "lockfile_version=4\n",
		"packages/api/mise.toml":   "[tools]\nnode='22'\n",
		"packages/api/mise.lock":   "lockfile_version=4\n",
		"packages/web/mise.toml":   "[tools]\nnode='22'\n",
		"packages/web/mise.lock":   "lockfile_version=4\n",
		"mise.production.toml":     "[tools]\nnode='22'\n",
		"mise.production.lock":     "lockfile_version=4\n",
		".config/mise.toml":        "[tools]\nnode='22'\n",
		".mise/config.toml":        "[tools]\nnode='22'\n",
		"mise/config.toml":         "[tools]\nnode='22'\n",
		"orphan/mise.lock":         "lockfile_version=4\n",
		"unrelated.txt":            strings.Repeat("unrelated content\n", 8),
	}
	for i := range workload.generatedPairs {
		base := fmt.Sprintf("packages/pkg-%04d", i)
		files[path.Join(base, "mise.toml")] = "[tools]\nnode='22'\n"
		files[path.Join(base, "mise.lock")] = "lockfile_version=4\n"
	}
	writeDiscoveryFiles(t, dir, files)
	callGit("add", "-A")
	callGit("commit", "-qm", "base")
	base := callGit("rev-parse", "HEAD")
	for _, name := range workload.changes {
		contents, ok := files[name]
		if !ok {
			t.Fatalf("fixture change %q is not tracked", name)
		}
		if strings.HasSuffix(name, ".toml") {
			contents += "# target change\n"
		} else {
			contents += "# target lock change\n"
		}
		files[name] = contents
	}
	writeDiscoveryFiles(t, dir, files)
	callGit("add", "-A")
	callGit("commit", "-qm", "target")
	target := callGit("rev-parse", "HEAD")
	// These must not enter any committed-snapshot strategy.
	if err := os.WriteFile(path.Join(dir, "untracked.txt"), []byte("untracked"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path.Join(dir, "unrelated.txt"), []byte("dirty worktree"), 0600); err != nil {
		t.Fatal(err)
	}
	status := callGit("status", "--porcelain")
	if !strings.Contains(status, "?? untracked.txt") || !strings.Contains(status, "M unrelated.txt") {
		t.Fatalf("expected untracked and dirty worktree controls, got %q", status)
	}
	return discoveryRepo{dir: dir, base: base, target: target}
}

func writeDiscoveryFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, contents := range files {
		full := path.Join(dir, name)
		if err := os.MkdirAll(path.Dir(full), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func runDiscoveryStrategy(repo discoveryRepo, strategy string) discoveryMeasurement {
	measurement := discoveryMeasurement{strategy: strategy}
	var before runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	started := time.Now()
	call := func(args ...string) []byte {
		measurement.gitCalls++
		cmd := exec.Command("git", append([]string{"-C", repo.dir, "-c", "core.hooksPath=/dev/null"}, args...)...)
		out, err := cmd.Output()
		if err != nil {
			panic(fmt.Sprintf("git %v: %v", args, err))
		}
		return out
	}
	changedRaw := call("diff", "--name-only", "-z", "--no-renames", repo.base, repo.target, "--")
	changed := strings.Split(strings.TrimSuffix(string(changedRaw), "\x00"), "\x00")
	var candidates map[string]bool
	switch strategy {
	case "known-pairs":
		candidates = make(map[string]bool)
		known := map[string]string{
			"mise.toml": "mise.lock", ".mise.toml": "mise.lock",
			".config/mise/config.toml": ".config/mise/mise.lock",
		}
		for _, name := range changed {
			if lock, ok := known[name]; ok {
				candidates[name], candidates[lock] = true, true
			}
			for manifest, lock := range known {
				if name == lock || known[name] == lock {
					candidates[manifest], candidates[lock] = true, true
				}
			}
		}
	case "changed-paths":
		candidates = make(map[string]bool)
		for _, name := range changed {
			for _, pair := range conventionPairCandidates(name) {
				candidates[pair[0]], candidates[pair[1]] = true, true
			}
			if path.Base(name) == "mise.toml" || path.Base(name) == ".mise.toml" {
				candidates[path.Join(path.Dir(name), "mise.toml")] = true
				candidates[path.Join(path.Dir(name), ".mise.toml")] = true
			}
		}
	case "full-inventory":
		candidates = make(map[string]bool)
		inventory := make(map[string]bool)
		for _, revision := range []string{repo.base, repo.target} {
			raw := call("ls-tree", "-r", "--name-only", "-z", revision)
			entries := strings.Split(strings.TrimSuffix(string(raw), "\x00"), "\x00")
			measurement.files += len(entries)
			for _, name := range entries {
				if isSpikeManifest(name) || isSpikeLock(name) {
					inventory[name] = true
				}
			}
		}
		for _, name := range changed {
			for _, pair := range conventionPairCandidates(name) {
				if inventory[pair[0]] {
					candidates[pair[0]] = true
				}
				if inventory[pair[1]] {
					candidates[pair[1]] = true
				}
			}
			if path.Base(name) == "mise.toml" || path.Base(name) == ".mise.toml" {
				for _, variant := range []string{
					path.Join(path.Dir(name), "mise.toml"),
					path.Join(path.Dir(name), ".mise.toml"),
				} {
					if inventory[variant] {
						candidates[variant] = true
					}
				}
			}
		}
	default:
		panic("unknown strategy " + strategy)
	}
	if strategy != "full-inventory" {
		candidates = existingSnapshotPaths(repo, candidates, &measurement)
	}
	for _, revision := range []string{repo.base, repo.target} {
		var specs []string
		for name := range candidates {
			specs = append(specs, revision+":"+name)
		}
		slices.Sort(specs)
		if len(specs) > 0 {
			input := strings.Join(specs, "\n") + "\n"
			cmd := exec.Command("git", "-C", repo.dir, "cat-file", "--batch")
			cmd.Stdin = strings.NewReader(input)
			out, err := cmd.Output()
			measurement.gitCalls++
			if err != nil {
				panic(fmt.Sprintf("git cat-file --batch: %v", err))
			}
			// Generated fixture bodies never contain this header marker.
			measurement.blobs += bytes.Count(out, []byte(" blob "))
		}
	}
	changedSet := make(map[string]bool, len(changed))
	for _, name := range changed {
		changedSet[name] = true
	}
	measurement.pairs = associateSpikePairs(candidates, changedSet)
	measurement.elapsed = time.Since(started)
	var after runtime.MemStats
	runtime.ReadMemStats(&after)
	measurement.allocBytes = after.TotalAlloc - before.TotalAlloc
	return measurement
}

func existingSnapshotPaths(repo discoveryRepo, candidates map[string]bool, measurement *discoveryMeasurement) map[string]bool {
	present := make(map[string]bool)
	for _, revision := range []string{repo.base, repo.target} {
		var specs []string
		for name := range candidates {
			specs = append(specs, revision+":"+name)
		}
		slices.Sort(specs)
		if len(specs) == 0 {
			continue
		}
		cmd := exec.Command("git", "-C", repo.dir, "cat-file", "--batch-check")
		cmd.Stdin = strings.NewReader(strings.Join(specs, "\n") + "\n")
		out, err := cmd.Output()
		measurement.gitCalls++
		if err != nil {
			panic(fmt.Sprintf("git cat-file --batch-check failed: %v", err))
		}
		lines := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
		for i, line := range lines {
			fields := strings.Fields(line)
			if len(fields) >= 2 && fields[1] == "blob" {
				_, name, _ := strings.Cut(specs[i], ":")
				present[name] = true
				measurement.files++
			}
		}
	}
	return present
}

func conventionPairCandidates(changed string) [][2]string {
	base := path.Base(changed)
	dir := path.Dir(changed)
	if base == "config.toml" && dir == ".config/mise" {
		return [][2]string{{changed, ".config/mise/mise.lock"}}
	}
	if base == "mise.lock" && dir == ".config/mise" {
		return [][2]string{{".config/mise/config.toml", changed}}
	}
	if strings.HasSuffix(base, ".toml") && (base == "mise.toml" || base == ".mise.toml" || strings.HasPrefix(base, "mise.")) {
		if base == ".mise.toml" {
			return [][2]string{{changed, path.Join(dir, "mise.lock")}}
		}
		stem := strings.TrimSuffix(base, ".toml")
		return [][2]string{{changed, path.Join(dir, stem+".lock")}}
	}
	if strings.HasSuffix(base, ".lock") && (base == "mise.lock" || strings.HasPrefix(base, "mise.")) {
		stem := strings.TrimSuffix(base, ".lock")
		return [][2]string{{path.Join(dir, stem+".toml"), changed}, {path.Join(dir, "."+stem+".toml"), changed}}
	}
	return nil
}

func isSpikeManifest(name string) bool {
	base := path.Base(name)
	return base == "mise.toml" || base == ".mise.toml" || strings.HasPrefix(base, "mise.") && strings.HasSuffix(base, ".toml") || name == ".config/mise/config.toml"
}

func isSpikeLock(name string) bool {
	base := path.Base(name)
	return base == "mise.lock" || strings.HasPrefix(base, "mise.") && strings.HasSuffix(base, ".lock") || name == ".config/mise/mise.lock"
}

func associateSpikePairs(paths, changed map[string]bool) []string {
	byLock := make(map[string][]string)
	affectedLocks := make(map[string]bool)
	for name := range paths {
		if !isSpikeManifest(name) {
			continue
		}
		for _, candidate := range conventionPairCandidates(name) {
			if paths[candidate[1]] {
				byLock[candidate[1]] = append(byLock[candidate[1]], candidate[0])
				if changed[candidate[0]] || changed[candidate[1]] {
					affectedLocks[candidate[1]] = true
				}
			}
		}
	}
	var pairs []string
	for lock, manifests := range byLock {
		if !affectedLocks[lock] {
			continue
		}
		slices.Sort(manifests)
		if len(manifests) > 1 {
			pairs = append(pairs, "AMBIGUOUS "+lock+" <- "+strings.Join(manifests, ", "))
			continue
		}
		for _, manifest := range manifests {
			pairs = append(pairs, manifest+" -> "+lock)
		}
	}
	for lock := range paths {
		if isSpikeLock(lock) && changed[lock] && len(byLock[lock]) == 0 {
			pairs = append(pairs, "ORPHAN "+lock)
		}
	}
	sort.Strings(pairs)
	return slices.Compact(pairs)
}

func discoveryWorkloads() []discoveryWorkload {
	return []discoveryWorkload{
		{name: "single changed manifest", changes: []string{"packages/api/mise.toml"}},
		{name: "single changed lockfile", changes: []string{".config/mise/mise.lock"}},
		{name: "multiple independent pairs", changes: []string{"mise.lock", ".config/mise/mise.lock", "packages/api/mise.lock", "packages/web/mise.lock", "mise.production.lock", "orphan/mise.lock"}},
		{name: "many manifests with few changes", generatedPairs: 1500, changes: []string{"packages/pkg-0000/mise.toml", "packages/pkg-1499/mise.lock"}},
	}
}
