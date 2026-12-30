// Package actionrun runs a local dependency comparison and replays its report.
package actionrun

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"syscall"
)

var commitID = regexp.MustCompile(`^[0-9a-fA-F]{40}([0-9a-fA-F]{24})?$`)

type Config struct {
	BaseSHA, HeadSHA string
	VeePath          string
	BuildDir         string
	ScratchDir       string // Private working directory owned and cleaned up by the caller.
	MiseTaskTools    bool
	MiseMinVersion   bool
	MiseLock         bool
	MiseLockExpanded bool
	MiseLockDirs     []string
	ConfigPath       string
	Replay           io.Writer // Optional copy of the text printed by vee show.
}

// Skipped distinguishes a command that never ran from a successful command.
const Skipped = -1

type Result struct {
	DiffStatus int
	ShowStatus int
	ReportPath string
}

// ErrInvalidInput distinguishes rejected inputs from Git and build failures.
var ErrInvalidInput = errors.New("invalid comparison input")

// Run preserves command exit codes separately from orchestration errors.
func Run(ctx context.Context, cfg Config, stdout, stderr io.Writer) (Result, error) {
	result := Result{DiffStatus: Skipped, ShowStatus: Skipped}
	if !commitID.MatchString(cfg.BaseSHA) || !commitID.MatchString(cfg.HeadSHA) {
		return result, fmt.Errorf("%w: invalid or missing commit SHA", ErrInvalidInput)
	}
	vee := cfg.VeePath
	if vee != "" {
		if !filepath.IsAbs(vee) {
			return result, fmt.Errorf("%w: vee-path must be absolute", ErrInvalidInput)
		}
		info, err := os.Stat(vee)
		if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0111 == 0 {
			return result, fmt.Errorf("%w: vee-path must name an executable file", ErrInvalidInput)
		}
	}

	scratch := cfg.ScratchDir
	if !filepath.IsAbs(scratch) {
		return result, fmt.Errorf("%w: missing absolute scratch directory", ErrInvalidInput)
	}
	revisions := cfg.BaseSHA + "..." + cfg.HeadSHA
	fmt.Fprintln(stdout, "Git changes for", revisions)
	stat := exec.CommandContext(ctx, "git", "diff", "--stat", revisions, "--")
	stat.Stdout, stat.Stderr = stdout, stderr
	if err := stat.Run(); err != nil {
		return result, fmt.Errorf("git diff --stat: %w", err)
	}
	if vee == "" {
		if !filepath.IsAbs(cfg.BuildDir) {
			return result, errors.New("missing trusted source directory")
		}
		vee = filepath.Join(scratch, "vee")
		build := exec.CommandContext(ctx, "go", "build", "-buildvcs=false", "-o", vee, "./cmd/vee")
		build.Dir, build.Stdout, build.Stderr = cfg.BuildDir, stdout, stderr
		build.Env = append(build.Environ(), "GOWORK=off", "GOTOOLCHAIN=local", "GOFLAGS=-mod=readonly",
			"GOOS="+runtime.GOOS, "GOARCH="+runtime.GOARCH)
		if err := build.Run(); err != nil {
			return result, fmt.Errorf("build vee: %w", err)
		}
	}

	args := []string{"diff", revisions}
	if cfg.ConfigPath != "" {
		args = append(args, "--config-path", cfg.ConfigPath)
	}
	if cfg.MiseTaskTools {
		args = append(args, "--mise-task-tools")
	}
	if cfg.MiseMinVersion {
		args = append(args, "--mise-min-version")
	}
	if cfg.MiseLock {
		args = append(args, "--mise-lock")
	}
	if cfg.MiseLockExpanded {
		args = append(args, "--mise-lock-expanded")
	}
	for _, dir := range cfg.MiseLockDirs {
		args = append(args, "--mise-lock-dir", dir)
	}
	report, err := os.Create(filepath.Join(scratch, "report.json"))
	if err != nil {
		return result, err
	}
	result.ReportPath = report.Name()
	result.DiffStatus, err = execute(ctx, report, stderr, vee, append(args, "--json")...)
	closeErr := report.Close()
	if err != nil || closeErr != nil {
		return result, errors.Join(err, closeErr)
	}
	fmt.Fprint(stdout, "vee diff")
	flags := args[2:]
	for i, arg := range flags {
		if i > 0 && (flags[i-1] == "--mise-lock-dir" || flags[i-1] == "--config-path") {
			// Bash ANSI-C quotes keep whitespace and shell metacharacters literal.
			quoted := strconv.Quote(arg)
			arg = "$'" + strings.ReplaceAll(quoted[1:len(quoted)-1], "'", `\'`) + "'"
		}
		fmt.Fprint(stdout, " ", arg)
	}
	fmt.Fprintf(stdout, " --json exited with %d\n", result.DiffStatus)
	info, err := os.Stat(report.Name())
	if err != nil {
		return result, err
	}
	if info.Size() == 0 {
		return result, errors.New("No JSON report to display.")
	}

	// Incomplete reports can still contain confirmed changes.
	replay := stdout
	if cfg.Replay != nil {
		replay = io.MultiWriter(stdout, cfg.Replay)
	}
	result.ShowStatus, err = execute(ctx, replay, stderr, vee, "show", report.Name())
	fmt.Fprintf(stdout, "\nvee show exited with %d\n", result.ShowStatus)
	return result, err
}

func execute(ctx context.Context, out, stderr io.Writer, binary string, args ...string) (int, error) {
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Stdout, cmd.Stderr = out, stderr
	err := cmd.Run()
	if err == nil {
		return 0, nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		if status, ok := exit.Sys().(syscall.WaitStatus); ok && status.Signaled() {
			return 128 + int(status.Signal()), nil
		}
		return exit.ExitCode(), nil
	}
	return Skipped, err
}
