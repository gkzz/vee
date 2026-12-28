package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/gkzz/vee/internal/report"
)

// Minimal declaration fixtures from gkzz/corp#26, gkzz/corp#27 and
// gkzz/dotfiles#166. The dotfiles control leaves lock comparison off.
func TestMiseTaskToolUpdateFixtures(t *testing.T) {
	const task = `[tasks."test:install"]
hide = true
dir = "tests"
tools = { node = "24.22.3", pnpm = "12.24.0" }
run = "pnpm install --frozen-lockfile --ignore-scripts"
`
	for _, tc := range []struct {
		name, config, tool, from, to string
		task                         bool
	}{
		{"corp-26", task, "node", "24.22.3", "24.24.0", true},
		{"corp-27", task, "pnpm", "12.24.0", "12.29.0", true},
		{"dotfiles-166", `tools.node = "24.22.3"`, "node", "24.22.3", "24.24.0", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			initTestRepository(t)
			writeFile(t, "mise.toml", []byte(tc.config))
			testGit(t, "add", "mise.toml")
			commitRevision(t, "baseline")
			writeFile(t, "mise.toml", []byte(strings.Replace(tc.config, tc.from, tc.to, 1)))
			testGit(t, "add", "mise.toml")
			for _, enabled := range []bool{false, true} {
				args := []string{"diff", "--staged"}
				schema := 1
				if enabled {
					args = append(args, "--mise-task-tools")
					schema = 5
				}
				got := checkTaskReplay(t, args)
				if got.SchemaVersion != schema || !got.Complete {
					t.Fatal(got)
				}
				if tc.task && !enabled {
					if len(got.Changes) != 0 {
						t.Fatal(got)
					}
					continue
				}
				if len(got.Changes) != 1 {
					t.Fatal(got)
				}
				row := got.Changes[0]
				if row.DepName != tc.tool || row.Before == nil || row.After == nil || row.Before.Value != tc.from || row.After.Value != tc.to {
					t.Fatal(row)
				}
				if tc.task {
					if row.Task == nil || *row.Task != "test:install" || row.DisplayType() != "taskTools" {
						t.Fatal(row)
					}
				} else if row.Task != nil || row.DisplayType() != "tools" {
					t.Fatal(row)
				}
			}
		})
	}
}

func checkTaskReplay(t *testing.T, args []string) report.Report {
	t.Helper()
	var data, plain, diag bytes.Buffer
	if code := Run(t.Context(), append(args, "--json"), &data, &diag); code != 0 || diag.Len() != 0 {
		t.Fatalf("%v: exit %d, %s", args, code, diag.String())
	}
	got, err := report.ReadJSON(data.Bytes())
	if err != nil {
		t.Fatalf("%s: %v", data.String(), err)
	}
	if code := Run(t.Context(), args, &plain, &diag); code != 0 || diag.Len() != 0 {
		t.Fatalf("%v: exit %d, %s", args, code, diag.String())
	}
	t.Run("offline", func(t *testing.T) {
		t.Chdir(t.TempDir())
		t.Setenv("PATH", t.TempDir())
		writeFile(t, "report.json", data.Bytes())
		for _, src := range []string{"report.json", "-"} {
			var out, stderr bytes.Buffer
			if code := runShow([]string{src}, bytes.NewReader(data.Bytes()), &out, &stderr); code != 0 || out.String() != plain.String() || stderr.Len() != 0 {
				t.Fatalf("show %s: exit %d, stdout %q stderr %q", src, code, out.String(), stderr.String())
			}
		}
	})
	return got
}
