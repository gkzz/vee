//go:build linux

package github

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

var diffActionRunner, diffActionSummary, diffActionCLI string

func TestMain(m *testing.M) {
	root, err := os.Getwd()
	if err != nil {
		os.Exit(2)
	}
	root = filepath.Clean(filepath.Join(root, "../../.."))
	tmp, err := os.MkdirTemp("", "vee-diff-action-test-")
	if err != nil {
		os.Exit(2)
	}
	build := func(output, target string) bool {
		cmd := exec.Command("go", "build", "-o", output, target)
		cmd.Dir = root
		env := envMap(os.Environ())
		env["GOWORK"], env["GOTOOLCHAIN"], env["GOENV"] = "off", "local", "/dev/null"
		env["GOFLAGS"], env["GOPROXY"], env["GOSUMDB"] = "-mod=readonly", "off", "off"
		cmd.Env = envSlice(env)
		if out, err := cmd.CombinedOutput(); err != nil {
			_, _ = os.Stderr.Write(out)
			return false
		}
		return true
	}
	diffActionRunner = filepath.Join(tmp, "runner")
	diffActionSummary = filepath.Join(tmp, "summary")
	diffActionCLI = filepath.Join(tmp, "vee")
	if !build(diffActionRunner, "./internal/adapter/github/cmd/runner") ||
		!build(diffActionSummary, "./internal/adapter/github/cmd/summary") ||
		!build(diffActionCLI, "./cmd/vee") {
		_ = os.RemoveAll(tmp)
		os.Exit(2)
	}
	code := m.Run()
	_ = os.RemoveAll(tmp)
	os.Exit(code)
}

type diffActionFixture struct {
	root, action, base, head, cli string
	env                           map[string]string
}

func newDiffActionFixture(t *testing.T) diffActionFixture {
	t.Helper()
	root := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		env := envMap(os.Environ())
		env["GIT_CONFIG_GLOBAL"], env["GIT_CONFIG_NOSYSTEM"] = "/dev/null", "1"
		env["GIT_TERMINAL_PROMPT"] = "0"
		cmd.Env = envSlice(env)
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	git("config", "user.name", "Action test")
	git("config", "user.email", "action-test@example.invalid")
	git("commit", "--allow-empty", "-qm", "base")
	base := git("rev-parse", "HEAD")
	if err := os.WriteFile(filepath.Join(root, "::warning::filename"), []byte("change\n"), 0600); err != nil {
		t.Fatal(err)
	}
	git("add", ".")
	git("commit", "-qm", "update")
	head := git("rev-parse", "HEAD")
	repo, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	cli := filepath.Join(root, "trusted vee")
	fake := "#!/bin/sh\nset -eu\nprintf '%s\\n' \"$@\" >> \"$CALLS\"\ncase \"$1\" in\n  diff) printf '%s' \"$REPORT\"; exit \"$DIFF\" ;;\n  show) [ \"$#\" = 2 ]; if [ -n \"${LARGE_REPLAY_FILE:-}\" ]; then cat \"$LARGE_REPLAY_FILE\"; else cat \"$2\"; fi; exit \"$SHOW\" ;;\n  *) exit 98 ;;\nesac\n"
	if err := os.WriteFile(cli, []byte(fake), 0700); err != nil {
		t.Fatal(err)
	}
	return diffActionFixture{
		root: root, action: filepath.Join(repo, ".github/actions/vee-diff"), base: base, head: head, cli: cli,
		env: map[string]string{
			"HOME": root, "GIT_CONFIG_GLOBAL": "/dev/null", "GIT_CONFIG_NOSYSTEM": "1",
			"RUNNER_TEMP": root, "GITHUB_OUTPUT": filepath.Join(root, "outputs"),
			"GITHUB_ACTION_PATH": filepath.Join(repo, ".github/actions/vee-diff"),
			"BASE_SHA":           base, "HEAD_SHA": head, "VEE_PATH": cli,
			"CONFIG_PATH": "",
			"MISE_LOCK":   "true", "MISE_MIN_VERSION": "true",
			"GOWORK": "off", "GOTOOLCHAIN": "local", "GOENV": "/dev/null",
			"GOFLAGS": "-mod=readonly", "GOPROXY": "off", "GOSUMDB": "off",
			"CALLS": filepath.Join(root, "calls"),
		},
	}
}

