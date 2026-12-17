package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gkzz/vee/internal/adapter/github"
	"github.com/gkzz/vee/internal/evidence"
	"github.com/gkzz/vee/internal/githubrepo"
	"github.com/gkzz/vee/internal/review"
)

func TestReleaseCommandHelp(t *testing.T) {
	var stdout, stderr strings.Builder
	status := Run(context.Background(), []string{"evidence", "release", "--help"}, &stdout, &stderr, time.Now())
	if status != 0 || !strings.Contains(stderr.String(), "evidence release --staged") {
		t.Fatalf("release help = %d, %q", status, stderr.String())
	}
}

type releaseFixtureClient struct {
	get  func(githubrepo.Repository) (github.Repository, error)
	list func(githubrepo.Repository, int64) (github.ReleaseList, error)
}

func (client releaseFixtureClient) GetRepository(_ context.Context, repo githubrepo.Repository) (github.Repository, error) {
	return client.get(repo)
}

func (client releaseFixtureClient) ListReleases(_ context.Context, repo githubrepo.Repository, id int64) (github.ReleaseList, error) {
	return client.list(repo, id)
}

func TestReleaseAcquisitionOfflineReview(t *testing.T) {
	fixtures := map[string][]github.Release{}
	for name, file := range map[string]string{
		"klauspost/compress": "compress.json", "fsnotify/fsnotify": "fsnotify.json",
	} {
		var releases []github.Release
		if err := json.Unmarshal(readAcquisitionFile(t, filepath.Join("testdata", "release-notes", file)), &releases); err != nil {
			t.Fatal(err)
		}
		fixtures[name] = releases
	}
	repo := testRepository(t)
	t.Setenv("GOPRIVATE", "")
	manifest := "module example.org/project\n\ngo 1.27\n\nrequire (\n github.com/klauspost/compress v1.18.1\n github.com/fsnotify/fsnotify v1.6.0\n)\n"
	writeFile(t, "go.mod", []byte(manifest))
	testGit(t, "add", "go.mod")
	testGit(t, "-c", "commit.gpgsign=false", "commit", "-qm", "release fixture baseline")
	replacer := strings.NewReplacer("v1.18.1", "v1.18.2", "v1.6.0", "v1.8.0")
	writeFile(t, "go.mod", []byte(replacer.Replace(manifest)))
	testGit(t, "add", "go.mod")
	writeFile(t, "go.mod", []byte(manifest)) // Working copy deliberately differs from staged data.
	index := filepath.Join(repo, ".git", "index")
	indexBefore := readAcquisitionFile(t, index)
	mapping := filepath.Join(t.TempDir(), "mapping.json")
	writeFile(t, mapping, []byte(`{"schema":1,"mappings":[
		{"module":"github.com/klauspost/compress","repository":"Klauspost/Compress","tag_prefix":""},
		{"module":"github.com/fsnotify/fsnotify","repository":"fsnotify/fsnotify","tag_prefix":""}
	]}`))
	out := filepath.Join(t.TempDir(), "release-notes.json")
	now := time.Date(2026, 12, 12, 2, 0, 0, 0, time.UTC)
	var lookedUp, listed []string
	client := releaseFixtureClient{
		get: func(repo githubrepo.Repository) (github.Repository, error) {
			name := strings.ToLower(repo.FullName())
			lookedUp = append(lookedUp, name)
			return github.Repository{FullName: name, ID: int64(len(lookedUp))}, nil
		},
		list: func(repo githubrepo.Repository, id int64) (github.ReleaseList, error) {
			name := repo.FullName()
			listed = append(listed, name)
			if id != int64(len(listed)) || fixtures[name] == nil {
				t.Fatalf("unexpected listing for %q (%d)", name, id)
			}
			return github.ReleaseList{Releases: fixtures[name], PagesFetched: 1, Complete: true}, nil
		},
	}
	var diagnostics strings.Builder
	args := []string{"--staged", "--allow-module", "github.com/klauspost/compress", "--allow-module", "github.com/fsnotify/fsnotify", "--mapping", mapping, "--out", out}
	if status := runReleaseAcquisition(context.Background(), args, &diagnostics, client, func() time.Time { return now }); status != 0 || len(listed) != 2 || !slices.Equal(lookedUp, listed) {
		t.Fatalf("acquisition = %d, repository lookups %v, listings %v: %s", status, lookedUp, listed, diagnostics.String())
	}
	reviewArgs := []string{"review", "--staged", "--evidence", filepath.Join(repo, "missing"), "--release-evidence", out}
	var stdout strings.Builder
	if status := Run(context.Background(), append(slices.Clone(reviewArgs), "--format", "json"), &stdout, &diagnostics, now); status != 3 {
		t.Fatalf("review status = %d: %s", status, diagnostics.String())
	}
	var report review.Report
	if err := json.Unmarshal([]byte(stdout.String()), &report); err != nil {
		t.Fatal(err)
	}
	wantVersions := map[string][]string{
		"github.com/klauspost/compress": {"v1.18.2"},
		"github.com/fsnotify/fsnotify":  {"v1.7.0", "v1.8.0"},
	}
	if len(report.Changes) != len(wantVersions) || report.ReleaseEvidenceError != "" || report.Decision != "BLOCK" {
		t.Fatalf("unexpected review: %s", stdout.String())
	}
	for _, change := range report.Changes {
		notes := change.ReleaseNotes
		var versions []string
		for _, release := range notes.Releases {
			versions = append(versions, release.Version)
		}
		if !slices.Equal(versions, wantVersions[change.Module]) || notes.Coverage != "listing_complete_target_found" || !notes.Complete ||
			notes.AcquiredAt == nil || !notes.AcquiredAt.Equal(now) || change.Result != "UNKNOWN" {
			t.Fatalf("unexpected release coverage for %q: %+v", change.Module, change)
		}
	}
	stdout.Reset()
	if status := Run(context.Background(), reviewArgs, &stdout, &diagnostics, now); status != 3 ||
		!strings.Contains(stdout.String(), "Release notes (GitHub listing complete; target release found)") ||
		!strings.Contains(stdout.String(), "stateless compression") ||
		!strings.Contains(stdout.String(), "https://github.com/fsnotify/fsnotify/releases/tag/v1.7.0") {
		t.Fatalf("text review = %d: %s", status, stdout.String())
	}
	if !bytes.Equal(indexBefore, readAcquisitionFile(t, index)) || string(readAcquisitionFile(t, "go.mod")) != manifest {
		t.Fatal("acquisition or review changed the index or worktree")
	}
}

