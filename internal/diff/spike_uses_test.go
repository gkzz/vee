package diff

import (
	"reflect"
	"testing"
)

func TestWorkflowUses(t *testing.T) {
	input := `name: CI
jobs:
  build:
    uses: owner/reusable/.github/workflows/test.yml@v2
    steps:
      - uses: actions/checkout@v7
      - uses: ./local-action
      - uses: $/.github/actions/setup-mise
      - uses: docker://alpine:3.20
      - run: echo hello
  lint:
    steps:
      - uses: actions/checkout@v6
      - uses: actions/cache@v6
      - uses: actions/checkout@v7
`
	got, err := workflowUses(input)
	want := map[string]string{
		"owner/reusable/.github/workflows/test.yml": "v2",
		"actions/checkout":                          "v6,v7",
		"actions/cache":                             "v6",
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("workflowUses() = %#v, %v, want %#v", got, err, want)
	}
}

func TestWorkflowUsesRejectsRemoteReferenceWithoutRef(t *testing.T) {
	for _, value := range []string{"actions/checkout", "actions/checkout@"} {
		input := "jobs:\n  build:\n    steps:\n      - uses: " + value + "\n"
		if _, err := workflowUses(input); err == nil {
			t.Errorf("workflowUses(%q) succeeded", value)
		}
	}
}

func TestWorkflowUsesEmptyWorkflow(t *testing.T) {
	got, err := workflowUses("name: empty\njobs: {}\n")
	if err != nil || len(got) != 0 {
		t.Fatalf("workflowUses() = %#v, %v", got, err)
	}
}