func (f diffActionFixture) invoke(t *testing.T, runner string, extra map[string]string) (string, int) {
	t.Helper()
	cmd := exec.Command("/bin/bash", filepath.Join(f.action, "run.sh"))
	cmd.Dir = f.root
	env := map[string]string{"PATH": os.Getenv("PATH")}
	for key, value := range f.env {
		env[key] = value
	}
	if runner != "" {
		env["VEE_ACTION_RUNNER"] = runner
	} else {
		delete(env, "VEE_ACTION_RUNNER")
	}
	for key, value := range extra {
		env[key] = value
	}
	cmd.Env = envSlice(env)
	out, err := cmd.CombinedOutput()
	if err == nil {
		return string(out), 0
	}
	if exit, ok := err.(*exec.ExitError); ok {
		return string(out), exit.ExitCode()
	}
	t.Fatalf("run action: %v", err)
	return "", -1
}

func TestDiffActionBothModesPreserveReportOutcomes(t *testing.T) {
	modes := []struct {
		name   string
		runner string
	}{
		{name: "prebuilt_runner", runner: diffActionRunner},
		{name: "external_vee_without_Go"},
	}
	cases := []struct {
		name, report string
		diff, show   int
		expected     int
		shown        bool
	}{
		{name: "complete", report: `{"complete":true,"changes":["one upgrade"]}`, expected: 0, shown: true},
		{name: "empty", report: `{"complete":true,"changes":[]}`, expected: 0, shown: true},
		{name: "incomplete", report: `{"complete":false,"changes":["confirmed upgrade"]}`, diff: 1, expected: 1, shown: true},
		{name: "show_failure", report: `{"complete":false,"changes":["confirmed upgrade"]}`, show: 2, expected: 1, shown: true},
		{name: "both_fail", report: `{"complete":false,"changes":["confirmed upgrade"]}`, diff: 1, show: 1, expected: 1, shown: true},
		{name: "malformed_report", report: "invalid", show: 1, expected: 1, shown: true},
		{name: "workflow_command_text", report: `{"complete":true,"changes":["::warning::from-report"]}`, expected: 0, shown: true},
		{name: "empty_report", diff: 2, expected: 1},
		{name: "missing_report_after_success", expected: 1},
	}
	for _, mode := range modes {
		for _, tc := range cases {
			t.Run(mode.name+"/"+tc.name, func(t *testing.T) {
				f := newDiffActionFixture(t)
				log, status := f.invoke(t, mode.runner, map[string]string{
					"REPORT": tc.report, "DIFF": fmt.Sprint(tc.diff), "SHOW": fmt.Sprint(tc.show),
				})
				if status != tc.expected {
					t.Fatalf("exit status %d, want %d, log=%s", status, tc.expected, log)
				}
				calls := readDiffActionFile(t, filepath.Join(f.root, "calls"), tc.shown)
				if strings.Contains(calls, "diff\n") && !strings.Contains(calls, f.base+"..."+f.head) {
					t.Fatalf("comparison did not receive requested revision range: %q", calls)
				}
				if tc.shown != strings.Contains(calls, "show\n") {
					t.Fatalf("unexpected replay invocation: %q", calls)
				}
				wantOutput := "diff-status=" + fmt.Sprint(tc.diff) + "\nshow-status=" + fmt.Sprint(tc.show) + "\n"
				if !tc.shown {
					wantOutput = "diff-status=" + fmt.Sprint(tc.diff) + "\nshow-status=skipped\n"
				}
				if got := readDiffActionFile(t, filepath.Join(f.root, "outputs"), true); got != wantOutput {
					t.Fatalf("outputs %q, want %q", got, wantOutput)
				}
				if tc.shown {
					lines := strings.Split(strings.TrimSpace(log), "\n")
					if len(lines) < 2 || !strings.HasPrefix(lines[0], "::stop-commands::") ||
						lines[len(lines)-1] != "::"+strings.TrimPrefix(lines[0], "::stop-commands::")+"::" {
						t.Fatalf("workflow log guard did not bracket output: %q", log)
					}
					if tc.report != "" && !strings.Contains(log, tc.report) {
						t.Fatalf("report replay missing from log: %q", log)
					}
					if !strings.Contains(log, "::warning::filename") {
						t.Fatalf("git path missing from guarded log: %q", log)
					}
				}
				if tc.name == "empty_report" && !strings.Contains(log, "No JSON report") {
					t.Fatalf("missing report error not shown: %q", log)
				}
			})
		}
	}
}

func TestDiffActionExternalVeePathDoesNotInvokeGo(t *testing.T) {
	f := newDiffActionFixture(t)
	goDir := t.TempDir()
	marker := filepath.Join(goDir, "go-called")
	if err := os.WriteFile(filepath.Join(goDir, "go"), []byte("#!/bin/sh\ntouch \"$GO_MARKER\"\nexit 91\n"), 0700); err != nil {
		t.Fatal(err)
	}
	log, status := f.invoke(t, "", map[string]string{
		"PATH":        goDir + string(os.PathListSeparator) + os.Getenv("PATH"),
		"JOB_SUMMARY": "true", "GITHUB_STEP_SUMMARY": filepath.Join(f.root, "summary"),
		"GO_MARKER": marker, "REPORT": `{"complete":true,"changes":[]}`,
		"DIFF": "0", "SHOW": "0",
	})
	if !strings.Contains(log, "Review context unavailable") || status != 0 || !strings.Contains(log, "Summary unavailable.") {
		t.Fatalf("external vee path failed, status=%d log=%q", status, log)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("Go was invoked for an external vee path: %v", err)
	}
}

