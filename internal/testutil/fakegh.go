// Package testutil contains test helpers shared by GitHub client and CLI tests.
package testutil

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	fakeGHModeEnv    = "VEE_FAKE_GH_MODE"
	fakeGHPayloadEnv = "VEE_FAKE_GH_PAYLOAD"
	fakeGHChildEnv   = "VEE_FAKE_GH_CHILD"
)

// RunWithFakeGH serves the copied test executable as an offline gh command.
// The ordinary test runner remains active when the executable is not named gh.
func RunWithFakeGH(m *testing.M) {
	if strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe") == "gh" {
		if os.Getenv(fakeGHChildEnv) == "descendant" {
			runFakeGHDescendant()
			os.Exit(0)
		}
		runFakeGH()
	}
	os.Exit(m.Run())
}

// InstallFakeGH places a copy of the current test executable at the beginning
// of PATH. The fake validates the command arguments before returning a result.
func InstallFakeGH(t *testing.T, mode, payload string) {
	t.Helper()
	dir := t.TempDir()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(executable)
	if err != nil {
		t.Fatal(err)
	}
	name := "gh"
	if runtime.GOOS == "windows" {
		name = "gh.exe"
		t.Setenv("PATHEXT", ".EXE")
	}
	if err := os.WriteFile(filepath.Join(dir, name), data, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv(fakeGHModeEnv, mode)
	t.Setenv(fakeGHPayloadEnv, payload)
	t.Setenv("GORACE", "atexit_sleep_ms=0")
	// Keep a caller's real GitHub credentials out of subprocess tests.
	t.Setenv("GH_TOKEN", "")
	t.Setenv("GITHUB_TOKEN", "")
}

func runFakeGH() {
	if !slices.Equal(os.Args[1:], []string{"auth", "token", "--hostname", "github.com"}) {
		fakeGHFail("unexpected gh arguments", 2)
	}
	mode := os.Getenv(fakeGHModeEnv)
	payload := os.Getenv(fakeGHPayloadEnv)
	switch mode {
	case "token":
		fakeGHWrite(payload)
	case "environment-token":
		token := os.Getenv("GH_TOKEN")
		if token == "" {
			token = os.Getenv("GITHUB_TOKEN")
		}
		fakeGHWrite(token)
	case "environment":
		fakeGHWrite(base64.RawStdEncoding.EncodeToString([]byte(fakeGHEnvironment())))
	case "sequence":
		fakeGHSequence(payload)
	case "failure":
		fakeGHFail("synthetic gh failure token=secret-value", 1)
	case "oversized":
		fakeGHWrite(strings.Repeat("x", 5000))
	case "wait":
		fakeGHWait(payload)
	case "descendant-wait":
		fakeGHWaitForDescendant(payload)
	default:
		fakeGHFail("unsupported gh test mode", 2)
	}
}

func fakeGHSequence(payload string) {
	var sequence struct {
		Marker string `json:"marker"`
		First  string `json:"first"`
		Next   string `json:"next"`
	}
	if err := json.Unmarshal([]byte(payload), &sequence); err != nil || sequence.Marker == "" {
		fakeGHFail("invalid fake gh sequence", 2)
	}
	count := 0
	data, err := os.ReadFile(sequence.Marker)
	if err == nil {
		_, _ = fmt.Sscanf(string(data), "%d", &count)
	} else if !errors.Is(err, os.ErrNotExist) {
		fakeGHFail("cannot read fake gh sequence state", 2)
	}
	if err := os.WriteFile(sequence.Marker, []byte(fmt.Sprint(count+1)), 0o600); err != nil {
		fakeGHFail("cannot write fake gh sequence state", 2)
	}
	if count == 0 {
		fakeGHWrite(sequence.First)
	}
	fakeGHWrite(sequence.Next)
}

func fakeGHWait(startedPath string) {
	if startedPath == "" {
		fakeGHFail("missing fake gh wait marker", 2)
	}
	if _, err := io.WriteString(os.Stdout, "partial response"); err != nil {
		fakeGHFail("cannot write fake gh output", 2)
	}
	_, _ = fmt.Fprintln(os.Stderr, "synthetic stderr token=secret-value")
	if err := os.WriteFile(startedPath, []byte("ready"), 0o600); err != nil {
		fakeGHFail("cannot notify fake gh wait marker", 2)
	}
	time.Sleep(10 * time.Second)
}

func fakeGHWaitForDescendant(payload string) {
	var paths struct {
		Started string `json:"started"`
		Marker  string `json:"marker"`
	}
	if err := json.Unmarshal([]byte(payload), &paths); err != nil || paths.Started == "" || paths.Marker == "" {
		fakeGHFail("invalid fake gh descendant payload", 2)
	}
	cmd := exec.Command(os.Args[0])
	cmd.Env = replaceEnv(os.Environ(), fakeGHChildEnv, "descendant")
	cmd.Env = replaceEnv(cmd.Env, fakeGHPayloadEnv, paths.Marker)
	if err := cmd.Start(); err != nil {
		fakeGHFail("cannot start fake gh descendant", 2)
	}
	if err := os.WriteFile(paths.Started, []byte("started"), 0o600); err != nil {
		fakeGHFail("cannot notify fake gh descendant start", 2)
	}
	if err := cmd.Wait(); err != nil {
		fakeGHFail("fake gh descendant failed", 2)
	}
}

func runFakeGHDescendant() {
	time.Sleep(500 * time.Millisecond)
	if err := os.WriteFile(os.Getenv(fakeGHPayloadEnv), []byte("finished"), 0o600); err != nil {
		os.Exit(2)
	}
}

func fakeGHEnvironment() string {
	values := map[string]string{
		"cwd":                             mustGetwd(),
		"GH_PROMPT_DISABLED":              os.Getenv("GH_PROMPT_DISABLED"),
		"GH_NO_UPDATE_NOTIFIER":           os.Getenv("GH_NO_UPDATE_NOTIFIER"),
		"GH_NO_EXTENSION_UPDATE_NOTIFIER": os.Getenv("GH_NO_EXTENSION_UPDATE_NOTIFIER"),
		"GH_TELEMETRY":                    os.Getenv("GH_TELEMETRY"),
		"GH_HOST":                         os.Getenv("GH_HOST"),
		"GH_REPO":                         os.Getenv("GH_REPO"),
		"GH_DEBUG":                        os.Getenv("GH_DEBUG"),
		"DEBUG":                           os.Getenv("DEBUG"),
		"GODEBUG":                         os.Getenv("GODEBUG"),
		"HTTP_PROXY":                      os.Getenv("HTTP_PROXY"),
		"HTTPS_PROXY":                     os.Getenv("HTTPS_PROXY"),
		"ALL_PROXY":                       os.Getenv("ALL_PROXY"),
		"NO_PROXY":                        os.Getenv("NO_PROXY"),
	}
	data, err := json.Marshal(values)
	if err != nil {
		os.Exit(2)
	}
	return string(data)
}

func mustGetwd() string {
	dir, err := os.Getwd()
	if err != nil {
		os.Exit(2)
	}
	return dir
}

func fakeGHWrite(value string) {
	if _, err := io.WriteString(os.Stdout, value); err != nil {
		os.Exit(2)
	}
	os.Exit(0)
}

func fakeGHFail(message string, status int) {
	_, _ = fmt.Fprintln(os.Stderr, message)
	os.Exit(status)
}

func replaceEnv(env []string, name, value string) []string {
	prefix := name + "="
	result := make([]string, 0, len(env)+1)
	for _, entry := range env {
		if !strings.HasPrefix(entry, prefix) {
			result = append(result, entry)
		}
	}
	return append(result, prefix+value)
}

// WaitForFakeGHReady waits for the synthetic gh process to create its marker.
func WaitForFakeGHReady(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); err == nil {
			return
		} else if !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("checking fake gh readiness: %v", err)
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("timed out waiting for fake gh readiness")
}
