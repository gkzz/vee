package cli

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gkzz/vee/internal/evidence"
)

func TestGoAcquisitionEmptyStagedChanges(t *testing.T) {
	testRepository(t)
	testGit(t, "read-tree", "HEAD")
	out := filepath.Join(t.TempDir(), "requirements.json")
	now := time.Now()
	var diagnostics bytes.Buffer
	args := []string{"evidence", "go", "--staged", "--allow-module", "golang.org/x/mod", "--out", out}
	if status := Run(context.Background(), args, &bytes.Buffer{}, &diagnostics, now); status != 0 {
		t.Fatalf("status = %d, want 0: %s", status, &diagnostics)
	}
	got, err := evidence.ReadGoRequirements(out, now)
	if err != nil || len(got) != 0 {
		t.Fatalf("want empty evidence: %v, %v", got, err)
	}
	for _, args := range [][]string{args[:3], append(append([]string{}, args...), "--allow-module", "golang.org/x/*")} {
		diagnostics.Reset()
		if status := Run(context.Background(), args, &bytes.Buffer{}, &diagnostics, now); status != 2 || !strings.Contains(diagnostics.String(), "--allow-module") {
			t.Fatalf("want usage failure: %d, %s", status, &diagnostics)
		}
	}
}

type goRoundTripper func(*http.Request) (*http.Response, error)

func (fn goRoundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	return fn(request)
}

func TestGoAcquisitionStagedUpgrade(t *testing.T) {
	testGoAcquisitionUpgrade(t, false)
}

func TestGoAcquisitionPublicProxy(t *testing.T) {
	if os.Getenv("VEE_TEST_PUBLIC_GO_PROXY") != "1" {
		t.Skip("set VEE_TEST_PUBLIC_GO_PROXY=1 to request the public fixture module")
	}
	testGoAcquisitionUpgrade(t, true)
}

func testGoAcquisitionUpgrade(t *testing.T, public bool) {
	t.Helper()
	fixtures := make(map[string]string)
	for _, version := range []string{"v0.17.0", "v0.43.0"} {
		fixtures[version] = string(readAcquisitionFile(t, filepath.Join("testdata", "go-requirements", version+".mod")))
	}
	repo := testRepository(t)
	t.Setenv("GOPRIVATE", "")
	manifest := func(owner, version string) []byte {
		return []byte("module example.org/" + owner + "\n\ngo 1.25.0\n\nrequire golang.org/x/mod " + version + "\n")
	}
	stageManifests(t, map[string]string{
		"moved/go.mod":  string(manifest("moved", "v0.17.0")),
		"stable/go.mod": string(manifest("stable", "v0.17.0")),
	})
	testGit(t, "-c", "commit.gpgsign=false", "commit", "-qm", "baseline")
	testGit(t, "rm", "moved/go.mod")
	stageManifests(t, map[string]string{
		"new/go.mod":    string(manifest("moved", "v0.43.0")),
		"stable/go.mod": string(manifest("stable", "v0.43.0")),
	})
	unstaged := manifest("moved", "v0.44.0")
	writeFile(t, "new/go.mod", unstaged)
	indexPath := filepath.Join(repo, ".git", "index")
	before := readAcquisitionFile(t, indexPath)
	out := filepath.Join(t.TempDir(), "requirements.json")

	var calls []string
	var transport http.RoundTripper
	if !public {
		transport = goRoundTripper(func(request *http.Request) (*http.Response, error) {
			if request.Method != http.MethodGet || request.URL.Scheme != "https" || request.URL.Host != "proxy.golang.org" || request.URL.RawQuery != "" {
				t.Fatalf("unexpected request %s %s", request.Method, request.URL)
			}
			version := strings.TrimSuffix(strings.TrimPrefix(request.URL.Path, "/golang.org/x/mod/@v/"), ".mod")
			body, ok := fixtures[version]
			if !ok {
				t.Fatalf("unexpected module path or version: %s", request.URL)
			}
			calls = append(calls, version)
			return goTestResponse(200, body), nil
		})
	}
	now := time.Now()
	var diagnostics bytes.Buffer
	args := []string{"evidence", "go", "--staged", "--allow-module", "golang.org/x/mod", "--out", out}
	var status int
	if public {
		status = Run(context.Background(), args, io.Discard, &diagnostics, now)
	} else {
		status = runGoAcquisition(context.Background(), args[2:], &diagnostics, now, transport)
	}
	if status != 0 || (!public && !slices.Equal(calls, []string{"v0.17.0", "v0.43.0"})) {
		t.Fatalf("acquisition status = %d, requests = %v: %s", status, calls, &diagnostics)
	}
	got, err := evidence.ReadGoRequirements(out, now)
	if err != nil || len(got) != 2 {
		t.Fatalf("want two observations: %v, %v", got, err)
	}
	for version, goVersion := range map[string]string{"v0.17.0": "1.18", "v0.43.0": "1.26.0"} {
		observation := got[evidence.Coordinate{Module: "golang.org/x/mod", Version: version}]
		if observation.GoVersion != goVersion || !observation.AcquiredAt.Equal(now) || observation.Source != goModuleProxy+"/golang.org/x/mod/@v/"+version+".mod" {
			t.Errorf("unexpected observation for %s: %+v", version, observation)
		}
	}

	// Review reads the generated file using the regular offline entry point.
	var report bytes.Buffer
	args = []string{"review", "--staged", "--go-evidence", out, "--evidence", filepath.Join(repo, "missing"), "--format", "json"}
	status = Run(context.Background(), args, &report, &diagnostics, now)
	for _, want := range []string{`"decision": "BLOCK"`, `"go_requirement_increased"`, `"go_version": "1.18"`, `"go_version": "1.26.0"`, `"before_path": "moved/go.mod"`} {
		if !strings.Contains(report.String(), want) {
			t.Errorf("review is missing %s: %s", want, &report)
		}
	}
	if status != 3 || !bytes.Equal(before, readAcquisitionFile(t, indexPath)) ||
		!bytes.Equal(unstaged, readAcquisitionFile(t, "new/go.mod")) {
		t.Fatalf("review status = %d or Git inputs changed", status)
	}
}