func TestDiffActionBuildsTrustedSource(t *testing.T) {
	for name, runner := range map[string]string{"bootstrap": "", "supplied_runner": diffActionRunner} {
		t.Run(name, func(t *testing.T) {
			testTrustedSourceBuild(t, runner)
		})
	}
}

func testTrustedSourceBuild(t *testing.T, runner string) {
	f := newDiffActionFixture(t)
	cache, err := exec.Command("go", "env", "GOCACHE", "GOMODCACHE").Output()
	if err != nil {
		t.Fatal(err)
	}
	paths := strings.Split(strings.TrimSpace(string(cache)), "\n")
	if len(paths) != 2 {
		t.Fatalf("unexpected cache paths: %q", cache)
	}
	for name, content := range map[string]string{
		"go.work": "invalid workspace", "go.mod": "module example.org/caller",
		"goenv": "GOFLAGS=-modfile=caller.mod\n",
	} {
		if err := os.WriteFile(filepath.Join(f.root, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	log, status := f.invoke(t, runner, map[string]string{
		"JOB_SUMMARY": "true", "GITHUB_STEP_SUMMARY": filepath.Join(f.root, "summary"),
		"VEE_PATH": "", "GOCACHE": paths[0], "GOMODCACHE": paths[1],
		"GOWORK": filepath.Join(f.root, "go.work"), "GOENV": filepath.Join(f.root, "goenv"),
		"GOFLAGS": "-modfile=caller.mod", "GOOS": "windows", "GOARCH": "arm64",
	})
	if !strings.Contains(log, "Expected an update?") || status != 0 || !strings.Contains(log, "No dependency changes.") {
		t.Fatalf("source build failed, status=%d log=%q", status, log)
	}
	if got := readDiffActionFile(t, filepath.Join(f.root, "summary"), true); !strings.Contains(got, "No changes detected") {
		t.Fatal(got)
	}
	if got := readDiffActionFile(t, filepath.Join(f.root, "outputs"), true); got != "diff-status=0\nshow-status=0\n" {
		t.Fatalf("outputs %q", got)
	}
}

func TestDiffActionRunnerWriterFailureKeepsComparisonStatus(t *testing.T) {
	for _, mode := range []struct {
		name   string
		runner string
	}{{"runner", diffActionRunner}, {"external_vee", ""}} {
		for _, tc := range []struct{ diff, show int }{{0, 0}, {1, 0}, {0, 2}, {1, 1}} {
			t.Run(mode.name+fmt.Sprintf("/diff_%d_show_%d", tc.diff, tc.show), func(t *testing.T) {
				f := newDiffActionFixture(t)
				writer := filepath.Join(f.root, "failing summary writer")
				if err := os.WriteFile(writer, []byte("#!/bin/sh\ntouch writer-called\necho private-writer-stdout\necho private-writer-stderr >&2\nexit 42\n"), 0700); err != nil {
					t.Fatal(err)
				}
				log, status := f.invoke(t, mode.runner, map[string]string{
					"REPORT": `{"complete":true,"changes":[]}`, "DIFF": fmt.Sprint(tc.diff),
					"JOB_SUMMARY": "true", "SHOW": fmt.Sprint(tc.show), "VEE_GITHUB_SUMMARY": writer,
					"GITHUB_STEP_SUMMARY": filepath.Join(f.root, "summary"),
				})
				if _, err := os.Stat(filepath.Join(f.root, "writer-called")); err != nil {
					t.Fatal(err)
				}
				if status != boolStatus(tc.diff != 0 || tc.show != 0) ||
					strings.Contains(log, "private-writer") || !strings.Contains(log, "Summary unavailable.") {
					t.Fatalf("writer failure changed action result, status=%d log=%q", status, log)
				}
				want := fmt.Sprintf("diff-status=%d\nshow-status=%d\n", tc.diff, tc.show)
				if got := readDiffActionFile(t, filepath.Join(f.root, "outputs"), true); got != want {
					t.Fatalf("outputs %q, want %q", got, want)
				}
			})
		}
	}
}

func TestDiffActionRunnerLargeSummaryRetainsFullLog(t *testing.T) {
	for _, mode := range []struct {
		name   string
		runner string
	}{{"runner", diffActionRunner}, {"external_vee", ""}} {
		t.Run(mode.name, func(t *testing.T) {
			f := newDiffActionFixture(t)
			var huge strings.Builder
			for i := 0; i < (128<<10)+100; i++ {
				huge.WriteByte('x')
			}
			large := filepath.Join(f.root, "large replay")
			if err := os.WriteFile(large, []byte(huge.String()), 0600); err != nil {
				t.Fatal(err)
			}
			log, status := f.invoke(t, mode.runner, map[string]string{
				"REPORT": `{"complete":true,"changes":[]}`, "DIFF": "0", "SHOW": "0",
				"LARGE_REPLAY_FILE": large, "VEE_GITHUB_SUMMARY": diffActionSummary,
				"GITHUB_STEP_SUMMARY": filepath.Join(f.root, "summary"),
			})
			if status != 0 || !strings.Contains(log, huge.String()) {
				t.Fatalf("full replay missing from log, status=%d", status)
			}
			summary := readDiffActionFile(t, filepath.Join(f.root, "summary"), true)
			if !strings.Contains(summary, "Preview only") || len(summary) > (128<<10)+2048 {
				t.Fatalf("summary was not bounded: %d bytes", len(summary))
			}
		})
	}
}

func TestDiffActionRunnerInputsAndFlags(t *testing.T) {
	modes := []struct {
		name   string
		runner string
	}{{"runner", diffActionRunner}, {"external_vee", ""}}
	for _, mode := range modes {
		for _, tc := range []struct {
			name string
			env  map[string]string
		}{
			{"event_endpoints", map[string]string{
				"BASE_SHA": "", "HEAD_SHA": "", "GITHUB_EVENT_NAME": "pull_request",
				"PR_BASE_SHA": strings.Repeat("0", 40), "PR_HEAD_SHA": strings.Repeat("1", 40),
				"REPORT": `{"complete":true,"changes":[]}`, "DIFF": "0", "SHOW": "0",
			}},
			{"explicit_endpoints_override_event", map[string]string{
				"GITHUB_EVENT_NAME": "pull_request", "PR_BASE_SHA": "bad", "PR_HEAD_SHA": "bad",
				"REPORT": `{"complete":true,"changes":[]}`, "DIFF": "0", "SHOW": "0",
			}},
		} {
			t.Run(mode.name+"/"+tc.name, func(t *testing.T) {
				f := newDiffActionFixture(t)
				if tc.name == "event_endpoints" {
					tc.env["PR_BASE_SHA"], tc.env["PR_HEAD_SHA"] = f.base, f.head
				}
				_, status := f.invoke(t, mode.runner, tc.env)
				if status != 0 {
					t.Fatalf("status=%d", status)
				}
				_, err := os.Stat(filepath.Join(f.root, "calls"))
				if err != nil {
					t.Fatalf("comparison invocation mismatch: %v", err)
				}
			})
		}
	}
	for _, tc := range []struct {
		name string
		env  map[string]string
	}{
		{"missing_head", map[string]string{"HEAD_SHA": ""}},
		{"missing_non_pr_endpoints", map[string]string{"BASE_SHA": "", "HEAD_SHA": "", "GITHUB_EVENT_NAME": "push"}},
		{"invalid_event_sha", map[string]string{"BASE_SHA": "", "HEAD_SHA": "", "GITHUB_EVENT_NAME": "pull_request", "PR_BASE_SHA": "bad", "PR_HEAD_SHA": strings.Repeat("1", 40)}},
		{"invalid_base", map[string]string{"BASE_SHA": "bad"}},
		{"invalid_head", map[string]string{"HEAD_SHA": "bad"}},
		{"relative_binary", map[string]string{"VEE_PATH": "vee"}},
		{"non_executable_binary", map[string]string{"VEE_PATH": "/tmp"}},
		{"invalid_lock_flag", map[string]string{"MISE_LOCK": "--bad"}},
		{"invalid_minimum_flag", map[string]string{"MISE_MIN_VERSION": "yes"}},
	} {
		for _, mode := range modes {
			t.Run(mode.name+"/"+tc.name, func(t *testing.T) {
				f := newDiffActionFixture(t)
				enableSetupSummary(t, f)
				_, status := f.invoke(t, mode.runner, tc.env)
				checkSetupSummary(t, f)
				if status != 1 {
					t.Fatal("invalid input was accepted")
				}
				if _, err := os.Stat(filepath.Join(f.root, "calls")); !os.IsNotExist(err) {
					t.Fatalf("vee CLI was called for invalid input: %v", err)
				}
				if got := readDiffActionFile(t, f.env["GITHUB_OUTPUT"], true); got != "diff-status=skipped\nshow-status=skipped\n" {
					t.Fatalf("unexpected outputs: %q", got)
				}
			})
		}
	}
	for _, tc := range []struct {
		name, lock, min, want string
	}{
		{"both", "true", "true", "--mise-min-version --mise-lock --json"},
		{"minimum_only", "false", "true", "--mise-min-version --json"},
		{"lock_only", "true", "false", "--mise-lock --json"},
		{"neither", "false", "false", "--json"},
	} {
		for _, mode := range modes {
			t.Run(mode.name+"/flags_"+tc.name, func(t *testing.T) {
				f := newDiffActionFixture(t)
				_, status := f.invoke(t, mode.runner, map[string]string{
					"MISE_LOCK": tc.lock, "MISE_MIN_VERSION": tc.min,
					"REPORT": `{"complete":true,"changes":[]}`, "DIFF": "0", "SHOW": "0",
				})
				if status != 0 {
					t.Fatalf("action failed: %d", status)
				}
				calls := strings.Join(readDiffActionLines(t, filepath.Join(f.root, "calls")), " ")
				if !strings.Contains(calls, tc.want) {
					t.Fatalf("calls %q do not include flags %q", calls, tc.want)
				}
			})
		}
	}
	for _, mode := range modes {
		t.Run(mode.name+"/config_path_is_forwarded_literally", func(t *testing.T) {
			f := newDiffActionFixture(t)
			path := "config dir/vee settings.json"
			_, status := f.invoke(t, mode.runner, map[string]string{
				"CONFIG_PATH": path, "REPORT": `{"complete":true,"changes":[]}`, "DIFF": "0", "SHOW": "0",
			})
			if status != 0 {
				t.Fatalf("action failed: %d", status)
			}
			calls := readDiffActionLines(t, filepath.Join(f.root, "calls"))
			want := []string{"diff", f.base + "..." + f.head, "--config-path", path, "--mise-min-version", "--mise-lock", "--json"}
			if len(calls) != len(want)+2 || !slices.Equal(calls[:len(want)], want) || calls[len(want)] != "show" || filepath.Base(calls[len(want)+1]) != "report.json" {
				t.Fatalf("argv = %#v, want %#v", calls, want)
			}
		})
	}
}

func TestDiffActionSourceBuildFailureIsGuarded(t *testing.T) {
	f := newDiffActionFixture(t)
	enableSetupSummary(t, f)
	goDir := t.TempDir()
	goBin := filepath.Join(goDir, "go")
	if err := os.WriteFile(goBin, []byte("#!/bin/sh\ncase $1 in\n env) echo linux ;;\n list) echo 'github.com/gkzz/vee github.com/gkzz/vee/cmd/vee main' ;;\n build) echo '::warning::source build failed' >&2; exit 1 ;;\n *) exit 2 ;;\nesac\n"), 0700); err != nil {
		t.Fatal(err)
	}
	log, status := f.invoke(t, "", map[string]string{
		"VEE_PATH": "", "PATH": goDir + string(os.PathListSeparator) + os.Getenv("PATH"),
	})
	checkSetupSummary(t, f)
	if status == 0 || !strings.Contains(log, "::stop-commands::") ||
		!strings.Contains(log, "source build failed") {
		t.Fatalf("source build failure was not guarded, status=%d log=%q", status, log)
	}
	if got := readDiffActionFile(t, filepath.Join(f.root, "outputs"), true); got != "diff-status=skipped\nshow-status=skipped\n" {
		t.Fatalf("outputs %q", got)
	}
}

func TestDiffActionWrongSourceIsRejected(t *testing.T) {
	f := newDiffActionFixture(t)
	goDir := t.TempDir()
	goBin := filepath.Join(goDir, "go")
	if err := os.WriteFile(goBin, []byte("#!/bin/sh\ncase $1 in\n env) echo linux ;;\n list) echo 'example.org/untrusted example.org/untrusted/cmd/vee main' ;;\n *) exit 99 ;;\nesac\n"), 0700); err != nil {
		t.Fatal(err)
	}
	log, status := f.invoke(t, "", map[string]string{
		"VEE_PATH": "", "PATH": goDir + string(os.PathListSeparator) + os.Getenv("PATH"),
	})
	if status == 0 || !strings.Contains(log, "unexpected vee source") || !strings.Contains(log, "stop-commands") {
		t.Fatalf("unexpected source was accepted or unguarded: status=%d log=%q", status, log)
	}
}

func readDiffActionFile(t *testing.T, path string, required bool) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		if !required && os.IsNotExist(err) {
			return ""
		}
		t.Fatal(err)
	}
	return string(data)
}

func readDiffActionLines(t *testing.T, path string) []string {
	t.Helper()
	return strings.Split(strings.TrimSpace(readDiffActionFile(t, path, true)), "\n")
}

func envMap(values []string) map[string]string {
	result := make(map[string]string, len(values))
	for _, value := range values {
		key, val, ok := strings.Cut(value, "=")
		if ok {
			result[key] = val
		}
	}
	return result
}

func envSlice(values map[string]string) []string {
	result := make([]string, 0, len(values))
	for key, value := range values {
		result = append(result, key+"="+value)
	}
	return result
}

func boolStatus(value bool) int {
	if value {
		return 1
	}
	return 0
}

func TestEmptyReviewUsesSavedReport(t *testing.T) {
	for _, runner := range []string{"", diffActionRunner} {
		for _, tc := range []struct{ minimum, lock, state string }{
			{"false", "false", "disabled"},
			{"true", "false", "enabled"},
			{"false", "true", "disabled"},
			{"true", "true", "enabled"},
		} {
			f := newDiffActionFixture(t)
			summary := filepath.Join(f.root, "summary")
			// Only the Bash wrapper may choose a private context file.
			unrelated := filepath.Join(f.root, "unrelated")
			if err := os.WriteFile(unrelated, []byte("keep"), 0600); err != nil {
				t.Fatal(err)
			}
			report := `{"schemaVersion":1,"complete":true,"changes":[],"diagnostics":[]}`
			scope := "excludes mise lockfiles"
			if tc.lock == "true" {
				report = `{"schemaVersion":2,"complete":true,"changes":[],"diagnostics":[],"miseLock":{"path":".config/mise/mise.lock","status":"unavailable","updates":[]}}`
				scope = "Only `.config/mise/mise.lock`"
			}
			log, status := f.invoke(t, runner, map[string]string{
				"REPORT": report, "MISE_LOCK": tc.lock, "MISE_MIN_VERSION": tc.minimum,
				"DIFF": "0", "SHOW": "0", "VEE_GITHUB_SUMMARY": diffActionSummary,
				"GITHUB_STEP_SUMMARY": summary, "VEE_REVIEW_LOG": unrelated,
			})
			if readDiffActionFile(t, unrelated, true) != "keep" {
				t.Fatal("writer overwrote a caller file")
			}
			got := readDiffActionFile(t, summary, true)
			minimum := "mise minimum version checks are " + tc.state + "."
			if status != 0 || !strings.Contains(got, scope) || !strings.Contains(got, minimum) ||
				!strings.Contains(log, strings.ReplaceAll(scope, "`", "")) || !strings.Contains(log, minimum) {
				t.Errorf("runner %q, settings %+v: %s, log %s", runner, tc, got, log)
			}
		}
	}
}

func TestSignalStatuses(t *testing.T) {
	for _, runner := range []string{diffActionRunner, ""} {
		for _, tc := range []struct{ command, want string }{
			{"diff", "diff-status=137\nshow-status=0\n"},
			{"show", "diff-status=0\nshow-status=143\n"},
		} {
			f := newDiffActionFixture(t)
			const script = `#!/bin/sh
case "$1" in
  diff) echo confirmed; if [ "$STOP" = diff ]; then kill -KILL $$; fi ;;
  show) cat "$2"; if [ "$STOP" = show ]; then kill -TERM $$; fi ;;
esac
`
			if err := os.WriteFile(f.cli, []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			log, status := f.invoke(t, runner, map[string]string{"STOP": tc.command})
			got := readDiffActionFile(t, filepath.Join(f.root, "outputs"), true)
			if status != 1 || got != tc.want || !strings.Contains(log, "confirmed") {
				t.Errorf("runner %q, signal during %s: status %d, outputs %q, log %s", runner, tc.command, status, got, log)
			}
		}
	}
}

func TestRunnerLaunchFailureSkipsBothCommands(t *testing.T) {
	for _, kind := range []string{"missing", "empty_executable", "bad_interpreter"} {
		t.Run(kind, func(t *testing.T) {
			f := newDiffActionFixture(t)
			runner := filepath.Join(f.root, "runner")
			switch kind {
			case "empty_executable":
				if err := os.WriteFile(runner, nil, 0700); err != nil {
					t.Fatal(err)
				}
			case "bad_interpreter":
				writeUnlaunchableScript(t, runner)
			}
			enableSetupSummary(t, f)
			_, status := f.invoke(t, runner, nil)
			checkSetupSummary(t, f)
			if status == 0 {
				t.Fatal("runner launch failure succeeded")
			}
			if got := readDiffActionFile(t, f.env["GITHUB_OUTPUT"], true); got != "diff-status=skipped\nshow-status=skipped\n" {
				t.Fatalf("unexpected outputs: %q", got)
			}
		})
	}
}

func TestScratchCreationFailureSkipsBothCommands(t *testing.T) {
	for _, tc := range []struct{ name, runner string }{
		{"source_build", ""},
		{"prebuilt", ""},
		{"go_runner", diffActionRunner},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newDiffActionFixture(t)
			env := map[string]string{"RUNNER_TEMP": filepath.Join(f.root, "missing")}
			if tc.name == "source_build" {
				env["VEE_PATH"] = ""
			}
			enableSetupSummary(t, f)
			_, status := f.invoke(t, tc.runner, env)
			checkSetupSummary(t, f)
			if status == 0 {
				t.Fatal("action succeeded without a scratch directory")
			}
			if got := readDiffActionFile(t, f.env["GITHUB_OUTPUT"], true); got != "diff-status=skipped\nshow-status=skipped\n" {
				t.Fatalf("unexpected outputs: %q", got)
			}
		})
	}
}

