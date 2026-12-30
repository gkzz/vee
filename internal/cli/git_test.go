package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gkzz/vee/internal/diff"
	"github.com/gkzz/vee/internal/staged"
)

func TestRepositoryPreservesExternalGitConfig(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(*testing.T) string
	}{{"update", testRepository}, {"addition", testAddedRepository}} {
		t.Run(tc.name, func(t *testing.T) {
			config := filepath.Join(t.TempDir(), "external.gitconfig")
			const original = "[user]\n\tname = Original\n\temail = original@example.invalid\n"
			writeFile(t, config, []byte(original))
			// Inject only the fixture config after isolateTestGit clears inherited Git variables.
			t.Setenv("EXTERNAL_CONFIG", config)
			installGitWrapper(t, `export GIT_CONFIG_GLOBAL="$EXTERNAL_CONFIG" GIT_CONFIG="$EXTERNAL_CONFIG"`)
			tc.setup(t)
			if got := strings.TrimSpace(string(revisionGitOutput(t, "config", "--get", "user.name"))); got != "Original" {
				t.Fatalf("external Git config not active: user.name = %q", got)
			}
			got, err := os.ReadFile(config)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != original {
				t.Fatal("repository setup changed external Git configuration")
			}
		})
	}
}

func TestAlternateIndexRevalidationScope(t *testing.T) {
	for _, mutation := range []string{"file", "symlink", "gitlink", "manifest", "workspace", "ancestor symlink", "ancestor gitlink"} {
		t.Run(mutation, func(t *testing.T) {
			repo := initTestRepository(t)
			stageFiles(t, map[string]string{"nested/go.mod": "module example.org/project\nrequire example.org/lib v1.0.0\n"})
			commitRevision(t, "initial")
			index := filepath.Join(repo, "alternate.index")
			t.Setenv("GIT_INDEX_FILE", index)
			testGit(t, "read-tree", "HEAD")
			testGit(t, "rm", "nested/go.mod")
			const removed = "nested/go.mod\n  - example.org/lib  v1.0.0\n\n1 changed requirement\n"
			checkDiff(t, 0, removed)

			// Swap in a prepared index during the first blob read.
			replacement := filepath.Join(repo, "replacement.index")
			original, err := os.ReadFile(index)
			if err != nil {
				t.Fatal(err)
			}
			writeFile(t, replacement, original)
			t.Setenv("GIT_INDEX_FILE", replacement)
			name := "unrelated"
			relevant := strings.HasPrefix(mutation, "ancestor")
			if relevant {
				name = "nested"
			}
			switch mutation {
			case "manifest", "workspace":
				relevant = true
				if mutation == "manifest" {
					name = "go.mod"
				} else {
					name = "go.work"
				}
				stageFiles(t, map[string]string{name: "go 1.26\n"})
			case "file":
				stageFiles(t, map[string]string{name: "file"})
			case "symlink", "ancestor symlink":
				if err := os.Symlink("missing", name); err != nil {
					t.Fatal(err)
				}
				testGit(t, "add", name)
			case "gitlink", "ancestor gitlink":
				head := strings.TrimSpace(string(revisionGitOutput(t, "rev-parse", "HEAD")))
				testGit(t, "update-index", "--add", "--cacheinfo", "160000,"+head+","+name)
			}

			if err := os.Mkdir("sub", 0700); err != nil {
				t.Fatal(err)
			}
			t.Chdir("sub")
			t.Setenv("GIT_INDEX_FILE", "alternate.index")
			t.Setenv("REPLACEMENT", replacement)
			installGitWrapper(t, `for arg do
 if [ "$arg" = cat-file ] && [ -f "$REPLACEMENT" ]; then
   mv "$REPLACEMENT" "$GIT_INDEX_FILE" || exit 1
 fi
done`)
			if relevant {
				if diag := checkDiff(t, 1, ""); !strings.Contains(diag, "snapshot_changed_during_review") {
					t.Fatal(diag)
				}
			} else {
				checkDiff(t, 0, removed)
			}
			if _, err := os.Stat(replacement); !os.IsNotExist(err) {
				t.Fatal("index swap did not run")
			}
		})
	}
}

func TestRepositoryIgnoresInheritedIndex(t *testing.T) {
	index := filepath.Join(t.TempDir(), "external.index")
	t.Setenv("GIT_INDEX_FILE", index)
	repo := testAddedRepository(t)
	if _, err := os.Stat(index); !os.IsNotExist(err) {
		t.Fatalf("unexpected external index: %v", err)
	}
	if _, err := os.Stat(filepath.Join(repo, ".git", "index")); err != nil {
		t.Fatal(err)
	}
}

func TestRevalidationKeepsMiseLockDirs(t *testing.T) {
	initTestRepository(t)
	if err := os.Mkdir("app", 0700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, "app/README.md", []byte("app"))
	testGit(t, "add", ".")
	commitRevision(t, "base")

	dirs := []string{"app"}
	changes, err := staged.ReadChanges(t.Context(), diff.Options{MiseLockExpanded: true, MiseLockDirs: dirs}, nil)
	if err != nil {
		t.Fatal(err)
	}
	dirs[0] = "other"
	if issue := changes.RevalidationIssue(); issue != "" {
		t.Fatalf("unchanged Git snapshot: %s", issue)
	}
}
