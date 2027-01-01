package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gkzz/vee/internal/diff"
	"github.com/gkzz/vee/internal/report"
	"github.com/gkzz/vee/internal/staged"
)

func TestReferenceChecks(t *testing.T) {
	initTestRepository(t)
	if err := os.MkdirAll(".github/workflows", 0700); err != nil {
		t.Fatal(err)
	}
	stage := func(ref, image string) {
		writeFile(t, ".github/workflows/label-pr.yml", []byte("jobs:\n  label:\n    steps:\n      - uses: actions/github-script@"+ref+"\n"))
		writeFile(t, "Dockerfile.dev", []byte("FROM "+image+" AS build\n"))
		writeFile(t, "Dockerfile.dev.dockerignore", []byte("FROM "+image+"\nFROM ${SECRET}\n"))
		writeFile(t, ".github/workflows/actions.lock", []byte(ref))
		testGit(t, "add", ".")
	}
	stage("v8.0.0", "registry.example/image:22")
	commitRevision(t, "base")
	stage("v9.0.0", "registry.example:5000/image:22")
	for _, mode := range []string{"--staged", strings.TrimSpace(string(revisionGitOutput(t, "rev-parse", "HEAD"))) + "...HEAD"} {
		if mode != "--staged" {
			commitRevision(t, "head")
		}
		for _, tc := range []struct {
			flags string
			count int
		}{
			{"", 0}, {"--github-actions", 1}, {"--dockerfile", 1}, {"--github-actions --dockerfile --mise-lock-expanded --mise-min-version --mise-task-tools", 2},
		} {
			args := append([]string{mode}, strings.Fields(tc.flags)...)
			var out, diag bytes.Buffer
			if runDiffWithFormat(t.Context(), append(args, "--json"), &out, &diag, true) != 0 {
				t.Fatalf("%v: %s", args, diag.String())
			}
			r, err := report.ReadV6(out.Bytes())
			if err != nil || len(r.Changes) != tc.count {
				t.Fatalf("%v: %s, %v", args, out.String(), err)
			}
			for _, row := range r.Changes {
				if row.VersionChange == nil || *row.VersionChange != report.VersionUnknown || row.Manager == "github-actions" && row.JobID != "label" || row.Manager == "dockerfile" && row.Stage != "build" {
					t.Fatal(r.Text())
				}
			}
			if strings.Contains(tc.flags, "--dockerfile") && !strings.Contains(r.Text(), "registry.example:5000/image:22") {
				t.Fatal(r.Text())
			}
			if strings.Contains(tc.flags, "--github-actions") && !strings.Contains(r.Text(), "v9.0.0") {
				t.Fatal(r.Text())
			}
			saved := out.String()
			out.Reset()
			if runDiffWithFormat(t.Context(), args, &out, &diag, true) != 0 || out.String() != r.Text() {
				t.Fatal(out.String(), diag.String())
			}
			if tc.flags != "" {
				out.Reset()
				if runDiff(t.Context(), args, &out, &diag) != 0 || out.String() != r.Text() {
					t.Fatalf("public text %v: %s %s", args, out.String(), diag.String())
				}
			}
			out.Reset()
			if runShowWithReader([]string{"-"}, strings.NewReader(saved), &out, &diag, report.ReadV6) != 0 || out.String() != r.Text() {
				t.Fatal(out.String(), diag.String())
			}
		}
	}
}

