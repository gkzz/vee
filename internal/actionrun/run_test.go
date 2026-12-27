package actionrun

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestRunPreservesConfirmedReplayAndStatuses(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake git and vee commands require direct execution of POSIX shell scripts")
	}
	root := t.TempDir()
	bin := filepath.Join(root, "bin")
	if err := os.Mkdir(bin, 0700); err != nil {
		t.Fatal(err)
	}
	git := filepath.Join(bin, "git")
	if err := os.WriteFile(git, []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	cli := filepath.Join(root, "vee cli")
	if err := os.WriteFile(cli, []byte("#!/bin/sh\ncase \"$1\" in\n"+
		"diff) printf '{ }'; exit 1 ;;\n"+
		"show) echo confirmed; exit 0 ;;\nesac\n"), 0700); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	var replay bytes.Buffer
	got, err := Run(context.Background(), Config{
		BaseSHA: strings.Repeat("a", 40), HeadSHA: strings.Repeat("b", 40), VeePath: cli, ScratchDir: root,
		MiseLock: true, MiseMinVersion: true, Replay: &replay,
	}, &stdout, &stderr)
	if err != nil {
		t.Fatal(err)
	}
	if got.DiffStatus != 1 || got.ShowStatus != 0 || replay.String() != "confirmed\n" {
		t.Fatalf("result = %#v", got)
	}
	if !strings.Contains(stdout.String(), "vee diff --mise-min-version --mise-lock --json exited with 1") ||
		!strings.Contains(stdout.String(), "confirmed") {
		t.Fatalf("unexpected stdout: %q", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("unexpected stderr: %q", stderr.String())
	}
}

func TestRunRejectsRelativeExecutableBeforeGit(t *testing.T) {
	_, err := Run(context.Background(), Config{
		BaseSHA: strings.Repeat("a", 40), HeadSHA: strings.Repeat("b", 40), VeePath: "vee",
	}, &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "absolute") {
		t.Fatalf("error = %v", err)
	}
}
