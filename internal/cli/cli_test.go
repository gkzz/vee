package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gkzz/vee/internal/adapter/osv"
	"github.com/gkzz/vee/internal/evidence"
	"github.com/gkzz/vee/internal/review"
)

func TestReviewMissingEvidence(t *testing.T) {
	repo := testRepository(t)
	var out bytes.Buffer
	if code := Run(context.Background(), []string{"review", "--staged", "--evidence", repo + "/missing", "--format", "json"}, &out, &out, time.Now()); code != 3 {
		t.Fatalf("missing evidence status = %d, want 3: %s", code, &out)
	}
}

func TestParseOnlineOSVOptions(t *testing.T) {
	tests := []struct {
		name        string
		args        []string
		wantTargets int
		wantError   bool
	}{
		{name: "opt in without targets", args: []string{"review", "--staged", "--allow-osv"}, wantTargets: 0},
		{name: "repeatable exact targets", args: []string{
			"review", "--staged", "--allow-osv",
			"--allow-osv-target", "example.org/lib@v1.0.0",
			"--allow-osv-target", "example.org/lib@v1.1.0",
		}, wantTargets: 2},
		{name: "target requires opt in", args: []string{"review", "--staged", "--allow-osv-target", "example.org/lib@v1.0.0"}, wantError: true},
		{name: "evidence cannot be combined", args: []string{"review", "--staged", "--allow-osv", "--evidence", "evidence.json"}, wantError: true},
		{name: "empty evidence flag cannot be combined", args: []string{"review", "--staged", "--allow-osv", "--evidence", ""}, wantError: true},
		{name: "invalid version", args: []string{"review", "--staged", "--allow-osv", "--allow-osv-target", "example.org/lib@latest"}, wantError: true},
		{name: "missing version", args: []string{"review", "--staged", "--allow-osv", "--allow-osv-target", "example.org/lib@"}, wantError: true},
		{name: "missing module", args: []string{"review", "--staged", "--allow-osv", "--allow-osv-target", "@v1.0.0"}, wantError: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var diagnostics bytes.Buffer
			got, err := parseOptions(test.args, &diagnostics)
			if !test.wantError {
				if err != nil || !got.allowOSV || len(got.allowOSVTargets) != test.wantTargets {
					t.Fatalf("options = %+v, err = %v, diagnostics = %s", got, err, diagnostics.String())
				}
				return
			}
			if err == nil {
				t.Fatalf("expected argument error, got %+v", got)
			}
		})
	}
}

type fakeOnlineOSVClient struct {
	batches     [][]osv.Target
	idsByTarget map[osv.Target][]string
	ids         []string
	onBatch     func()
}

func (client *fakeOnlineOSVClient) QueryBatch(_ context.Context, targets []osv.Target) osv.Batch {
	client.batches = append(client.batches, append([]osv.Target(nil), targets...))
	if client.onBatch != nil {
		client.onBatch()
	}
	result := osv.Batch{Lookups: make([]osv.Lookup, len(targets))}
	for i, target := range targets {
		ids := client.ids
		if client.idsByTarget != nil {
			ids = client.idsByTarget[target]
		}
		result.Lookups[i] = osv.Lookup{Target: target, Complete: true, IDs: slices.Clone(ids), Pages: 1}
	}
	return result
}

func (client *fakeOnlineOSVClient) GetAdvisory(context.Context, string) (osv.Advisory, error) {
	return osv.Advisory{}, errors.New("unexpected advisory lookup")
}

