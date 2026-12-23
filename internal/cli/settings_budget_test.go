package cli

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gkzz/vee/internal/report"
)

const settingsBudget = 8 << 20
const settingsBlobBudget = 1 << 20

func TestSettingsShareStagedManifestBudget(t *testing.T) {
	for _, tc := range []struct {
		name        string
		useSettings bool
		tinyConfig  bool
		wantFailure bool
	}{
		{name: "settings plus manifests exactly at 8 MiB", useSettings: true},
		{name: "settings plus one byte exceed 8 MiB", useSettings: true, tinyConfig: true, wantFailure: true},
		{name: "without config ignores same settings and manifests", tinyConfig: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			makeSettingsBudgetFixture(t, 7, tc.tinyConfig)
			args := []string{"diff", "--staged", "--json"}
			if tc.useSettings {
				args = append(args, "--config")
			}
			var out, diag bytes.Buffer
			code := Run(t.Context(), args, &out, &diag)
			if tc.wantFailure {
				want := fmt.Sprintf("combined manifest limit of %d bytes", settingsBudget)
				if code != 1 || out.Len() != 0 || !strings.Contains(diag.String(), want) {
					t.Fatalf("exit %d stdout bytes %d stderr %q, want %q", code, out.Len(), diag.String(), want)
				}
				return
			}
			if code != 0 || diag.Len() != 0 {
				t.Fatalf("exit %d stdout bytes %d stderr %q", code, out.Len(), diag.String())
			}
			result, err := report.ReadJSON(out.Bytes())
			if err != nil || !result.Complete || len(result.Changes) != 7 {
				t.Fatalf("unexpected report with %d changes: %s (%v)", len(result.Changes), out.String(), err)
			}
		})
	}
}

func TestSettingsRevisionHasSeparateBudget(t *testing.T) {
	base := makeSettingsBudgetFixture(t, 7, true)
	testGit(t, "-c", "commit.gpgsign=false", "commit", "-qm", "target")
	target := strings.TrimSpace(string(mustGitOutput(t, "rev-parse", "HEAD")))

	var out, diag bytes.Buffer
	code := Run(t.Context(), []string{"diff", base + "..." + target, "--config", "--json"}, &out, &diag)
	if code != 0 || diag.Len() != 0 {
		t.Fatalf("revision settings have a separate budget, exit %d stdout bytes %d stderr %q", code, out.Len(), diag.String())
	}
	result, err := report.ReadJSON(out.Bytes())
	if err != nil || !result.Complete || len(result.Changes) != 7 {
		t.Fatalf("unexpected report with %d changes: %s (%v)", len(result.Changes), out.String(), err)
	}
}

// makeSettingsBudgetFixture commits a 1 MiB settings file with seven 1 MiB
// manifests. The optional one-byte mise file makes the total exceed 8 MiB by
// exactly one byte. It leaves the removals staged for the caller to compare.
func makeSettingsBudgetFixture(t *testing.T, manifestCount int, tinyConfig bool) string {
	t.Helper()
	initTestRepository(t)
	settings := paddedSettings(settingsBlobBudget)
	writeFile(t, ".veerc.json", settings)
	assertFileSize(t, ".veerc.json", settingsBlobBudget)
	for i := range manifestCount {
		name := filepath.Join("packages", fmt.Sprintf("pkg-%02d", i), "package.json")
		if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
			t.Fatal(err)
		}
		manifest := paddedPackageJSON(i, settingsBlobBudget)
		writeFile(t, name, manifest)
		assertFileSize(t, name, settingsBlobBudget)
	}
	if tinyConfig {
		writeFile(t, "mise.toml", []byte("\n"))
		assertFileSize(t, "mise.toml", 1)
	}
	testGit(t, "add", "-A")
	testGit(t, "-c", "commit.gpgsign=false", "commit", "-qm", "baseline")
	base := strings.TrimSpace(string(mustGitOutput(t, "rev-parse", "HEAD")))
	for i := range manifestCount {
		name := filepath.Join("packages", fmt.Sprintf("pkg-%02d", i), "package.json")
		if err := os.Remove(name); err != nil {
			t.Fatal(err)
		}
	}
	if tinyConfig {
		if err := os.Remove("mise.toml"); err != nil {
			t.Fatal(err)
		}
	}
	testGit(t, "add", "-A")
	return base
}

func assertFileSize(t *testing.T, name string, want int64) {
	t.Helper()
	info, err := os.Stat(name)
	if err != nil {
		t.Fatalf("stat %s: %v", name, err)
	}
	if info.Size() != want {
		t.Fatalf("%s size = %d, want %d", name, info.Size(), want)
	}
}

func paddedSettings(size int) []byte {
	settings := []byte(`{}`)
	return append(settings, bytes.Repeat([]byte{' '}, size-len(settings))...)
}

func paddedPackageJSON(index, size int) []byte {
	manifest := []byte(fmt.Sprintf(`{"name":"pkg-%02d","dependencies":{"example.org/lib":"1.0.0"}}`, index))
	return append(manifest, bytes.Repeat([]byte{' '}, size-len(manifest))...)
}