func TestReleaseAcquisitionAuthorizationAndCoverage(t *testing.T) {
	testRepository(t)
	t.Setenv("GOPRIVATE", "example.org/private")
	requirements := "module example.org/project\n\ngo 1.27\n\nrequire (\n example.org/one v1.0.0\n example.org/two v1.0.0\n example.org/private v1.0.0\n example.org/denied v1.0.0\n example.org/missing v1.0.0\n example.org/closed v1.0.0\n google.golang.org/grpc v1.0.0\n)\n"
	writeFile(t, "go.mod", []byte(requirements))
	testGit(t, "add", "go.mod")
	testGit(t, "-c", "commit.gpgsign=false", "commit", "-qm", "authorization baseline")
	writeFile(t, "go.mod", []byte(strings.ReplaceAll(requirements, "v1.0.0", "v1.1.0")))
	testGit(t, "add", "go.mod")
	mapping := filepath.Join(t.TempDir(), "mapping.json")
	writeFile(t, mapping, []byte(`{"schema":1,"mappings":[
		{"module":"example.org/one","repository":"owner/shared","tag_prefix":"one/"},
		{"module":"example.org/two","repository":"OWNER/SHARED","tag_prefix":"two/"},
		{"module":"example.org/private","repository":"owner/no-private","tag_prefix":""},
		{"module":"example.org/denied","repository":"owner/no-denied","tag_prefix":""},
		{"module":"example.org/closed","repository":"owner/closed","tag_prefix":""},
		{"module":"google.golang.org/grpc","repository":"grpc/grpc-go","tag_prefix":""}
	]}`))
	out := filepath.Join(t.TempDir(), "release-notes.json")
	now := time.Now().UTC()
	var got, listed []string
	client := releaseFixtureClient{
		get: func(repo githubrepo.Repository) (github.Repository, error) {
			name := strings.ToLower(repo.FullName())
			got = append(got, name)
			switch name {
			case "owner/closed":
				return github.Repository{}, github.ErrNotPublic
			case "owner/shared", "grpc/grpc-go":
				return github.Repository{FullName: name, ID: int64(len(got))}, nil
			default:
				t.Fatalf("queried unauthorized repository %q", name)
				return github.Repository{}, nil
			}
		},
		list: func(repo githubrepo.Repository, _ int64) (github.ReleaseList, error) {
			listed = append(listed, repo.FullName())
			if repo.FullName() == "owner/shared" {
				return github.ReleaseList{
					PagesFetched: 1, PartialReason: github.ReleaseReasonRateLimited,
					Releases: []github.Release{{
						ID: 1, TagName: "two/v1.1.0", PublishedAt: now.Add(-time.Hour),
						HTMLURL: "https://github.com/owner/shared/releases/tag/two/v1.1.0",
					}},
				}, github.ErrRateLimit
			}
			return github.ReleaseList{PagesFetched: 1, Complete: true}, nil
		},
	}
	args := []string{"--staged", "--mapping", mapping, "--out", out}
	for _, name := range []string{"example.org/one", "example.org/two", "example.org/private", "example.org/missing", "example.org/closed", "google.golang.org/grpc"} {
		args = append(args, "--allow-module", name)
	}
	var diagnostics strings.Builder
	if status := runReleaseAcquisition(context.Background(), args, &diagnostics, client, func() time.Time { return now }); status != 1 {
		t.Fatalf("acquisition status = %d: %s", status, diagnostics.String())
	}
	slices.Sort(got)
	slices.Sort(listed)
	if !slices.Equal(got, []string{"grpc/grpc-go", "owner/closed", "owner/shared"}) ||
		!slices.Equal(listed, []string{"grpc/grpc-go", "owner/shared"}) {
		t.Fatalf("unexpected requests: lookups %v, lists %v", got, listed)
	}
	records, err := evidence.ReadReleases(out, now)
	if err != nil || len(records) != 5 {
		t.Fatalf("evidence = %v, %v", records, err)
	}
	one, two := records["example.org/one"], records["example.org/two"]
	if one.Listing == nil || one.Listing != two.Listing || one.TagPrefix != "one/" || two.TagPrefix != "two/" ||
		two.Listing.PartialReason != github.ReleaseReasonRateLimited || len(two.Listing.Releases) != 1 ||
		records["example.org/closed"].Listing.PartialReason != github.ReleaseReasonRepositoryNotPublic ||
		records["example.org/missing"].Module == "" || records["example.org/missing"].Listing != nil {
		t.Fatalf("unexpected observation coverage: %+v", records)
	}
}

