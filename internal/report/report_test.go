package report

import "testing"

func TestIncompleteReportOutput(t *testing.T) {
	r := Report{
		SchemaVersion: 1,
		Complete:      false,
		Changes: []Change{{
			Manager: "npm", PackageFile: "package.json", DepName: "typescript",
			After:      &Declaration{DepType: "dependencies", Value: "5.9.0"},
			ChangeType: ChangeAdded,
		}},
		Diagnostics: []Diagnostic{{PackageFile: "mise.toml", Code: "nonRegularManifest", Message: "not a regular file"}},
	}
	if err := r.ValidateEncoding(); err != nil {
		t.Fatal(err)
	}
	const text = "Comparison incomplete\n\npackage.json\n  + dependencies:typescript  5.9.0\n"
	if got := r.Text(); got != text {
		t.Fatalf("text = %q, want %q", got, text)
	}
	const want = `{"schemaVersion":1,"complete":false,"changes":[{"manager":"npm","packageFile":"package.json","depName":"typescript","before":null,"after":{"depType":"dependencies","value":"5.9.0"},"changeType":"added","versionChange":null}],"diagnostics":[{"packageFile":"mise.toml","code":"nonRegularManifest","message":"not a regular file"}]}` + "\n"
	got, err := r.JSON()
	if err != nil || got != want {
		t.Fatalf("JSON = %q, %v, want %q", got, err, want)
	}
}

func TestValidateEncodingRejectsInvalidUTF8(t *testing.T) {
	for name, r := range map[string]Report{
		"path":            {Changes: []Change{{PackageFile: "\xff"}}},
		"dependency":      {Changes: []Change{{DepName: "\xff"}}},
		"before":          {Changes: []Change{{Before: &Declaration{Value: "\xff"}}}},
		"after":           {Changes: []Change{{After: &Declaration{Value: "\xff"}}}},
		"diagnostic path": {Diagnostics: []Diagnostic{{PackageFile: "\xff"}}},
	} {
		t.Run(name, func(t *testing.T) {
			if err := r.ValidateEncoding(); err == nil {
				t.Fatal("accepted invalid UTF-8")
			}
		})
	}
}
