// Command runner connects the vee-diff composite action to local comparisons.
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gkzz/vee/internal/actionrun"
	"github.com/gkzz/vee/internal/adapter/github"
	"github.com/gkzz/vee/internal/report"
)

func main() {
	os.Exit(run(github.ReadSavedReport))
}

func run(readReport func(string) *report.Report) int {
	base, head := os.Getenv("BASE_SHA"), os.Getenv("HEAD_SHA")
	if base == "" && head == "" && os.Getenv("GITHUB_EVENT_NAME") == "pull_request" {
		base, head = os.Getenv("PR_BASE_SHA"), os.Getenv("PR_HEAD_SHA")
	}
	if base == "" || head == "" {
		fmt.Fprintln(os.Stderr, "Supply both commit SHAs or omit both on a pull_request event.")
		return setupFailure()
	}
	minimum, lock := os.Getenv("MISE_MIN_VERSION"), os.Getenv("MISE_LOCK")
	taskTools, ok := os.LookupEnv("MISE_TASK_TOOLS")
	if !ok {
		taskTools = "false"
	}
	expanded, ok := os.LookupEnv("MISE_LOCK_EXPANDED")
	if !ok {
		expanded = "false"
	}
	for _, option := range []string{taskTools, minimum, lock, expanded} {
		if option != "true" && option != "false" {
			fmt.Fprintln(os.Stderr, "Expected true or false.")
			return setupFailure()
		}
	}

	raw := os.Getenv("MISE_LOCK_DIRS")
	if expanded == "true" && lock == "true" || expanded == "false" && raw != "" {
		fmt.Fprintln(os.Stderr, "Invalid mise lock selection.")
		return setupFailure()
	}
	var dirs []string
	for raw != "" {
		dir, rest, terminated := strings.Cut(raw, "\n")
		if terminated {
			dir = strings.TrimSuffix(dir, "\r")
		}
		if dir == "" {
			fmt.Fprintln(os.Stderr, "Empty mise lock directory.")
			return setupFailure()
		}
		dirs = append(dirs, dir)
		raw = rest
	}

	// Bracket all output that can contain untrusted filenames or report values.
	token := rand.Text()
	fmt.Printf("::stop-commands::%s\n", token)
	defer fmt.Printf("\n::%s::\n", token)
	scratch, err := os.MkdirTemp(os.Getenv("RUNNER_TEMP"), "vee-diff.")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return setupFailure()
	}
	defer os.RemoveAll(scratch)
	configPath := os.Getenv("CONFIG_PATH")
	var preview previewBuffer
	result, err := actionrun.Run(context.Background(), actionrun.Config{
		BaseSHA: base, HeadSHA: head, VeePath: os.Getenv("VEE_PATH"),
		BuildDir:   filepath.Join(os.Getenv("GITHUB_ACTION_PATH"), "../../.."),
		ScratchDir: scratch, Replay: &preview,
		MiseTaskTools:  taskTools == "true",
		MiseMinVersion: minimum == "true", MiseLock: lock == "true",
		MiseLockExpanded: expanded == "true", MiseLockDirs: dirs,
		ConfigPath: configPath,
	}, os.Stdout, os.Stderr)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		if errors.Is(err, actionrun.ErrInvalidInput) {
			return setupFailure()
		}
	}
	status := 0
	if err != nil || result.DiffStatus != 0 || result.ShowStatus != 0 {
		status = 1
	}
	saved := readReport(result.ReportPath)
	hint := github.MinimumVersionHint(minimum, configPath)
	if note := github.ReviewLog(saved, status != 0, hint); note != "" {
		fmt.Println(note)
	}
	if target := os.Getenv("GITHUB_STEP_SUMMARY"); target != "" {
		if err := writeSummary(target, result.ReportPath, preview, status, saved, hint); err != nil {
			fmt.Fprintln(os.Stderr, "Summary unavailable.")
		}
	}
	return finish(result, status)
}

func setupFailure() int {
	if target := os.Getenv("GITHUB_STEP_SUMMARY"); target != "" && os.Getenv("JOB_SUMMARY") == "true" {
		const notice = "\n### Dependency review · vee-diff\n\nComparison skipped. Check the vee-diff setup log.\n"
		if err := github.AppendFile(target, notice); err != nil {
			fmt.Fprintln(os.Stderr, "Summary unavailable.")
		}
	}
	return finish(actionrun.Result{DiffStatus: actionrun.Skipped, ShowStatus: actionrun.Skipped}, 1)
}

func writeSummary(target, reportPath string, preview previewBuffer, status int, saved *report.Report, hint string) error {
	if path := os.Getenv("VEE_GITHUB_SUMMARY"); path != "" {
		if !filepath.IsAbs(path) {
			return os.ErrInvalid
		}
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0111 == 0 {
			return os.ErrInvalid
		}
		cmd := exec.Command(path, "diff", strconv.Itoa(status))
		// Only the Bash fallback requests a separate log file.
		cmd.Env = append(os.Environ(), "VEE_REVIEW_REPORT="+reportPath, "VEE_REVIEW_LOG=")
		cmd.Stdin = bytes.NewReader(preview)
		return cmd.Run()
	}
	if os.Getenv("JOB_SUMMARY") != "true" {
		return nil
	}
	return github.AppendDependencySummary(target, bytes.NewReader(preview), status != 0, saved, hint)
}

func finish(result actionrun.Result, status int) int {
	outputs := fmt.Sprintf("diff-status=%s\nshow-status=%s\n", output(result.DiffStatus), output(result.ShowStatus))
	if err := github.AppendFile(os.Getenv("GITHUB_OUTPUT"), outputs); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return status
}

func output(code int) string {
	if code == actionrun.Skipped {
		return "skipped"
	}
	return strconv.Itoa(code)
}

// Keep one extra byte so the summary writer can detect truncation.
type previewBuffer []byte

func (b *previewBuffer) Write(p []byte) (int, error) {
	n := min(len(p), github.PreviewLimit+1-len(*b))
	*b = append(*b, p[:n]...)
	return len(p), nil
}
