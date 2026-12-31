package cli

import (
	"bytes"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/gkzz/vee/internal/custommanager"
)

type scanCase struct {
	name, before, after string
	patterns            []string
	overflow            bool
}

func scanCases() []scanCase {
	const version = "v(?P<version>[0-9]+)"
	// Model the two mise inputs and unrelated Go input from tari #10.
	cases := []scanCase{{
		name:     "tari",
		before:   string(customManagerWorkflow("v8", "2026.12.6")),
		after:    string(customManagerWorkflow("v9", "2026.12.10")),
		patterns: []string{customManagerPattern, customManagerPattern},
	}}
	for _, size := range []int{4096, 1 << 20} {
		padding := strings.Repeat("x", size-1)
		for _, count := range []int{1, 32} {
			for _, width := range []int{1, 256} {
				patterns := make([]string, count)
				for i := range patterns {
					patterns[i] = strings.Repeat("z", width) + strconv.Itoa(i) + version
				}
				cases = append(cases, scanCase{
					name:   "miss/bytes=" + strconv.Itoa(size) + "/rules=" + strconv.Itoa(count) + "/prefix=" + strconv.Itoa(width),
					before: padding + "a", after: padding + "b", patterns: patterns,
				})
			}
		}
	}
	for _, n := range []int{9999, 10000, 10001} {
		cases = append(cases, scanCase{
			name:   "matches=" + strconv.Itoa(n),
			before: strings.Repeat("v1\n", min(n, 10000)), after: strings.Repeat("v2\n", n),
			patterns: []string{version, "^" + version}, overflow: n > 10000,
		})
	}
	return cases
}

func BenchmarkCustomScans(b *testing.B) {
	for _, c := range scanCases() {
		b.Run(c.name, func(b *testing.B) {
			var rules []custommanager.Rule
			for i, pattern := range c.patterns {
				rules = append(rules, custommanager.Rule{
					Name: "tool-" + strconv.Itoa(i), CustomType: custommanager.Regex,
					FilePattern: `^\.github/workflows/ci\.ya?ml$`, MatchPattern: pattern,
				})
			}
			b.Run("compile", func(b *testing.B) {
				for b.Loop() {
					if _, err := custommanager.Compile(rules); err != nil {
						b.Fatal(err)
					}
				}
			})
			managers, err := custommanager.Compile(rules)
			if err != nil {
				b.Fatal(err)
			}
			input := len(c.before) + len(c.after)
			b.Run("extract", func(b *testing.B) {
				for b.Loop() {
					for i, m := range managers {
						for side, raw := range []string{c.before, c.after} {
							_, err := m.Extract(raw)
							var want error
							if c.overflow && i == 0 && side == 1 {
								want = custommanager.ErrMatchLimit
							}
							if err != want {
								b.Fatalf("extract: got %v, want %v", err, want)
							}
						}
					}
				}
				b.ReportMetric(float64(input*len(rules)), "scan-bytes/op")
			})
			for _, mode := range []string{"staged", "revision"} {
				b.Run(mode, func(b *testing.B) {
					benchmarkSnapshot(b, c, rules, mode)
				})
			}
		})
	}
}

func benchmarkSnapshot(b *testing.B, c scanCase, rules []custommanager.Rule, mode string) {
	var entries []string
	for _, r := range rules {
		entries = append(entries, customManagerEntry(true, r.Name, r.MatchPattern))
	}
	var output, diagnostics string
	var haveForward bool
	for _, order := range []string{"forward", "reverse"} {
		if order == "reverse" {
			slices.Reverse(entries)
		}
		b.Run(order, func(b *testing.B) {
			args := prepareCustomManagerSnapshots(b, mode, customManagerSettings(entries...), []byte(c.before), []byte(c.after))
			if order == "forward" {
				b.Run("git", func(b *testing.B) {
					benchmarkBlobReads(b, mode, c)
				})
			}
			b.Run("cli", func(b *testing.B) {
				var code int
				var out, diag string
				for b.Loop() {
					code, out, diag = runCustomManagerDiff(b, args...)
				}
				if c.overflow {
					if code != 1 || !strings.Contains(diag, "match limit exceeded") {
						b.Fatalf("expected one-sided overflow, exit %d: %s", code, diag)
					}
				} else if code != 0 || diag != "" {
					b.Fatalf("exit %d: %s", code, diag)
				}
				if order == "forward" {
					output, diagnostics, haveForward = out, diag, true
				} else if haveForward && (out != output || diag != diagnostics) {
					b.Fatal("rule order changed comparison results")
				}
				b.ReportMetric(float64((len(c.before)+len(c.after))*len(rules)), "scan-bytes/op")
			})
		})
	}
}

func benchmarkBlobReads(b *testing.B, mode string, c scanCase) {
	const path = ":.github/workflows/ci.yml"
	before, after := "HEAD"+path, path
	if mode == "revision" {
		before, after = "HEAD^"+path, "HEAD"+path
	}
	ids := bytes.Fields(revisionGitOutput(b, "rev-parse", before, after))
	if len(ids) != 2 {
		b.Fatal("expected two workflow blobs")
	}
	for b.Loop() {
		for _, id := range ids {
			revisionGitOutput(b, "cat-file", "-s", string(id))
			revisionGitOutput(b, "cat-file", "blob", string(id))
		}
	}
	b.ReportMetric(float64(len(c.before)+len(c.after)), "blob-bytes/op")
}