func TestReleaseAcquisitionRevalidatesSnapshot(t *testing.T) {
	for _, kind := range []string{"unrelated-symlink", "unrelated-gitlink", "staged-go-mod", "staged-go-work"} {
		t.Run(kind, func(t *testing.T) {
			repo := testRepository(t)
			t.Setenv("GOPRIVATE", "")
			alternate := filepath.Join(t.TempDir(), "alternate-index")
			writeFile(t, alternate, readAcquisitionFile(t, filepath.Join(repo, ".git", "index")))
			t.Setenv("GIT_INDEX_FILE", alternate)
			mapping := filepath.Join(t.TempDir(), "mapping.json")
			writeFile(t, mapping, []byte(`{"schema":1,"mappings":[{"module":"example.org/lib","repository":"owner/lib","tag_prefix":""}]}`))
			now := time.Now()
			var requested bool
			client := releaseFixtureClient{
				get: func(repo githubrepo.Repository) (github.Repository, error) {
					requested = true
					switch kind {
					case "unrelated-symlink":
						if err := os.Symlink("missing", "unrelated-link"); err != nil {
							t.Fatal(err)
						}
						testGit(t, "add", "unrelated-link")
					case "unrelated-gitlink":
						head, err := exec.Command("git", "rev-parse", "HEAD").Output()
						if err != nil {
							t.Fatal(err)
						}
						testGit(t, "update-index", "--add", "--cacheinfo", "160000,"+strings.TrimSpace(string(head))+",unrelated-link")
					case "staged-go-mod":
						writeFile(t, "go.mod", []byte("module example.org/project\n\ngo 1.27\n\nrequire example.org/lib v1.2.0\n"))
						testGit(t, "add", "go.mod")
					case "staged-go-work":
						writeFile(t, "go.work", []byte("go 1.27\nuse .\n"))
						testGit(t, "add", "go.work")
					}
					return github.Repository{FullName: repo.FullName(), ID: 1}, nil
				},
				list: func(githubrepo.Repository, int64) (github.ReleaseList, error) {
					return github.ReleaseList{PagesFetched: 1, Complete: true}, nil
				},
			}
			out := filepath.Join(t.TempDir(), "release-notes.json")
			writeFile(t, out, []byte("previous"))
			args := []string{"--staged", "--allow-module", "example.org/lib", "--mapping", mapping, "--out", out}
			var diagnostics strings.Builder
			status := runReleaseAcquisition(context.Background(), args, &diagnostics, client, func() time.Time { return now })
			if !requested {
				t.Fatalf("repository was not requested: %s", diagnostics.String())
			}
			if strings.HasPrefix(kind, "unrelated") {
				if status != 0 {
					t.Fatalf("unrelated Git change blocked acquisition: %d, %s", status, diagnostics.String())
				}
				if records, err := evidence.ReadReleases(out, now); err != nil || len(records) != 1 {
					t.Fatalf("expected updated evidence: %v, %v", records, err)
				}
			} else if status != 1 || !strings.Contains(diagnostics.String(), "snapshot_changed_during_review") ||
				string(readAcquisitionFile(t, out)) != "previous" {
				t.Fatalf("relevant Git change did not preserve old output: %d, %s", status, diagnostics.String())
			}
			if status := runReleaseAcquisition(context.Background(), append(slices.Clone(args), "--out", filepath.Join(repo, "go.mod")), io.Discard, nil, time.Now); status != 1 {
				t.Fatalf("worktree output guard status = %d", status)
			}
		})
	}
}