func TestOnlineOSVCLIUsesExplicitAuthorization(t *testing.T) {
	testRepository(t)
	t.Setenv("GOPRIVATE", "")

	t.Run("no authorized targets sends no request and ignores offline evidence path", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", "relative")
		client := &fakeOnlineOSVClient{}
		var output bytes.Buffer
		status := run(context.Background(), []string{"review", "--staged", "--allow-osv", "--format", "json"},
			&output, &output, time.Now(), client)
		if status != 3 || len(client.batches) != 0 {
			t.Fatalf("status = %d, requests = %d, output = %s", status, len(client.batches), output.String())
		}
		var report review.Report
		if err := json.Unmarshal(output.Bytes(), &report); err != nil {
			t.Fatalf("decode online report: %v, output = %s", err, output.String())
		}
		if len(report.Changes) != 1 || report.Changes[0].Result != "UNKNOWN" {
			t.Fatalf("online report = %+v", report)
		}
	})

	t.Run("authorized before and after are queried together", func(t *testing.T) {
		client := &fakeOnlineOSVClient{}
		var output bytes.Buffer
		args := []string{
			"review", "--staged", "--allow-osv", "--format", "json",
			"--allow-osv-target", "example.org/lib@v1.0.0",
			"--allow-osv-target", "example.org/lib@v1.1.0",
		}
		status := run(context.Background(), args, &output, &output, time.Now(), client)
		if status != 0 || len(client.batches) != 1 || len(client.batches[0]) != 2 {
			t.Fatalf("status = %d, batches = %+v, output = %s", status, client.batches, output.String())
		}
		want := []osv.Target{{Module: "example.org/lib", Version: "v1.0.0"}, {Module: "example.org/lib", Version: "v1.1.0"}}
		if !reflect.DeepEqual(client.batches[0], want) {
			t.Fatalf("batch = %+v, want %+v", client.batches[0], want)
		}
	})

	t.Run("GOPRIVATE excludes an otherwise authorized target", func(t *testing.T) {
		testRepository(t)
		t.Setenv("GOPRIVATE", "example.org/*")
		client := &fakeOnlineOSVClient{}
		var output bytes.Buffer
		args := []string{"review", "--staged", "--allow-osv", "--format", "json",
			"--allow-osv-target", "example.org/lib@v1.0.0",
			"--allow-osv-target", "example.org/lib@v1.1.0"}
		status := run(context.Background(), args, &output, &output, time.Now(), client)
		if status != 3 || len(client.batches) != 0 {
			t.Fatalf("status = %d, batches = %+v, output = %s", status, client.batches, output.String())
		}
	})

	t.Run("proven absent before side is not queried and new finding blocks", func(t *testing.T) {
		testAddedRepository(t)
		t.Setenv("GOPRIVATE", "")
		client := &fakeOnlineOSVClient{ids: []string{"GO-2026-0001"}}
		var output bytes.Buffer
		args := []string{"review", "--staged", "--allow-osv", "--format", "json",
			"--allow-osv-target", "example.org/lib@v1.0.0"}
		status := run(context.Background(), args, &output, &output, time.Now(), client)
		want := []osv.Target{{Module: "example.org/lib", Version: "v1.0.0"}}
		if status != 4 || len(client.batches) != 1 || !reflect.DeepEqual(client.batches[0], want) {
			t.Fatalf("status = %d, batches = %+v, output = %s", status, client.batches, output.String())
		}
		var report review.Report
		if err := json.Unmarshal(output.Bytes(), &report); err != nil {
			t.Fatalf("decode online report: %v, output = %s", err, output.String())
		}
		if len(report.Recovery) != 1 || report.Recovery[0].Side != "after" || report.Recovery[0].Reason != "advisory_newly_reported" {
			t.Fatalf("missing target advisory recovery: %+v", report.Recovery)
		}
		if len(report.Changes) != 1 || report.Changes[0].Result != "FAIL" ||
			len(report.Changes[0].Introduced) != 1 || report.Changes[0].Introduced[0].ID != "GO-2026-0001" {
			t.Fatalf("new advisory is missing from review: %+v", report)
		}
	})

	t.Run("snapshot is revalidated after collection", func(t *testing.T) {
		repo := testRepository(t)
		t.Setenv("GOPRIVATE", "")
		client := &fakeOnlineOSVClient{}
		client.onBatch = func() {
			writeFile(t, filepath.Join(repo, "go.mod"), []byte("module example.org/project\n\ngo 1.27\n\nrequire example.org/lib v1.2.0\n"))
			testGit(t, "add", "go.mod")
		}
		var output bytes.Buffer
		args := []string{"review", "--staged", "--allow-osv", "--format", "json",
			"--allow-osv-target", "example.org/lib@v1.0.0",
			"--allow-osv-target", "example.org/lib@v1.1.0"}
		status := run(context.Background(), args, &output, &output, time.Now(), client)
		if status != 1 || len(client.batches) != 1 {
			t.Fatalf("status = %d, batches = %+v, output = %s", status, client.batches, output.String())
		}
		var report review.Report
		if err := json.Unmarshal(output.Bytes(), &report); err != nil {
			t.Fatalf("decode online report: %v, output = %s", err, output.String())
		}
		if len(report.Recovery) != 1 || report.Recovery[0].ReasonIndex == nil || *report.Recovery[0].ReasonIndex != 0 ||
			report.Recovery[0].Reason != "snapshot_changed_during_review" || !strings.Contains(report.Recovery[0].Message, "HEAD") {
			t.Fatalf("missing snapshot recovery: %+v", report.Recovery)
		}
		if !slices.Contains(report.Reasons, "snapshot_changed_during_review") {
			t.Fatalf("review did not report snapshot mutation: %+v", report)
		}
	})
}

func TestOnlineOSVSharedQueryAcrossManifests(t *testing.T) {
	reviewSharedOSVTarget(t, &fakeOnlineOSVClient{}, 0)
}

