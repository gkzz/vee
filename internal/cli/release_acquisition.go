package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/gkzz/vee/internal/adapter/github"
	"github.com/gkzz/vee/internal/diff"
	"github.com/gkzz/vee/internal/evidence"
	"github.com/gkzz/vee/internal/githubrepo"
	"github.com/gkzz/vee/internal/staged"
)

const releaseNetworkLimit = 30 * time.Second

type releaseClient interface {
	GetRepository(context.Context, githubrepo.Repository) (github.Repository, error)
	ListReleases(context.Context, githubrepo.Repository, int64) (github.ReleaseList, error)
}

func runReleaseAcquisition(ctx context.Context, args []string, stderr io.Writer, client releaseClient, clock func() time.Time) int {
	flags := flag.NewFlagSet("evidence release", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { fmt.Fprintln(stderr, usage) }
	fromStaged := flags.Bool("staged", false, "collect for staged changes")
	destination := flags.String("out", "", "output evidence file")
	mapping := flags.String("mapping", "", "trusted local release mapping file")
	allowed := allowModuleFlag(flags)
	if err := flags.Parse(args); err == flag.ErrHelp {
		return 0
	} else if err != nil {
		return 2
	}
	if !*fromStaged || *destination == "" || *mapping == "" || len(allowed) == 0 || flags.NArg() != 0 {
		flags.Usage()
		return 2
	}
	complete, err := acquireReleases(ctx, client, clock, *mapping, *destination, allowed, stderr)
	if ctx.Err() != nil {
		return 130
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
	}
	if err != nil || !complete {
		return 1
	}
	return 0
}

func acquireReleases(ctx context.Context, client releaseClient, clock func() time.Time, mappingFile, destination string, allowed map[string]bool, stderr io.Writer) (bool, error) {
	changes, err := staged.ReadChanges(ctx)
	if err != nil {
		return false, err
	}
	destination, err = changes.EvidenceDestination(destination)
	if err != nil {
		return false, err
	}
	mappingInfo, err := os.Stat(mappingFile)
	if err != nil {
		return false, fmt.Errorf("read release mappings: %w", err)
	}
	if outputInfo, err := os.Stat(destination); err == nil && os.SameFile(mappingInfo, outputInfo) {
		return false, fmt.Errorf("release evidence destination must differ from the mapping file")
	}
	mappings, err := evidence.ReadReleaseMappings(mappingFile)
	if err != nil {
		return false, fmt.Errorf("read release mappings: %w", err)
	}

	targets, complete := acquisitionTargets(changes, allowed, os.Getenv("GOPRIVATE"), stderr, "Release notes", false, true,
		func(change diff.RequirementChange) bool {
			return evidence.SupportsReleaseUpgrade(change.Module, change.Before, change.After)
		})
	if len(targets) > evidence.MaxReleaseMappings {
		return false, fmt.Errorf("release acquisition exceeds the limit of %d mapped modules", evidence.MaxReleaseMappings)
	}

	repositories := make(map[string]githubrepo.Repository)
	bindings := make([]evidence.ReleaseMapping, 0, len(targets))
	for _, target := range targets {
		mapping, ok := mappings[target.Module]
		if !ok {
			fmt.Fprintf(stderr, "Release notes for %q: repository mapping missing\n", target.Module)
			bindings = append(bindings, evidence.ReleaseMapping{Module: target.Module})
			complete = false
			continue
		}
		key := strings.ToLower(mapping.Repository)
		if _, exists := repositories[key]; !exists {
			// ReadReleaseMappings validated the identifier before staging any requests.
			repositories[key], _ = githubrepo.Parse(mapping.Repository)
		}
		bindings = append(bindings, mapping)
	}
	if len(repositories) > evidence.MaxReleaseRepositories {
		return false, fmt.Errorf("release acquisition requires %d repository lookups, exceeding the limit of %d", len(repositories), evidence.MaxReleaseRepositories)
	}

	network, cancel := context.WithTimeout(ctx, releaseNetworkLimit)
	defer cancel()
	listings := make([]evidence.ReleaseListing, 0, len(repositories))
	listed := make(map[string]string, len(repositories))
	for i, binding := range bindings {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		if binding.Repository == "" {
			continue
		}
		key := strings.ToLower(binding.Repository)
		name, ok := listed[key]
		if !ok {
			listing, err := observeReleaseListing(network, client, repositories[key], clock)
			listings = append(listings, listing)
			name = listing.Repository
			listed[key] = name
			if !listing.Complete {
				complete = false
				fmt.Fprintf(stderr, "Release notes for %q: %s", name, listing.PartialReason)
				if err != nil {
					fmt.Fprintf(stderr, " (%q)", err.Error())
				}
				fmt.Fprintln(stderr)
			}
		}
		bindings[i].Repository = name
	}
	cancel()
	if issue := changes.RevalidationIssue(); issue != "" {
		return false, fmt.Errorf("release acquisition: %s", issue)
	}
	return complete, evidence.WriteReleases(ctx, destination, bindings, listings, clock().UTC())
}

func observeReleaseListing(ctx context.Context, client releaseClient, repo githubrepo.Repository, clock func() time.Time) (evidence.ReleaseListing, error) {
	listing := evidence.ReleaseListing{
		Repository: repo.FullName(), Provider: evidence.ReleaseProvider,
		Releases: []github.Release{},
	}
	var err error
	if ctx.Err() != nil {
		err = ctx.Err()
	} else {
		var metadata github.Repository
		metadata, err = client.GetRepository(ctx, repo)
		if err == nil {
			listing.RepositoryID, listing.Repository = metadata.ID, metadata.FullName
			canonical, _ := githubrepo.Parse(metadata.FullName)
			var result github.ReleaseList
			result, err = client.ListReleases(ctx, canonical, metadata.ID)
			listing.PagesFetched, listing.Complete, listing.PartialReason = result.PagesFetched, result.Complete, result.PartialReason
			if result.Releases != nil {
				listing.Releases = result.Releases
			}
		}
	}
	if err != nil && listing.PartialReason == "" {
		listing.PartialReason = github.ReleaseFailureReason(err)
	}
	listing.Source = evidence.ReleaseSource(listing.Repository)
	listing.AcquiredAt = clock().UTC()
	if validationErr := listing.Validate(listing.AcquiredAt); validationErr != nil {
		listing.PagesFetched = 0
		listing.Complete = false
		listing.PartialReason = github.ReleaseReasonInvalidResponse
		listing.Releases = []github.Release{}
		return listing, validationErr
	}
	return listing, err
}
