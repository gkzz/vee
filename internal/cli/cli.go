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
	"strings"
	"time"

	"github.com/gkzz/vee/internal/adapter/github"
	"github.com/gkzz/vee/internal/adapter/osv"
	"github.com/gkzz/vee/internal/evidence"
	"github.com/gkzz/vee/internal/review"
	"golang.org/x/mod/module"
)

const usage = diffUsage + "\n       vee review --staged [--format json] [--evidence FILE] [--go-evidence FILE] [--version-evidence FILE] [--retraction-evidence FILE] [--release-evidence FILE]\n       vee review --staged --allow-osv [--allow-osv-target MODULE@VERSION ...] [--format json] [--go-evidence FILE] [--version-evidence FILE] [--retraction-evidence FILE] [--release-evidence FILE]\n       vee sync --from FILE [--evidence FILE]\n       vee evidence go --staged --allow-module MODULE [--allow-module MODULE ...] --out FILE\n       vee evidence version --staged --allow-module MODULE [--allow-module MODULE ...] --out FILE\n       vee evidence retraction --staged --allow-module MODULE [--allow-module MODULE ...] --out FILE\n       vee evidence release --staged --allow-module MODULE [--allow-module MODULE ...] --mapping FILE --out FILE"

type options struct {
	command                string
	evidenceFile           string
	source                 string
	format                 string
	goEvidenceFile         string
	versionEvidenceFile    string
	retractionEvidenceFile string
	releaseEvidenceFile    string
	staged                 bool
	allowOSV               bool
	allowOSVTargets        map[osv.Target]struct{}
	evidenceExplicit       bool
}

func Run(ctx context.Context, args []string, stdout, stderr io.Writer, now time.Time) int {
	return run(ctx, args, stdout, stderr, now, nil)
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer, now time.Time, onlineClient review.OSVClient) int {
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
		if _, err := fmt.Fprintln(stdout, usage); err != nil {
			return 1
		}
		return 0
	}

	if len(args) > 0 && args[0] == "diff" {
		return runDiff(ctx, args[1:], stdout, stderr)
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
	if opts.allowOSV {
		if onlineClient == nil {
			onlineClient = osv.NewClient()
		}
		return runReview(ctx, opts, stdout, stderr, now, onlineClient)
	}
	if opts.evidenceFile == "" {
		config, err := os.UserConfigDir()
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		opts.evidenceFile = filepath.Join(config, "vee", "evidence.json")
	}

	if opts.command == "sync" {
		return runSync(ctx, opts, stderr, now)
	}
	return runReview(ctx, opts, stdout, stderr, now, nil)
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
	flags.Func("evidence", "trusted local evidence file", func(value string) error {
		opts.evidenceFile = value
		opts.evidenceExplicit = true
		return nil
	})
	if opts.command == "sync" {
		flags.StringVar(&opts.source, "from", "", "prepared evidence file to import")
	} else {
		flags.StringVar(&opts.goEvidenceFile, "go-evidence", "", "trusted local Go requirement evidence file")
		flags.StringVar(&opts.versionEvidenceFile, "version-evidence", "", "trusted local version metadata evidence file")
		flags.StringVar(&opts.retractionEvidenceFile, "retraction-evidence", "", "trusted local module retraction evidence file")
		flags.StringVar(&opts.releaseEvidenceFile, "release-evidence", "", "trusted local release notes evidence file")
		flags.StringVar(&opts.format, "format", "text", "output format (text or json)")
		flags.BoolVar(&opts.staged, "staged", false, "review staged changes")
		flags.BoolVar(&opts.allowOSV, "allow-osv", false, "allow online vulnerability lookups to api.osv.dev")
		opts.allowOSVTargets = make(map[osv.Target]struct{})
		flags.Func("allow-osv-target", "authorize an exact public Go module target (repeatable)", func(value string) error {
			modulePath, version, ok := strings.Cut(value, "@")
			if !ok || module.Check(modulePath, version) != nil || module.CanonicalVersion(version) != version {
				return fmt.Errorf("invalid OSV target %q, expected MODULE@VERSION", value)
			}
			opts.allowOSVTargets[osv.Target{Module: modulePath, Version: version}] = struct{}{}
			return nil
		})
	}
	if err := flags.Parse(args[1:]); err != nil {
		return opts, err
	}
	if flags.NArg() != 0 {
		flags.Usage()
		return opts, invalid
	}
	switch opts.command {
	case "sync":
		if opts.source != "" {
			return opts, nil
		}
	case "review":
		if opts.allowOSV && opts.evidenceExplicit {
			fmt.Fprintln(stderr, "--allow-osv cannot be combined with --evidence")
			return opts, invalid
		}
		if !opts.allowOSV && len(opts.allowOSVTargets) > 0 {
			fmt.Fprintln(stderr, "--allow-osv-target requires --allow-osv")
			return opts, invalid
		}
		if opts.staged && (opts.format == "text" || opts.format == "json") {
			return opts, nil
		}
	}
	flags.Usage()
	return opts, invalid
}

func runSync(ctx context.Context, opts options, stderr io.Writer, now time.Time) int {
	err := evidence.Install(ctx, opts.source, opts.evidenceFile, now)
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

func runReview(ctx context.Context, opts options, stdout, stderr io.Writer, now time.Time, onlineClient review.OSVClient) int {
	var result review.Report
	var status int
	var err error
	if opts.allowOSV {
		result, status, err = review.RunOnline(ctx, review.OnlineOptions{
			Client: onlineClient, Allowed: opts.allowOSVTargets, PrivatePatterns: os.Getenv("GOPRIVATE"),
		}, opts.goEvidenceFile, opts.versionEvidenceFile, opts.retractionEvidenceFile, opts.releaseEvidenceFile, now)
	} else {
		result, status, err = review.Run(ctx, opts.evidenceFile, opts.goEvidenceFile, opts.versionEvidenceFile, opts.retractionEvidenceFile, opts.releaseEvidenceFile, now)
	}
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
