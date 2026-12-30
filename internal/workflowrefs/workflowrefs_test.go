package workflowrefs

import (
	"reflect"
	"strings"
	"testing"
)

const workflowPath = ".github/workflows/ci.yml"

func workflow(steps string) []byte {
	return []byte("name: CI\njobs:\n  test:\n    runs-on: ubuntu-latest\n    steps:\n" + steps)
}

func step(ref string) string {
	return "      - uses: " + ref + "\n"
}

func TestInScope(t *testing.T) {
	tests := []struct {
		path string
		want bool
	}{
		{path: ".github/workflows/ci.yml", want: true},
		{path: ".github/workflows/release.yaml", want: true},
		{path: ".github/workflows/nested/ci.yml"},
		{path: ".github/actions/ci.yml"},
		{path: ".github/workflows/actions.lock"},
		{path: ".github/workflows/CI.YML"},
		{path: ".github\\workflows\\ci.yml"},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			if got := InScope(tt.path); got != tt.want {
				t.Fatalf("InScope(%q) = %v, want %v", tt.path, got, tt.want)
			}
		})
	}
}

func TestCompareLiteralStepReferences(t *testing.T) {
	before := workflow("      # uses: ignored/action@v0\n" +
		"      - run: \"echo uses: ignored/script@v0\"\n" +
		"      - uses: actions/checkout@v4\n" +
		"      - uses: example/action/subdir@release-1\n" +
		"      - uses: ./local-action\n" +
		"      - uses: docker://alpine:3\n" +
		"  reusable:\n    uses: example/reusable/.github/workflows/child.yml@v1\n")
	after := workflow("      - uses: actions/checkout@v4\n" +
		"      - uses: example/action/subdir@release-2\n" +
		"      - run: \"echo uses: ignored/script@v1\"\n" +
		"      - uses: ./local-action\n" +
		"      - uses: docker://alpine:4\n" +
		"  reusable:\n    uses: example/reusable/.github/workflows/child.yml@v2\n")

	got, incomplete := Compare(workflowPath, before, after)
	want := []Change{{
		Job: "test", Action: "example/action/subdir", Before: "release-1", After: "release-2",
	}}
	if incomplete || !reflect.DeepEqual(got, want) {
		t.Fatalf("Compare() = %#v, %v, want %#v, false", got, incomplete, want)
	}
}

func TestCompareCancelsIdenticalRefsBeforePairing(t *testing.T) {
	tests := []struct {
		name string
		old  []string
		new  []string
		want []Change
	}{
		{
			name: "reordered identical refs",
			old:  []string{"example/action@v1", "example/action@v2"},
			new:  []string{"example/action@v2", "example/action@v1"},
		},
		{
			name: "identical duplicate occurrences cancel one at a time",
			old:  []string{"example/action@v1", "example/action@v1"},
			new:  []string{"example/action@v1", "example/action@v2"},
			want: []Change{{Job: "test", Action: "example/action", Before: "v1", After: "v2"}},
		},
		{
			name: "one remaining pair becomes an edit",
			old:  []string{"example/action@v1", "example/action@v2"},
			new:  []string{"example/action@v2", "example/action@v3"},
			want: []Change{{Job: "test", Action: "example/action", Before: "v1", After: "v3"}},
		},
		{
			name: "multiple remaining refs are removals and additions",
			old:  []string{"example/action@v1", "example/action@v2"},
			new:  []string{"example/action@v3", "example/action@v4"},
			want: []Change{
				{Job: "test", Action: "example/action", Before: "v1"},
				{Job: "test", Action: "example/action", Before: "v2"},
				{Job: "test", Action: "example/action", After: "v3"},
				{Job: "test", Action: "example/action", After: "v4"},
			},
		},
		{
			name: "commit IDs remain literal",
			old:  []string{"example/action@0123456789abcdef0123456789abcdef01234567"},
			new:  []string{"example/action@abcdef0123456789abcdef0123456789abcdef01"},
			want: []Change{{
				Job: "test", Action: "example/action",
				Before: "0123456789abcdef0123456789abcdef01234567",
				After:  "abcdef0123456789abcdef0123456789abcdef01",
			}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var beforeSteps, afterSteps string
			for _, ref := range tt.old {
				beforeSteps += step(ref)
			}
			for _, ref := range tt.new {
				afterSteps += step(ref)
			}
			got, incomplete := Compare(workflowPath, workflow(beforeSteps), workflow(afterSteps))
			if incomplete || !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("Compare() = %#v, %v, want %#v, false", got, incomplete, tt.want)
			}
		})
	}
}