func TestVeeLaunchFailureAfterValidation(t *testing.T) {
	for _, runner := range []string{diffActionRunner, ""} {
		f := newDiffActionFixture(t)
		writeUnlaunchableScript(t, f.cli)
		log, status := f.invoke(t, runner, nil)
		got := readDiffActionFile(t, f.env["GITHUB_OUTPUT"], true)
		valid := got == "diff-status=skipped\nshow-status=skipped\n"
		if runner == "" {
			valid = got == "diff-status=126\nshow-status=skipped\n" || got == "diff-status=127\nshow-status=skipped\n"
		}
		if status == 0 || !valid {
			t.Errorf("runner %q: status %d, outputs %q, log %s", runner, status, got, log)
		}
	}
}

func writeUnlaunchableScript(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("#!/dev/null/missing-interpreter\n"), 0700); err != nil {
		t.Fatal(err)
	}
}

func TestJobSummaryOptIn(t *testing.T) {
	for _, tc := range []struct {
		name, option string
		status       int
		outputs      string
	}{
		{"disabled", "false", 0, "diff-status=0\nshow-status=0\n"},
		{"unwritable", "true", 0, "diff-status=0\nshow-status=0\n"},
		{"invalid", "yes", 1, "diff-status=skipped\nshow-status=skipped\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newDiffActionFixture(t)
			log, status := f.invoke(t, diffActionRunner, map[string]string{
				"JOB_SUMMARY": tc.option, "GITHUB_STEP_SUMMARY": f.root,
				"DIFF": "0", "SHOW": "0", "REPORT": "{}",
			})
			if status != tc.status || readDiffActionFile(t, f.env["GITHUB_OUTPUT"], true) != tc.outputs ||
				strings.Contains(log, "Summary unavailable.") != (tc.name == "unwritable") {
				t.Fatalf("status=%d log=%q", status, log)
			}
		})
	}
}

