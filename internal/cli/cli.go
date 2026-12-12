// Package cli handles vee's command-line arguments, output, and exit status.
//
// See docs/specs/internal/cli/README.md for the package specification.
package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/gkzz/vee/internal/evidence"
	"github.com/gkzz/vee/internal/github"
	"github.com/gkzz/vee/internal/review"
)

const usage = "Usage: vee review --staged [--format json] [--vulnerability-coverage required|advisory] [--evidence FILE] [--go-evidence FILE] [--version-evidence FILE] [--retraction-evidence FILE] [--release-evidence FILE]\n       vee sync --from FILE [--evidence FILE]\n       vee evidence go --staged --allow-module MODULE [--allow-module MODULE ...] --out FILE\n       vee evidence version --staged --allow-module MODULE [--allow-module MODULE ...] --out FILE\n       vee evidence retraction --staged --allow-module MODULE [--allow-module MODULE ...] --out FILE\n       vee evidence release --staged --allow-module MODULE [--allow-module MODULE ...] --mapping FILE --out FILE"

type options struct {
	review.Options
	command string
	source  string
	format  string
	staged  bool
}

func Run(ctx context.Context, args []string, stdout, stderr io.Writer, now time.Time) int {
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
		if _, err := fmt.Fprintln(stdout, usage); err != nil {
			return 1
		}
		return 0
	}

	if len(args) >= 2 && args[0] == "evidence" {
		switch args[1] {
		case "go":
			return runGoAcquisition(ctx, args[2:], stderr, now, nil)
		case "version":
			return runVersionAcquisition(ctx, args[2:], stderr, now, nil)
		case "release":
			return runReleaseAcquisition(ctx, args[2:], stderr, github.NewClient(github.Anonymous, ""), time.Now)
		case "retraction":
			return runRetractionAcquisition(ctx, args[2:], stderr, now, nil, time.Now)
		}
	}

	opts, err := parseOptions(args, stderr)
	if err == flag.ErrHelp {
		return 0
	}
	if err != nil {
		return 2
	}
	if opts.EvidenceFile == "" {
		config, err := os.UserConfigDir()
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		opts.EvidenceFile = filepath.Join(config, "vee", "evidence.json")
	}

	if opts.command == "sync" {
		return runSync(ctx, opts, stderr, now)
	}
	return runReview(ctx, opts, stdout, stderr, now)
}

func parseOptions(args []string, stderr io.Writer) (options, error) {
	var opts options
	invalid := errors.New("invalid arguments")
	if len(args) == 0 || (args[0] != "review" && args[0] != "sync") {
		fmt.Fprintln(stderr, usage)
		return opts, invalid
	}
	opts.command = args[0]
	flags := flag.NewFlagSet(opts.command, flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { fmt.Fprintln(stderr, usage) }
	flags.StringVar(&opts.EvidenceFile, "evidence", "", "trusted local evidence file")
	if opts.command == "sync" {
		flags.StringVar(&opts.source, "from", "", "prepared evidence file to import")
	} else {
		flags.StringVar(&opts.GoEvidenceFile, "go-evidence", "", "trusted local Go requirement evidence file")
		flags.StringVar(&opts.VersionEvidenceFile, "version-evidence", "", "trusted local version metadata evidence file")
		flags.StringVar(&opts.RetractionEvidenceFile, "retraction-evidence", "", "trusted local module retraction evidence file")
		flags.StringVar(&opts.ReleaseEvidenceFile, "release-evidence", "", "trusted local release notes evidence file")
		flags.StringVar(&opts.VulnerabilityCoverage, "vulnerability-coverage", review.CoverageRequired, "vulnerability coverage policy (required or advisory)")
		flags.StringVar(&opts.format, "format", "text", "output format (text or json)")
		flags.BoolVar(&opts.staged, "staged", false, "review staged changes")
	}
	if err := flags.Parse(args[1:]); err != nil {
		return opts, err
	}
	if flags.NArg() != 0 {
		flags.Usage()
		return opts, invalid
	}
	flags.Visit(func(f *flag.Flag) {
		if f.Name == "evidence" {
			opts.ExplicitEvidence = true
		}
	})
	switch opts.command {
	case "sync":
		if opts.source != "" {
			return opts, nil
		}
	case "review":
		validCoverage := opts.VulnerabilityCoverage == review.CoverageRequired || opts.VulnerabilityCoverage == review.CoverageAdvisory
		if opts.staged && validCoverage && (opts.format == "text" || opts.format == "json") {
			return opts, nil
		}
	}
	flags.Usage()
	return opts, invalid
}

func runSync(ctx context.Context, opts options, stderr io.Writer, now time.Time) int {
	err := evidence.Install(ctx, opts.source, opts.EvidenceFile, now)
	switch {
	case err == nil:
		return 0
	case errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded):
		return 130
	default:
		fmt.Fprintln(stderr, err)
		return 1
	}
}

func runReview(ctx context.Context, opts options, stdout, stderr io.Writer, now time.Time) int {
	result, status, err := review.Run(ctx, opts.Options, now)
	if ctx.Err() != nil {
		return 130
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if err := review.Print(stdout, opts.format, result); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return status
}
