package github

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gkzz/vee/internal/githubrepo"
)

func writeGHScript(t *testing.T, body string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell-based gh fixture requires a Unix environment")
	}
	path := filepath.Join(t.TempDir(), "gh")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestAuthenticatedClientLoadsAndCachesToken(t *testing.T) {
	t.Setenv("GH_HOST", "enterprise.invalid")
	t.Setenv("GH_DEBUG", "api")
	t.Setenv("GODEBUG", "http2debug=2")
	invocations := filepath.Join(t.TempDir(), "invocations")
	ghPath := writeGHScript(t, "printf '%s\\n' \"$*|$PWD|${GH_HOST-unset}|${GH_DEBUG-unset}|${GODEBUG-unset}\" >> '"+invocations+"'\nprintf 'test-token\\n'")
	client := NewClient(Authenticated, ghPath)
	if _, err := os.Stat(invocations); !errors.Is(err, os.ErrNotExist) {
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
	data, err := os.ReadFile(invocations)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 1 {
		t.Fatalf("gh invocation count = %d, want 1", len(lines))
	}
	fields := strings.Split(lines[0], "|")
	if len(fields) != 5 || fields[0] != "auth token --hostname github.com" {
		t.Fatalf("gh invocation = %q", lines[0])
	}
	if fields[1] != "/" {
		t.Errorf("gh working directory = %q, want /", fields[1])
	}
	if fields[2] != "unset" || fields[3] != "unset" || fields[4] != "unset" {
		t.Errorf("repository-controlled or debug environment reached gh: %q", lines[0])
	}
}

func TestAuthenticatedClientRejectsUntrustedExecutable(t *testing.T) {
	for _, path := range []string{"gh", filepath.Join(t.TempDir(), "missing-gh")} {
		client := NewClient(Authenticated, path)
		_, err := client.credentials(context.Background())
		if !errors.Is(err, ErrAuthentication) || !errors.Is(err, ErrGHExecutable) {
			t.Errorf("credentials error = %v, want authentication and executable errors", err)
		}
	}
}

func TestAuthenticatedClientSuppressesCommandDiagnostics(t *testing.T) {
	client := NewClient(Authenticated, writeGHScript(t, "printf 'credential-secret' >&2\nexit 1"))
	_, err := client.credentials(context.Background())
	if !errors.Is(err, ErrAuthentication) {
		t.Fatalf("credentials error = %v, want ErrAuthentication", err)
	}
	if strings.Contains(err.Error(), "credential-secret") {
		t.Fatalf("credentials error leaked subprocess output: %v", err)
	}
}

func TestAuthenticatedClientHonorsCallerDeadline(t *testing.T) {
	client := NewClient(Authenticated, writeGHScript(t, "while :; do :; done"))
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Millisecond)
	defer cancel()
	_, err := client.credentials(ctx)
	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("credentials error = %v, want ErrTimeout", err)
	}
}

func TestAuthenticatedGetRepositoryDoesNotSendAfterAuthFailure(t *testing.T) {
	flagPath := filepath.Join(t.TempDir(), "first-call")
	ghPath := writeGHScript(t, "if [ -f '"+flagPath+"' ]; then printf 'test-token\\n'; else : > '"+flagPath+"'; exit 1; fi")
	client := NewClient(Authenticated, ghPath)
	requestCount := 0
	client.http.Transport = clientRoundTripFunc(func(request *http.Request) (*http.Response, error) {
		requestCount++
		values := request.Header.Values("Authorization")
		if len(values) != 1 || values[0] != "Bearer test-token" {
			t.Errorf("Authorization values = %q, want exactly one bearer token", values)
		}
		return clientResponse(http.StatusNotFound, nil, ""), nil
	})
	repository := githubrepo.Repository{Owner: "golang", Name: "go"}
	if _, err := client.GetRepository(context.Background(), repository); !errors.Is(err, ErrAuthentication) {
		t.Fatalf("first GetRepository() error = %v, want ErrAuthentication", err)
	}
	if requestCount != 0 {
		t.Fatalf("HTTP request count after auth failure = %d, want 0", requestCount)
	}
	_, _ = client.GetRepository(context.Background(), repository)
	if requestCount != 1 {
		t.Fatalf("HTTP request count after credential recovery = %d, want 1", requestCount)
	}
}

func TestAuthenticatedClientPassesExplicitEnvironmentTokens(t *testing.T) {
	t.Setenv("GH_TOKEN", "gh-token")
	t.Setenv("GITHUB_TOKEN", "github-token")
	client := NewClient(Authenticated, writeGHScript(t, "printf '%s:%s\\n' \"$GH_TOKEN\" \"$GITHUB_TOKEN\""))
	credential, err := client.credentials(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if credential.token != "gh-token:github-token" {
		t.Fatal("expected both synthetic environment tokens to reach gh")
	}
}

func TestAuthenticatedClientBoundsCredentialOutput(t *testing.T) {
	client := NewClient(Authenticated, writeGHScript(t, "i=0\nwhile [ \"$i\" -lt 5000 ]; do printf x; i=$((i+1)); done"))
	started := time.Now()
	_, err := client.credentials(context.Background())
	if !errors.Is(err, ErrAuthentication) {
		t.Fatalf("credentials error = %v, want ErrAuthentication", err)
	}
	if time.Since(started) > 5*time.Second {
		t.Fatal("oversized credential output was not bounded")
	}
}
