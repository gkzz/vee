package cli

import (
	"bytes"
	"os"
	"testing"
)

func TestDiffOnlyUsage(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("PATH", t.TempDir())
	for _, args := range [][]string{nil, {"review", "--staged"}, {"sync", "--from", "unused"}, {"evidence", "go"}, {"unknown"}, {"--help", "extra"}} {
		var out, errOut bytes.Buffer
		code := Run(t.Context(), args, &out, &errOut)
		if code != 2 || out.Len() != 0 || errOut.String() != diffUsage+"\n" {
			t.Errorf("%v: exit %d, stdout %q, stderr %q", args, code, out.String(), errOut.String())
		}
	}
}

func TestDispatchWithoutGit(t *testing.T) {
	t.Chdir(t.TempDir())
	installGitWrapper(t, "touch called; exit 99")
	const usage = "Usage: vee diff --staged [--json]\n       vee diff A...B [--json]\n"
	for _, args := range [][]string{{"-h"}, {"--help"}, {"diff", "-h"}, {"diff", "--help"}} {
		var out, diag bytes.Buffer
		if code := Run(t.Context(), args, &out, &diag); code != 0 || out.String() != usage || diag.Len() != 0 {
			t.Errorf("%v: exit %d, stdout %q, stderr %q", args, code, out.String(), diag.String())
		}
		if code := Run(t.Context(), args, &shortFailWriter{}, &diag); code != 1 {
			t.Errorf("%v: write failure returned %d", args, code)
		}
	}
	for _, args := range [][]string{
		{"diff", "--help", "extra"}, {"diff", "--unknown", "--help"}, {"diff", "--invalid"},
		{"diff", "--json", "HEAD...HEAD"}, {"diff", "--staged", "-json"}, {"diff", "--staged", "--json=false"},
		{"diff", "--staged", "--json=true"}, {"diff", "--staged", "--json", "--json"},
	} {
		var out, diag bytes.Buffer
		if code := Run(t.Context(), args, &out, &diag); code != 2 || out.Len() != 0 || diag.String() != usage {
			t.Errorf("%v: exit %d, stdout %q, stderr %q", args, code, out.String(), diag.String())
		}
	}
	if _, err := os.Stat("called"); !os.IsNotExist(err) {
		t.Fatalf("unexpected Git invocation: %v", err)
	}
}

func TestUsageWriteFailure(t *testing.T) {
	for _, args := range [][]string{{"unknown"}, {"diff", "--invalid"}} {
		var out bytes.Buffer
		if code := Run(t.Context(), args, &out, &shortFailWriter{}); code != 2 || out.Len() != 0 {
			t.Errorf("%v: exit %d, stdout %q", args, code, out.String())
		}
	}
}