func TestReleaseAcquisitionRepositoryLimit(t *testing.T) {
	testRepository(t)
	t.Setenv("GOPRIVATE", "")
	mapping := filepath.Join(t.TempDir(), "mapping.json")
	out := filepath.Join(t.TempDir(), "release-notes.json")
	args := []string{"--staged", "--mapping", mapping, "--out", out}
	var mappings []evidence.ReleaseMapping
	var manifest strings.Builder
	manifest.WriteString("module example.org/project\n\ngo 1.27\n\nrequire (\n")
	for i := range evidence.MaxReleaseRepositories + 1 {
		name := fmt.Sprintf("example.org/lib%d", i)
		fmt.Fprintf(&manifest, " %s v1.0.0\n", name)
		args = append(args, "--allow-module", name)
		mappings = append(mappings, evidence.ReleaseMapping{Module: name, Repository: fmt.Sprintf("owner/lib%d", i)})
	}
	manifest.WriteString(")\n")
	writeFile(t, "go.mod", []byte(manifest.String()))
	testGit(t, "add", "go.mod")
	testGit(t, "-c", "commit.gpgsign=false", "commit", "-qm", "repository limit baseline")
	writeFile(t, "go.mod", []byte(strings.ReplaceAll(manifest.String(), "v1.0.0", "v1.1.0")))
	testGit(t, "add", "go.mod")
	data, err := json.Marshal(map[string]any{"schema": 1, "mappings": mappings})
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, mapping, data)
	writeFile(t, out, []byte("previous"))
	noNetwork := releaseFixtureClient{
		get: func(githubrepo.Repository) (github.Repository, error) {
			t.Fatal("repository limit must be checked before contacting GitHub")
			return github.Repository{}, nil
		},
	}
	var diagnostics strings.Builder
	if status := runReleaseAcquisition(context.Background(), args, &diagnostics, noNetwork, time.Now); status != 1 ||
		!strings.Contains(diagnostics.String(), "exceeding the limit") ||
		string(readAcquisitionFile(t, out)) != "previous" {
		t.Fatalf("repository limit = %d, %s", status, diagnostics.String())
	}
}

