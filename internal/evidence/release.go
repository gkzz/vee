package evidence

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gkzz/vee/internal/adapter/github"
	"github.com/gkzz/vee/internal/githubrepo"
	"golang.org/x/mod/module"
	"golang.org/x/mod/semver"
)

const (
	MaxReleaseRepositories = 4
	MaxReleaseMappings     = 1024
	maxReleaseMappingBytes = 1 << 20
	maxTagPrefixBytes      = 256
	ReleaseProvider        = "github"
)

type ReleaseMapping struct {
	Module     string `json:"module"`
	Repository string `json:"repository,omitempty"`
	TagPrefix  string `json:"tag_prefix"`
}

type ReleaseListing struct {
	Repository    string           `json:"repository"`
	RepositoryID  int64            `json:"repository_id,omitempty"`
	Provider      string           `json:"provider"`
	Source        string           `json:"source"`
	AcquiredAt    time.Time        `json:"acquired_at"`
	PagesFetched  int              `json:"pages_fetched"`
	Complete      bool             `json:"complete"`
	PartialReason string           `json:"partial_reason,omitempty"`
	Releases      []github.Release `json:"releases"`
}

type ReleaseObservation struct {
	ReleaseMapping
	Listing *ReleaseListing
}

type releaseFile struct {
	Schema       int              `json:"schema"`
	Modules      []ReleaseMapping `json:"modules"`
	Repositories []ReleaseListing `json:"repositories"`
}

type releaseMappingInput struct {
	ReleaseMapping
	TagPrefix *string `json:"tag_prefix"`
}

func (input releaseMappingInput) mapping() (ReleaseMapping, error) {
	if input.TagPrefix == nil {
		return ReleaseMapping{}, fmt.Errorf("tag_prefix is required")
	}
	input.ReleaseMapping.TagPrefix = *input.TagPrefix
	return input.ReleaseMapping, nil
}

type releaseListingInput struct {
	ReleaseListing
	Releases []struct {
		github.Release
		Draft      *bool `json:"draft"`
		Prerelease *bool `json:"prerelease"`
	} `json:"releases"`
}

func (input releaseListingInput) listing() (ReleaseListing, error) {
	if input.Releases == nil {
		return ReleaseListing{}, fmt.Errorf("release listing requires a releases array")
	}
	listing := input.ReleaseListing
	listing.Releases = make([]github.Release, 0, len(input.Releases))
	for _, release := range input.Releases {
		if release.Draft == nil || release.Prerelease == nil {
			return ReleaseListing{}, fmt.Errorf("release draft and prerelease flags are required")
		}
		release.Release.Draft = *release.Draft
		release.Release.Prerelease = *release.Prerelease
		listing.Releases = append(listing.Releases, release.Release)
	}
	return listing, nil
}

func SupportsReleaseUpgrade(name, before, after string) bool {
	return StableReleaseVersion(name, before) && StableReleaseVersion(name, after) &&
		semver.Compare(before, after) < 0
}

func StableReleaseVersion(name, version string) bool {
	return Supported(name, version) && semver.Prerelease(version) == "" && semver.Build(version) == ""
}

func ReadReleaseMappings(path string) (map[string]ReleaseMapping, error) {
	data, err := readBoundedLocalEvidence(path, maxReleaseMappingBytes)
	if err != nil {
		return nil, err
	}
	if !utf8.Valid(data) {
		return nil, fmt.Errorf("release mapping file is not valid UTF-8")
	}
	var input struct {
		Schema   int                   `json:"schema"`
		Mappings []releaseMappingInput `json:"mappings"`
	}
	if err := decodeEvidence(data, &input); err != nil {
		return nil, err
	}
	if input.Schema != 1 || input.Mappings == nil || len(input.Mappings) > MaxReleaseMappings {
		return nil, fmt.Errorf("invalid release mapping header")
	}
	mappings := make(map[string]ReleaseMapping, len(input.Mappings))
	for _, row := range input.Mappings {
		if row.Repository == "" {
			return nil, fmt.Errorf("release mapping for %q requires repository", row.Module)
		}
		mapping, err := row.mapping()
		if err != nil {
			return nil, fmt.Errorf("release mapping for %q: %w", row.Module, err)
		}
		if err := mapping.validate(); err != nil {
			return nil, fmt.Errorf("release mapping for %q: %w", row.Module, err)
		}
		if _, exists := mappings[mapping.Module]; exists {
			return nil, fmt.Errorf("duplicate release mapping for %q", mapping.Module)
		}
		mappings[mapping.Module] = mapping
	}
	return mappings, nil
}

