package main

import (
	"flag"
	"os"
	"testing"

	"github.com/gkzz/vee/internal/adapter/github"
)

// The composite Action smoke test selects the candidate reader only in
// this test executable. The distributed runner keeps its public reader.
func TestCandidateRunner(t *testing.T) {
	if flag.Arg(0) != "candidate-runner" {
		t.Skip("subprocess only")
	}
	os.Exit(run(github.ReadCandidateReport))
}