func TestCompareReportsAdditionsRemovalsAndJobMoves(t *testing.T) {
	before := []byte("jobs:\n  old:\n    steps:\n" + step("example/action@main"))
	after := []byte("jobs:\n  new:\n    steps:\n" + step("example/action@main"))
	got, incomplete := Compare(workflowPath, before, after)
	want := []Change{
		{Job: "new", Action: "example/action", After: "main"},
		{Job: "old", Action: "example/action", Before: "main"},
	}
	if incomplete || !reflect.DeepEqual(got, want) {
		t.Fatalf("Compare() = %#v, %v, want %#v, false", got, incomplete, want)
	}
}

func TestComparePathAndSnapshotAbsence(t *testing.T) {
	for _, path := range []string{
		".github/workflows/nested/ci.yml",
		".github/actions/ci.yml",
		".github/workflows/actions.lock",
		".github/workflows/ci.yaml.lock",
		"other/ci.yml",
	} {
		if got, incomplete := Compare(path, workflow(step("example/action@v1")), workflow(step("example/action@v2"))); len(got) != 0 || incomplete {
			t.Errorf("Compare(%q) = %#v, %v, want no changes and complete", path, got, incomplete)
		}
	}
	got, incomplete := Compare(".github/workflows/release.yaml", nil, workflow(step("example/action@v1")))
	want := []Change{{Job: "test", Action: "example/action", After: "v1"}}
	if incomplete || !reflect.DeepEqual(got, want) {
		t.Fatalf("addition Compare() = %#v, %v, want %#v, false", got, incomplete, want)
	}
	got, incomplete = Compare(workflowPath, workflow(step("example/action@v1")), nil)
	want = []Change{{Job: "test", Action: "example/action", Before: "v1"}}
	if incomplete || !reflect.DeepEqual(got, want) {
		t.Fatalf("removal Compare() = %#v, %v, want %#v, false", got, incomplete, want)
	}
}

func TestCompareMarksExpressionsAndInvalidWorkflowsIncomplete(t *testing.T) {
	before := workflow(step("example/stable@v1") + step("example/dynamic@v1"))
	after := workflow(step("example/stable@v1") + step("example/dynamic@\u0024{{ inputs.ref }}"))
	got, incomplete := Compare(workflowPath, before, after)
	if !incomplete || len(got) != 0 {
		t.Fatalf("expression Compare() = %#v, %v, want no changes and incomplete", got, incomplete)
	}

	for _, invalid := range [][]byte{
		[]byte("jobs: ["),
		[]byte("---\njobs: {}\n---\njobs: {}\n"),
	} {
		got, incomplete := Compare(workflowPath, before, invalid)
		if !incomplete || len(got) != 0 {
			t.Errorf("invalid workflow Compare() = %#v, %v, want no changes and incomplete", got, incomplete)
		}
	}
}

func TestCompareKeepsLiteralChangesBesideExpressions(t *testing.T) {
	before := workflow(step("example/stable@v1") + step("example/dynamic@v1"))
	after := workflow(step("example/stable@v2") + step("example/dynamic@\u0024{{ inputs.ref }}"))
	got, incomplete := Compare(workflowPath, before, after)
	want := []Change{{Job: "test", Action: "example/stable", Before: "v1", After: "v2"}}
	if !incomplete || !reflect.DeepEqual(got, want) {
		t.Fatalf("Compare() = %#v, %v, want %#v, true", got, incomplete, want)
	}
}

func TestCompareKeepsOtherJobsBesideUnknownExpression(t *testing.T) {
	before := []byte("jobs:\n  build:\n    steps:\n" +
		step("example/stable@v1") +
		"  dynamic:\n    steps:\n      - uses: old/dynamic@v1\n")
	after := []byte("jobs:\n  build:\n    steps:\n" +
		step("example/stable@v2") +
		"  dynamic:\n    steps:\n      - uses: \u0024{{ inputs.action }}\n")
	got, incomplete := Compare(workflowPath, before, after)
	want := []Change{{Job: "build", Action: "example/stable", Before: "v1", After: "v2"}}
	if !incomplete || !reflect.DeepEqual(got, want) {
		t.Fatalf("Compare() = %#v, %v, want %#v, true", got, incomplete, want)
	}
}

