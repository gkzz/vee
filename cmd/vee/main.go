package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr, time.Now().UTC())
	stop()
	os.Exit(code)
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer, now time.Time) int {
	const usage = "Usage: vee review --staged [--format json] [--evidence FILE] [--go-evidence FILE]\n       vee sync --from FILE [--evidence FILE]"
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
		if _, err := fmt.Fprintln(stdout, usage); err != nil {
			return 1
		}
		return 0
	}
	if len(args) == 0 || (args[0] != "review" && args[0] != "sync") {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	command := flag.NewFlagSet(args[0], flag.ContinueOnError)
	command.SetOutput(stderr)
	var file, source, format, goFile string
	var staged bool
	command.StringVar(&file, "evidence", "", "trusted local evidence file")
	if args[0] == "sync" {
		command.StringVar(&source, "from", "", "prepared evidence file to import")
	} else {
		command.StringVar(&goFile, "go-evidence", "", "trusted local Go requirement evidence file")
		command.StringVar(&format, "format", "text", "output format (text or json)")
		command.BoolVar(&staged, "staged", false, "review staged changes")
	}
	command.Usage = func() { fmt.Fprintln(stderr, usage) }
	if err := command.Parse(args[1:]); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if command.NArg() != 0 {
		command.Usage()
		return 2
	}
	sync := args[0] == "sync"
	if (sync && source == "") || (!sync && (!staged || (format != "text" && format != "json"))) {
		command.Usage()
		return 2
	}
	if file == "" {
		config, err := os.UserConfigDir()
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		file = filepath.Join(config, "vee", "evidence.json")
	}
	if sync {
		if err := installEvidence(ctx, source, file, now); err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return 130
			}
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	}
	result, status, err := review(ctx, file, goFile, now)
	if ctx.Err() != nil {
		return 130
	}
	if err == nil {
		if format == "json" {
			encoder := json.NewEncoder(stdout)
			encoder.SetIndent("", "  ")
			err = encoder.Encode(result)
		} else {
			err = render(stdout, result)
		}
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return status
}

func render(writer io.Writer, result report) error {
	var text strings.Builder
	if result.Evidence != nil {
		fmt.Fprintf(&text, "Evidence %q (%q), generated %s, %s\n", result.Evidence.Source, result.Evidence.Dataset, result.Evidence.GeneratedAt.Format(time.RFC3339), result.EvidenceID)
		if result.Evidence.DatasetUpdatedAt != nil {
			fmt.Fprintf(&text, "  Provider %q, dataset updated %s\n", result.Evidence.ProviderVersion, result.Evidence.DatasetUpdatedAt.Format(time.RFC3339))
		}
	}
	hasAdvisory := false
	for _, item := range result.Changes {
		fmt.Fprintf(&text, "[%s] %s %q %s %s → %s (%s)\n", item.Result, item.Scanner, item.Path, item.Module, item.Before, item.After, item.Reason)
		for _, advisory := range item.Introduced {
			fmt.Fprintf(&text, "  Newly reported %q %q\n", advisory.ID, advisory.URL)
		}
		for _, advisory := range item.Resolved {
			fmt.Fprintf(&text, "  No longer reported %q %q\n", advisory.ID, advisory.URL)
		}
		if len(item.AfterFindings) > len(item.Introduced) {
			fmt.Fprint(&text, "  Advisories observed at target")
			for _, advisory := range item.AfterFindings {
				fmt.Fprintf(&text, " %q", advisory.ID)
			}
			fmt.Fprintln(&text)
		}
		if check := item.GoRequirements; check != nil {
			hasAdvisory = true
			fmt.Fprintf(&text, "  Upstream Go requirement %s → %s (%s)\n",
				endpointGoVersion(check.Before, item.Before), endpointGoVersion(check.After, item.After), check.Change)
			project := check.Project
			if project == "" {
				project = "Unknown"
			}
			fmt.Fprintf(&text, "  Project Go requirement %s\n", project)
			fmt.Fprintf(&text, "  [%s] Go requirement (advisory) (%s)\n", check.Compatibility, check.Reason)
			if check.Reason == "project_go_too_low" {
				fmt.Fprintf(&text, "  The target module requires Go %s. Review the project's Go directive and build environment before upgrading.\n", check.After.GoVersion)
			}
		}
		if item.AlternativeStatus != "" {
			fmt.Fprintf(&text, "  Alternative %s %s\n", item.AlternativeStatus, item.Suggestion)
		}
	}
	if result.GoEvidenceError != "" {
		fmt.Fprintf(&text, "  Go evidence unavailable: %q\n", result.GoEvidenceError)
	}
	for _, reason := range result.Reasons {
		fmt.Fprintf(&text, "  %q\n", reason)
	}
	if hasAdvisory {
		fmt.Fprintln(&text, "Advisory checks do not affect the decision.")
	}
	fmt.Fprintln(&text, result.Decision)
	_, err := io.WriteString(writer, text.String())
	return err
}