func TestDockerStageTransitions(t *testing.T) {
	for _, tc := range []struct {
		before, after            string
		added, removed, modified int
	}{
		{"node:22 AS build", "node:24 AS build", 0, 0, 1},
		{"node:22 AS builder", "node:22 AS build", 1, 1, 0},
		{"node:22 AS builder", "node:24 AS build", 1, 1, 0},
		{"node:22 AS build", "node:22", 1, 1, 0},
		{"node:22 AS build", "previous AS build", 0, 1, 0},
	} {
		t.Run(tc.before+" to "+tc.after, func(t *testing.T) {
			initTestRepository(t)
			stage := func(image string) {
				writeFile(t, "Dockerfile", []byte("FROM alpine AS previous\nFROM "+image+"\n"))
				testGit(t, "add", "Dockerfile")
			}
			stage(tc.before)
			commitRevision(t, "base")
			base := strings.TrimSpace(string(revisionGitOutput(t, "rev-parse", "HEAD")))
			stage(tc.after)
			for _, mode := range []string{"--staged", base + "...HEAD"} {
				if mode != "--staged" {
					commitRevision(t, "head")
				}
				var out, diag bytes.Buffer
				if runDiffWithFormat(t.Context(), []string{mode, "--dockerfile", "--json"}, &out, &diag, true) != 0 {
					t.Fatal(diag.String())
				}
				r, err := report.ReadV6(out.Bytes())
				if err != nil {
					t.Fatal(err)
				}
				counts := map[report.ChangeType]int{}
				for _, row := range r.Changes {
					counts[row.ChangeType]++
				}
				if counts[report.ChangeAdded] != tc.added || counts[report.ChangeRemoved] != tc.removed || counts[report.ChangeModified] != tc.modified {
					t.Fatal(out.String())
				}
			}
		})
	}
}

func TestReferenceIncompleteAndEmptyReplay(t *testing.T) {
	initTestRepository(t)
	writeFile(t, "Dockerfile", []byte("FROM node:20 AS build\n"))
	testGit(t, "add", ".")
	commitRevision(t, "base")
	for _, tc := range []struct {
		body        string
		code, count int
	}{
		{"FROM node:20 AS build\n# only a comment\n", 0, 0},
		{"FROM node:22 AS build\nFROM ${PRIVATE_BASE} AS run\n", 1, 1},
	} {
		writeFile(t, "Dockerfile", []byte(tc.body))
		testGit(t, "add", "Dockerfile")
		var out, diag bytes.Buffer
		if runDiffWithFormat(t.Context(), []string{"--staged", "--dockerfile", "--json"}, &out, &diag, true) != tc.code {
			t.Fatalf("%s %s", out.String(), diag.String())
		}
		r, err := report.ReadV6(out.Bytes())
		if err != nil || len(r.Changes) != tc.count || strings.Contains(out.String()+diag.String(), "PRIVATE_BASE") || !slices.Contains(r.Replay.Enabled, "dockerfile.base-image") {
			t.Fatalf("%v %s", err, out.String())
		}
	}
}

func TestIncompleteWorkflowKeepsIndependentChanges(t *testing.T) {
	initTestRepository(t)
	if err := os.MkdirAll(".github/workflows", 0700); err != nil {
		t.Fatal(err)
	}
	stage := func(ref string) {
		writeFile(t, ".github/workflows/review.yaml", []byte("jobs:\n  review:\n    steps:\n      - uses: org/example@"+ref+"\n      - uses: ${{ inputs.SECRET }}\n      - run: echo PRIVATE\n"))
		testGit(t, "add", ".github")
	}
	stage("v1")
	commitRevision(t, "base")
	base := strings.TrimSpace(string(revisionGitOutput(t, "rev-parse", "HEAD")))
	stage("v2")
	for _, mode := range []string{"--staged", base + "...HEAD"} {
		if mode != "--staged" {
			commitRevision(t, "head")
		}
		var out, diag bytes.Buffer
		if runDiffWithFormat(t.Context(), []string{mode, "--github-actions", "--json", "--mise-lock"}, &out, &diag, true) != 1 {
			t.Fatalf("%s %s", out.String(), diag.String())
		}
		r, err := report.ReadV6(out.Bytes())
		if err != nil || r.Complete || len(r.Changes) != 1 || len(r.Diagnostics) != 1 || r.Diagnostics[0].Code != "workflowReferenceUnsupported" {
			t.Fatalf("%v %s", err, out.String())
		}
		for _, private := range []string{"PRIVATE", "SECRET"} {
			if strings.Contains(out.String()+diag.String(), private) {
				t.Fatal("workflow contents leaked")
			}
		}
	}
}