func TestGoAcquisitionPartial(t *testing.T) {
	testRepository(t)
	t.Setenv("GOPRIVATE", "example.org/private")
	writeFile(t, "go.mod", []byte(`module example.org/project
go 1.25.0
require (
	example.org/lib v1.1.0
	example.org/Lib v1.0.0
	example.org/missing v1.0.0
	example.org/gone v1.0.0
	example.org/error v1.0.0
	example.org/redirect v1.0.0
	example.org/invalid v1.0.0
	example.org/huge v1.0.0
	example.org/private/key v1.0.0
	example.org/lib/sub v1.0.0
)
`))
	stageManifests(t, map[string]string{"unsupported/go.mod": "module example.org/owner\n\nrequire example.org/replace v1.0.0\nreplace example.org/replace => ../local\n"})
	testGit(t, "add", "go.mod")
	var calls int
	transport := goRoundTripper(func(request *http.Request) (*http.Response, error) {
		calls++
		switch request.URL.Path {
		case "/example.org/!lib/@v/v1.0.0.mod":
			return goTestResponse(200, "module example.org/Lib\n"), nil
		case "/example.org/missing/@v/v1.0.0.mod":
			return goTestResponse(404, ""), nil
		case "/example.org/gone/@v/v1.0.0.mod":
			return goTestResponse(410, ""), nil
		case "/example.org/error/@v/v1.0.0.mod":
			return goTestResponse(500, ""), nil
		case "/example.org/redirect/@v/v1.0.0.mod":
			response := goTestResponse(302, "")
			response.Header.Set("Location", "https://other.example/forbidden")
			return response, nil
		case "/example.org/invalid/@v/v1.0.0.mod":
			return goTestResponse(200, "module example.org/wrong\n"), nil
		case "/example.org/huge/@v/v1.0.0.mod":
			return goTestResponse(200, strings.Repeat("x", maxProxyBodyBytes+1)), nil
		default:
			t.Fatalf("unexpected request: %s", request.URL)
			return nil, nil
		}
	})
	out := filepath.Join(t.TempDir(), "requirements.json")
	now := time.Now()
	args := []string{"--staged", "--out", out}
	for _, name := range []string{"Lib", "missing", "gone", "error", "redirect", "invalid", "huge", "private/key", "replace"} {
		args = append(args, "--allow-module", "example.org/"+name)
	}
	var diagnostics bytes.Buffer
	status := runGoAcquisition(context.Background(), args, &diagnostics, now, transport)
	if status != 1 || calls != 7 {
		t.Fatalf("status = %d, requests = %d: %s", status, calls, &diagnostics)
	}
	for _, want := range []string{"metadata missing (HTTP 404)", "metadata missing (HTTP 410)", "HTTP 500", "HTTP 302", "invalid Go module metadata", "response exceeds", "module not authorized", "GOPRIVATE", "unsupported declaration"} {
		if !strings.Contains(diagnostics.String(), want) {
			t.Errorf("missing diagnostic %q: %s", want, &diagnostics)
		}
	}
	got, err := evidence.ReadGoRequirements(out, now)
	observation, ok := got[evidence.Coordinate{Module: "example.org/Lib", Version: "v1.0.0"}]
	if err != nil || len(got) != 1 || !ok || observation.GoVersion != "" {
		t.Fatalf("want one observation without a Go directive: %v, %v", got, err)
	}
}

