package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gkzz/vee/internal/evidence"
	"github.com/gkzz/vee/internal/review"
)

func TestRetractionCommandAndMissingEvidence(t *testing.T) {
	repo := testRepository(t)
	testGit(t, "read-tree", "HEAD")
	ctx := context.Background()
	now := time.Now().UTC()
	var output, diagnostics bytes.Buffer
	out := filepath.Join(t.TempDir(), "retractions.json")
	args := []string{"evidence", "retraction", "--staged", "--allow-module", "example.org/lib", "--out", out}
	if status := Run(ctx, args, io.Discard, &diagnostics, now); status != 0 {
		t.Fatalf("empty acquisition status = %d, want 0: %s", status, &diagnostics)
	}
	stageManifests(t, map[string]string{"go.mod": "module example.org/project\nrequire example.org/lib v1.1.0\n"})
	args = []string{"review", "--staged", "--evidence", filepath.Join(repo, "missing"), "--retraction-evidence", out, "--format", "json"}
	if status := Run(ctx, args, &output, &diagnostics, now); status != 3 {
		t.Fatalf("review status = %d, want 3: %s", status, &diagnostics)
	}
	if !strings.Contains(output.String(), "retraction_evidence_missing") {
		t.Fatalf("missing retraction diagnostic: %s", &output)
	}
	writeFile(t, out, []byte(`{"schema":2,"modules":[]}`))
	output.Reset()
	if status := Run(ctx, args, &output, &diagnostics, now); status != 3 ||
		!strings.Contains(output.String(), "retraction_evidence_unavailable") ||
		!strings.Contains(output.String(), "invalid retraction evidence header") {
		t.Fatalf("invalid evidence changed policy or lacked a diagnostic: %d, %s %s", status, &output, &diagnostics)
	}
}