func TestOnlineOSVSharedTargetHasIndependentResults(t *testing.T) {
	client := &fakeOnlineOSVClient{idsByTarget: map[osv.Target][]string{
		{Module: "example.org/lib", Version: "v1.1.0"}: {"OSV-A"},
		{Module: "example.org/lib", Version: "v1.2.0"}: {"OSV-A"},
	}}
	report := reviewSharedOSVTarget(t, client, 4)
	one := 1
	if !reflect.DeepEqual(report.BlockingReasons, []review.BlockingReason{{Code: "advisory_newly_reported", ChangeIndex: &one}}) {
		t.Fatalf("expected a new advisory for the service module: %+v", report.BlockingReasons)
	}
	if len(report.Checklist) != 4 || report.Checklist[0].Kind != "still_reported" || report.Checklist[0].ChangeIndex != 0 ||
		report.Checklist[2].Kind != "introduced" || report.Checklist[2].ChangeIndex != 1 {
		t.Fatalf("expected separate review suggestions: %+v", report.Checklist)
	}
	root, service := report.Changes[0], report.Changes[1]
	if root.Path != "go.mod" || root.Result != "PASS" || len(root.Introduced) != 0 ||
		len(root.StillReported) != 1 || root.StillReported[0].ID != "OSV-A" {
		t.Fatalf("expected a persistent advisory in the root module: %+v", root)
	}
	if service.Path != "service/go.mod" || service.Result != "FAIL" || len(service.StillReported) != 0 ||
		len(service.Introduced) != 1 || service.Introduced[0].ID != "OSV-A" {
		t.Fatalf("expected a new advisory in the service module: %+v", service)
	}
	if report.Decision != "BLOCK" || len(report.Recovery) != 1 || report.Recovery[0].ChangeIndex == nil ||
		*report.Recovery[0].ChangeIndex != 1 || report.Recovery[0].Side != "after" || report.Recovery[0].Reason != "advisory_newly_reported" {
		t.Fatalf("expected only the service module to block: %s, %+v", report.Decision, report.Recovery)
	}
}

func reviewSharedOSVTarget(t *testing.T, client *fakeOnlineOSVClient, wantStatus int) review.Report {
	t.Helper()
	testRepository(t)
	t.Setenv("GOPRIVATE", "")
	const service = "module example.org/service\n\nrequire example.org/lib "
	stageManifests(t, map[string]string{"service/go.mod": service + "v1.0.0\n"})
	testGit(t, "-c", "commit.gpgsign=false", "commit", "-qm", "baseline")
	stageManifests(t, map[string]string{
		"go.mod":         "module example.org/project\n\ngo 1.27\n\nrequire example.org/lib v1.2.0\n",
		"service/go.mod": service + "v1.2.0\n",
	})
	args := []string{"review", "--staged", "--allow-osv", "--format", "json"}
	for _, v := range []string{"v1.0.0", "v1.1.0", "v1.2.0"} {
		args = append(args, "--allow-osv-target", "example.org/lib@"+v)
	}
	var output bytes.Buffer
	status := run(t.Context(), args, &output, &output, time.Now(), client)
	var report review.Report
	if err := json.Unmarshal(output.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	want := []osv.Target{
		{Module: "example.org/lib", Version: "v1.1.0"},
		{Module: "example.org/lib", Version: "v1.2.0"},
		{Module: "example.org/lib", Version: "v1.0.0"},
	}
	if status != wantStatus || len(client.batches) != 1 || !slices.Equal(client.batches[0], want) ||
		report.OnlineOSV == nil || !slices.Equal(report.OnlineOSV.Targets, want) || len(report.Changes) != 2 {
		t.Fatalf("exit %d, batches %v, report %s", status, client.batches, output.String())
	}
	for i, before := range []int{0, 2} {
		change := report.Changes[i]
		if change.BeforeOSV == nil || change.BeforeOSV.Query == nil || *change.BeforeOSV.Query != before ||
			change.AfterOSV == nil || change.AfterOSV.Query == nil || *change.AfterOSV.Query != 1 {
			t.Fatalf("wrong query positions for %s: %s", change.Path, output.String())
		}
	}
	return report
}

func TestOnlineOSVQueriesSupportedSideOfUnsupportedVersionChange(t *testing.T) {
	for _, tc := range []struct {
		name, before, after string
		allowed             string
	}{
		{name: "unsupported After", before: "v1.0.0", after: "v1.2", allowed: "v1.0.0"},
		{name: "unsupported Before", before: "v1.0", after: "v1.2.0", allowed: "v1.2.0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			testRepository(t)
			t.Setenv("GOPRIVATE", "")
			stageVersion := func(version string) {
				t.Helper()
				writeFile(t, "go.mod", []byte("module example.org/project\nrequire example.org/lib "+version+"\n"))
				testGit(t, "add", "go.mod")
			}
			stageVersion(tc.before)
			testGit(t, "-c", "commit.gpgsign=false", "commit", "-qm", "before")
			stageVersion(tc.after)

			client := &fakeOnlineOSVClient{ids: []string{"OSV-A"}}
			var output bytes.Buffer
			args := []string{"review", "--staged", "--allow-osv", "--format", "json",
				"--allow-osv-target", "example.org/lib@" + tc.allowed}
			status := run(context.Background(), args, &output, &output, time.Now(), client)
			want := [][]osv.Target{{{Module: "example.org/lib", Version: tc.allowed}}}
			if status != 3 || !reflect.DeepEqual(client.batches, want) {
				t.Fatalf("status = %d, batches = %+v, want status 3 and %+v", status, client.batches, want)
			}
			var report review.Report
			if err := json.Unmarshal(output.Bytes(), &report); err != nil {
				t.Fatalf("decode OSV report: %v", err)
			}
			if len(report.Changes) != 1 {
				t.Fatalf("changes = %+v, want one change", report.Changes)
			}
			got := report.Changes[0]
			complete, excluded, findings := got.BeforeOSV, got.AfterOSV, got.BeforeFindings
			if tc.allowed == tc.after {
				complete, excluded, findings = got.AfterOSV, got.BeforeOSV, got.AfterFindings
			}
			if got.Result != "UNKNOWN" || complete.Status != "Complete" || excluded.Status != "NotChecked" ||
				excluded.Reason != "unsupported_target" || len(findings) != 1 || findings[0].ID != "OSV-A" {
				t.Fatalf("comparison = %s, supported = %+v, unsupported = %+v, findings = %+v",
					got.Result, complete, excluded, findings)
			}
		})
	}
}