func TestGoAcquisitionRequestLimitAndTimeout(t *testing.T) {
	testRepository(t)
	manifests := make(map[string]string)
	for i := 0; i <= maxGoRequests; i++ {
		manifests[fmt.Sprintf("m%d/go.mod", i)] = fmt.Sprintf("module example.org/m%d\n\nrequire example.org/limited v1.0.%d\n", i, i)
	}
	stageManifests(t, manifests)
	out := filepath.Join(t.TempDir(), "requirements.json")
	writeFile(t, out, []byte("existing"))
	var diagnostics bytes.Buffer
	now := time.Now()
	transport := goRoundTripper(func(request *http.Request) (*http.Response, error) {
		t.Fatalf("over-limit plan sent %s", request.URL)
		return nil, nil
	})
	args := []string{"--staged", "--out", out, "--allow-module", "example.org/limited"}
	t.Setenv("GOPRIVATE", "")
	status := runGoAcquisition(context.Background(), args, &diagnostics, now, transport)
	if status != 1 || !strings.Contains(diagnostics.String(), "exceeding the limit") || string(readAcquisitionFile(t, out)) != "existing" {
		t.Fatalf("want an intact destination on limit error: %d %s", status, &diagnostics)
	}

	transport = goRoundTripper(func(request *http.Request) (*http.Response, error) {
		<-request.Context().Done()
		return nil, request.Context().Err()
	})
	client := &http.Client{Transport: transport, Timeout: 20 * time.Millisecond}
	key := evidence.Coordinate{Module: "example.org/limited", Version: "v1.0.0"}
	proxy := proxyAcquisition{ctx: context.Background(), client: client}
	if _, _, err := proxy.metadata(key, ".mod"); err == nil || !strings.Contains(err.Error(), "deadline exceeded") {
		t.Fatalf("expected a timeout error, got %v", err)
	}
}

func goTestResponse(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}
}