func TestRetractionAcquisitionAndOfflineReview(t *testing.T) {
	const name = "github.com/fsnotify/fsnotify"
	const baseline, target, source = "v1.5.2", "v1.5.3", "v1.10.1"
	list := readAcquisitionFile(t, "testdata/retraction/fsnotify/list")
	manifest := readAcquisitionFile(t, "testdata/retraction/fsnotify/"+source+".mod")
	info := readAcquisitionFile(t, "testdata/retraction/fsnotify/"+target+".info")
	repo := testRepository(t)
	t.Setenv("GOPRIVATE", "")
	t.Setenv("GOPROXY", "off")
	t.Setenv("GOSUMDB", "off")
	t.Setenv("GOTOOLCHAIN", "local")

	stagedManifest := func(project, version string) string {
		return "module example.org/" + project + "\n\ngo 1.26.0\n\nrequire " + name + " " + version + "\n"
	}
	stageManifests(t, map[string]string{"go.mod": stagedManifest("project", baseline), "nested/go.mod": stagedManifest("nested", baseline)})
	testGit(t, "-c", "commit.gpgsign=false", "commit", "-qm", "baseline")
	stageManifests(t, map[string]string{"go.mod": stagedManifest("project", target), "nested/go.mod": stagedManifest("nested", "v1.5.4")})
	unstaged := []byte(stagedManifest("project", "v1.9.0"))
	writeFile(t, "go.mod", unstaged)
	indexPath := filepath.Join(repo, ".git", "index")
	index := readAcquisitionFile(t, indexPath)

	started := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	observed := started.Add(time.Second)
	acquired := observed.Add(time.Second)
	ctx := context.Background()
	out := filepath.Join(t.TempDir(), "retractions.json")
	prefix := goModuleProxy + "/" + name + "/@v/"
	requests := 0
	transport := goRoundTripper(func(request *http.Request) (*http.Response, error) {
		requests++
		switch {
		case requests == 1 && request.URL.String() == prefix+"list":
			return goTestResponse(http.StatusOK, string(list)), nil
		case requests == 2 && request.URL.String() == prefix+source+".mod":
			return goTestResponse(http.StatusOK, string(manifest)), nil
		default:
			t.Fatalf("unexpected request %d: %s", requests, request.URL)
			return nil, nil
		}
	})
	clock := func() time.Time { return started.Add(time.Duration(requests) * time.Second) }
	var diagnostics bytes.Buffer
	args := []string{"--staged", "--allow-module", name, "--out", out}
	if status := runRetractionAcquisition(ctx, args, &diagnostics, started, transport, clock); status != 0 || requests != 2 {
		t.Fatalf("status = %d, requests = %d: %s", status, requests, &diagnostics)
	}

	goFile := filepath.Join(t.TempDir(), "go.json")
	var mods []evidence.GoModRecord
	for _, v := range []string{baseline, target, "v1.5.4"} {
		mods = append(mods, evidence.GoModRecord{Module: name, Version: v, Source: "fixture", AcquiredAt: started, GoMod: "module " + name + "\ngo 1.26.0\n"})
	}
	if err := evidence.WriteGoRequirements(ctx, goFile, mods); err != nil {
		t.Fatal(err)
	}
	versionFile := filepath.Join(t.TempDir(), "versions.json")
	version, issue, err := evidence.DecodeVersionInfo(evidence.Coordinate{Module: name, Version: target}, prefix+target+".info", info, started)
	if err != nil || issue != "" {
		t.Fatalf("fixture issue: %v, %s", err, issue)
	}
	if err := evidence.WriteVersionMetadata(ctx, versionFile, []evidence.VersionRecord{version}); err != nil {
		t.Fatal(err)
	}
	vulnFile := filepath.Join(t.TempDir(), "vulns.json")
	vulns := evidence.Snapshot{
		Schema:     1,
		Provenance: evidence.Provenance{Source: "fixture", Dataset: "fixture", GeneratedAt: started, DatasetUpdatedAt: &started, ProviderVersion: "1"},
		Targets: []evidence.Observation{
			{Module: name, Version: baseline, Findings: []evidence.Finding{}},
			{Module: name, Version: target, Findings: []evidence.Finding{}},
			{Module: name, Version: "v1.5.4", Findings: []evidence.Finding{}},
		},
	}
	writeJSON(t, vulnFile, vulns)

	reviewAt := func(at time.Time, format string, wantStatus int) []byte {
		t.Helper()
		var output bytes.Buffer
		args := []string{"review", "--staged", "--retraction-evidence", out, "--evidence", vulnFile, "--go-evidence", goFile, "--version-evidence", versionFile, "--format", format}
		if status := Run(ctx, args, &output, &diagnostics, at); status != wantStatus {
			t.Fatalf("status = %d, want %d: %s %s", status, wantStatus, &output, &diagnostics)
		}
		return output.Bytes()
	}
	checkReport := func(at time.Time, wantStatus int, wantResult, wantPrior string) {
		t.Helper()
		data := reviewAt(at, "json", wantStatus)
		var report review.Report
		if err := json.Unmarshal(data, &report); err != nil || len(report.Changes) != 2 {
			t.Fatalf("unexpected report: %s, %v", data, err)
		}
		item := report.Changes[0]
		check := item.Retraction
		p := check.RetractionProvenance
		if item.After != target || item.GoRequirements.Compatibility != "PASS" || item.VersionMetadata.VersionAge == nil ||
			check.Result != wantResult || check.PriorResult != wantPrior || !strings.Contains(check.Rationale, "incorrect branch") ||
			p == nil || p.SourceVersion != source || p.ListSource != prefix+"list" || p.Source != prefix+source+".mod" ||
			!p.StartedAt.Equal(started) || !p.ObservedAt.Equal(observed) || !p.AcquiredAt.Equal(acquired) {
			t.Fatalf("unexpected review: %s", data)
		}
		wantOther := "NOT_RETRACTED"
		if wantPrior != "" {
			wantOther = "UNKNOWN"
			if check.Reason != "retraction_evidence_stale" {
				t.Fatalf("missing stale diagnostic: %s", data)
			}
		}
		if other := report.Changes[1]; other.After != "v1.5.4" || other.Retraction.Result != wantOther {
			t.Fatalf("unexpected second target: %s", data)
		}
	}
	checkReport(observed.Add(24*time.Hour), 0, "RETRACTED", "")
	checkReport(observed.Add(24*time.Hour+time.Nanosecond), 0, "UNKNOWN", "RETRACTED")
	text := string(reviewAt(acquired, "text", 0))
	for _, want := range []string{"[RETRACTED] Retraction", "incorrect branch", "REVIEW REQUIRED", "Retraction source version v1.10.1"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q: %s", want, text)
		}
	}
	vulns.Targets[1].Findings = []evidence.Finding{{ID: "EXAMPLE"}}
	writeJSON(t, vulnFile, vulns)
	checkReport(acquired, 4, "RETRACTED", "")

	if !bytes.Equal(index, readAcquisitionFile(t, indexPath)) || !bytes.Equal(unstaged, readAcquisitionFile(t, "go.mod")) {
		t.Fatal("acquisition or review modified Git inputs")
	}
}

func TestRetractionAcquisitionBudget(t *testing.T) {
	testRepository(t)
	t.Setenv("GOPRIVATE", "")
	var manifest strings.Builder
	manifest.WriteString("module example.org/project\nrequire (\n")
	out := filepath.Join(t.TempDir(), "retractions.json")
	args := []string{"--staged", "--out", out}
	for i := range 34 {
		name := fmt.Sprintf("example.org/lib%02d", i)
		fmt.Fprintf(&manifest, "%s v1.0.0\n", name)
		args = append(args, "--allow-module", name)
	}
	manifest.WriteString(")\n")
	stageManifests(t, map[string]string{"go.mod": manifest.String()})
	var diagnostics bytes.Buffer
	requests := 0
	transport := goRoundTripper(func(request *http.Request) (*http.Response, error) {
		requests++
		path := request.URL.Path
		switch {
		case requests > maxGoRequests:
			t.Fatalf("request beyond budget: %s", path)
		case path == "/example.org/lib00/@v/list":
			return goTestResponse(http.StatusNotFound, ""), nil
		case strings.HasSuffix(path, "/@v/list"):
			return goTestResponse(http.StatusOK, "v1.0.0\n"), nil
		}
		name := strings.SplitN(strings.TrimPrefix(path, "/"), "/@v/", 2)[0]
		return goTestResponse(http.StatusOK, "module "+name+"\n"), nil
	})
	now := time.Now()
	status := runRetractionAcquisition(context.Background(), args, &diagnostics, now, transport, func() time.Time { return now })
	records, err := evidence.ReadRetractions(out, now)
	if status != 1 || requests != maxGoRequests || err != nil || len(records) != 31 ||
		!strings.Contains(diagnostics.String(), "source manifest: request limit of 64 reached") {
		t.Fatalf("status = %d, requests = %d, records = %d, error = %v: %s", status, requests, len(records), err, &diagnostics)
	}
}