func (mapping ReleaseMapping) validate() error {
	if module.CheckPath(mapping.Module) != nil {
		return fmt.Errorf("invalid module path")
	}
	if mapping.Repository == "" {
		if mapping.TagPrefix != "" {
			return fmt.Errorf("tag prefix requires a repository")
		}
		return nil
	}
	if _, err := githubrepo.Parse(mapping.Repository); err != nil {
		return err
	}
	if len(mapping.TagPrefix) > maxTagPrefixBytes || strings.Contains(mapping.TagPrefix, "..") ||
		strings.ContainsAny(mapping.TagPrefix, "~^:?*[\\") ||
		strings.ContainsFunc(mapping.TagPrefix, func(r rune) bool {
			return !unicode.IsPrint(r) || unicode.IsSpace(r) || r == utf8.RuneError
		}) {
		return fmt.Errorf("invalid release tag prefix")
	}
	return nil
}

func ReleaseSource(repository string) string {
	return "https://api.github.com/repos/" + repository + "/releases"
}

// Validate checks one repository observation before acquisition, storage, or review uses it.
func (listing ReleaseListing) Validate(now time.Time) error {
	repo, err := githubrepo.Parse(listing.Repository)
	if err != nil {
		return err
	}
	if listing.Provider != ReleaseProvider || listing.Source != ReleaseSource(listing.Repository) ||
		listing.AcquiredAt.IsZero() || listing.AcquiredAt.After(now) {
		return fmt.Errorf("invalid release listing provenance")
	}
	if _, err := listing.AcquiredAt.MarshalJSON(); err != nil {
		return fmt.Errorf("invalid release acquisition timestamp")
	}
	if listing.RepositoryID < 0 || listing.PagesFetched < 0 || listing.PagesFetched > github.MaxReleasePages ||
		listing.Releases == nil || len(listing.Releases) > listing.PagesFetched*github.ReleasePageSize ||
		(listing.RepositoryID == 0 && listing.PagesFetched > 0) {
		return fmt.Errorf("invalid release page coverage")
	}
	if listing.Complete {
		if listing.PagesFetched == 0 || listing.PartialReason != "" {
			return fmt.Errorf("invalid complete release listing")
		}
	} else {
		switch listing.PartialReason {
		case github.ReleaseReasonPageLimit:
			if listing.PagesFetched != github.MaxReleasePages {
				return fmt.Errorf("invalid release page limit coverage")
			}
		case github.ReleaseReasonRepositoryNotPublic:
			if listing.RepositoryID != 0 {
				return fmt.Errorf("invalid public repository coverage")
			}
		case github.ReleaseReasonInvalidPagination:
			if listing.PagesFetched == 0 {
				return fmt.Errorf("invalid release pagination coverage")
			}
		case github.ReleaseReasonRateLimited, github.ReleaseReasonHTTPError, github.ReleaseReasonTimeout, github.ReleaseReasonTransportError, github.ReleaseReasonResponseTooLarge, github.ReleaseReasonInvalidResponse:
		default:
			return fmt.Errorf("invalid partial release reason")
		}
	}

	seen := make(map[int64]bool, len(listing.Releases))
	var size int
	for _, release := range listing.Releases {
		if !release.Valid(repo) || seen[release.ID] {
			return fmt.Errorf("invalid or duplicate release")
		}
		if release.PublishedAt.After(listing.AcquiredAt) {
			return fmt.Errorf("release published_at is after acquired_at")
		}
		seen[release.ID] = true
		size += len(release.TagName) + len(release.Name) + len(release.Body) + len(release.HTMLURL)
	}
	if size > listing.PagesFetched*github.MaxReleaseBodyBytes {
		return fmt.Errorf("release listing exceeds observed page size limit")
	}
	return nil
}