func readAcquisitionFile(t *testing.T, file string) []byte {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestGoAcquisitionProtectsGitInputs(t *testing.T) {
	repo := testRepository(t)
	t.Setenv("GOPRIVATE", "")
	alternate := filepath.Join(t.TempDir(), "alternate.index")
	t.Setenv("GIT_INDEX_FILE", alternate)
	index := readAcquisitionFile(t, filepath.Join(repo, ".git", "index"))
	writeFile(t, alternate, index)
	manifest := readAcquisitionFile(t, "go.mod")
	rejectTransport := func(t *testing.T) goRoundTripper {
		return func(request *http.Request) (*http.Response, error) {
			t.Fatalf("invalid destination allowed request %s", request.URL)
			return nil, nil
		}
	}
	for _, file := range []string{"go.mod", ".git/index", alternate} {
		var diagnostics bytes.Buffer
		args := []string{"--staged", "--out", file, "--allow-module", "example.org/lib"}
		status := runGoAcquisition(context.Background(), args, &diagnostics, time.Now(), rejectTransport(t))
		if status != 1 || !strings.Contains(diagnostics.String(), "destination must") {
			t.Errorf("expected destination error for %s, got %d: %s", file, status, &diagnostics)
		}
	}
	if !bytes.Equal(manifest, readAcquisitionFile(t, "go.mod")) ||
		!bytes.Equal(index, readAcquisitionFile(t, ".git/index")) ||
		!bytes.Equal(index, readAcquisitionFile(t, alternate)) {
		t.Fatal("Git inputs changed")
	}

	t.Run("alternate index lock", func(t *testing.T) {
		lock := alternate + ".lock"
		var diagnostics bytes.Buffer
		args := []string{"--staged", "--out", lock, "--allow-module", "example.org/lib"}
		for _, existing := range []bool{false, true} {
			if existing {
				writeFile(t, lock, []byte("Git lock contents"))
			}
			diagnostics.Reset()
			status := runGoAcquisition(context.Background(), args, &diagnostics, time.Now(), rejectTransport(t))
			if status != 1 || !strings.Contains(diagnostics.String(), "Git index lock") {
				t.Fatalf("expected lock protection, got %d: %s", status, &diagnostics)
			}
			if existing {
				if string(readAcquisitionFile(t, lock)) != "Git lock contents" {
					t.Fatal("existing lock changed")
				}
			} else if _, err := os.Lstat(lock); !os.IsNotExist(err) {
				t.Fatalf("expected lock to remain absent, got %v", err)
			}
		}
	})

	for _, test := range []struct {
		name, target, destination string
	}{
		{"dangling index symlink", alternate + ".missing", alternate + ".missing"},
		{"lock of symlinked index", alternate, alternate + ".lock"},
	} {
		t.Run(test.name, func(t *testing.T) {
			link := filepath.Join(t.TempDir(), "linked.index")
			if err := os.Symlink(test.target, link); err != nil {
				t.Fatal(err)
			}
			t.Setenv("GIT_INDEX_FILE", link)
			if test.target == alternate {
				writeFile(t, test.destination, []byte("Git lock contents"))
			}
			var diagnostics bytes.Buffer
			args := []string{"--staged", "--out", test.destination, "--allow-module", "example.org/lib"}
			status := runGoAcquisition(context.Background(), args, &diagnostics, time.Now(), rejectTransport(t))
			if status != 1 || !strings.Contains(diagnostics.String(), "Git index must not be a symlink") {
				t.Fatalf("expected symlink protection, got %d: %s", status, &diagnostics)
			}
			if test.target == alternate {
				if string(readAcquisitionFile(t, test.destination)) != "Git lock contents" {
					t.Fatal("existing lock changed")
				}
			} else if _, err := os.Lstat(test.destination); !os.IsNotExist(err) {
				t.Fatalf("expected index target to remain absent, got %v", err)
			}
		})
	}
}

func TestGoAcquisitionAllowsDistinctCaseVariantOfIndex(t *testing.T) {
	repo := testRepository(t)
	testGit(t, "read-tree", "HEAD")
	dir := t.TempDir()
	alternate := filepath.Join(dir, "alternate.index")
	out := filepath.Join(dir, "ALTERNATE.INDEX")
	index := readAcquisitionFile(t, filepath.Join(repo, ".git", "index"))
	writeFile(t, alternate, index)
	if _, err := os.Stat(out); err == nil {
		t.Skip("filesystem treats both names as the same file")
	} else if !os.IsNotExist(err) {
		t.Fatal(err)
	}
	writeFile(t, out, []byte("existing"))
	t.Setenv("GIT_INDEX_FILE", alternate)

	now := time.Now()
	for _, destination := range []string{out, filepath.Join(dir, "Alternate.Index")} {
		var diagnostics bytes.Buffer
		args := []string{"evidence", "go", "--staged", "--out", destination, "--allow-module", "example.org/lib"}
		if status := Run(context.Background(), args, io.Discard, &diagnostics, now); status != 0 {
			t.Fatalf("status for %q = %d, want 0: %s", destination, status, &diagnostics)
		}
		if _, err := evidence.ReadGoRequirements(destination, now); err != nil {
			t.Fatalf("cannot read evidence: %v", err)
		}
	}
	if !bytes.Equal(index, readAcquisitionFile(t, alternate)) {
		t.Fatal("alternate index changed")
	}
}

func TestGoAcquisitionDiscardsStaleSnapshot(t *testing.T) {
	testRepository(t)
	t.Setenv("GOPRIVATE", "")
	out := filepath.Join(t.TempDir(), "requirements.json")
	writeFile(t, out, []byte("existing"))
	var calls int
	transport := goRoundTripper(func(_ *http.Request) (*http.Response, error) {
		if calls == 0 {
			testGit(t, "read-tree", "HEAD")
		}
		calls++
		return goTestResponse(200, "module example.org/lib\ngo 1.18\n"), nil
	})
	var diagnostics bytes.Buffer
	args := []string{"--staged", "--out", out, "--allow-module", "example.org/lib"}
	status := runGoAcquisition(context.Background(), args, &diagnostics, time.Now(), transport)
	if status != 1 || !strings.Contains(diagnostics.String(), "snapshot_changed_during_review") ||
		string(readAcquisitionFile(t, out)) != "existing" {
		t.Fatalf("want an intact destination on snapshot change: %d %s", status, &diagnostics)
	}
}

func TestGoAcquisitionResolvesOutputParent(t *testing.T) {
	testRepository(t)
	testGit(t, "read-tree", "HEAD")
	dir := t.TempDir()
	actual := filepath.Join(dir, "actual")
	lexical := filepath.Join(dir, "lexical")
	for _, name := range []string{filepath.Join(actual, "child"), lexical} {
		if err := os.MkdirAll(name, 0700); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(lexical, "link")
	if err := os.Symlink(filepath.Join(actual, "child"), link); err != nil {
		t.Fatal(err)
	}
	decoy := filepath.Join(lexical, "requirements.json")
	writeFile(t, decoy, []byte("keep this file"))
	out := link + string(os.PathSeparator) + ".." + string(os.PathSeparator) + "requirements.json"
	now := time.Now()
	var diagnostics bytes.Buffer
	args := []string{"evidence", "go", "--staged", "--allow-module", "example.org/lib", "--out", out}
	if status := Run(context.Background(), args, io.Discard, &diagnostics, now); status != 0 {
		t.Fatalf("status = %d, want 0: %s", status, &diagnostics)
	}
	if got := string(readAcquisitionFile(t, decoy)); got != "keep this file" {
		t.Fatalf("decoy was overwritten: %s", got)
	}
	if _, err := evidence.ReadGoRequirements(filepath.Join(actual, "requirements.json"), now); err != nil {
		t.Fatalf("cannot read evidence at the filesystem-resolved destination: %v", err)
	}
}

func TestGoAcquisitionReportsCommittedOutput(t *testing.T) {
	testRepository(t)
	testGit(t, "read-tree", "HEAD")
	dir := t.TempDir()
	out := filepath.Join(dir, "requirements.json")
	base, cancel := context.WithCancel(context.Background())
	defer cancel()
	ctx := cancelAfterOutput{Context: base, cancel: cancel, destination: out}
	var diagnostics bytes.Buffer
	now := time.Now()
	args := []string{"evidence", "go", "--staged", "--allow-module", "example.org/lib", "--out", out}
	if status := Run(ctx, args, io.Discard, &diagnostics, now); status != 0 {
		t.Fatalf("status = %d after the output was committed: %s", status, &diagnostics)
	}
	if _, err := evidence.ReadGoRequirements(out, now); err != nil {
		t.Fatalf("cannot read committed evidence: %v", err)
	}
}

type cancelAfterOutput struct {
	context.Context
	cancel      context.CancelFunc
	destination string
}

func (ctx cancelAfterOutput) Err() error {
	if _, err := os.Stat(ctx.destination); err == nil {
		ctx.cancel()
	}
	return ctx.Context.Err()
}
