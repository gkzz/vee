package github

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gkzz/vee/internal/githubrepo"
	"github.com/gkzz/vee/internal/testutil"
)

func TestAuthenticatedClientLoadsAndCachesToken(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "calls")
	testutil.InstallFakeGH(t, "sequence", mustJSON(t, map[string]string{
		"marker": marker,
		"first":  "test-token",
		"next":   "unexpected-second-token",
	}))
	client := NewClient(Authenticated, "")
	if _, err := os.Stat(marker); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("gh ran during client setup, stat error = %v", err)
	}

	var callers sync.WaitGroup
	for range 4 {
		callers.Go(func() {
			credential, err := client.credentials(context.Background())
			if err != nil || credential.token != "test-token" {
				t.Errorf("credential lookup failed: %v", err)
			}
		})
	}
	callers.Wait()

	data, err := os.ReadFile(marker)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(data)); got != "1" {
		t.Fatalf("gh token lookup count = %q, want 1", got)
	}
}

func TestAuthenticatedClientRejectsMissingGH(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	_, err := NewClient(Authenticated, "").credentials(context.Background())
	if !errors.Is(err, ErrAuthentication) || !errors.Is(err, ErrGHExecutable) {
		t.Fatalf("credentials error = %v, want authentication and executable errors", err)
	}
}

func TestAuthenticatedClientSuppressesCommandDiagnostics(t *testing.T) {
	testutil.InstallFakeGH(t, "failure", "")
	_, err := NewClient(Authenticated, "").credentials(context.Background())
	if !errors.Is(err, ErrAuthentication) {
		t.Fatalf("credentials error = %v, want ErrAuthentication", err)
	}
	if strings.Contains(err.Error(), "secret-value") || strings.Contains(err.Error(), "synthetic gh failure") {
		t.Fatalf("credentials error leaked subprocess output: %v", err)
	}
}

func TestAuthenticatedClientRejectsMalformedCredentials(t *testing.T) {
	for _, payload := range []string{"", "fake token", "token\nsecond-token", "token with\ttab"} {
		t.Run(payload, func(t *testing.T) {
			testutil.InstallFakeGH(t, "token", payload)
			_, err := NewClient(Authenticated, "").credentials(context.Background())
			if !errors.Is(err, ErrAuthentication) {
				t.Fatalf("credentials error = %v, want ErrAuthentication", err)
			}
		})
	}
}

