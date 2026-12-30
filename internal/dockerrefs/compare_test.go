package dockerrefs

import (
	"reflect"
	"testing"
)

func TestCompareImageChanges(t *testing.T) {
	tests := []struct {
		name          string
		before, after string
		want          []Change
		incomplete    bool
	}{
		{
			name:       "tag update in named stage",
			before:     "FROM node:22 AS build\n",
			after:      "FROM node:24 AS build\n",
			want:       []Change{{Stage: "build", Before: "node:22", After: "node:24"}},
			incomplete: false,
		},
		{
			name:       "digest only update",
			before:     "FROM node:24@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\n",
			after:      "FROM node:24@sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb\n",
			want:       []Change{{Before: "node:24@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", After: "node:24@sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}},
			incomplete: false,
		},
		{
			name:       "platform selector and continuation",
			before:     "FROM --platform=linux/amd64 registry.example:5000/node:22@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa AS build\n",
			after:      "FROM --platform linux/amd64 \\\n registry.example:5000/node:22@sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb AS build\n",
			want:       []Change{{Stage: "build", Before: "registry.example:5000/node:22@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", After: "registry.example:5000/node:22@sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}},
			incomplete: false,
		},
		{
			name:       "registry and port are preserved",
			before:     "FROM registry.example/image:22\n",
			after:      "FROM registry.example:5000/image:22\n",
			want:       []Change{{After: "registry.example:5000/image:22"}, {Before: "registry.example/image:22"}},
			incomplete: false,
		},
		{
			name:       "external image becomes local stage",
			before:     "FROM node:22 AS build\nFROM alpine AS test\n",
			after:      "FROM node:22 AS build\nFROM build AS test\n",
			want:       []Change{{Stage: "test", Before: "alpine"}},
			incomplete: false,
		},
		{
			name:       "unresolved arg makes coverage incomplete but preserves other edits",
			before:     "FROM node:22 AS build\nFROM alpine AS test\n",
			after:      "FROM node:24 AS build\nFROM ${BASE} AS test\n",
			want:       []Change{{Stage: "build", Before: "node:22", After: "node:24"}},
			incomplete: true,
		},
		{
			name:       "unresolved new stage does not create an empty change",
			before:     "FROM node:20 AS build\n",
			after:      "FROM node:22 AS build\nFROM ${PRIVATE_BASE} AS run\n",
			want:       []Change{{Stage: "build", Before: "node:20", After: "node:22"}},
			incomplete: true,
		},
		{
			name:       "ignore commands comments heredoc and scratch",
			before:     "FROM node:22 AS build\n# FROM fake:1\nRUN echo 'FROM fake:2'\nRUN <<EOF\nFROM fake:3\nEOF\nFROM scratch\n",
			after:      "FROM node:22 AS build\n# FROM fake:4\nRUN echo 'FROM fake:5'\nRUN <<EOF\nFROM fake:6\nEOF\nFROM scratch\n",
			incomplete: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, incomplete := Compare("Dockerfile", []byte(tt.before), []byte(tt.after))
			if incomplete != tt.incomplete {
				t.Fatalf("incomplete = %t, want %t", incomplete, tt.incomplete)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("changes = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestCompareAddedAndRemovedFiles(t *testing.T) {
	got, incomplete := Compare("Dockerfile.dev", nil, []byte("FROM node:22\n"))
	if incomplete || !reflect.DeepEqual(got, []Change{{After: "node:22"}}) {
		t.Fatalf("added file = %#v, incomplete %t", got, incomplete)
	}
	got, incomplete = Compare("Dockerfile.dev", []byte("FROM node:22\n"), nil)
	if incomplete || !reflect.DeepEqual(got, []Change{{Before: "node:22"}}) {
		t.Fatalf("removed file = %#v, incomplete %t", got, incomplete)
	}
}

func TestCompareAliasChangesAreRemovalAndAddition(t *testing.T) {
	got, incomplete := Compare("Dockerfile", []byte("FROM node:22 AS builder\n"), []byte("FROM node:22 AS build\n"))
	if incomplete || !reflect.DeepEqual(got, []Change{
		{Stage: "build", After: "node:22"},
		{Stage: "builder", Before: "node:22"},
	}) {
		t.Fatalf("changes = %#v, incomplete %t", got, incomplete)
	}
}

func TestCompareAmbiguousUnnamedStagesAreSeparateChanges(t *testing.T) {
	got, incomplete := Compare("Dockerfile", []byte("FROM node:20\nFROM node:21\n"), []byte("FROM node:22\nFROM node:23\n"))
	want := []Change{
		{After: "node:22"},
		{After: "node:23"},
		{Before: "node:20"},
		{Before: "node:21"},
	}
	if incomplete || !reflect.DeepEqual(got, want) {
		t.Fatalf("changes = %#v, incomplete %t", got, incomplete)
	}
}

func TestCompareIgnoresCommentAndQuotedHeredocMarkers(t *testing.T) {
	before := []byte("# comment with continuation \\\nFROM node:20\nRUN echo '<<EOF'\n")
	after := []byte("# comment with continuation \\\nFROM node:22\nRUN echo '<<EOF'\n")
	got, incomplete := Compare("Dockerfile", before, after)
	want := []Change{{Before: "node:20", After: "node:22"}}
	if incomplete || !reflect.DeepEqual(got, want) {
		t.Fatalf("changes = %#v, incomplete %t", got, incomplete)
	}
}

func TestCompareHeredocTerminatorOrderingAndIndentation(t *testing.T) {
	input := []byte("RUN cat <<FIRST <<SECOND\nFROM fake:1\nFIRST\nFROM fake:2\nSECOND\nFROM node:22\n")
	got, incomplete := Compare("Dockerfile", input, input)
	if incomplete || len(got) != 0 {
		t.Fatalf("changes = %#v, incomplete %t", got, incomplete)
	}

	input = []byte("RUN cat <<END\nFROM fake:1\n  END\nFROM fake:2\n")
	got, incomplete = Compare("Dockerfile", input, input)
	if !incomplete || len(got) != 0 {
		t.Fatalf("indented delimiter changes = %#v, incomplete %t", got, incomplete)
	}
}

func TestCompareUnclosedHeredocIsIncomplete(t *testing.T) {
	input := []byte("RUN cat <<END\nFROM fake:1\n")
	got, incomplete := Compare("Dockerfile", input, input)
	if !incomplete || len(got) != 0 {
		t.Fatalf("changes = %#v, incomplete %t", got, incomplete)
	}
}

func TestCompareUnresolvedUnnamedStageDoesNotRemoveKnownImage(t *testing.T) {
	before := []byte("FROM alpine:3.20\n")
	after := []byte("FROM ${PRIVATE_BASE}\n")
	got, incomplete := Compare("Dockerfile", before, after)
	if !incomplete || len(got) != 0 {
		t.Fatalf("changes = %#v, incomplete %t", got, incomplete)
	}
}

func TestCompareUnresolvedUnnamedStagesDoNotCreateEmptyChange(t *testing.T) {
	before := []byte("FROM ${BEFORE_BASE}\n")
	after := []byte("FROM ${AFTER_BASE}\n")
	got, incomplete := Compare("Dockerfile", before, after)
	if !incomplete || len(got) != 0 {
		t.Fatalf("changes = %#v, incomplete %t", got, incomplete)
	}
}

func TestInScopeDockerfilePaths(t *testing.T) {
	for _, tt := range []struct {
		path string
		want bool
	}{
		{path: "Dockerfile", want: true},
		{path: "services/api/Dockerfile", want: true},
		{path: "Dockerfile.dev", want: true},
		{path: "services/api/Dockerfile.prod", want: true},
		{path: "Dockerfile.dockerignore", want: false},
		{path: "services/api/Dockerfile.dev.dockerignore", want: false},
		{path: "custom.dockerfile", want: false},
		{path: "Containerfile", want: false},
	} {
		t.Run(tt.path, func(t *testing.T) {
			if got := InScope(tt.path); got != tt.want {
				t.Fatalf("InScope(%q) = %t, want %t", tt.path, got, tt.want)
			}
		})
	}
}

func TestCompareDetailedReportsUnresolvedStages(t *testing.T) {
	for _, tt := range []struct {
		name       string
		before     string
		after      string
		want       []Change
		wantIssues []Issue
	}{
		{
			name:       "named unresolved stage",
			before:     "FROM ${PRIVATE_BASE} AS builder\n",
			after:      "FROM alpine:3.21 AS builder\n",
			wantIssues: []Issue{{Stage: "builder"}},
		},
		{
			name:       "same unresolved named stage is reported once",
			before:     "FROM ${BEFORE_BASE} AS builder\n",
			after:      "FROM ${AFTER_BASE} AS BUILDER\n",
			wantIssues: []Issue{{Stage: "builder"}},
		},
		{
			name:       "unnamed unresolved stage",
			before:     "FROM node:22\n",
			after:      "FROM ${PRIVATE_BASE}\n",
			wantIssues: []Issue{{}},
		},
		{
			name:       "known change remains alongside unresolved stage",
			before:     "FROM node:20 AS build\nFROM alpine:3.20 AS runtime\n",
			after:      "FROM node:22 AS build\nFROM ${PRIVATE_BASE} AS runtime\n",
			want:       []Change{{Stage: "build", Before: "node:20", After: "node:22"}},
			wantIssues: []Issue{{Stage: "runtime"}},
		},
		{
			name:       "named unresolved stage preserves independent additions and removals",
			before:     "FROM ${BEFORE_BASE} AS builder\nFROM node:22 AS worker\n",
			after:      "FROM ${AFTER_BASE} AS builder\nFROM alpine:3.20 AS runtime\n",
			want:       []Change{{Stage: "runtime", After: "alpine:3.20"}, {Stage: "worker", Before: "node:22"}},
			wantIssues: []Issue{{Stage: "builder"}},
		},
		{
			name:       "duplicate alias suppresses that stage but keeps other changes",
			before:     "FROM node:20 AS build\nFROM alpine:3.20 AS build\nFROM alpine:3.20 AS runner\n",
			after:      "FROM node:22 AS build\nFROM alpine:3.21 AS runner\n",
			want:       []Change{{Stage: "runner", Before: "alpine:3.20", After: "alpine:3.21"}},
			wantIssues: []Issue{{Stage: "build"}},
		},
		{
			name:   "out of scope file",
			before: "FROM node:20\n",
			after:  "FROM node:22\n",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, issues := CompareDetailed("Dockerfile", []byte(tt.before), []byte(tt.after))
			if tt.name == "out of scope file" {
				got, issues = CompareDetailed("custom.dockerfile", []byte(tt.before), []byte(tt.after))
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("changes = %#v, want %#v", got, tt.want)
			}
			if !reflect.DeepEqual(issues, tt.wantIssues) {
				t.Fatalf("issues = %#v, want %#v", issues, tt.wantIssues)
			}
		})
	}
}

func TestUnresolvedUnnamedStageKeepsNamedChanges(t *testing.T) {
	changes, issues := CompareDetailed("Dockerfile", []byte("FROM node AS build\n"), []byte("FROM ${BASE}\n"))
	if len(issues) != 1 || len(changes) != 1 || changes[0].Stage != "build" || changes[0].Before != "node" {
		t.Fatalf("%v %v", changes, issues)
	}
}
func TestIncompleteDockerfileCannotConfirmRemoval(t *testing.T) {
	changes, issues := CompareDetailed("Dockerfile", []byte("FROM node AS build\n"), []byte("RUN <<EOF\nFROM node AS build\n"))
	if len(issues) != 1 || len(changes) != 0 {
		t.Fatalf("%v %v", changes, issues)
	}
}

func TestDockerfileFirstLineAndHeredoc(t *testing.T) {
	for _, prefix := range []string{"\ufeff", "RUN <<EOF\r\nFROM fake\r\nEOF\r\n"} {
		before := []byte(prefix + "FROM node:22 AS build\r\n")
		after := []byte(prefix + "FROM node:24 AS build\r\n")
		changes, issues := CompareDetailed("Dockerfile", before, after)
		if len(issues) != 0 || !reflect.DeepEqual(changes, []Change{{Stage: "build", Before: "node:22", After: "node:24"}}) {
			t.Errorf("prefix %q: %v %v", prefix, changes, issues)
		}
	}
}

func TestInvalidImageKeepsIndependentStage(t *testing.T) {
	for _, image := range []string{"node:", "alpine@", "node:@sha256:abc", "node@sha256:", "node@sha256:abc", "node:22:24", "node@sha256:abc@other"} {
		before := []byte("FROM node:22 AS build\nFROM alpine:3.20 AS runtime\n")
		after := []byte("FROM " + image + " AS build\nFROM alpine:3.21 AS runtime\n")
		changes, issues := CompareDetailed("Dockerfile", before, after)
		if !reflect.DeepEqual(issues, []Issue{{Stage: "build"}}) || !reflect.DeepEqual(changes, []Change{{Stage: "runtime", Before: "alpine:3.20", After: "alpine:3.21"}}) {
			t.Errorf("%q: %v %v", image, changes, issues)
		}
	}
}

func TestDanglingContinuation(t *testing.T) {
	before := []byte("FROM node:22 AS build\nFROM alpine AS runtime\n")
	after := []byte("FROM node:24 AS build \\")
	changes, issues := CompareDetailed("Dockerfile", before, after)
	if len(issues) == 0 || len(changes) != 0 {
		t.Fatalf("%v %v", changes, issues)
	}
}

func TestUnresolvedUnnamedStagePreventsAmbiguousPair(t *testing.T) {
	a := []byte("FROM alpine:3.20\nFROM node:22 AS build\n")
	b := []byte("FROM alpine:3.21\nFROM ${BASE}\nFROM node:24 AS build\n")
	for _, pair := range [][2][]byte{{a, b}, {b, a}} {
		changes, issues := CompareDetailed("Dockerfile", pair[0], pair[1])
		if len(issues) != 1 || len(changes) != 1 || changes[0].Stage != "build" {
			t.Errorf("%v %v", changes, issues)
		}
	}
}
