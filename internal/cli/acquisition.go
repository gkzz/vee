package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gkzz/vee/internal/diff"
	"github.com/gkzz/vee/internal/evidence"
	"github.com/gkzz/vee/internal/staged"
	"golang.org/x/mod/module"
)

const (
	goModuleProxy     = "https://proxy.golang.org"
	maxGoRequests     = 64
	maxProxyBodyBytes = 64 << 10
	goRequestLimit    = 5 * time.Second
	goNetworkLimit    = 30 * time.Second
)

type acquisition[T any] struct {
	command, label string
	includeBefore  bool
	byModule       bool
	collect        func(*proxyAcquisition, evidence.Coordinate, time.Time) (T, string, error)
	write          func(context.Context, string, []T) error
}

func (acq acquisition[T]) run(ctx context.Context, args []string, stderr io.Writer, now time.Time, transport http.RoundTripper) int {
	flags := flag.NewFlagSet("evidence "+acq.command, flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { fmt.Fprintln(stderr, usage) }
	fromStaged := flags.Bool("staged", false, "collect for staged changes")
	destination := flags.String("out", "", "output evidence file")
	allowed := allowModuleFlag(flags)
	if err := flags.Parse(args); err == flag.ErrHelp {
		return 0
	} else if err != nil {
		return 2
	}
	if !*fromStaged || *destination == "" || len(allowed) == 0 || flags.NArg() != 0 {
		flags.Usage()
		return 2
	}
	complete, err := acq.acquire(ctx, allowed, *destination, stderr, now.UTC(), transport)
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

func allowModuleFlag(flags *flag.FlagSet) map[string]bool {
	allowed := make(map[string]bool)
	flags.Func("allow-module", "authorize a public module path (repeatable)", func(name string) error {
		if err := module.CheckPath(name); err != nil {
			return err
		}
		allowed[name] = true
		return nil
	})
	return allowed
}

func (acq acquisition[T]) acquire(ctx context.Context, allowed map[string]bool, destination string, stderr io.Writer, now time.Time, transport http.RoundTripper) (bool, error) {
	changes, err := staged.ReadChanges(ctx)
	if err != nil {
		return false, err
	}
	destination, err = changes.EvidenceDestination(destination)
	if err != nil {
		return false, err
	}
	targets, complete := acquisitionTargets(changes, allowed, os.Getenv("GOPRIVATE"), stderr, acq.label, acq.includeBefore, acq.byModule, nil)
	if len(targets) > maxGoRequests {
		return false, fmt.Errorf("%s acquisition requires at least %d requests, exceeding the limit of %d", acq.label, len(targets), maxGoRequests)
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
	proxy := proxyAcquisition{ctx: network, client: client}
	var records []T
	for _, target := range targets {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		record, issue, err := acq.collect(&proxy, target, now)
		coordinate := fmt.Sprintf("%q", target.Module)
		if target.Version != "" {
			coordinate += fmt.Sprintf("@%q", target.Version)
		}
		if err != nil {
			fmt.Fprintf(stderr, "%s for %s: %q\n", acq.label, coordinate, err.Error())
			complete = false
			continue
		}
		if issue != "" {
			fmt.Fprintf(stderr, "%s for %s: %s\n", acq.label, coordinate, issue)
			complete = false
		}
		records = append(records, record)
	}
	if issue := changes.RevalidationIssue(); issue != "" {
		return false, fmt.Errorf("%s acquisition: %s", acq.label, issue)
	}
	return complete, acq.write(ctx, destination, records)
}

func acquisitionTargets(changes staged.Changes, allowed map[string]bool, private string, stderr io.Writer, label string, includeBefore, byModule bool, eligible func(diff.RequirementChange) bool) ([]evidence.Coordinate, bool) {
	complete := len(changes.Reasons) == 0
	for _, reason := range changes.Reasons {
		fmt.Fprintf(stderr, "%s staged scope: %q\n", label, reason)
	}
	var targets []evidence.Coordinate
	seen := make(map[evidence.Coordinate]bool)
	for _, change := range changes.Requirements {
		if eligible != nil && !eligible(change) {
			fmt.Fprintf(stderr, "Skipped %s for %q in %q: unsupported upgrade\n", label, change.Module, change.Path)
			complete = false
			continue
		}
		supported := change.SupportsGoCheck() &&
			(change.Before == "" || evidence.Supported(change.Module, change.Before)) &&
			(change.After == "" || evidence.Supported(change.Module, change.After))
		versions := []string{change.After}
		if includeBefore {
			versions = []string{change.Before, change.After}
		}
		for _, version := range versions {
			if version == "" {
				continue
			}
			key := evidence.Coordinate{Module: change.Module, Version: version}
			var reason string
			switch {
			case !supported || (byModule && strings.HasSuffix(version, "+incompatible")):
				reason = "unsupported declaration"
			case !allowed[key.Module]:
				reason = "module not authorized"
			case module.MatchPrefixPatterns(private, key.Module):
				reason = "module matches GOPRIVATE"
			}
			if reason != "" {
				complete = false
				fmt.Fprintf(stderr, "Skipped %s for %q@%q in %q: %s\n", label, key.Module, key.Version, change.Path, reason)
				continue
			}
			if byModule {
				key.Version = ""
			}
			if !seen[key] {
				targets = append(targets, key)
				seen[key] = true
			}
		}
	}
	return targets, complete
}

type proxyAcquisition struct {
	ctx      context.Context
	client   *http.Client
	requests int
}

func collectMetadata[T any](extension string, decode func(evidence.Coordinate, string, []byte, time.Time) (T, string, error)) func(*proxyAcquisition, evidence.Coordinate, time.Time) (T, string, error) {
	return func(proxy *proxyAcquisition, key evidence.Coordinate, now time.Time) (T, string, error) {
		source, body, err := proxy.metadata(key, extension)
		if err != nil {
			var empty T
			return empty, "", err
		}
		return decode(key, source, body, now)
	}
}

func (proxy *proxyAcquisition) metadata(key evidence.Coordinate, extension string) (string, []byte, error) {
	version, err := module.EscapeVersion(key.Version)
	if err != nil {
		return "", nil, err
	}
	return proxy.get(key.Module, version+extension)
}

func (proxy *proxyAcquisition) get(name, endpoint string) (string, []byte, error) {
	if err := proxy.ctx.Err(); err != nil {
		return "", nil, err
	}
	if proxy.requests >= maxGoRequests {
		return "", nil, fmt.Errorf("request limit of %d reached", maxGoRequests)
	}
	escaped, err := module.EscapePath(name)
	if err != nil {
		return "", nil, err
	}
	source := goModuleProxy + "/" + escaped + "/@v/" + endpoint
	request, err := http.NewRequestWithContext(proxy.ctx, http.MethodGet, source, nil)
	if err != nil {
		return "", nil, err
	}
	proxy.requests++
	response, err := proxy.client.Do(request)
	if err != nil {
		return "", nil, fmt.Errorf("request failed: %w", err)
	}
	defer response.Body.Close()
	switch response.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound, http.StatusGone:
		return "", nil, fmt.Errorf("metadata missing (HTTP %d)", response.StatusCode)
	default:
		return "", nil, fmt.Errorf("request failed (HTTP %d)", response.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(response.Body, maxProxyBodyBytes+1))
	if err != nil {
		return "", nil, fmt.Errorf("read response: %w", err)
	}
	if len(body) > maxProxyBodyBytes {
		return "", nil, fmt.Errorf("response exceeds %d bytes", maxProxyBodyBytes)
	}
	if response.ContentLength > 0 && int64(len(body)) != response.ContentLength {
		return "", nil, fmt.Errorf("incomplete response body")
	}
	if !utf8.Valid(body) {
		return "", nil, fmt.Errorf("response is not valid UTF-8")
	}
	return source, body, nil
}
