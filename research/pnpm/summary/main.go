package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

func summary(r result, counts bool) string {
	if r.status == "unsupported" {
		return "Unsupported pnpm lockfile input."
	}
	text := "Compared reachable paths in the root pnpm lockfile."
	if !r.changed {
		text = "Root pnpm lockfile unchanged."
	}
	if r.status == "partial" {
		const gap = "Partial comparison. Some paths could not be compared."
		if !r.changed {
			return text + "\n\n" + gap
		}
		text = gap
	}
	if !counts || !r.changed {
		return text
	}
	text = fmt.Sprintf("%s\n\nVersion changes on matched paths: %d direct, %d transitive, transitive downgrades: %d", text, r.direct, r.transitive, r.downgrades)
	if r.unknownDirection > 0 {
		text += fmt.Sprintf(", unknown transitive direction: %d", r.unknownDirection)
	}
	return text
}

var sha = regexp.MustCompile(`^[0-9a-f]{40}$`)

func git(ctx context.Context, repo string, limit int64, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"--no-replace-objects", "-c", "core.fsmonitor=false", "-c", "core.hooksPath=/dev/null", "-C", repo}, args...)...)
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "GIT_ALLOW_PROTOCOL=", "GIT_NO_LAZY_FETCH=1", "GIT_OPTIONAL_LOCKS=0", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0"}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(out, limit+1))
	out.Close()
	waitErr := cmd.Wait()
	if err != nil || int64(len(data)) > limit {
		return nil, fmt.Errorf("invalid git output")
	}
	return data, waitErr
}

func review(ctx context.Context, repo, base, head string) (result, bool) {
	if repo == "" || !sha.MatchString(base) || !sha.MatchString(head) {
		return result{}, false
	}
	raw, err := git(ctx, repo, 128, "merge-base", "--all", base, head)
	common := strings.TrimSpace(string(raw))
	if err != nil || !sha.MatchString(common) {
		return result{}, false
	}
	read := func(commit string) ([]byte, error) {
		// Refuse symlinks and directories before reading the blob.
		entry, err := git(ctx, repo, 256, "ls-tree", commit, "--", "pnpm-lock.yaml")
		if err != nil || !(bytes.HasPrefix(entry, []byte("100644 blob ")) || bytes.HasPrefix(entry, []byte("100755 blob "))) {
			return nil, fmt.Errorf("missing regular lockfile")
		}
		return git(ctx, repo, 16<<20, "cat-file", "blob", commit+":pnpm-lock.yaml")
	}
	a, err := read(common)
	if err != nil {
		return result{}, false
	}
	b, err := read(head)
	if err != nil {
		return result{}, false
	}
	return compare(a, b), true
}

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	r, ok := review(ctx, os.Getenv("REPO"), os.Getenv("BASE"), os.Getenv("HEAD_SHA"))
	cancel()
	if !ok {
		fmt.Println("Comparison unavailable. Check local history and both root lockfiles.")
		os.Exit(2)
	}
	fmt.Println(summary(r, os.Getenv("SHOW_COUNTS") == "true"))
	if r.status == "unsupported" {
		os.Exit(2)
	}
}
