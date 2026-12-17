package review

import (
	"fmt"
	"io"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/gkzz/vee/internal/adapter/github"
	"github.com/gkzz/vee/internal/evidence"
	"golang.org/x/mod/semver"
)

type ReleaseNotesReview struct {
	Releases      []ReleaseNote `json:"releases"`
	Coverage      string        `json:"coverage"`
	Repository    string        `json:"repository,omitempty"`
	Provider      string        `json:"provider,omitempty"`
	Source        string        `json:"source,omitempty"`
	PartialReason string        `json:"partial_reason,omitempty"`
	AcquiredAt    *time.Time    `json:"acquired_at,omitempty"`
	PagesFetched  int           `json:"pages_fetched"`
	Complete      bool          `json:"complete"`
}

type ReleaseNote struct {
	ID            int64     `json:"id"`
	Version       string    `json:"version"`
	Title         string    `json:"title,omitempty"`
	Body          string    `json:"body,omitempty"`
	BodyStatus    string    `json:"body_status"`
	BodyTruncated bool      `json:"body_truncated"`
	PublishedAt   time.Time `json:"published_at"`
	URL           string    `json:"html_url"`
}

func loadReleaseNotes(result *Report, file string, now time.Time) map[string]evidence.ReleaseObservation {
	if file == "" || len(result.Changes) == 0 {
		return nil
	}
	observations, err := evidence.ReadReleases(file, now)
	if err != nil {
		result.ReleaseEvidenceError = err.Error()
	}
	return observations
}

func evaluateReleaseNotes(item *Change, observations map[string]evidence.ReleaseObservation, invalidEvidence bool) {
	check := &item.ReleaseNotes
	check.Releases = []ReleaseNote{}
	check.Coverage = "evidence_missing"
	if item.VersionMetadata.Reason == "unsupported_target" || !evidence.SupportsReleaseUpgrade(item.Module, item.Before, item.After) {
		check.Coverage = "unsupported_upgrade"
		return
	}
	if invalidEvidence {
		check.Coverage = "evidence_unavailable"
		return
	}
	observation, found := observations[item.Module]
	if !found {
		return
	}
	if observation.Repository == "" {
		check.Coverage = "repository_mapping_missing"
		return
	}
	check.Repository = observation.Repository
	listing := observation.Listing
	check.AcquiredAt = &listing.AcquiredAt
	check.PagesFetched = listing.PagesFetched
	check.Complete = listing.Complete
	check.PartialReason = listing.PartialReason
	check.Provider = listing.Provider
	check.Source = listing.Source

	check.Releases = releaseNotesInRange(item.Module, item.Before, item.After, observation.TagPrefix, listing.Releases)
	if !listing.Complete {
		check.Coverage = "partial_listing"
		return
	}
	if len(check.Releases) == 0 {
		check.Coverage = "no_release_in_range"
		return
	}
	for _, release := range check.Releases {
		if release.Version == item.After {
			check.Coverage = "listing_complete_target_found"
			return
		}
	}
	check.Coverage = "target_release_missing"
}

func releaseNotesInRange(name, before, after, prefix string, releases []github.Release) []ReleaseNote {
	byVersion := make(map[string]github.Release)
	for _, release := range releases {
		if release.Draft || release.Prerelease || !strings.HasPrefix(release.TagName, prefix) {
			continue
		}
		version := strings.TrimPrefix(release.TagName, prefix)
		if !evidence.StableReleaseVersion(name, version) ||
			semver.Compare(version, before) <= 0 || semver.Compare(version, after) > 0 {
			continue
		}
		current, duplicate := byVersion[version]
		if !duplicate || release.ID < current.ID {
			byVersion[version] = release
		}
	}

	versions := make([]string, 0, len(byVersion))
	for version := range byVersion {
		versions = append(versions, version)
	}
	slices.SortFunc(versions, func(a, b string) int {
		if order := semver.Compare(a, b); order != 0 {
			return order
		}
		return strings.Compare(a, b)
	})

	result := make([]ReleaseNote, 0, len(versions))
	for _, version := range versions {
		release := byVersion[version]
		body, bodyTruncated := safeReleaseTextWithStatus(release.Body)
		bodyStatus := "available"
		if body == "" {
			bodyStatus = "release_body_missing"
		}
		result = append(result, ReleaseNote{
			ID: release.ID, Version: version, Title: safeReleaseText(release.Name), Body: body,
			BodyStatus: bodyStatus, BodyTruncated: bodyTruncated, PublishedAt: release.PublishedAt, URL: release.HTMLURL,
		})
	}
	return result
}

func safeReleaseText(raw string) string {
	text, _ := safeReleaseTextWithStatus(raw)
	return text
}

func safeReleaseTextWithStatus(raw string) (string, bool) {
	const limit = 500
	var output strings.Builder
	count := 0
	pendingSpace := false
	for _, r := range raw {
		switch {
		case unicode.IsSpace(r):
			pendingSpace = count > 0
			continue
		case !unicode.IsPrint(r):
			continue
		}
		// Count whitespace only once another printable character follows it.
		if pendingSpace && count < limit {
			output.WriteByte(' ')
			count++
		}
		if count == limit {
			return output.String() + "…", true
		}
		output.WriteRune(r)
		count++
		pendingSpace = false
	}
	return output.String(), false
}

func printReleaseNotes(writer io.Writer, check ReleaseNotesReview) {
	if check.Coverage == "listing_complete_target_found" {
		fmt.Fprint(writer, "  Release notes (GitHub listing complete; target release found)")
	} else {
		fmt.Fprintf(writer, "  Release notes (%s)", check.Coverage)
	}
	if check.Repository != "" {
		fmt.Fprintf(writer, " from %s", check.Repository)
	}
	fmt.Fprintln(writer)
	if check.Provider != "" || check.Source != "" {
		fmt.Fprintf(writer, "  Release source %s %s\n", check.Provider, safeReleaseURL(check.Source))
	}
	if check.AcquiredAt != nil {
		fmt.Fprintf(writer, "  Release evidence acquired %s, pages fetched %d\n", check.AcquiredAt.Format(time.RFC3339Nano), check.PagesFetched)
	}
	for _, release := range check.Releases {
		title := safeReleaseText(release.Title)
		if title == "" {
			title = release.Version
		}
		fmt.Fprintf(writer, "  %s — %s, published %s\n", release.Version, title, release.PublishedAt.Format(time.RFC3339))
		if release.BodyStatus == "release_body_missing" {
			fmt.Fprintln(writer, "    Release body unavailable")
		} else if body := safeReleaseText(release.Body); body != "" {
			fmt.Fprintf(writer, "    %s\n", body)
			if release.BodyTruncated {
				fmt.Fprintln(writer, "    Release body truncated after 500 characters")
			}
		}
		fmt.Fprintf(writer, "    Upstream release: %s\n", safeReleaseURL(release.URL))
	}
	if check.PartialReason != "" {
		fmt.Fprintf(writer, "  Release listing incomplete: %s\n", check.PartialReason)
	}
}

func safeReleaseURL(value string) string {
	const maxURLLength = 2048
	if value == "" || len(value) > maxURLLength {
		return "[link omitted]"
	}
	for _, r := range value {
		if !unicode.IsPrint(r) || unicode.IsSpace(r) {
			return "[link omitted]"
		}
	}
	return value
}