func TestPrebuiltGitFailureWriterStatus(t *testing.T) {
	f := newDiffActionFixture(t)
	writer := filepath.Join(f.root, "writer")
	summary := filepath.Join(f.root, "summary")
	if err := os.WriteFile(writer, []byte(`#!/bin/sh
echo "$@" >> "$GITHUB_STEP_SUMMARY"
`), 0700); err != nil {
		t.Fatal(err)
	}
	log, status := f.invoke(t, "", map[string]string{
		"BASE_SHA": strings.Repeat("1", 40), "VEE_GITHUB_SUMMARY": writer, "GITHUB_STEP_SUMMARY": summary,
	})
	if got := readDiffActionFile(t, summary, true); got != "diff 1\n" || status != 128 || readDiffActionFile(t, f.env["GITHUB_OUTPUT"], true) != "diff-status=skipped\nshow-status=skipped\n" {
		t.Fatalf("writer %q, status %d, log %s", got, status, log)
	}
}

func checkSetupSummary(t *testing.T, f diffActionFixture) {
	t.Helper()
	const want = "existing\n\n### Dependency review · vee-diff\n\nComparison skipped. Check the vee-diff setup log.\n"
	if got := readDiffActionFile(t, f.env["GITHUB_STEP_SUMMARY"], true); got != want {
		t.Fatalf("summary %q", got)
	}
}