func TestReleaseAcquisitionPreservesMappingFile(t *testing.T) {
	testRepository(t)
	testGit(t, "read-tree", "HEAD")
	mapping := filepath.Join(t.TempDir(), "mapping.json")
	data := []byte(`{"schema":1,"mappings":[]}`)
	writeFile(t, mapping, data)
	args := []string{"--staged", "--allow-module", "example.org/lib", "--mapping", mapping, "--out", mapping}
	var diagnostics strings.Builder
	if status := runReleaseAcquisition(context.Background(), args, &diagnostics, nil, time.Now); status != 1 ||
		!strings.Contains(diagnostics.String(), "must differ from the mapping file") ||
		!bytes.Equal(readAcquisitionFile(t, mapping), data) {
		t.Fatalf("mapping output collision = %d: %s", status, diagnostics.String())
	}
}

func TestReleaseAcquisitionPreservesOtherRepositoriesOnInvalidPublicationTime(t *testing.T) {
	testRepository(t)
	t.Setenv("GOPRIVATE", "")
	manifest := "module example.org/project\n\ngo 1.27\n\nrequire (\n example.org/good v1.0.0\n example.org/future v1.0.0\n)\n"
	writeFile(t, "go.mod", []byte(manifest))
	testGit(t, "add", "go.mod")
	testGit(t, "-c", "commit.gpgsign=false", "commit", "-qm", "release validation baseline")
	writeFile(t, "go.mod", []byte(strings.ReplaceAll(manifest, "v1.0.0", "v1.1.0")))
	testGit(t, "add", "go.mod")

	dir := t.TempDir()
	mapping, output := filepath.Join(dir, "mapping.json"), filepath.Join(dir, "release-notes.json")
	writeFile(t, mapping, []byte(`{"schema":1,"mappings":[
		{"module":"example.org/good","repository":"owner/good","tag_prefix":""},
		{"module":"example.org/future","repository":"owner/future","tag_prefix":""}
	]}`))
	now := time.Date(2026, 12, 12, 2, 0, 0, 0, time.UTC)
	fullBody := "Release notes\n" + strings.Repeat("字", 501)
	client := releaseFixtureClient{
		get: func(repo githubrepo.Repository) (github.Repository, error) {
			return github.Repository{FullName: repo.FullName(), ID: 1}, nil
		},
		list: func(repo githubrepo.Repository, id int64) (github.ReleaseList, error) {
			release := github.Release{
				ID: id, TagName: "v1.1.0", Body: fullBody, PublishedAt: now.Add(-time.Second),
				HTMLURL: "https://github.com/" + repo.FullName() + "/releases/tag/v1.1.0",
			}
			if repo.Name == "future" {
				release.PublishedAt = now.Add(time.Second)
			}
			return github.ReleaseList{Releases: []github.Release{release}, PagesFetched: 1, Complete: true}, nil
		},
	}
	args := []string{"--staged", "--allow-module", "example.org/good", "--allow-module", "example.org/future", "--mapping", mapping, "--out", output}
	var diagnostics strings.Builder
	if status := runReleaseAcquisition(context.Background(), args, &diagnostics, client, func() time.Time { return now }); status != 1 {
		t.Fatalf("acquisition status = %d, want 1: %s", status, diagnostics.String())
	}
	observations, err := evidence.ReadReleases(output, now)
	if err != nil {
		t.Fatalf("read partial evidence: %v; acquisition diagnostics: %s", err, diagnostics.String())
	}
	good := observations["example.org/good"].Listing
	if good == nil || !good.Complete || good.PagesFetched != 1 || len(good.Releases) != 1 ||
		good.Releases[0].TagName != "v1.1.0" || good.Releases[0].Body != fullBody {
		t.Fatalf("expected valid listing to be retained, got %+v", good)
	}
	future := observations["example.org/future"].Listing
	if future == nil || future.Complete || future.PagesFetched != 0 || len(future.Releases) != 0 ||
		future.PartialReason != github.ReleaseReasonInvalidResponse || !strings.Contains(diagnostics.String(), "invalid_response") {
		t.Fatalf("expected invalid listing to be marked as partial, got %+v; diagnostics: %s", future, diagnostics.String())
	}
}