func TestReferenceSnapshotSelection(t *testing.T) {
	initTestRepository(t)
	if err := os.MkdirAll("services/api", 0700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, "services/api/Dockerfile.prod", []byte("FROM node:22\n"))
	testGit(t, "add", ".")
	commitRevision(t, "base")
	base := strings.TrimSpace(string(revisionGitOutput(t, "rev-parse", "HEAD")))
	writeFile(t, "services/api/Dockerfile.prod", []byte("FROM node:24\n"))
	writeFile(t, "services/api/Dockerfile.dockerignore", []byte("FROM ${UNRESOLVED}\n"))
	writeFile(t, "services/api/Containerfile", []byte("FROM ignored:1\n"))
	testGit(t, "add", ".")
	writeFile(t, "services/api/Dockerfile.prod", []byte("FROM node:26\n"))
	for _, mode := range []string{"--staged", base + "...HEAD"} {
		if mode != "--staged" {
			commitRevision(t, "head")
		}
		var out, diag bytes.Buffer
		if runDiffWithFormat(t.Context(), []string{mode, "--dockerfile", "--json", "--mise-lock-expanded", "--mise-lock-dir", "services/api"}, &out, &diag, true) != 0 {
			t.Fatalf("%s %s", out.String(), diag.String())
		}
		r, err := report.ReadV6(out.Bytes())
		if err != nil || len(r.Changes) != 1 || r.Changes[0].After.Value != "node:24" || len(r.MiseLockDirs) != 1 || r.MiseLockDirs[0] != "services/api" {
			t.Fatalf("%v %s", err, out.String())
		}
	}
}

// Reduced inputs from dotfiles #166. The Docker tag and mise version differ.
func TestReferenceNodeUpdates(t *testing.T) {
	initTestRepository(t)
	if err := os.MkdirAll(".config/textlint", 0700); err != nil {
		t.Fatal(err)
	}
	stage := func(image, version string) {
		writeFile(t, ".config/textlint/Dockerfile", []byte("FROM "+image+"\n"))
		writeFile(t, "mise.toml", []byte("[tools]\nnode = \""+version+"\"\n"))
		testGit(t, "add", ".")
	}
	stage("node:24.22.3-bookworm-slim@sha256:873f586f3794f52281bd039bf02c048a0be08fde619338f9941bad1eb6b34530", "24.22.3")
	commitRevision(t, "base")
	base := strings.TrimSpace(string(revisionGitOutput(t, "rev-parse", "HEAD")))
	stage("node:24.23.0-bookworm-slim@sha256:f3690d9da7fcdea20facb2f14f08cbd0f6e442164d8b4bae44f11e850597b48f", "24.24.0")
	for _, mode := range []string{"--staged", base + "...HEAD"} {
		if mode != "--staged" {
			commitRevision(t, "head")
		}
		var out, diag bytes.Buffer
		if runDiffWithFormat(t.Context(), []string{mode, "--dockerfile", "--json"}, &out, &diag, true) != 0 {
			t.Fatal(diag.String())
		}
		r, err := report.ReadV6(out.Bytes())
		if err != nil || len(r.Changes) != 2 || r.Changes[0].AfterImage == nil || r.Changes[0].AfterImage.Tag != "24.23.0-bookworm-slim" || r.Changes[0].AfterImage.Digest == "" || r.Changes[1].After.Value != "24.24.0" {
			t.Fatalf("%s: %v %s", mode, err, out.String())
		}
	}
}

func TestReferenceFlagsBeforeCutover(t *testing.T) {
	initTestRepository(t)
	for _, flag := range []string{"--github-actions", "--dockerfile"} {
		var out, diag bytes.Buffer
		if runDiff(t.Context(), []string{"--staged", flag, "--json"}, &out, &diag) != 1 || out.Len() != 0 || !strings.Contains(diag.String(), "JSON v6") {
			t.Fatalf("public flag %s: %s", flag, diag.String())
		}
	}
}