func TestCompareUsesDeterministicJobAndActionOrder(t *testing.T) {
	before := []byte("jobs:\n  z:\n    steps:\n" + step("z/action@v1") +
		"      - uses: a/action@v1\n  a:\n    steps:\n      - uses: z/action@v1\n")
	after := []byte("jobs:\n  z:\n    steps:\n" + step("z/action@v2") +
		"      - uses: a/action@v2\n  a:\n    steps:\n      - uses: z/action@v2\n")
	got, incomplete := Compare(workflowPath, before, after)
	want := []Change{
		{Job: "a", Action: "z/action", Before: "v1", After: "v2"},
		{Job: "z", Action: "a/action", Before: "v1", After: "v2"},
		{Job: "z", Action: "z/action", Before: "v1", After: "v2"},
	}
	if incomplete || !reflect.DeepEqual(got, want) {
		t.Fatalf("Compare() = %#v, %v, want %#v, false", got, incomplete, want)
	}
}

func TestCompareDetailedReportsUnreadableWorkflow(t *testing.T) {
	changes, issues := CompareDetailed(workflowPath, workflow(step("example/action@v1")), []byte("jobs: ["))
	if len(changes) != 0 || !reflect.DeepEqual(issues, []Issue{{Unreadable: true}}) {
		t.Fatalf("CompareDetailed() = %#v, %#v, want no changes and unreadable issue", changes, issues)
	}
}

func TestCompareDetailedReportsAffectedJobsAndKeepsOtherJobs(t *testing.T) {
	before := []byte("jobs:\n  build:\n    steps:\n" + step("example/stable@v1") + step("example/dynamic@v1") +
		"  test:\n    steps:\n" + step("example/check@v1"))
	after := []byte("jobs:\n  build:\n    steps:\n" + step("example/stable@v2") + step("example/dynamic@${{ inputs.ref }}") +
		"  test:\n    steps:\n" + step("example/check@v2"))
	changes, issues := CompareDetailed(workflowPath, before, after)
	wantChanges := []Change{
		{Job: "build", Action: "example/stable", Before: "v1", After: "v2"},
		{Job: "test", Action: "example/check", Before: "v1", After: "v2"},
	}
	wantIssues := []Issue{{Job: "build"}}
	if !reflect.DeepEqual(changes, wantChanges) || !reflect.DeepEqual(issues, wantIssues) {
		t.Fatalf("CompareDetailed() = %#v, %#v, want %#v, %#v", changes, issues, wantChanges, wantIssues)
	}
}

func TestCompareDetailedKeepsLiteralChangesInJobWithUnknownExpression(t *testing.T) {
	before := workflow(step("org/example@v1") + step("example/dynamic@v1"))
	after := workflow(step("org/example@v2") + step("${{ inputs.SECRET }}"))
	changes, issues := CompareDetailed(workflowPath, before, after)
	want := []Change{{Job: "test", Action: "org/example", Before: "v1", After: "v2"}}
	if !reflect.DeepEqual(changes, want) || !reflect.DeepEqual(issues, []Issue{{Job: "test"}}) {
		t.Fatalf("CompareDetailed() = %#v, %#v, want %#v and job issue", changes, issues, want)
	}
}

func TestSplitReferenceRejectsWhitespaceAndExtraAt(t *testing.T) {
	for _, ref := range []string{"org/action@v 1", "org/action@v1@other", "org /action@v1", "org/action @v1"} {
		if _, _, ok := splitReference(ref); ok {
			t.Errorf("splitReference(%q) accepted malformed reference", ref)
		}
	}
}

