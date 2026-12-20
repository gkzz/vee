package diff

import (
	"reflect"
	"testing"
)

func TestNodeRuntime(t *testing.T) {
	got, err := nodeRuntime(`{"name":"app","packageManager":"pnpm@9.15.0","engines":{"node":">=20.10","npm":"^10"},"dependencies":{"x":"1"}}`)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"packageManager": "pnpm@9.15.0", "engines.node": ">=20.10", "engines.npm": "^10"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

func TestNodeRuntimeOptionalAndEmpty(t *testing.T) {
	for _, input := range []string{`{"name":"app"}`, `{ "packageManager":"", "engines":{} }`} {
		got, err := testNodeRuntime(input)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 0 {
			t.Fatalf("got %#v, want empty", got)
		}
	}
}

func TestNodeRuntimeRejectsInvalid(t *testing.T) {
	for _, input := range []string{
		`[]`, `{`, `{"packageManager":12}`, `{"engines":[]}`, `{"engines":{"node":null}}`, `{"packageManager":"a","packageManager":"b"}`, `{"x":{"a":1,"a":2}}`,
	} {
		if _, err := testNodeRuntime(input); err == nil {
			t.Errorf("accepted %q", input)
		}
	}
}

func testNodeRuntime(input string) (map[string]string, error) {
	if err := packageDeclarations(input, make(map[dependency]string)); err != nil {
		return nil, err
	}
	return nodeRuntime(input)
}