func TestReferenceOverlappingPath(t *testing.T) {
	initTestRepository(t)
	if err := os.MkdirAll(".github/workflows", 0700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, ".github/workflows/Dockerfile.yml", []byte("FROM node:22\n"))
	testGit(t, "add", ".")
	for _, both := range []bool{false, true} {
		args := []string{"--staged", "--json", "--dockerfile"}
		want := 0
		if both {
			args = append(args, "--github-actions")
			want = 1
		}
		var out, diag bytes.Buffer
		if code := runDiffWithFormat(t.Context(), args, &out, &diag, true); code != want {
			t.Fatalf("code %d: %s %s", code, out.String(), diag.String())
		}
		r, err := report.ReadV6(out.Bytes())
		if err != nil || len(r.Changes) != 1 || r.Changes[0].Manager != "dockerfile" || len(r.Diagnostics) != want {
			t.Fatalf("%v %s", err, out.String())
		}
	}
}

func TestReferenceOverlappingReplay(t *testing.T) {
	initTestRepository(t)
	if err := os.MkdirAll(".github/workflows", 0700); err != nil {
		t.Fatal(err)
	}
	const workflow = ".github/workflows/review.yml"
	writeFile(t, workflow, []byte("jobs:\n  review:\n    steps:\n      - uses: org/example@v1\n"))
	testGit(t, "add", ".")
	commitRevision(t, "base")
	base := strings.TrimSpace(string(revisionGitOutput(t, "rev-parse", "HEAD")))
	const shared = ".github/workflows/Dockerfile.yml"
	writeFile(t, shared, []byte("FROM node:22\n"))
	writeFile(t, workflow, []byte("jobs:\n  review:\n    steps:\n      - uses: org/example@v2\n      - uses: ${{ inputs.SECRET }}\n"))
	testGit(t, "add", ".")
	for _, mode := range []string{"--staged", base + "...HEAD"} {
		if mode != "--staged" {
			commitRevision(t, "head")
		}
		for _, tc := range []struct {
			flags                      []string
			exit, changes, diagnostics int
		}{
			{[]string{"--dockerfile"}, 0, 1, 0},
			{[]string{"--dockerfile", "--github-actions"}, 1, 2, 2},
		} {
			args := append([]string{mode}, tc.flags...)
			var out, diag bytes.Buffer
			code := runDiffWithFormat(t.Context(), append(args, "--json"), &out, &diag, true)
			if code != tc.exit || diag.Len() != 0 || strings.Contains(out.String(), "SECRET") {
				t.Fatalf("%v: JSON exit %d, stderr %q or leaked workflow input", args, code, diag.String())
			}
			r, err := report.ReadV6(out.Bytes())
			if err != nil || len(r.Changes) != tc.changes || len(r.Diagnostics) != tc.diagnostics {
				t.Fatalf("%v: %v %s", args, err, out.String())
			}
			if !slices.ContainsFunc(r.Changes, func(c report.Change) bool {
				return c.Manager == "dockerfile" && c.PackageFile == shared &&
					c.DepName == "node" && c.ChangeType == report.ChangeAdded &&
					c.Before == nil && c.After != nil && c.After.Value == "node:22"
			}) {
				t.Fatalf("%v: expected node:22 addition in %s: %s", args, shared, out.String())
			}
			text := r.Text()
			if !strings.Contains(text, "node:22") {
				t.Fatalf("lost confirmed image: %s", text)
			}
			if tc.diagnostics > 0 {
				if !slices.ContainsFunc(r.Changes, func(c report.Change) bool {
					return c.Manager == "github-actions" && c.PackageFile == workflow &&
						c.JobID == "review" && c.DepName == "org/example" && c.ChangeType == report.ChangeModified &&
						c.Before != nil && c.Before.Value == "v1" && c.After != nil && c.After.Value == "v2"
				}) {
					t.Fatalf("%v: expected org/example v1 → v2 in %s: %s", args, workflow, out.String())
				}
				if r.Diagnostics[0].PackageFile != shared || r.Diagnostics[1].PackageFile != workflow {
					t.Fatalf("unexpected diagnostic order: %+v", r.Diagnostics)
				}
				if !strings.Contains(text, "org/example") || strings.Contains(text, "changed requirement") {
					t.Fatalf("unexpected incomplete result: %s", text)
				}
			}
			checkReferenceReplay(t, args, out.Bytes(), tc.exit)
		}
	}
}

