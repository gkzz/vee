package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/gkzz/vee/internal/compare"
	"github.com/gkzz/vee/internal/diff"
	"github.com/gkzz/vee/internal/report"
	"github.com/gkzz/vee/internal/staged"
)

func TestV6SnapshotReplay(t *testing.T) {
	for _, mode := range []string{"staged", "revision"} {
		t.Run(mode, func(t *testing.T) {
			initTestRepository(t)
			writeFile(t, ".veerc.json", []byte(`{"managers":{"mise":{"minVersion":{"enabled":true}}}}`))
			writeFile(t, "mise.toml", []byte("min_version = \"1.0.0\"\n"))
			testGit(t, "add", ".")
			commitRevision(t, "base")
			base := strings.TrimSpace(string(revisionGitOutput(t, "rev-parse", "HEAD")))
			writeFile(t, "mise.toml", []byte(`min_version = "2.0.0"
[tasks."build:web".tools]
node = "22"
bad = ["1"]
[tasks.test]
tools = false
`))
			writeFile(t, ".veerc.json", []byte("{}"))
			testGit(t, "add", ".")
			opts := diff.Options{MiseTaskTools: true}
			var changes staged.Changes
			var err error
			if mode == "revision" {
				commitRevision(t, "head")
				changes, err = staged.ReadRevisionChanges(t.Context(), base, "HEAD", opts, resolveSettings)
			} else {
				changes, err = staged.ReadChanges(t.Context(), opts, resolveSettings)
			}
			if err != nil {
				t.Fatal(err)
			}
			r := compare.BuildV6(changes.Result)
			encoded, err := r.JSONV6()
			if err != nil {
				t.Fatal(err)
			}
			if issue := changes.RevalidationIssue(); issue != "" {
				t.Fatal(issue)
			}
			replay, err := report.ReadV6([]byte(encoded))
			if err != nil {
				t.Fatal(err)
			}
			if replay.Complete || len(replay.Changes) != 2 || len(replay.Diagnostics) != 2 {
				t.Fatal(encoded)
			}
			first, second := replay.Diagnostics[0].Context, replay.Diagnostics[1].Context
			if first.Task == nil || *first.Task != "build:web" || first.DepName == nil || *first.DepName != "bad" || second.Task == nil || *second.Task != "test" || second.DepName != nil {
				t.Fatal(encoded)
			}
			var out, diag bytes.Buffer
			exit := runShowWithReader([]string{"-"}, strings.NewReader(encoded), &out, &diag, report.ReadV6)
			if exit != 1 || out.String() != r.Text() || !strings.Contains(out.String(), "mise.minimum") || strings.Contains(out.String(), "changed requirement") || strings.Count(diag.String(), "mise.toml: ") != 2 {
				t.Fatalf("exit %d: %s %s", exit, out.String(), diag.String())
			}
		})
	}
}
