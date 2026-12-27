package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeInput(t *testing.T, repo, name, content string) {
	t.Helper()
	file := filepath.Join(repo, name)
	if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

func snapshot(t *testing.T, repo string) string {
	t.Helper()
	historyGit(t, repo, "add", "-A")
	historyGit(t, repo, "commit", "-qm", "fixture")
	return historyGit(t, repo, "rev-parse", "HEAD")
}

func TestSelectedRoots(t *testing.T) {
	ctx := context.Background()
	repo := historyRepo(t)
	const worker = ".github/actions/publish-worker"
	addPair := func(dir, lock string) {
		writeInput(t, repo, dir+"/package.json", "{}")
		writeInput(t, repo, dir+"/pnpm-lock.yaml", lock)
	}
	check := func(base, head, inputs, coverage string) rootReport {
		t.Helper()
		got := selectedRoots(ctx, repo, base, head, true)
		if got.Inputs != inputs || got.Coverage != coverage {
			t.Fatalf("%s/%s: %+v", inputs, coverage, got)
		}
		return got
	}
	writeInput(t, repo, "outside/package.json", "{}")
	empty := snapshot(t, repo)
	if r := check(empty, empty, "none", "none"); r.summary(true) != "No applicable pnpm input pairs were found in selected locations. No dependency graph comparison was performed." {
		t.Fatal(r)
	}
	check(empty, strings.Repeat("0", 40), "indeterminate", "unavailable")

	// Reproduce the corp addition without copying any private package data.
	multi := historyLock + "---\n" + historyLock
	addPair(".", multi)
	addPair(worker, multi)
	base := snapshot(t, repo)
	got := check(base, base, "unchanged", "unavailable")
	if got.summary(false) != "- No changes to package.json or pnpm-lock.yaml in selected locations.\n- No dependency paths could be compared.\n\nReview the Git diff for package.json and pnpm-lock.yaml changes." {
		t.Fatal(got)
	}
	addPair("tests", multi)
	head := snapshot(t, repo)
	got = check(base, head, "changed", "unavailable")
	if len(got.Pairs) != 3 || got.Pairs[1].Reason != "pair added" || got.Pairs[2].Root != worker ||
		got.summary(true) != "- Changes to package.json or pnpm-lock.yaml in selected locations.\n- No dependency paths could be compared.\n\nReview the Git diff for package.json and pnpm-lock.yaml changes." {
		t.Fatal(got)
	}

	before, err := os.ReadFile("../testdata/traversal/pnpm-lock.base.yaml")
	if err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile("../testdata/traversal/pnpm-lock.downgrade.yaml")
	if err != nil {
		t.Fatal(err)
	}
	addPair(".", string(before))
	addPair("tests", string(before))
	base = snapshot(t, repo)
	addPair("tests", string(after))
	head = snapshot(t, repo)
	got = check(base, head, "changed", "partial")
	if got.Pairs[0].Lockfile != "unchanged" || got.Pairs[1].Lockfile != "changed" || got.Pairs[2].Reason == "" ||
		got.summary(true) != "- Changes to package.json or pnpm-lock.yaml in selected locations.\n- Some dependency paths could not be compared.\n\nReview the Git diff for package.json and pnpm-lock.yaml changes.\n\nVersion changes on matched paths: 0 direct, 1 transitive, transitive downgrades: 1" {
		t.Fatal(got)
	}
	if got.summary(false) != "- Changes to package.json or pnpm-lock.yaml in selected locations.\n- Some dependency paths could not be compared.\n\nReview the Git diff for package.json and pnpm-lock.yaml changes." {
		t.Fatal(got)
	}
	addPair(".", string(after))
	got = check(base, snapshot(t, repo), "changed", "partial")
	if got.total.transitive != 2 || got.total.downgrades != 2 {
		t.Fatal(got)
	}

	addPair(worker, historyLock)
	base = snapshot(t, repo)
	check(base, base, "unchanged", "complete")
	writeInput(t, repo, worker+"/package.json", "{ }")
	head = snapshot(t, repo)
	got = check(base, head, "changed", "complete")
	if got.Pairs[2].Manifest != "changed" || got.Pairs[2].Lockfile != "unchanged" || got.total.transitive != 0 {
		t.Fatal(got)
	}
	historyGit(t, repo, "rm", "-q", "tests/pnpm-lock.yaml")
	got = check(head, snapshot(t, repo), "changed", "partial")
	if got.Pairs[1].Reason != "incomplete pair" {
		t.Fatal(got)
	}
}

func TestUnsafeInputsDoNotMaskOtherChanges(t *testing.T) {
	repo := historyRepo(t)
	writeInput(t, repo, "package.json", "{}")
	historyGit(t, repo, "add", "package.json")
	base := historyCommit(t, repo, historyLock, "base")
	if err := os.Symlink("..", filepath.Join(repo, ".github")); err != nil {
		t.Skip(err)
	}
	head := snapshot(t, repo)
	got := selectedRoots(context.Background(), repo, base, head, false)
	if got.Inputs != "indeterminate" || got.Coverage != "partial" || got.Pairs[0].Counts != "" {
		t.Fatal(got)
	}
	writeInput(t, repo, "package.json", "{ }")
	got = selectedRoots(context.Background(), repo, base, snapshot(t, repo), false)
	if got.Inputs != "changed" || got.Coverage != "partial" {
		t.Fatal(got)
	}
}

func TestPairGaps(t *testing.T) {
	file := func(text string) input { return input{data: []byte(text), present: true} }
	good := pair{file("{}"), file(historyLock)}
	orphan := pair{lock: good.lock}
	unsafe := pair{good.manifest, input{unknown: true}}
	foreign := pair{good.manifest, file(strings.Replace(historyLock, ".:", "other:", 1))}
	broken := pair{good.manifest, file(strings.Replace(historyLock, "tool@1.0.0", "missing@1.0.0", 1))}
	for _, tc := range []struct {
		a, b   pair
		reason string
	}{
		{good, pair{}, "pair removed"},
		{orphan, orphan, "incomplete pair"},
		{good, unsafe, "unsafe or unreadable input"},
		{foreign, foreign, "expected local importer"},
		{broken, broken, "incomplete traversal"},
	} {
		p, _, matched := comparePair("tests", tc.a, tc.b)
		if matched || p.Coverage != "unavailable" || p.Reason != tc.reason {
			t.Fatal(p)
		}
	}
}

func TestFileChangeWithUnreadablePresentInput(t *testing.T) {
	missing := input{}
	unreadable := input{present: true, unknown: true}
	unknownPresence := input{unknown: true}
	for _, tc := range []struct {
		name string
		a, b input
		want string
	}{
		{"added but unreadable", missing, unreadable, "added"},
		{"removed but unreadable", unreadable, missing, "removed"},
		{"presence unknown", unknownPresence, input{present: true}, "indeterminate"},
		{"one content unreadable", input{present: true}, unreadable, "indeterminate"},
		{"missing and unknown", missing, unknownPresence, "indeterminate"},
		{"both contents unreadable", unreadable, unreadable, "indeterminate"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := fileChange(tc.a, tc.b); got != tc.want {
				t.Fatalf("fileChange() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestPairUnreadableInputSkipsGraphComparison(t *testing.T) {
	file := func(text string) input { return input{data: []byte(text), present: true} }
	lock := file(historyLock)
	missing := input{}
	unreadable := input{present: true, unknown: true}
	for _, tc := range []struct {
		name, want string
		a, b       pair
	}{
		{"added but unreadable", "added", pair{manifest: missing, lock: lock}, pair{manifest: unreadable, lock: lock}},
		{"removed but unreadable", "removed", pair{manifest: unreadable, lock: lock}, pair{manifest: missing, lock: lock}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, _, matched := comparePair("tests", tc.a, tc.b)
			if matched || p.Manifest != tc.want || p.Coverage != "unavailable" || p.Reason != "unsafe or unreadable input" {
				t.Fatalf("unexpected result: %+v, matched %v", p, matched)
			}
		})
	}
}

func TestSelectedRootsOversizedAddedManifest(t *testing.T) {
	repo := historyRepo(t)
	base := historyCommit(t, repo, historyLock, "base")
	writeInput(t, repo, "package.json", strings.Repeat("x", (16<<20)+1))
	head := snapshot(t, repo)
	got := selectedRoots(context.Background(), repo, base, head, false)
	if got.Inputs != "changed" || got.Coverage != "unavailable" || len(got.Pairs) != 1 ||
		got.Pairs[0].Manifest != "added" || got.Pairs[0].Reason != "unsafe or unreadable input" {
		t.Fatalf("unexpected result: %+v", got)
	}
}