func checkReferenceReplay(t *testing.T, args []string, saved []byte, want int) (string, string) {
	t.Helper()
	var text, diagnostics bytes.Buffer
	directCode := runDiffWithFormat(t.Context(), args, &text, &diagnostics, true)
	if directCode != want {
		t.Fatalf("%v: direct text exit %d, want %d", args, directCode, want)
	}
	path := filepath.Join(t.TempDir(), "report.json")
	writeFile(t, path, saved)
	for _, source := range []string{path, "-"} {
		var out, diag bytes.Buffer
		var stdin bytes.Reader
		if source == "-" {
			stdin.Reset(saved)
		}
		code := runShowWithReader([]string{source}, &stdin, &out, &diag, report.ReadV6)
		statusMatches := code == want
		stdoutMatches := out.String() == text.String()
		stderrMatches := diag.String() == diagnostics.String()
		if !statusMatches || !stdoutMatches || !stderrMatches {
			t.Fatalf("%v via %s: exit %d (matches=%t), stdout matches=%t, stderr matches=%t", args, source, code, statusMatches, stdoutMatches, stderrMatches)
		}
	}
	return text.String(), diagnostics.String()
}

func TestReferencePlanRevalidatesBaselineSelection(t *testing.T) {
	initTestRepository(t)
	writeFile(t, ".veerc.json", []byte(`{"managers":{"dockerfile":{"baseImage":{"enabled":true}}}}`))
	writeFile(t, "Dockerfile", []byte("FROM node:20\n"))
	testGit(t, "add", ".")
	commitRevision(t, "base")
	writeFile(t, ".veerc.json", []byte("{}"))
	writeFile(t, "Dockerfile", []byte("FROM node:22\n"))
	testGit(t, "add", ".")
	changes, err := staged.ReadChanges(t.Context(), diff.Options{}, resolveSettings)
	if err != nil || len(changes.Requirements) != 1 {
		t.Fatalf("baseline check: %+v, %v", changes.Requirements, err)
	}
	if issue := changes.RevalidationIssue(); issue != "" {
		t.Fatal(issue)
	}
	writeFile(t, "Dockerfile", []byte("FROM node:24\n"))
	testGit(t, "add", "Dockerfile")
	if got := changes.RevalidationIssue(); got != "snapshot_changed_during_review" {
		t.Fatalf("expected changed Dockerfile in revalidation, got %q", got)
	}
}

