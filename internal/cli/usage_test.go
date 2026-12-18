package cli

import (
	"bytes"
	"testing"
)

func TestDiffOnlyUsage(t *testing.T) {
	for _, args := range [][]string{nil, {"review", "--staged"}, {"sync", "--from", "unused"}, {"evidence", "go"}, {"unknown"}, {"--help", "extra"}} {
		var out, errOut bytes.Buffer
		code := Run(t.Context(), args, &out, &errOut)
		if code != 2 || out.Len() != 0 || errOut.String() != diffUsage+"\n" {
			t.Errorf("%v: exit %d, stdout %q, stderr %q", args, code, out.String(), errOut.String())
		}
	}
}
