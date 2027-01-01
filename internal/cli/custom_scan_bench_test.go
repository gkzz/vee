package cli

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/gkzz/vee/internal/custommanager"
)

type scanCase struct {
	name, before, after string
	patterns            []string
	want                []scanWant // One entry per manager, nil for zero matches.
}

type scanWant struct {
	before, after string
	count         int
	overflow      [2]bool // Before and after snapshots.
}

func scanCases() []scanCase {
	const version = "v(?P<version>[0-9]+)"
	// Model the two mise inputs and unrelated Go input from tari #10.
	mise := scanWant{before: "2026.12.6", after: "2026.12.10", count: 2}
	cases := []scanCase{{
		name:     "tari",
		before:   string(customManagerWorkflow("v8", "2026.12.6")),
		after:    string(customManagerWorkflow("v9", "2026.12.10")),
		patterns: []string{customManagerPattern, customManagerPattern},
		want:     []scanWant{mise, mise},
	}}
	for _, size := range []int{4096, 1 << 20} {
		miss := strings.Repeat("x", size-1)
		// Dense overlapping prefixes can exhaust the staged deadline before
		// the next rule runs. Start each 16 KiB block with a 256-byte run.
		padding := []byte(miss)
		for offset := 0; offset < len(padding); offset += 16 << 10 {
			copy(padding[offset:], strings.Repeat("z", 256))
		}
		near := string(padding)
		for _, count := range []int{1, 32} {
			for _, width := range []int{1, 256} {
				patterns := make([]string, count)
				for i := range patterns {
					patterns[i] = strings.Repeat("z", width) + strconv.Itoa(i) + version
				}
				name := fmt.Sprintf("miss/bytes=%d/rules=%d/prefix=%d", size, count, width)
				cases = append(cases,
					scanCase{name: name, before: miss + "a", after: miss + "b", patterns: patterns},
					scanCase{name: "near-" + name, before: near + "a", after: near + "b", patterns: patterns},
				)
			}
		}
	}
	for _, n := range []int{9999, 10000, 10001} {
		cases = append(cases, scanCase{
			name:   "matches=" + strconv.Itoa(n),
			before: strings.Repeat("v1\n", min(n, 10000)), after: strings.Repeat("v2\n", n),
			patterns: []string{version, "^" + version},
			want: []scanWant{
				{before: "1", after: "2", count: min(n, 10000), overflow: [2]bool{false, n > 10000}},
				{before: "1", after: "2", count: 1},
			},
		})
	}
	return append(cases, scanCase{
		name:     "before-matches=10001",
		before:   strings.Repeat("v1\n", 10001),
		after:    strings.Repeat("v2\n", 10000),
		patterns: []string{version, "^" + version},
		want: []scanWant{
			{before: "1", after: "2", count: 10000, overflow: [2]bool{true, false}},
			{before: "1", after: "2", count: 1},
		},
	})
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
				type result struct {
					counts map[string]int
					err    error
				}
				got := make([][2]result, len(managers))
				for b.Loop() {
					for i, m := range managers {
						got[i][0].counts, got[i][0].err = m.Extract(c.before)
						got[i][1].counts, got[i][1].err = m.Extract(c.after)
					}
				}
				for i, pair := range got {
					want := c.expected(i)
					for side, r := range pair {
						if want.overflow[side] {
							if r.err != custommanager.ErrMatchLimit || r.counts != nil {
								b.Fatalf("manager %d side %d: expected overflow without counts", i, side)
							}
							continue
						}
						version := [2]string{want.before, want.after}[side]
						if r.err != nil || len(r.counts) != min(want.count, 1) || r.counts[version] != want.count {
							b.Fatalf("manager %d side %d: got %v (%v), want %d matches of %q", i, side, r.counts, r.err, want.count, version)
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

func (c scanCase) expected(i int) scanWant {
	if c.want == nil {
		return scanWant{}
	}
	return c.want[i]
}

func (c scanCase) checkCLI(b *testing.B, rules []custommanager.Rule, code int, out, diag string) {
	b.Helper()
	changes, wantCode := 0, 0
	for i, rule := range rules {
		want := c.expected(i)
		if want.overflow[0] || want.overflow[1] {
			wantCode = 1
			if !strings.Contains(diag, fmt.Sprintf("custom manager %q: match limit exceeded", rule.Name)) {
				b.Fatalf("missing overflow for %s: %s", rule.Name, diag)
			}
			continue
		}
		if want.count == 0 {
			continue
		}
		changes++
		block := fmt.Sprintf("custom manager %q (regex)\n    before: %q × %d\n    after: %q × %d\n",
			rule.Name, want.before, want.count, want.after, want.count)
		if !strings.Contains(out, block) {
			b.Fatalf("missing %q in %q", block, out)
		}
	}
	if code != wantCode || (wantCode == 0 && diag != "") || strings.Count(out, " (regex)\n") != changes {
		b.Fatalf("unexpected CLI result: exit %d, stdout %q, stderr %q", code, out, diag)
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
				c.checkCLI(b, rules, code, out, diag)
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
	const path = ".github/workflows/ci.yml"
	before, after := "HEAD:"+path, ":"+path // HEAD and the index.
	if mode == "revision" {
		before, after = "HEAD^:"+path, "HEAD:"+path
	}
	ids := strings.Fields(string(revisionGitOutput(b, "rev-parse", before, after)))
	if len(ids) != 2 {
		b.Fatal("expected two workflow blobs")
	}
	want := [2]string{c.before, c.after}
	b.Run("size", func(b *testing.B) {
		var sizes [2][]byte
		for b.Loop() {
			for i, id := range ids {
				sizes[i] = revisionGitOutput(b, "cat-file", "-s", id)
			}
		}
		for i, size := range sizes {
			if strings.TrimSpace(string(size)) != strconv.Itoa(len(want[i])) {
				b.Fatalf("unexpected size for %s: %q", ids[i], size)
			}
		}
	})
	b.Run("content", func(b *testing.B) {
		var blobs [2][]byte
		for b.Loop() {
			for i, id := range ids {
				blobs[i] = revisionGitOutput(b, "cat-file", "blob", id)
			}
		}
		for i, blob := range blobs {
			if string(blob) != want[i] {
				b.Fatalf("blob %s differs from snapshot %d", ids[i], i)
			}
		}
		b.ReportMetric(float64(len(c.before)+len(c.after)), "blob-bytes/op")
	})
}

func TestCustomScanMissPairs(t *testing.T) {
	cases := scanCases()
	pairs := 0
	for _, c := range cases {
		if !strings.HasPrefix(c.name, "miss/") {
			continue
		}
		i := slices.IndexFunc(cases, func(other scanCase) bool { return other.name == "near-"+c.name })
		if i < 0 {
			t.Fatalf("missing near-miss for %s", c.name)
		}
		near := cases[i]
		if !slices.Equal(c.patterns, near.patterns) || !strings.HasPrefix(near.before, strings.Repeat("z", 256)) ||
			!strings.HasPrefix(near.after, strings.Repeat("z", 256)) ||
			strings.ReplaceAll(near.before, "z", "x") != c.before || strings.ReplaceAll(near.after, "z", "x") != c.after {
			t.Fatalf("inconsistent inputs for %s", c.name)
		}
		pairs++
	}
	if pairs == 0 {
		t.Fatal("no miss pairs")
	}
}
