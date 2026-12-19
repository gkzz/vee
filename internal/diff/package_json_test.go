package diff

import "testing"

func comparePackages(old, next string) (Result, error) {
	const name = "app/package.json"
	return Compare(Inventory{name: {ID: "a", Regular: true}}, Inventory{name: {ID: "b", Regular: true}}, []string{name}, func(id string) (string, error) {
		if id == "a" {
			return old, nil
		}
		return next, nil
	})
}

func TestPackageJSONPresence(t *testing.T) {
	got, err := comparePackages(`{"dependencies":{"x":"","keep":"^1"}}`, `{"dependencies":{"keep":"^1"},"devDependencies":{"x":""}}`)
	if err != nil || len(got.Requirements) != 1 {
		t.Fatalf("section move: %+v %v", got, err)
	}
	row := got.Requirements[0]
	if row.BeforeType != "dependencies" || row.AfterType != "devDependencies" || row.Before != "" || row.After != "" || row.Module != "x" {
		t.Fatal(row)
	}
}

func TestPackageJSONInvalid(t *testing.T) {
	for _, raw := range []string{
		`{"dependencies":{"dep":"\uD800"}}`, `{"dependencies":{"\udc00":"1"}}`,
		`[]`, `null`, `{}{}`, `{"dependencies":null}`, `{"devDependencies":[]}`,
		`{"dependencies":{"a":1}}`, `{"dependencies":{"x":null}}`,
		`{"dependencies":{},"dependencies":{}}`, `{"dependencies":{"a":"1","\u0061":"2"}}`,
		`{"metadata":[{"a":0,"a":1}]}`, "{\"name\":\"\xff\"}",
	} {
		if _, err := comparePackages("{}", raw); err == nil {
			t.Errorf("accepted %q", raw)
		}
	}
}

func TestPackageJSONIgnoreOtherFields(t *testing.T) {
	got, err := comparePackages("{}", `{"scripts":{"test":"foo"},"Dependencies":{"a":"2"},"peerDependencies":{"b":"1"},"workspaces":["a",{"x":1e999}]}`)
	if err != nil || len(got.Requirements) != 0 {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestPackageJSONUnicode(t *testing.T) {
	got, err := comparePackages(`{"dependencies":{"x":"🚀","y":"\\uD800"}}`, `{"dependencies":{"x":"\ud83d\ude80","y":"\\uD800"}}`)
	if err != nil || len(got.Requirements) != 0 {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestPackageJSONPathMove(t *testing.T) {
	old := Inventory{"a/package.json": {ID: "same", Regular: true}}
	next := Inventory{"b/package.json": {ID: "same", Regular: true}}
	got, err := Compare(old, next, []string{"a/package.json", "b/package.json"}, func(string) (string, error) {
		return `{"dependencies":{"foo":"1.0.0"}}`, nil
	})
	if err != nil || len(got.Requirements) != 2 || got.Requirements[0].AfterType != "" || got.Requirements[1].BeforeType != "" {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestSameSectionTakesPriority(t *testing.T) {
	got, err := comparePackages(`{"dependencies":{"foo":"1.0.0"},"devDependencies":{"foo":"2.0.0"}}`, `{"dependencies":{"foo":"3.0.0"}}`)
	if err != nil || len(got.Requirements) != 2 {
		t.Fatalf("%+v %v", got, err)
	}
	first, second := got.Requirements[0], got.Requirements[1]
	if first.Before != "1.0.0" || first.After != "3.0.0" || second.Before != "2.0.0" || second.AfterType != "" {
		t.Fatal(got.Requirements)
	}
}
