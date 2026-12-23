package cli

import (
	"bytes"
	"strings"
	"testing"
)

const v3TwoNodePairs = `{
  "schemaVersion":3,
  "complete":true,
  "changes":[],
  "diagnostics":[],
  "misePairs":[
    {
      "lockPath":".config/mise/mise.lock",
      "configPaths":[".config/mise/config.toml"],
      "status":"available",
      "updates":[
        {"name":"node","requested":{"before":"22","after":"22","changed":false},"locked":{"before":"22.13.0","after":"22.14.0","changed":true}}
      ]
    },
    {
      "lockPath":"mise.lock",
      "configPaths":["mise.toml"],
      "status":"available",
      "updates":[
        {"name":"node","requested":{"before":"22","after":"22","changed":false},"locked":{"before":"22.14.0","after":"22.15.0","changed":true}}
      ]
    }
  ]
}`

const v3PartialNodePair = `{
  "schemaVersion":3,
  "complete":false,
  "changes":[],
  "diagnostics":[{"packageFile":"mise.lock","code":"miseLockIncomplete","message":"lockfile missing in one snapshot"}],
  "misePairs":[
    {
      "lockPath":".config/mise/mise.lock",
      "configPaths":[".config/mise/config.toml"],
      "status":"available",
      "updates":[
        {"name":"node","requested":{"before":"22","after":"22","changed":false},"locked":{"before":"22.13.0","after":"22.14.0","changed":true}}
      ]
    },
    {
      "lockPath":"mise.lock",
      "configPaths":["mise.toml"],
      "status":"incomplete",
      "updates":[]
    }
  ]
}`

func TestShowV3Reports(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("PATH", t.TempDir())

	badChangedFlag := strings.Replace(v3TwoNodePairs,
		`"after":"22.14.0","changed":true`,
		`"after":"22.14.0","changed":false`, 1)
	unsupportedVersion := strings.Replace(v3TwoNodePairs,
		`"schemaVersion":3`, `"schemaVersion":4`, 1)

	for _, tc := range []struct {
		name    string
		input   string
		exit    int
		wantOut []string
		wantErr []string
	}{
		{
			name:  "two independent node lock updates",
			input: v3TwoNodePairs,
			exit:  0,
			wantOut: []string{
				".config/mise/config.toml", "22.13.0", "22.14.0",
				"mise.toml", "22.15.0", ".config/mise/mise.lock", "\n  lockfile: mise.lock\n", "2 tool updates",
			},
		},
		{
			name:  "partial failure keeps confirmed pair and omits total",
			input: v3PartialNodePair,
			exit:  1,
			wantOut: []string{
				".config/mise/config.toml", "22.13.0", "22.14.0", "Comparison incomplete",
			},
			wantErr: []string{"mise.lock", "lockfile missing in one snapshot"},
		},
		{
			name:    "ambiguous root pair lists both candidates",
			input:   strings.Replace(v3PartialNodePair, `["mise.toml"]`, `[".mise.toml","mise.toml"]`, 1),
			exit:    1,
			wantOut: []string{"Comparison incomplete", "mise.lock", ".mise.toml, mise.toml"},
			wantErr: []string{"mise.lock"},
		},
		{
			name:    "inconsistent changed flag",
			input:   badChangedFlag,
			exit:    1,
			wantErr: []string{"Cannot read report:"},
		},
		{
			name:    "unsupported report version",
			input:   unsupportedVersion,
			exit:    1,
			wantErr: []string{"Cannot read report:", "schemaVersion"},
		},
	} {
		for _, source := range []string{"file", "stdin"} {
			t.Run(tc.name+"/"+source, func(t *testing.T) {
				path := "report.json"
				args := []string{path}
				stdin := strings.NewReader("must not be read")
				if source == "stdin" {
					args = []string{"-"}
					stdin = strings.NewReader(tc.input)
				} else {
					writeFile(t, path, []byte(tc.input))
				}

				var out, diag bytes.Buffer
				if code := runShow(args, stdin, &out, &diag); code != tc.exit {
					t.Fatalf("exit %d, want %d, stdout %q, stderr %q", code, tc.exit, out.String(), diag.String())
				}
				if len(tc.wantOut) == 0 && out.Len() != 0 {
					t.Errorf("invalid report produced stdout %q", out.String())
				}
				if tc.exit != 0 && (strings.Contains(out.String(), "tool update") || strings.Contains(out.String(), "changed requirement")) {
					t.Errorf("unexpected total %q", out.String())
				}
				for _, part := range tc.wantOut {
					if !strings.Contains(out.String(), part) {
						t.Errorf("stdout %q does not contain %q", out.String(), part)
					}
				}
				for _, part := range tc.wantErr {
					if !strings.Contains(diag.String(), part) {
						t.Errorf("stderr %q does not contain %q", diag.String(), part)
					}
				}
				if len(tc.wantErr) == 0 && diag.Len() != 0 {
					t.Errorf("unexpected stderr %q", diag.String())
				}
			})
		}
	}
}
