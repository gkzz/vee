package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Exercise each layout in isolation. The discovery probe only checks names.
// The lock contents need not resolve a tool in this test.
func TestDiscoveryLayouts(t *testing.T) {
	const root = "mise.toml -> mise.lock"
	const hidden = ".mise.toml -> mise.lock"
	const fixed = ".config/mise/config.toml -> .config/mise/mise.lock"
	const config = ".config/mise/config.toml"
	const alias = ".config/mise/mise.toml"
	const lock = ".config/mise/mise.lock"
	const ambiguous = "AMBIGUOUS .config/mise/mise.lock <- .config/mise/config.toml, .config/mise/mise.toml"
	for _, tc := range []struct {
		name                     string
		manifests, changed, want []string
	}{
		{"root", []string{"mise.toml"}, []string{"mise.lock"}, []string{root}},
		{"hidden", []string{".mise.toml"}, []string{"mise.lock"}, []string{hidden}},
		{"fixed alias lock edit", []string{alias}, []string{lock}, []string{".config/mise/mise.toml -> .config/mise/mise.lock"}},
		{"fixed ambiguous lock edit", []string{config, alias}, []string{lock}, []string{ambiguous}},
		{"fixed ambiguous config edit", []string{alias, lock}, []string{config}, []string{ambiguous}},
		{"fixed ambiguous alias edit", []string{config, lock}, []string{alias}, []string{ambiguous}},
		{"independent", []string{"mise.toml", ".config/mise/config.toml"}, []string{"mise.lock", ".config/mise/mise.lock"}, []string{fixed, root}},
		{"ambiguous manifest edit", []string{"mise.toml", ".mise.toml", "mise.lock"}, []string{"mise.toml"}, []string{"AMBIGUOUS mise.lock <- .mise.toml, mise.toml"}},
		{"orphan", nil, []string{"mise.lock"}, []string{"ORPHAN mise.lock"}},
		{"additional", []string{".config/mise.toml", ".mise/config.toml", "mise/config.toml"}, []string{".config/mise.lock", ".mise/mise.lock", "mise/mise.lock"}, []string{".config/mise.toml -> .config/mise.lock", "ORPHAN .mise/mise.lock", "ORPHAN mise/mise.lock"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := initTestRepository(t)
			write := func(name, body string) {
				if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
					t.Fatal(err)
				}
				writeFile(t, name, []byte(body))
			}
			commit := func() string {
				testGit(t, "add", "-A")
				testGit(t, "-c", "commit.gpgsign=false", "commit", "-qm", "snapshot")
				return strings.TrimSpace(string(revisionGitOutput(t, "rev-parse", "HEAD")))
			}
			for _, name := range tc.manifests {
				write(name, "# original\n")
			}
			for _, name := range tc.changed {
				write(name, "# before\n")
			}
			base := commit()
			for _, name := range tc.changed {
				write(name, "# after\n")
			}
			target := commit()
			// An untracked candidate must not create ambiguity. A dirty candidate
			// must not turn an unchanged declaration into a changed one.
			write(".mise.toml", "# dirty or untracked\n")
			for _, mode := range []string{"changed-paths", "full-inventory"} {
				got := runDiscoveryStrategy(discoveryRepo{dir: dir, base: base, target: target}, mode)
				if !slices.Equal(got.pairs, tc.want) {
					t.Errorf("%s got %q, want %q", mode, got.pairs, tc.want)
				}
			}
		})
	}
}

// A plausible path pair alone does not make a report replayable.
func TestDiscoveryReplayBoundary(t *testing.T) {
	const data = `{"schemaVersion":3,"complete":true,"changes":[],"diagnostics":[],"misePairs":[{"configPaths":["mise.toml"],"lockPath":"mise.lock","status":"available","updates":[]}]}`
	for _, prefix := range []string{"", "packages/api/"} {
		input := strings.ReplaceAll(data, `"mise.`, `"`+prefix+"mise.")
		var out, diag strings.Builder
		code := runShow([]string{"-"}, strings.NewReader(input), &out, &diag)
		if prefix == "" {
			if code != 0 || diag.Len() != 0 {
				t.Fatal(diag.String())
			}
		} else if code != 1 || out.Len() != 0 || !strings.Contains(diag.String(), "invalid mise pair paths") {
			t.Fatalf("exit %d: %q %q", code, out.String(), diag.String())
		}
	}
}