func (input releaseFile) observations(now time.Time) (map[string]ReleaseObservation, error) {
	if input.Schema != 1 || input.Modules == nil || input.Repositories == nil ||
		len(input.Modules) > MaxReleaseMappings || len(input.Repositories) > MaxReleaseRepositories {
		return nil, fmt.Errorf("invalid release evidence header")
	}
	repositories := make(map[string]*ReleaseListing, len(input.Repositories))
	for i := range input.Repositories {
		listing := &input.Repositories[i]
		if err := listing.Validate(now); err != nil {
			return nil, fmt.Errorf("release evidence for %q: %w", listing.Repository, err)
		}
		key := strings.ToLower(listing.Repository)
		if repositories[key] != nil {
			return nil, fmt.Errorf("duplicate release repository %q", listing.Repository)
		}
		repositories[key] = listing
	}
	used := make(map[string]bool, len(repositories))
	observations := make(map[string]ReleaseObservation, len(input.Modules))
	for _, mapping := range input.Modules {
		if err := mapping.validate(); err != nil {
			return nil, fmt.Errorf("release evidence for %q: %w", mapping.Module, err)
		}
		if _, exists := observations[mapping.Module]; exists {
			return nil, fmt.Errorf("duplicate release evidence for %q", mapping.Module)
		}
		key := strings.ToLower(mapping.Repository)
		listing := repositories[key]
		if mapping.Repository != "" {
			if listing == nil || listing.Repository != mapping.Repository {
				return nil, fmt.Errorf("missing matching release repository for %q", mapping.Module)
			}
			used[key] = true
		}
		observations[mapping.Module] = ReleaseObservation{ReleaseMapping: mapping, Listing: listing}
	}
	if len(used) != len(repositories) {
		return nil, fmt.Errorf("unreferenced release repository")
	}
	return observations, nil
}

func WriteReleases(ctx context.Context, path string, mappings []ReleaseMapping, listings []ReleaseListing, now time.Time) error {
	input := releaseFile{Schema: 1, Modules: mappings, Repositories: listings}
	if input.Modules == nil {
		input.Modules = []ReleaseMapping{}
	}
	if input.Repositories == nil {
		input.Repositories = []ReleaseListing{}
	}
	if _, err := input.observations(now); err != nil {
		return err
	}
	var data bytes.Buffer
	encoder := json.NewEncoder(&data)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(input); err != nil {
		return err
	}
	if data.Len() > maxLocalEvidenceBytes {
		return fmt.Errorf("release evidence exceeds %d bytes", maxLocalEvidenceBytes)
	}
	return writeAtomic(ctx, path, data.Bytes())
}

func ReadReleases(path string, now time.Time) (map[string]ReleaseObservation, error) {
	data, err := readLocalEvidence(path)
	if err != nil {
		return nil, err
	}
	if !utf8.Valid(data) {
		return nil, fmt.Errorf("release evidence is not valid UTF-8")
	}
	var input struct {
		Schema       int                   `json:"schema"`
		Modules      []releaseMappingInput `json:"modules"`
		Repositories []releaseListingInput `json:"repositories"`
	}
	if err := decodeEvidence(data, &input); err != nil {
		return nil, err
	}
	if input.Modules == nil || input.Repositories == nil ||
		len(input.Modules) > MaxReleaseMappings || len(input.Repositories) > MaxReleaseRepositories {
		return nil, fmt.Errorf("invalid release evidence header")
	}
	file := releaseFile{
		Schema: input.Schema, Modules: make([]ReleaseMapping, 0, len(input.Modules)),
		Repositories: make([]ReleaseListing, 0, len(input.Repositories)),
	}
	for _, row := range input.Modules {
		mapping, err := row.mapping()
		if err != nil {
			return nil, fmt.Errorf("release evidence for %q: %w", row.Module, err)
		}
		file.Modules = append(file.Modules, mapping)
	}
	for _, row := range input.Repositories {
		listing, err := row.listing()
		if err != nil {
			return nil, fmt.Errorf("release evidence for %q: %w", row.Repository, err)
		}
		file.Repositories = append(file.Repositories, listing)
	}
	return file.observations(now)
}
