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

const v3ConfigMove = `{
  "schemaVersion":3,
  "complete":false,
  "changes":[
    {"manager":"mise","packageFile":".mise.toml","depName":"node","before":null,"after":{"depType":"tools","value":"22"},"changeType":"added","versionChange":null},
    {"manager":"mise","packageFile":"mise.toml","depName":"node","before":{"depType":"tools","value":"22"},"after":null,"changeType":"removed","versionChange":null}
  ],
  "diagnostics":[
    {"packageFile":"mise.toml","code":"miseLockIncomplete","message":"configuration moved from this path"},
    {"packageFile":".mise.toml","code":"miseLockIncomplete","message":"configuration moved to this path"}
  ],
  "misePairs":[{"lockPath":"mise.lock","configPaths":[".mise.toml","mise.toml"],"status":"incomplete","updates":[]}]
}`

const v3PartialToolMatch = `{
  "schemaVersion":3,
  "complete":false,
  "changes":[],
  "diagnostics":[{"packageFile":"mise.lock","code":"miseLockIncomplete","message":"cannot match python"}],
  "misePairs":[
    {
      "lockPath":".config/mise/mise.lock",
      "configPaths":[".config/mise/config.toml"],
      "status":"available",
      "updates":[
        {"name":"go","requested":{"before":"1.24","after":"1.24","changed":false},"locked":{"before":"1.24.1","after":"1.24.2","changed":true}}
      ]
    },
    {
      "lockPath":"mise.lock",
      "configPaths":["mise.toml"],
      "status":"incomplete",
      "updates":[
        {"name":"node","requested":{"before":"22","after":"22","changed":false},"locked":{"before":"22.14.0","after":"22.15.0","changed":true}}
      ]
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

	const fixedNode = `.config/mise/config.toml
  lockfile: .config/mise/mise.lock
  tools:node
    requested  22 (unchanged)
    locked     22.13.0 → 22.14.0
`
	const rootNode = `mise.toml
  lockfile: mise.lock
  tools:node
    requested  22 (unchanged)
    locked     22.14.0 → 22.15.0
`
	const partial = "Comparison incomplete\n\n" + fixedNode

	for _, tc := range []struct {
		name          string
		input         string
		exit          int
		wantOut       string
		wantErr       string
		errorContains string
	}{
		{
			name:    "two independent node lock updates",
			input:   v3TwoNodePairs,
			exit:    0,
			wantOut: fixedNode + "\n" + rootNode + "\n2 tool updates\n",
		},
		{
			name:    "partial failure keeps confirmed pair and omits total",
			input:   v3PartialNodePair,
			exit:    1,
			wantOut: partial + "Incomplete mise comparison for mise.lock (mise.toml).\n",
			wantErr: "mise.lock: lockfile missing in one snapshot\n",
		},
		{
			name:    "ambiguous root pair lists both candidates",
			input:   strings.Replace(v3PartialNodePair, `["mise.toml"]`, `[".mise.toml","mise.toml"]`, 1),
			exit:    1,
			wantOut: partial + "Incomplete mise comparison for mise.lock (.mise.toml, mise.toml).\n",
			wantErr: "mise.lock: lockfile missing in one snapshot\n",
		},
		{
			name:  "config move keeps separate declarations and diagnostics",
			input: v3ConfigMove,
			exit:  1,
			wantOut: `Comparison incomplete

.mise.toml
  + tools:node  22

mise.toml
  - tools:node  22
Incomplete mise comparison for mise.lock (.mise.toml, mise.toml).
`,
			wantErr: `mise.toml: configuration moved from this path
.mise.toml: configuration moved to this path
`,
		},
		{
			name:  "failed python match keeps node in the same pair and go in another",
			input: v3PartialToolMatch,
			exit:  1,
			wantOut: `Comparison incomplete

.config/mise/config.toml
  lockfile: .config/mise/mise.lock
  tools:go
    requested  1.24 (unchanged)
    locked     1.24.1 → 1.24.2

` + rootNode,
			wantErr: "mise.lock: cannot match python\n",
		},
		{
			name:          "inconsistent changed flag",
			input:         badChangedFlag,
			exit:          1,
			errorContains: "inconsistent changed flag",
		},
		{
			name:          "unsupported report version",
			input:         unsupportedVersion,
			exit:          1,
			errorContains: "schemaVersion",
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
				if out.String() != tc.wantOut {
					t.Errorf("stdout %q, want %q", out.String(), tc.wantOut)
				}
				if tc.errorContains != "" {
					if !strings.HasPrefix(diag.String(), "Cannot read report:") || !strings.Contains(diag.String(), tc.errorContains) {
						t.Errorf("unexpected validation error %q", diag.String())
					}
				} else if diag.String() != tc.wantErr {
					t.Errorf("stderr %q, want %q", diag.String(), tc.wantErr)
				}
			})
		}
	}
}