func TestExpressionUsesOnlyItsOwnActionGroup(t *testing.T) {
	before := workflow(step("org/action@v1") + step("org/removed@v1"))
	for _, ref := range []string{"org/action@${{ inputs.ref }}", "org/action@${{inputs.ref}}"} {
		after := workflow(step(ref) + step("org/new@v2"))
		changes, issues := CompareDetailed(workflowPath, before, after)
		if len(issues) != 1 || len(changes) != 2 || changes[0].Action != "org/new" || changes[1].Action != "org/removed" {
			t.Errorf("%q: %v %v", ref, changes, issues)
		}
	}
}
func TestWorkflowRejectsInvalidPathsAndDuplicateJobs(t *testing.T) {
	for _, ref := range []string{"org/a$b@v1", "org/a\\b@v1"} {
		if _, _, ok := splitReference(ref); ok {
			t.Errorf("accepted %q", ref)
		}
	}
	after := workflow(step("org/action@v2") + "  test:\n    steps:\n" + step("org/action@v3"))
	changes, issues := CompareDetailed(workflowPath, workflow(step("org/action@v1")), after)
	if len(issues) == 0 || len(changes) > 0 {
		t.Fatalf("ambiguous job: %v %v", changes, issues)
	}
}

func TestUnresolvedReferencesAcrossSnapshots(t *testing.T) {
	const action = "actions/checkout"
	literal := step(action + "@v4")
	for _, expr := range []string{"${{ inputs.action }}", "actions/checkout@${{ inputs.ref }}"} {
		mixed := workflow(literal + step(expr))
		unresolved := workflow(step(expr))
		known := workflow(literal)
		for _, tc := range []struct {
			name          string
			before, after []byte
			want          []Change
		}{
			{"new file", nil, mixed, []Change{{Job: "test", Action: action, After: "v4"}}},
			{"deleted file", mixed, nil, []Change{{Job: "test", Action: action, Before: "v4"}}},
			{"uncertain addition", unresolved, known, nil},
			{"uncertain removal", known, unresolved, nil},
		} {
			t.Run(expr+"/"+tc.name, func(t *testing.T) {
				got, issues := CompareDetailed(workflowPath, tc.before, tc.after)
				if !reflect.DeepEqual(got, tc.want) || !reflect.DeepEqual(issues, []Issue{{Job: "test"}}) {
					t.Fatalf("got %v, issues %v; want %v and one job issue", got, issues, tc.want)
				}
			})
		}
	}
}

func TestMalformedActionIdentityKeepsIndependentEdit(t *testing.T) {
	for _, bad := range []string{"owner:bad/repo@v1", "owner/repo:bad@v1", "owner/repo/../step@v1", "owner//step@v1", "owner/repo@release@candidate"} {
		t.Run(bad, func(t *testing.T) {
			const action = "org-name/repo_1.2/.github/actions/build"
			before := workflow(step(action + "@v1"))
			after := workflow(step(action+"@v2") + step(bad))
			got, issues := CompareDetailed(workflowPath, before, after)
			want := []Change{{Job: "test", Action: action, Before: "v1", After: "v2"}}
			if !reflect.DeepEqual(got, want) || !reflect.DeepEqual(issues, []Issue{{Job: "test"}}) {
				t.Fatalf("changes %v, issues %v", got, issues)
			}
		})
	}
}

func TestWorkflowAliases(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		want       []Change
	}{
		{"job", "jobs:\n  base: &job\n    steps:\n      - uses: org/action@REF\n  copy: *job\n", []Change{{Job: "base", Action: "org/action", Before: "v1", After: "v2"}, {Job: "copy", Action: "org/action", Before: "v1", After: "v2"}}},
		{"scalar", "jobs:\n  base:\n    steps:\n      - uses: &action org/action@REF\n  copy:\n    steps:\n      - uses: *action\n", []Change{{Job: "base", Action: "org/action", Before: "v1", After: "v2"}, {Job: "copy", Action: "org/action", Before: "v1", After: "v2"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snapshot := func(ref string) []byte { return []byte(strings.ReplaceAll(tc.body, "REF", ref)) }
			got, issues := CompareDetailed(workflowPath, snapshot("v1"), snapshot("v2"))
			if !reflect.DeepEqual(got, tc.want) || len(issues) != 0 {
				t.Fatalf("%v %v", got, issues)
			}
		})
	}
}

func TestWorkflowAliasExpansionLimit(t *testing.T) {
	data := "jobs:\n  base:\n    steps:\n      - uses: &action org/action@" + strings.Repeat("x", 4096) + "\n" + strings.Repeat("      - uses: *action\n", 512)
	got, issues := CompareDetailed(workflowPath, nil, []byte(data))
	if len(got) != 0 || !reflect.DeepEqual(issues, []Issue{{Unreadable: true}}) {
		t.Fatalf("got %d changes and %v", len(got), issues)
	}
}