func TestRetractionAcquisitionFailures(t *testing.T) {
	repo := testRepository(t)
	t.Setenv("GOPRIVATE", "example.org/private")
	stageManifests(t, map[string]string{"go.mod": `module example.org/project
require (
	example.org/badlist v1.0.0
	example.org/incompatible v1.0.0
	example.org/missingmod v1.0.0
	example.org/oversize v1.0.0
	example.org/partial v1.0.0
	example.org/private/lib v1.0.0
	example.org/unauthorized v1.0.0
)
`})
	out := filepath.Join(t.TempDir(), "retractions.json")
	args := []string{"--staged", "--out", out}
	for _, name := range []string{"badlist", "incompatible", "missingmod", "oversize", "partial", "private/lib"} {
		args = append(args, "--allow-module", "example.org/"+name)
	}
	var diagnostics bytes.Buffer
	requests := 0
	transport := goRoundTripper(func(request *http.Request) (*http.Response, error) {
		requests++
		switch request.URL.Path {
		case "/example.org/badlist/@v/list":
			return goTestResponse(http.StatusBadGateway, ""), nil
		case "/example.org/incompatible/@v/list":
			return goTestResponse(http.StatusOK, "v1.0.0\nv2.0.0+incompatible\n"), nil
		case "/example.org/missingmod/@v/list":
			return goTestResponse(http.StatusOK, "v1.0.1\n"), nil
		case "/example.org/missingmod/@v/v1.0.1.mod":
			return goTestResponse(http.StatusNotFound, ""), nil
		case "/example.org/oversize/@v/list":
			return goTestResponse(http.StatusOK, strings.Repeat("v1.0.0\n", maxProxyBodyBytes/7+1)), nil
		case "/example.org/partial/@v/list":
			response := goTestResponse(http.StatusOK, "v1.0.0\n")
			response.ContentLength = 14
			return response, nil
		default:
			t.Fatalf("unexpected request: %s", request.URL)
			return nil, nil
		}
	})
	now := time.Now()
	status := runRetractionAcquisition(context.Background(), args, &diagnostics, now, transport, func() time.Time { return now })
	if status != 1 || requests != 6 || !strings.Contains(string(readAcquisitionFile(t, out)), `"modules": []`) {
		t.Fatalf("status = %d, requests = %d: %s", status, requests, &diagnostics)
	}
	for _, reason := range []string{"GOPRIVATE", "not authorized", "HTTP 502", "HTTP 404", "incomplete response body", "response exceeds", "+incompatible"} {
		if !strings.Contains(diagnostics.String(), reason) {
			t.Errorf("missing %q: %s", reason, &diagnostics)
		}
	}
	requests = 0
	args[2] = filepath.Join(repo, "protected.json")
	if status := runRetractionAcquisition(context.Background(), args, &diagnostics, now, transport, func() time.Time { return now }); status != 1 || requests != 0 {
		t.Fatalf("protected destination status = %d, requests = %d", status, requests)
	}
	if _, err := os.Stat(args[2]); !os.IsNotExist(err) {
		t.Fatalf("protected destination unexpectedly present: %v", err)
	}
}

func TestRetractionAcquisitionDiscardsStaleSnapshot(t *testing.T) {
	testRepository(t)
	t.Setenv("GOPRIVATE", "")
	out := filepath.Join(t.TempDir(), "retractions.json")
	previous := []byte("previous evidence")
	writeFile(t, out, previous)
	requests := 0
	transport := goRoundTripper(func(request *http.Request) (*http.Response, error) {
		requests++
		switch request.URL.Path {
		case "/example.org/lib/@v/list":
			return goTestResponse(http.StatusOK, "v1.1.0\n"), nil
		case "/example.org/lib/@v/v1.1.0.mod":
			testGit(t, "read-tree", "HEAD")
			return goTestResponse(http.StatusOK, "module example.org/lib\n"), nil
		default:
			t.Fatalf("unexpected request: %s", request.URL)
			return nil, nil
		}
	})
	var diagnostics bytes.Buffer
	now := time.Now()
	args := []string{"--staged", "--allow-module", "example.org/lib", "--out", out}
	status := runRetractionAcquisition(context.Background(), args, &diagnostics, now, transport, func() time.Time { return now })
	if status != 1 || requests != 2 || !bytes.Equal(previous, readAcquisitionFile(t, out)) {
		t.Fatalf("stale snapshot status = %d, requests = %d: %s", status, requests, &diagnostics)
	}
}