func initTestRepository(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	t.Chdir(repo)
	// An inherited GIT_CONFIG can redirect git config writes outside the repository.
	t.Setenv("GIT_AUTHOR_NAME", "vee")
	t.Setenv("GIT_AUTHOR_EMAIL", "vee@example.invalid")
	t.Setenv("GIT_COMMITTER_NAME", "vee")
	t.Setenv("GIT_COMMITTER_EMAIL", "vee@example.invalid")
	testGit(t, "init", "-q")
	return repo
}

func testAddedRepository(t *testing.T) string {
	t.Helper()
	repo := initTestRepository(t)
	writeFile(t, "go.mod", []byte("module example.org/project\n\ngo 1.27\n"))
	testGit(t, "add", "go.mod")
	testGit(t, "-c", "commit.gpgsign=false", "commit", "-qm", "baseline")
	writeFile(t, "go.mod", []byte("module example.org/project\n\ngo 1.27\n\nrequire example.org/lib v1.0.0\n"))
	testGit(t, "add", "go.mod")
	return repo
}

func testRepository(t *testing.T) string {
	t.Helper()
	repo := initTestRepository(t)
	write := func(version string) {
		t.Helper()
		if err := os.WriteFile("go.mod", []byte("module example.org/project\n\ngo 1.27\n\nrequire example.org/lib "+version+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
		testGit(t, "add", "go.mod")
	}
	write("v1.0.0")
	testGit(t, "-c", "commit.gpgsign=false", "commit", "-qm", "baseline")
	write("v1.1.0")
	return repo
}

func TestReviewEvidenceAndAlternatives(t *testing.T) {
	testRepository(t)
	now := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	existing := []evidence.Finding{{ID: "GO-EXISTING", Aliases: []string{"CVE-EXISTING"}}}
	fixture := evidence.Snapshot{
		Schema:     1,
		Provenance: evidence.Provenance{Source: "fixture", ProviderVersion: "v1.0.0", Dataset: "fixture-1", DatasetUpdatedAt: &now, GeneratedAt: now},
		Targets: []evidence.Observation{
			{Module: "example.org/lib", Version: "v1.0.0", Findings: existing},
			{Module: "example.org/lib", Version: "v1.1.0", Findings: []evidence.Finding{{ID: "CVE-EXISTING"}, {ID: "CVE-EXISTING"}}},
			{Module: "example.org/lib", Version: "v1.10.0", Published: true, Findings: []evidence.Finding{}},
			{Module: "example.org/lib", Version: "v1.2.0", Published: true, Findings: []evidence.Finding{{ID: "OTHER"}}},
			{Module: "example.org/lib", Version: "v1.3.0", Published: true, Findings: []evidence.Finding{}},
			{Module: "example.org/lib", Version: "v1.2.1", Findings: []evidence.Finding{}},
		},
	}
	sync := func(want int) {
		t.Helper()
		var output bytes.Buffer
		if code := Run(context.Background(), []string{"sync", "--from", "incoming.json", "--evidence", "installed.json"}, &output, &output, now); code != want {
			t.Fatalf("sync status %d, want %d: %s", code, want, &output)
		}
	}
	install := func() {
		t.Helper()
		data, err := json.Marshal(fixture)
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, "incoming.json", data)
		sync(0)
	}
	originalIndex, err := os.ReadFile(".git/index")
	if err != nil {
		t.Fatal(err)
	}
	// Review must use the staged version even when the working copy now differs.
	writeFile(t, "go.mod", []byte("unstaged content"))
	install()
	allowed := reviewOutput(t, now, 0)
	if allowed.Changes[0].After != "v1.1.0" || allowed.Changes[0].Result != "PASS" || allowed.Changes[0].Suggestion != "v1.3.0" {
		t.Fatalf("unexpected review: %+v", allowed)
	}

	persistent := allowed.Changes[0].StillReported
	if allowed.Decision != "ALLOW" || len(allowed.Changes[0].AfterFindings) != 2 || len(persistent) != 1 || persistent[0].ID != "CVE-EXISTING" {
		t.Fatalf("expected the shared advisory under its target ID: %+v", allowed)
	}
	if len(allowed.Checklist) == 0 || allowed.Checklist[0].Kind != "still_reported" ||
		allowed.Checklist[0].ChangeIndex != 0 || !slices.Equal(allowed.Checklist[0].Fields, []string{"still_reported"}) {
		t.Fatalf("missing persistent advisory suggestion: %+v", allowed.Checklist)
	}
	var text bytes.Buffer
	args := []string{"review", "--staged", "--evidence", "installed.json"}
	if code := Run(context.Background(), args, &text, &text, now); code != 0 ||
		!strings.Contains(text.String(), `Still reported "CVE-EXISTING"`) || strings.Count(text.String(), "CVE-EXISTING") != 1 ||
		strings.Contains(text.String(), "Advisories observed at target") ||
		!strings.Contains(text.String(), allowed.Checklist[0].Message) || !strings.HasSuffix(text.String(), "ALLOW\n") {
		t.Fatalf("unexpected offline checklist (exit %d): %s", code, &text)
	}

	fixture.Dataset = "fixture-2"
	fixture.Targets[1].Findings = append(fixture.Targets[1].Findings, evidence.Finding{ID: "NEW"})
	install()
	blocked := reviewOutput(t, now, 4)
	item := blocked.Changes[0]
	if blocked.Decision != "BLOCK" || blocked.EvidenceID == allowed.EvidenceID ||
		len(item.Introduced) != 1 || item.Introduced[0].ID != "NEW" || item.Suggestion != "v1.3.0" {
		t.Fatalf("unexpected review: %+v (%+v)", blocked, item)
	}
	writeFile(t, "incoming.json", []byte("{"))
	sync(1)
	retained := reviewOutput(t, now, 4)
	if retained.EvidenceID != blocked.EvidenceID {
		t.Fatal("failed sync replaced the previous evidence")
	}

	stale := reviewOutput(t, now.Add(31*24*time.Hour), 3)
	if stale.Changes[0].Reason != "evidence_stale" {
		t.Fatalf("unexpected stale review: %+v", stale.Changes)
	}
	fixture.Targets = fixture.Targets[:3]
	fixture.Targets[2].Published = false
	install()
	if noCandidate := reviewOutput(t, now, 4).Changes[0]; noCandidate.AlternativeStatus != "no_eligible_observed_candidate" || noCandidate.Suggestion != "" {
		t.Fatalf("unexpected candidate: %+v", noCandidate)
	}
	fixture.Targets = fixture.Targets[:1]
	install()
	if missing := reviewOutput(t, now, 3).Changes[0]; missing.Reason != "observation_missing" || missing.AlternativeStatus != "" || missing.Suggestion != "" {
		t.Fatalf("unexpected missing observation: %+v", missing)
	}
	currentIndex, err := os.ReadFile(".git/index")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(currentIndex, originalIndex) {
		t.Fatal("index changed")
	}
}

func TestReviewUnsupportedVersion(t *testing.T) {
	testRepository(t)
	writeFile(t, "go.mod", []byte("module example.org/project\nrequire example.org/lib v1.2\n"))
	testGit(t, "add", "go.mod")
	result := reviewOutput(t, time.Now(), 3)
	if len(result.Changes) != 1 || result.Changes[0].Reason != "unsupported_target" {
		t.Fatalf("unexpected review: %+v", result)
	}
}

func TestReviewUnsupportedContext(t *testing.T) {
	testRepository(t)
	writeFile(t, "go.mod", []byte("module example.org/project\nrequire example.org/lib v1.2.0\nreplace example.org/lib => ../lib\n"))
	testGit(t, "add", "go.mod")
	result := reviewOutput(t, time.Now(), 3)
	if len(result.Changes) != 1 || result.Changes[0].Reason != "unsupported_target" {
		t.Fatalf("unexpected review: %+v", result)
	}
}

func TestReviewNestedInvocationAndIntentToAdd(t *testing.T) {
	repo := testRepository(t)
	writeFile(t, "go.work", []byte("go 1.27\nuse .\n"))
	testGit(t, "add", "-N", "go.work")
	if err := os.Mkdir("nested", 0700); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	root := reviewOutput(t, now, 3)
	t.Chdir(repo + "/nested")
	nested := reviewOutput(t, now, 3)
	if len(root.Changes) != 1 || len(nested.Changes) != 1 ||
		nested.Changes[0].Reason != "evidence_unavailable" || root.Index != nested.Index {
		t.Fatalf("root %+v, nested %+v", root, nested)
	}
}

func reviewOutput(t *testing.T, now time.Time, want int) review.Report {
	t.Helper()
	var stdout, stderr bytes.Buffer
	args := []string{"review", "--staged", "--format", "json", "--evidence", "installed.json"}
	if code := Run(context.Background(), args, &stdout, &stderr, now); code != want {
		t.Fatalf("review status %d, want %d: %s %s", code, want, &stdout, &stderr)
	}
	var result review.Report
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	return result
}

func writeFile(t *testing.T, name string, data []byte) {
	t.Helper()
	if err := os.WriteFile(name, data, 0600); err != nil {
		t.Fatal(err)
	}
}

func testGit(t *testing.T, args ...string) {
	t.Helper()
	output, err := exec.Command("git", append([]string{"-c", "core.hooksPath=/dev/null"}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, output)
	}
}

func TestReviewWithInheritedGitPathspecSettings(t *testing.T) {
	testRepository(t)
	t.Setenv("GIT_LITERAL_PATHSPECS", "1")
	result := reviewOutput(t, time.Now(), 3)
	if len(result.Changes) != 1 || result.Changes[0].After != "v1.1.0" {
		t.Fatalf("staged update missing: %+v", result)
	}
}

func TestSyncRejectsUnusableEvidence(t *testing.T) {
	testRepository(t)
	now := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	original := []byte(`{
  "schema":1,"source":"fixture","dataset":"r1","generated_at":"2026-12-08T00:00:00Z",
  "provider_version":"v1.0.0","dataset_updated_at":"2026-12-07T00:00:00Z",
  "targets":[
    {"module":"example.org/lib","version":"v1.0.0","findings":[]},
    {"module":"example.org/lib","version":"v1.1.0","findings":[{"id":"EXAMPLE-1"}]}
  ]
 }`)
	writeFile(t, "installed.json", original)
	for _, test := range []struct {
		name, old, replacement, reason string
	}{
		{"duplicate", `"findings":[{"id":"EXAMPLE-1"}]`, `"findings":[{"id":"EXAMPLE-1"}],"findings":[]`, "duplicate evidence key"},
		{"case variant", `"findings":[{"id":"EXAMPLE-1"}]`, `"findings":[{"id":"EXAMPLE-1"}],"FINDINGS":[]`, "duplicate evidence key"},
		{"stale", "2026-12-08T00:00:00Z", "2026-11-07T00:00:00Z", "evidence_stale"},
		{"future", "2026-12-08T00:00:00Z", "2026-12-08T00:00:01Z", "evidence_from_future"},
	} {
		t.Run(test.name, func(t *testing.T) {
			writeFile(t, "incoming.json", bytes.Replace(original, []byte(test.old), []byte(test.replacement), 1))
			var output bytes.Buffer
			code := Run(context.Background(), []string{"sync", "--from", "incoming.json", "--evidence", "installed.json"}, &output, &output, now)
			if code != 1 || !bytes.Contains(output.Bytes(), []byte(test.reason)) {
				t.Errorf("sync status %d, want 1 with %s: %s", code, test.reason, &output)
			}
			installed, err := os.ReadFile("installed.json")
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(installed, original) {
				t.Error("sync replaced the previous evidence")
				writeFile(t, "installed.json", original)
			}
			reviewOutput(t, now, 4)
		})
	}
}

func TestDefaultEvidenceAndDatasetFreshness(t *testing.T) {
	testRepository(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	now := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	const input = `{
		"schema":1,"source":"fixture","provider_version":"v1.0.0","dataset":"r1",
		"generated_at":"2026-12-08T00:00:00Z","dataset_updated_at":"2026-12-07T00:00:00Z",
		"targets":[{"module":"example.org/lib","version":"v1.0.0","findings":[]},
		           {"module":"example.org/lib","version":"v1.1.0","findings":[]}]
	}`
	writeFile(t, "incoming.json", []byte(input))
	var out bytes.Buffer
	if code := Run(context.Background(), []string{"sync", "--from", "incoming.json"}, &out, &out, now); code != 0 {
		t.Fatalf("default sync = %d: %s", code, &out)
	}
	config, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name, data, reason string
	}{
		{"older dataset", strings.Replace(input, "2026-12-07", "2026-12-06", 1), "evidence_downgrade"},
		{"older observation", strings.Replace(input, "2026-12-08", "2026-12-07", 1), "evidence_downgrade"},
		{"stale dataset", strings.Replace(input, "2026-12-07", "2026-10-01", 1), "dataset_stale"},
		{"unknown dataset freshness", strings.Replace(input, `,"dataset_updated_at":"2026-12-07T00:00:00Z"`, "", 1), "dataset_freshness_unknown"},
		{"dataset after observation", strings.Replace(input, "2026-12-07", "2026-12-09", 1), "dataset_after_observation"},
		{"unknown provider version", strings.Replace(input, `"provider_version":"v1.0.0",`, "", 1), "provider_version_unknown"},
	} {
		t.Run(test.name, func(t *testing.T) {
			writeFile(t, "incoming.json", []byte(test.data))
			out.Reset()
			if code := Run(context.Background(), []string{"sync", "--from", "incoming.json"}, &out, &out, now); code != 1 || !strings.Contains(out.String(), test.reason) {
				t.Fatalf("sync = %d, want %s: %s", code, test.reason, &out)
			}
			installed, err := os.ReadFile(filepath.Join(config, "vee", "evidence.json"))
			if err != nil || string(installed) != input {
				t.Fatalf("installed evidence changed: %s, %v", installed, err)
			}
			if test.reason != "evidence_downgrade" {
				out.Reset()
				if code := Run(context.Background(), []string{"review", "--staged", "--evidence", "incoming.json"}, &out, &out, now); code != 3 || !strings.Contains(out.String(), test.reason) {
					t.Fatalf("review = %d, want %s: %s", code, test.reason, &out)
				}
			}
		})
	}
	destination := filepath.Join(config, "vee", "evidence.json")
	legacy := strings.Replace(input, `,"dataset_updated_at":"2026-12-07T00:00:00Z"`, "", 1)
	writeFile(t, destination, []byte(legacy))
	writeFile(t, "incoming.json", []byte(input))
	writeFile(t, destination+".lock", nil)
	out.Reset()
	if code := Run(context.Background(), []string{"sync", "--from", "incoming.json"}, &out, &out, now); code != 1 || !strings.Contains(out.String(), "lock evidence destination") {
		t.Fatalf("sync while locked = %d: %s", code, &out)
	}
	installed, err := os.ReadFile(destination)
	if err != nil || string(installed) != legacy {
		t.Fatalf("locked destination changed: %s, %v", installed, err)
	}
	if err := os.Remove(destination + ".lock"); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if code := Run(context.Background(), []string{"sync", "--from", "incoming.json"}, &out, &out, now); code != 0 {
		t.Fatalf("legacy refresh = %d: %s", code, &out)
	}
	out.Reset()
	if code := Run(context.Background(), []string{"review", "--staged"}, &out, &out, now); code != 0 {
		t.Fatalf("default review = %d: %s", code, &out)
	}
}

func TestReviewSymlinkIntentToAdd(t *testing.T) {
	testRepository(t)
	now := time.Now()
	baseline := reviewOutput(t, now, 3)
	if err := os.Symlink("missing.work", "go.work"); err != nil {
		t.Fatal(err)
	}
	testGit(t, "add", "-N", "go.work")
	result := reviewOutput(t, now, 3)
	if result.Index != baseline.Index || len(result.Changes) != 1 ||
		result.Changes[0].Reason != "evidence_unavailable" {
		t.Errorf("intent-to-add changed the review: %+v", result)
	}

	testGit(t, "add", "go.work")
	result = reviewOutput(t, now, 3)
	if result.Index == baseline.Index || !strings.Contains(strings.Join(result.Reasons, "\n"), "unsupported_workspace_change: go.work") {
		t.Errorf("staged symlink should block as a workspace change: %+v", result)
	}
}

func TestEvidenceSymlinks(t *testing.T) {
	testRepository(t)
	now := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	const snapshot = `{
		"schema":1,"source":"fixture","provider_version":"v1.0.0","dataset":"r1",
		"generated_at":"2026-12-08T00:00:00Z","dataset_updated_at":"2026-12-07T00:00:00Z",
		"targets":[{"module":"example.org/lib","version":"v1.0.0","findings":[]},
		           {"module":"example.org/lib","version":"v1.1.0","findings":[]}]
	}`
	writeFile(t, "actual.json", []byte(snapshot))
	if err := os.Symlink("actual.json", "installed.json"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("missing.json", "dangling.json"); err != nil {
		t.Fatal(err)
	}
	t.Run("review", func(t *testing.T) {
		result := reviewOutput(t, now, 3)
		if len(result.Changes) != 1 || result.Changes[0].Reason != "evidence_unavailable" {
			t.Errorf("review should report unavailable evidence: %+v", result)
		}
	})
	for _, test := range []struct {
		name, from, to string
	}{
		{"source", "installed.json", "unused.json"},
		{"destination", "actual.json", "installed.json"},
		{"dangling destination", "actual.json", "dangling.json"},
	} {
		t.Run(test.name, func(t *testing.T) {
			var out bytes.Buffer
			if code := Run(context.Background(), []string{"sync", "--from", test.from, "--evidence", test.to}, &out, &out, now); code != 1 {
				t.Errorf("sync status %d, want 1: %s", code, &out)
			}
		})
	}
	for name, want := range map[string]string{"installed.json": "actual.json", "dangling.json": "missing.json"} {
		if target, err := os.Readlink(name); err != nil || target != want {
			t.Errorf("link %s changed: %q, %v", name, target, err)
		}
	}
	if data, err := os.ReadFile("actual.json"); err != nil || string(data) != snapshot {
		t.Errorf("link target changed: %q, %v", data, err)
	}
	for _, name := range []string{"unused.json", "missing.json"} {
		if _, err := os.Lstat(name); !os.IsNotExist(err) {
			t.Errorf("%s should remain absent: %v", name, err)
		}
	}
}

func TestReviewAdvisoryIdentityConflict(t *testing.T) {
	testRepository(t)
	now := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	fixture := evidence.Snapshot{
		Schema:     1,
		Provenance: evidence.Provenance{Source: "fixture", ProviderVersion: "v1.0.0", Dataset: "r1", DatasetUpdatedAt: &now, GeneratedAt: now},
		Targets: []evidence.Observation{
			{Module: "example.org/lib", Version: "v1.0.0", Findings: []evidence.Finding{
				{ID: "GO-2026-0001", Aliases: []string{"CVE-2026-1001", "provider-alias"}},
			}},
			{Module: "example.org/lib", Version: "v1.1.0", Findings: []evidence.Finding{
				{ID: "provider-record", Aliases: []string{"CVE-2026-1002", "provider-alias"}},
			}},
		},
	}
	data, err := json.Marshal(fixture)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, "installed.json", data)
	result := reviewOutput(t, now, 3)
	item := result.Changes[0]
	if result.Decision != "BLOCK" || item.Result != "UNKNOWN" || item.Reason != "advisory_identity_conflict" ||
		len(item.Introduced) != 0 || len(item.Resolved) != 0 || len(item.StillReported) != 0 || len(item.BeforeFindings) != 1 || len(item.AfterFindings) != 1 {
		t.Fatalf("unexpected identity conflict report: %+v", result)
	}
}

func TestReviewBareAdvisoryIdentifiersAreNotNamespaced(t *testing.T) {
	for _, test := range []struct {
		bare, full string
	}{
		{bare: "GO", full: "GO-2026-0001"},
		{bare: "CVE", full: "CVE-2026-0001"},
		{bare: "GHSA", full: "GHSA-aaaa-bbbb-cccc"},
	} {
		t.Run(test.bare, func(t *testing.T) {
			testRepository(t)
			now := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
			fixture := evidence.Snapshot{
				Schema:     1,
				Provenance: evidence.Provenance{Source: "fixture", ProviderVersion: "v1.0.0", Dataset: "r1", DatasetUpdatedAt: &now, GeneratedAt: now},
				Targets: []evidence.Observation{
					{Module: "example.org/lib", Version: "v1.0.0", Findings: []evidence.Finding{
						{ID: test.bare, Aliases: []string{"shared-provider-id"}},
					}},
					{Module: "example.org/lib", Version: "v1.1.0", Findings: []evidence.Finding{
						{ID: test.full, Aliases: []string{"shared-provider-id"}},
					}},
				},
			}
			data, err := json.Marshal(fixture)
			if err != nil {
				t.Fatal(err)
			}
			writeFile(t, "installed.json", data)

			result := reviewOutput(t, now, 0)
			item := result.Changes[0]
			if result.Decision != "ALLOW" || item.Result != "PASS" || item.Reason != "no_new_advisory" ||
				len(item.Introduced) != 0 || len(item.Resolved) != 0 {
				t.Fatalf("bare %s identifier was treated as namespaced: %+v", test.bare, item)
			}
		})
	}
}

func TestSyncCancellationPreservesEvidence(t *testing.T) {
	t.Chdir(t.TempDir())
	now := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	const original = `{
		"schema":1,"source":"fixture","provider_version":"v1.0.0","dataset":"r1",
		"generated_at":"2026-12-08T00:00:00Z","dataset_updated_at":"2026-12-07T00:00:00Z","targets":[]
	}`
	writeFile(t, "incoming.json", []byte(strings.Replace(original, "r1", "r2", 1)))
	for _, name := range []string{"already canceled", "before rename"} {
		t.Run(name, func(t *testing.T) {
			writeFile(t, "installed.json", []byte(original))
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var syncCtx context.Context = ctx
			source := "incoming.json"
			if name == "already canceled" {
				cancel()
				source = "missing.json"
			} else {
				syncCtx = cancelWhenEvidenceTempExists{ctx, cancel}
			}
			var out bytes.Buffer
			if code := Run(syncCtx, []string{"sync", "--from", source, "--evidence", "installed.json"}, &out, &out, now); code != 130 {
				t.Errorf("sync status %d, want 130: %s", code, &out)
			}
			if data, err := os.ReadFile("installed.json"); err != nil || string(data) != original {
				t.Errorf("installed evidence changed: %q, %v", data, err)
			}
			if files, err := os.ReadDir("."); err != nil || len(files) != 2 {
				t.Errorf("sync left files behind: %v, %v", files, err)
			}
		})
	}
}

// Cancel when sync checks the context with a temporary snapshot ready to install.
type cancelWhenEvidenceTempExists struct {
	context.Context
	cancel context.CancelFunc
}

func (c cancelWhenEvidenceTempExists) Err() error {
	files, _ := filepath.Glob(".vee-evidence-*")
	if len(files) > 0 {
		c.cancel()
	}
	return c.Context.Err()
}