func TestAuthenticatedClientPassesEnvironmentTokensToGH(t *testing.T) {
	testutil.InstallFakeGH(t, "environment-token", "")
	t.Setenv("GH_TOKEN", "synthetic-gh-token")
	t.Setenv("GITHUB_TOKEN", "synthetic-github-token")
	credential, err := NewClient(Authenticated, "").credentials(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if credential.token != "synthetic-gh-token" {
		t.Fatal("gh did not select GH_TOKEN before GITHUB_TOKEN")
	}
}

func TestAuthenticatedClientScrubsHostOverridesAndUsesStableWorkingDirectory(t *testing.T) {
	worktree := t.TempDir()
	t.Setenv("GH_HOST", "enterprise.invalid")
	t.Setenv("GH_REPO", "attacker/repository")
	t.Setenv("GH_DEBUG", "api")
	t.Setenv("DEBUG", "1")
	t.Setenv("GODEBUG", "http2debug=2")
	t.Setenv("HTTPS_PROXY", "http://proxy.invalid")
	t.Setenv("HTTP_PROXY", "http://proxy.invalid")
	testutil.InstallFakeGH(t, "environment", "")

	credential, err := NewClient(Authenticated, worktree).credentials(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var environment map[string]string
	data, err := base64.RawStdEncoding.DecodeString(credential.token)
	if err != nil {
		t.Fatalf("fake gh environment response was invalid base64: %v", err)
	}
	if err := json.Unmarshal(data, &environment); err != nil {
		t.Fatalf("fake gh environment response was invalid JSON: %v", err)
	}
	for name, want := range map[string]string{
		"GH_HOST":                         "",
		"GH_REPO":                         "",
		"GH_DEBUG":                        "",
		"DEBUG":                           "",
		"GODEBUG":                         "",
		"HTTPS_PROXY":                     "",
		"HTTP_PROXY":                      "",
		"GH_PROMPT_DISABLED":              "1",
		"GH_NO_UPDATE_NOTIFIER":           "1",
		"GH_NO_EXTENSION_UPDATE_NOTIFIER": "1",
		"GH_TELEMETRY":                    "0",
	} {
		if got := environment[name]; got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	root := filepath.VolumeName(environment["cwd"]) + string(filepath.Separator)
	if environment["cwd"] != root || environment["cwd"] == worktree {
		t.Errorf("gh working directory = %q, want filesystem root outside %q", environment["cwd"], worktree)
	}
}

func TestAuthenticatedClientDoesNotSendRequestAfterAuthFailure(t *testing.T) {
	testutil.InstallFakeGH(t, "failure", "")
	client := NewClient(Authenticated, "")
	requestCount := 0
	var authorization string
	client.http.Transport = clientRoundTripFunc(func(request *http.Request) (*http.Response, error) {
		requestCount++
		authorization = request.Header.Get("Authorization")
		return clientResponse(http.StatusNotFound, nil, ""), nil
	})
	_, err := client.GetRepository(context.Background(), githubrepo.Repository{Owner: "golang", Name: "go"})
	if !errors.Is(err, ErrAuthentication) {
		t.Fatalf("GetRepository() error = %v, want ErrAuthentication", err)
	}
	if requestCount != 0 {
		t.Fatalf("HTTP request count after auth failure = %d, want 0", requestCount)
	}

	testutil.InstallFakeGH(t, "token", "recovered-test-token")
	_, err = client.GetRepository(context.Background(), githubrepo.Repository{Owner: "golang", Name: "go"})
	var httpError *HTTPError
	if !errors.As(err, &httpError) || httpError.StatusCode != http.StatusNotFound {
		t.Fatalf("GetRepository() after credential recovery error = %v, want HTTP 404", err)
	}
	if requestCount != 1 {
		t.Fatalf("HTTP request count after credential recovery = %d, want 1", requestCount)
	}
	if authorization != "Bearer recovered-test-token" {
		t.Fatalf("Authorization = %q, want recovered synthetic bearer token", authorization)
	}
}

func TestAuthenticatedClientHonorsCallerCancellation(t *testing.T) {
	started := filepath.Join(t.TempDir(), "gh-started")
	testutil.InstallFakeGH(t, "wait", started)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	result := make(chan error, 1)
	go func() {
		_, err := NewClient(Authenticated, "").credentials(ctx)
		result <- err
	}()
	testutil.WaitForFakeGHReady(t, started)
	cancel()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("credential lookup error = %v, want context.Canceled", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("credential lookup did not return after cancellation")
	}
}

func TestAuthenticatedClientHonorsCallerDeadline(t *testing.T) {
	started := filepath.Join(t.TempDir(), "gh-started")
	testutil.InstallFakeGH(t, "wait", started)
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()

	result := make(chan error, 1)
	go func() {
		_, err := NewClient(Authenticated, "").credentials(ctx)
		result <- err
	}()
	testutil.WaitForFakeGHReady(t, started)
	select {
	case err := <-result:
		if !errors.Is(err, ErrTimeout) {
			t.Fatalf("credential lookup error = %v, want ErrTimeout", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("credential lookup did not return at caller deadline")
	}
}

func TestAuthenticatedClientBoundsCredentialOutput(t *testing.T) {
	testutil.InstallFakeGH(t, "oversized", "")
	started := time.Now()
	_, err := NewClient(Authenticated, "").credentials(context.Background())
	if !errors.Is(err, ErrAuthentication) {
		t.Fatalf("credentials error = %v, want ErrAuthentication", err)
	}
	if time.Since(started) > 5*time.Second {
		t.Fatal("oversized credential output was not bounded")
	}
}

func mustJSON(t *testing.T, value any) string {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
