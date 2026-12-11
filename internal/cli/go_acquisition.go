package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"time"
	"unicode/utf8"

	"github.com/gkzz/vee/internal/evidence"
	"github.com/gkzz/vee/internal/staged"
	"golang.org/x/mod/module"
)

const (
	goModuleProxy  = "https://proxy.golang.org"
	maxGoRequests  = 64
	maxGoModBytes  = 64 << 10
	goRequestLimit = 5 * time.Second
	goNetworkLimit = 30 * time.Second
)

func runGoAcquisition(ctx context.Context, args []string, stderr io.Writer, now time.Time, transport http.RoundTripper) int {
	flags := flag.NewFlagSet("evidence go", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { fmt.Fprintln(stderr, usage) }
	fromStaged := flags.Bool("staged", false, "collect for staged changes")
	destination := flags.String("out", "", "output Go requirement evidence file")
	allowed := make(map[string]bool)
	flags.Func("allow-module", "authorize a public module path (repeatable)", func(name string) error {
		if err := module.CheckPath(name); err != nil {
			return err
		}
		allowed[name] = true
		return nil
	})
	if err := flags.Parse(args); err == flag.ErrHelp {
		return 0
	} else if err != nil {
		return 2
	}
	if !*fromStaged || *destination == "" || len(allowed) == 0 || flags.NArg() != 0 {
		flags.Usage()
		return 2
	}
	complete, err := acquireStagedGoRequirements(ctx, allowed, *destination, stderr, now.UTC(), transport)
	switch {
	case err != nil:
		if ctx.Err() != nil {
			return 130
		}
		fmt.Fprintln(stderr, err)
		return 1
	case !complete:
		return 1
	default:
		return 0
	}
}

func acquireStagedGoRequirements(ctx context.Context, allowed map[string]bool, destination string, stderr io.Writer, now time.Time, transport http.RoundTripper) (bool, error) {
	changes, err := staged.ReadChanges(ctx)
	if err != nil {
		return false, err
	}
	destination, err = changes.EvidenceDestination(destination)
	if err != nil {
		return false, err
	}
	targets, complete := goAcquisitionTargets(changes, allowed, os.Getenv("GOPRIVATE"), stderr)
	if len(targets) > maxGoRequests {
		return false, fmt.Errorf("Go evidence acquisition requires %d requests, exceeding the limit of %d", len(targets), maxGoRequests)
	}

	if transport == nil {
		dialer := &net.Dialer{Timeout: goRequestLimit}
		transport = &http.Transport{
			DialContext:            dialer.DialContext,
			TLSHandshakeTimeout:    goRequestLimit,
			DisableKeepAlives:      true,
			DisableCompression:     true,
			MaxResponseHeaderBytes: 64 << 10,
		}
	}
	client := &http.Client{
		Transport: transport,
		Timeout:   goRequestLimit,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	network, cancel := context.WithTimeout(ctx, goNetworkLimit)
	defer cancel()
	var records []evidence.GoModRecord
	for _, target := range targets {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		record, err := fetchGoMod(network, client, target, now)
		if err != nil {
			fmt.Fprintf(stderr, "Go evidence for %q@%q: %q\n", target.Module, target.Version, err.Error())
			complete = false
			continue
		}
		records = append(records, record)
	}
	if issue := changes.RevalidationIssue(); issue != "" {
		return false, fmt.Errorf("Go evidence acquisition: %s", issue)
	}
	return complete, evidence.WriteGoRequirements(ctx, destination, records)
}

func goAcquisitionTargets(changes staged.Changes, allowed map[string]bool, private string, stderr io.Writer) ([]evidence.Coordinate, bool) {
	complete := len(changes.Reasons) == 0
	for _, reason := range changes.Reasons {
		fmt.Fprintf(stderr, "Go evidence staged scope: %q\n", reason)
	}
	var targets []evidence.Coordinate
	seen := make(map[evidence.Coordinate]bool)
	for _, change := range changes.Requirements {
		supported := change.SupportsGoCheck() &&
			(change.Before == "" || evidence.Supported(change.Module, change.Before)) &&
			(change.After == "" || evidence.Supported(change.Module, change.After))
		for _, version := range []string{change.Before, change.After} {
			if version == "" {
				continue
			}
			key := evidence.Coordinate{Module: change.Module, Version: version}
			var reason string
			switch {
			case !supported:
				reason = "unsupported declaration"
			case !allowed[key.Module]:
				reason = "module not authorized"
			case module.MatchPrefixPatterns(private, key.Module):
				reason = "module matches GOPRIVATE"
			}
			if reason != "" {
				complete = false
				fmt.Fprintf(stderr, "Skipped Go evidence for %q@%q in %q: %s\n", key.Module, key.Version, change.Path, reason)
				continue
			}
			if !seen[key] {
				targets = append(targets, key)
				seen[key] = true
			}
		}
	}
	return targets, complete
}

func fetchGoMod(ctx context.Context, client *http.Client, key evidence.Coordinate, now time.Time) (evidence.GoModRecord, error) {
	if err := ctx.Err(); err != nil {
		return evidence.GoModRecord{}, err
	}
	name, err := module.EscapePath(key.Module)
	if err != nil {
		return evidence.GoModRecord{}, err
	}
	version, err := module.EscapeVersion(key.Version)
	if err != nil {
		return evidence.GoModRecord{}, err
	}
	source := goModuleProxy + "/" + name + "/@v/" + version + ".mod"
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, source, nil)
	if err != nil {
		return evidence.GoModRecord{}, err
	}
	response, err := client.Do(request)
	if err != nil {
		return evidence.GoModRecord{}, fmt.Errorf("request failed: %w", err)
	}
	defer response.Body.Close()
	switch response.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound, http.StatusGone:
		return evidence.GoModRecord{}, fmt.Errorf("metadata missing (HTTP %d)", response.StatusCode)
	default:
		return evidence.GoModRecord{}, fmt.Errorf("request failed (HTTP %d)", response.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(response.Body, maxGoModBytes+1))
	if err != nil {
		return evidence.GoModRecord{}, fmt.Errorf("read response: %w", err)
	}
	if len(body) > maxGoModBytes {
		return evidence.GoModRecord{}, fmt.Errorf("response exceeds %d bytes", maxGoModBytes)
	}
	if !utf8.Valid(body) {
		return evidence.GoModRecord{}, fmt.Errorf("response is not valid UTF-8")
	}
	record := evidence.GoModRecord{
		Module: key.Module, Version: key.Version, Source: source, AcquiredAt: now, GoMod: string(body),
	}
	if _, err := record.Validate(now); err != nil {
		return evidence.GoModRecord{}, fmt.Errorf("invalid Go module metadata")
	}
	return record, nil
}