func enableSetupSummary(t *testing.T, f diffActionFixture) {
	t.Helper()
	f.env["JOB_SUMMARY"] = "true"
	f.env["GITHUB_STEP_SUMMARY"] = filepath.Join(f.root, "summary")
	if err := os.WriteFile(f.env["GITHUB_STEP_SUMMARY"], []byte("existing\n"), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestExternalSummaryWriter(t *testing.T) {
	for mode, runner := range map[string]string{"go": diffActionRunner, "bash": ""} {
		for _, result := range []int{0, 1} {
			for _, kind := range []string{"absolute", "relative", "bare", "missing", "directory", "non_executable", "no_destination", "signal"} {
				t.Run(fmt.Sprintf("%s/%d/%s", mode, result, kind), func(t *testing.T) {
					f := newDiffActionFixture(t)
					enableSetupSummary(t, f)
					const name = "private writer"
					path := filepath.Join(f.root, name)
					marker := filepath.Join(f.root, "writer-called")
					script := "#!/bin/sh\ntouch writer-called\necho \"$@\" >> \"$GITHUB_STEP_SUMMARY\"\n"
					if kind == "signal" {
						script = "#!/bin/sh\ntouch writer-called\nkill -TERM $$\n"
					}
					if err := os.WriteFile(path, []byte(script), 0700); err != nil {
						t.Fatal(err)
					}
					writer := path
					switch kind {
					case "relative":
						writer = "./" + name
					case "bare":
						writer = name
					case "missing":
						writer = path + " missing"
					case "directory":
						writer = f.root
					case "non_executable":
						if err := os.Chmod(path, 0600); err != nil {
							t.Fatal(err)
						}
					case "no_destination":
						delete(f.env, "GITHUB_STEP_SUMMARY")
					}
					code := fmt.Sprint(result)
					log, status := f.invoke(t, runner, map[string]string{
						"VEE_GITHUB_SUMMARY": writer, "PATH": f.root + ":" + os.Getenv("PATH"),
						"DIFF": code, "SHOW": code, "REPORT": "confirmed replay",
					})
					if status != result || readDiffActionFile(t, f.env["GITHUB_OUTPUT"], true) != "diff-status="+code+"\nshow-status="+code+"\n" {
						t.Fatalf("status=%d log=%s", status, log)
					}
					_, err := os.Stat(marker)
					called := kind == "absolute" || kind == "signal"
					if (called && err != nil) || (!called && !os.IsNotExist(err)) {
						t.Fatalf("writer invocation mismatch: %v", err)
					}
					want := "existing\n"
					warnings := 1
					if kind == "absolute" {
						want += "diff " + code + "\n"
						warnings = 0
					}
					if kind == "no_destination" {
						warnings = 0
					}
					if got := readDiffActionFile(t, filepath.Join(f.root, "summary"), true); got != want {
						t.Fatalf("summary %q", got)
					}
					if kind == "signal" {
						first, _, _ := strings.Cut(log, "\n")
						_, tail, found := strings.Cut(log, "vee show exited with "+code+"\n")
						token := strings.TrimPrefix(first, "::stop-commands::")
						wantTail := "Review context unavailable. Check the command flags and diagnostics.\nSummary unavailable.\n"
						if runner == "" {
							wantTail = "Summary unavailable.\nReview context unavailable. Check the command flags, replay and diagnostics.\n"
						}
						if !found || token == first || tail != wantTail+"\n::"+token+"::\n" {
							t.Fatalf("unexpected writer output or missing log guard: %q", log)
						}
						if paths, err := filepath.Glob(filepath.Join(f.root, "vee-diff.*")); err != nil || len(paths) != 0 {
							t.Fatalf("scratch paths %v: %v", paths, err)
						}
					}
					if strings.Count(log, "Summary unavailable.") != warnings || strings.Contains(log, name) || strings.Contains(log, f.root) || !strings.Contains(log, "confirmed replay") {
						t.Fatalf("unexpected log %q", log)
					}
				})
			}
		}
	}
}

func TestSetupNoticeRequiresOptInAndDestination(t *testing.T) {
	for _, runner := range []string{diffActionRunner, ""} {
		for _, tc := range []struct {
			name, option string
			unwritable   bool
		}{
			{"disabled", "false", false}, {"invalid", "yes", false}, {"absent", "true", false}, {"unwritable", "true", true},
		} {
			t.Run(filepath.Base(runner)+"/"+tc.name, func(t *testing.T) {
				f := newDiffActionFixture(t)
				target := filepath.Join(f.root, "summary")
				if tc.name == "absent" {
					target = ""
				}
				if tc.unwritable {
					target = f.root
				}
				log, status := f.invoke(t, runner, map[string]string{"HEAD_SHA": "", "JOB_SUMMARY": tc.option, "GITHUB_STEP_SUMMARY": target})
				if status != 1 || strings.Count(log, "Summary unavailable.") != boolStatus(tc.unwritable) || readDiffActionFile(t, f.env["GITHUB_OUTPUT"], true) != "diff-status=skipped\nshow-status=skipped\n" {
					t.Fatalf("status=%d log=%s", status, log)
				}
				if _, err := os.Stat(filepath.Join(f.root, "summary")); !os.IsNotExist(err) {
					t.Fatal("unexpected summary")
				}
			})
		}
	}
}
