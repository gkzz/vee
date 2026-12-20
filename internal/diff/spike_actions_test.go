package diff

import (
	"reflect"
	"testing"
)

func TestActionsLock(t *testing.T) {
	const lock = `version: v0.0.3
workflows:
  a.yml:
    - actions/checkout@v7
  b.yml:
    - actions/checkout@v7
    - actions/cache@v6
dependencies:
  actions/checkout@v7:
    ref: v7
    commit: sha1-one
  actions/cache@v6:
    ref: v6
    commit: sha1-two
`
	got, err := actionsLock(lock)
	want := map[string]string{
		"actions/checkout": "v7@sha1-one",
		"actions/cache":    "v6@sha1-two",
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("actionsLock() = %#v, %v, want %#v", got, err, want)
	}
}

func TestActionsLockDetectsSameTagRepinAndMultipleVersions(t *testing.T) {
	const lock = `version: v0.0.3
workflows:
  a.yml:
    - actions/checkout@v7
    - actions/checkout@v6
dependencies:
  actions/checkout@v7:
    ref: v7
    commit: sha1-new
  actions/checkout@v6:
    ref: v6
    commit: sha1-old
`
	got, err := actionsLock(lock)
	if err != nil {
		t.Fatal(err)
	}
	if got["actions/checkout"] != "v6@sha1-old,v7@sha1-new" {
		t.Fatalf("checkout pins = %q", got["actions/checkout"])
	}
}

func TestActionsLockRejectsUnsupportedOrMissingLockData(t *testing.T) {
	for _, input := range []string{
		"version: v0.0.2\n",
		"version: v0.0.3\nworkflows:\n  a.yml:\n    - actions/checkout@v7\n",
	} {
		if _, err := actionsLock(input); err == nil {
			t.Errorf("actionsLock(%q) succeeded", input)
		}
	}
}