func TestReferenceReplayWithUnavailableLock(t *testing.T) {
	initTestRepository(t)
	for _, dir := range []string{".config/mise", ".github/workflows"} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	const workflow = ".github/workflows/ci.yml"
	writeFile(t, ".config/mise/config.toml", []byte("tools.node='20'\n"))
	testGit(t, "add", ".")
	commitRevision(t, "base")
	writeFile(t, ".config/mise/config.toml", []byte("tools.node='22'\n"))
	writeFile(t, "Dockerfile", []byte("FROM node:22 AS build\n"))
	writeFile(t, workflow, []byte("jobs:\n  lint:\n    steps:\n      - uses: org/check@v2\n      - uses: ${{ inputs.PRIVATE }}\n"))
	testGit(t, "add", ".")
	for _, mode := range []string{"--staged", strings.TrimSpace(string(revisionGitOutput(t, "rev-parse", "HEAD"))) + "...HEAD"} {
		if mode != "--staged" {
			commitRevision(t, "head")
		}
		for _, tc := range []struct {
			flags []string
			exit  int
		}{
			{[]string{"--dockerfile"}, 0},
			{[]string{"--dockerfile", "--github-actions"}, 1},
		} {
			args := append([]string{mode, "--mise-lock"}, tc.flags...)
			var out, diag bytes.Buffer
			code := runDiffWithFormat(t.Context(), append(args, "--json"), &out, &diag, true)
			if strings.Contains(out.String(), "PRIVATE") {
				t.Fatalf("%v: private workflow input leaked to JSON stdout", args)
			}
			if strings.Contains(diag.String(), "PRIVATE") {
				t.Fatalf("%v: private workflow input leaked to JSON stderr", args)
			}
			if code != tc.exit || diag.Len() != 0 {
				t.Fatalf("%v: unexpected JSON result (exit %d)", args, code)
			}
			r, err := report.ReadV6(out.Bytes())
			if err != nil {
				t.Fatal(err)
			}
			if r.MiseLock == nil || r.MiseLock.Status != "unavailable" || len(r.MiseLock.Updates) != 0 {
				t.Fatalf("%v: expected an unavailable fixed lock without updates", args)
			}
			if !slices.ContainsFunc(r.Changes, func(c report.Change) bool {
				return c.Manager == "mise" && c.PackageFile == ".config/mise/config.toml" && c.DepName == "node" &&
					c.ChangeType == report.ChangeModified && c.Before != nil && c.Before.Value == "20" &&
					c.After != nil && c.After.Value == "22"
			}) {
				t.Fatalf("%v: expected the mise node 20 to 22 modification", args)
			}
			if !slices.ContainsFunc(r.Changes, func(c report.Change) bool {
				return c.Manager == "dockerfile" && c.PackageFile == "Dockerfile" && c.Stage == "build" &&
					c.DepName == "node" && c.ChangeType == report.ChangeAdded &&
					c.Before == nil && c.After != nil && c.After.Value == "node:22"
			}) {
				t.Fatalf("%v: expected node:22 addition in Dockerfile stage build", args)
			}
			text := r.Text()
			if strings.Count(text, "Mise lock data unavailable.") != 1 || !strings.Contains(text, "20 → 22") || !strings.Contains(text, "node:22") {
				t.Fatalf("%v: missing confirmed change or incorrect lock notice count", args)
			}
			if r.Replay == nil || r.Replay.LockMode != "fixed" || !slices.Contains(r.Replay.Enabled, "dockerfile.base-image") ||
				slices.Contains(r.Replay.Enabled, "github-actions.step") != slices.Contains(tc.flags, "--github-actions") {
				t.Fatalf("%v: unexpected replay scope", args)
			}
			if tc.exit == 0 {
				if !r.Complete || len(r.Diagnostics) != 0 || len(r.Changes) != 2 || !strings.Contains(text, "2 changed requirements") {
					t.Fatalf("%v: unavailable lock should preserve complete totals", args)
				}
			} else {
				if r.Complete || len(r.Diagnostics) != 1 || r.Diagnostics[0].PackageFile != workflow || r.Diagnostics[0].Code != "workflowReferenceUnsupported" {
					t.Fatalf("%v: expected one unsupported workflow reference", args)
				}
				if ctx := r.Diagnostics[0].Context; ctx == nil || ctx.JobID != "lint" {
					t.Fatalf("%v: expected workflow diagnostic for job lint", args)
				}
				if len(r.Changes) != 3 || !strings.Contains(text, "Comparison incomplete") || !strings.Contains(text, "org/check") {
					t.Fatalf("%v: missing confirmed changes in incomplete comparison", args)
				}
				if strings.Contains(text, "changed requirement") || strings.Contains(text, "tool update") {
					t.Fatalf("%v: unexpected totals in incomplete comparison", args)
				}
				if !slices.ContainsFunc(r.Changes, func(c report.Change) bool {
					return c.Manager == "github-actions" && c.PackageFile == workflow && c.JobID == "lint" &&
						c.DepName == "org/check" && c.ChangeType == report.ChangeAdded &&
						c.Before == nil && c.After != nil && c.After.Value == "v2"
				}) {
					t.Fatalf("%v: expected org/check v2 addition in lint job", args)
				}
			}
			direct, stderr := checkReferenceReplay(t, args, out.Bytes(), tc.exit)
			if strings.Contains(direct, "PRIVATE") {
				t.Fatalf("%v: private workflow input leaked to direct stdout", args)
			}
			if strings.Contains(stderr, "PRIVATE") {
				t.Fatalf("%v: private workflow input leaked to direct stderr", args)
			}
			if direct != text {
				t.Fatalf("%v: direct stdout differs from the checked report text", args)
			}
			wantDiagnostic := ""
			if tc.exit != 0 {
				wantDiagnostic = workflow + ": Cannot compare a workflow step reference.\n"
			}
			if stderr != wantDiagnostic {
				t.Fatalf("%v: expected direct stderr %q", args, wantDiagnostic)
			}
		}
	}
}
