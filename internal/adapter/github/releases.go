package github

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gkzz/vee/internal/githubrepo"
)

const (
	ReleasePageSize                  = 10
	MaxReleasePages                  = 5
	MaxReleaseTitleBytes             = 4096
	MaxReleaseTagBytes               = 1024
	MaxReleaseBodyBytes              = 1 << 20
	ReleaseReasonPageLimit           = "page_limit"
	ReleaseReasonRepositoryNotPublic = "repository_not_public"
	ReleaseReasonRateLimited         = "rate_limited"
	ReleaseReasonHTTPError           = "http_error"
	ReleaseReasonTimeout             = "timeout"
	ReleaseReasonTransportError      = "transport_error"
	ReleaseReasonResponseTooLarge    = "response_too_large"
	ReleaseReasonInvalidResponse     = "invalid_response"
	ReleaseReasonInvalidPagination   = "invalid_pagination"
)

var ErrInvalidReleaseResponse = errors.New("invalid GitHub release response")

// ReleaseFailureReason maps GitHub lookup failures to stable, non-sensitive
// coverage codes suitable for evidence and review output.
func ReleaseFailureReason(err error) string {
	switch {
	case errors.Is(err, ErrNotPublic):
		return ReleaseReasonRepositoryNotPublic
	case errors.Is(err, ErrRateLimit):
		return ReleaseReasonRateLimited
	case errors.Is(err, ErrTimeout), errors.Is(err, context.DeadlineExceeded):
		return ReleaseReasonTimeout
	case errors.Is(err, ErrResponseTooLarge):
		return ReleaseReasonResponseTooLarge
	case errors.Is(err, ErrInvalidResponse), errors.Is(err, ErrInvalidReleaseResponse), errors.Is(err, githubrepo.ErrInvalidRepository):
		return ReleaseReasonInvalidResponse
	case errors.Is(err, ErrTransport), errors.Is(err, context.Canceled):
		return ReleaseReasonTransportError
	case err != nil:
		return ReleaseReasonHTTPError
	default:
		return ""
	}
}

// Release is an upstream GitHub Release observation. PublishedAt is the
// publication timestamp reported by GitHub, not a Go module proxy timestamp.
type Release struct {
	ID          int64     `json:"id"`
	TagName     string    `json:"tag_name"`
	Name        string    `json:"name"`
	Body        string    `json:"body"`
	PublishedAt time.Time `json:"published_at"`
	Draft       bool      `json:"draft"`
	Prerelease  bool      `json:"prerelease"`
	HTMLURL     string    `json:"html_url"`
}

// Valid checks the release fields and ensures the release URL identifies the
// supplied repository and tag.
func (release Release) Valid(repo githubrepo.Repository) bool {
	if !repo.Valid() || release.ID <= 0 || release.Draft ||
		release.TagName == "" || len(release.TagName) > MaxReleaseTagBytes ||
		len(release.Name) > MaxReleaseTitleBytes ||
		len(release.Body) > MaxReleaseBodyBytes || release.PublishedAt.IsZero() ||
		!utf8.ValidString(release.TagName) || !utf8.ValidString(release.Name) ||
		!utf8.ValidString(release.Body) {
		return false
	}
	parsed, err := url.Parse(release.HTMLURL)
	if err != nil || parsed.Scheme != "https" || parsed.Host != "github.com" ||
		parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return false
	}
	prefix := "/" + repo.FullName() + "/releases/tag/"
	if !strings.HasPrefix(strings.ToLower(parsed.Path), strings.ToLower(prefix)) {
		return false
	}
	return parsed.Path[len(prefix):] == release.TagName
}

// ReleaseList contains all releases observed before the API reported
// exhaustion or a bounded lookup stopped. A partial result may accompany err.
type ReleaseList struct {
	Releases      []Release
	PagesFetched  int
	Complete      bool
	PartialReason string
}

// ListReleases retrieves published releases for a validated public repository.
// Release enumeration is anonymous so a local gh token cannot expose private
// or draft data. The caller must first authorize the destination and confirm
// its public visibility with GetRepository.
func (c *Client) ListReleases(ctx context.Context, repo githubrepo.Repository, repositoryID int64) (ReleaseList, error) {
	if !repo.Valid() || repositoryID <= 0 {
		return ReleaseList{}, githubrepo.ErrInvalidRepository
	}
	if c.mode != Anonymous {
		return ReleaseList{}, ErrAuthMode
	}
	ctx, cancel := context.WithTimeout(ctx, lookupTimeout)
	defer cancel()

	result := ReleaseList{Releases: make([]Release, 0)}
	seen := make(map[int64]struct{})
	for page := 1; page <= MaxReleasePages; page++ {
		query := url.Values{"page": {strconv.Itoa(page)}, "per_page": {strconv.Itoa(ReleasePageSize)}}
		path := "/repos/" + repo.FullName() + "/releases"
		body, headers, err := c.getResponse(ctx, path, query)
		if err != nil {
			result.PartialReason = ReleaseFailureReason(err)
			return result, err
		}
		var releases []struct {
			ID          int64     `json:"id"`
			TagName     string    `json:"tag_name"`
			Name        string    `json:"name"`
			Body        string    `json:"body"`
			PublishedAt time.Time `json:"published_at"`
			Draft       *bool     `json:"draft"`
			Prerelease  *bool     `json:"prerelease"`
			HTMLURL     string    `json:"html_url"`
		}
		if !utf8.Valid(body) || json.Unmarshal(body, &releases) != nil || releases == nil || len(releases) > ReleasePageSize {
			result.PartialReason = ReleaseReasonInvalidResponse
			return result, ErrInvalidReleaseResponse
		}
		validPage := make([]Release, 0, len(releases))
		for _, release := range releases {
			if release.Draft == nil || release.Prerelease == nil {
				result.PartialReason = ReleaseReasonInvalidResponse
				return result, ErrInvalidReleaseResponse
			}
			if *release.Draft {
				continue
			}
			observation := Release{
				ID: release.ID, TagName: release.TagName, Name: release.Name, Body: release.Body,
				PublishedAt: release.PublishedAt, Prerelease: *release.Prerelease, HTMLURL: release.HTMLURL,
			}
			if !observation.Valid(repo) {
				result.PartialReason = ReleaseReasonInvalidResponse
				return result, ErrInvalidReleaseResponse
			}
			validPage = append(validPage, observation)
		}
		result.PagesFetched++
		for _, release := range validPage {
			if _, duplicate := seen[release.ID]; duplicate {
				continue
			}
			seen[release.ID] = struct{}{}
			result.Releases = append(result.Releases, release)
		}
		next, err := nextReleasePage(headers.Values("Link"), repo, repositoryID, page)
		if err != nil {
			result.PartialReason = ReleaseReasonInvalidPagination
			return result, ErrInvalidReleaseResponse
		}
		if !next {
			result.Complete = true
			return result, nil
		}
		if page == MaxReleasePages {
			result.PartialReason = ReleaseReasonPageLimit
			return result, nil
		}
	}
	return result, nil
}

func nextReleasePage(linkHeaders []string, repo githubrepo.Repository, repositoryID int64, currentPage int) (bool, error) {
	if len(linkHeaders) == 0 {
		return false, nil
	}
	nextFound := false
	for _, header := range linkHeaders {
		for _, link := range strings.Split(header, ",") {
			parts := strings.Split(strings.TrimSpace(link), ";")
			if len(parts) < 2 || !strings.HasPrefix(parts[0], "<") || !strings.HasSuffix(parts[0], ">") {
				return false, ErrInvalidReleaseResponse
			}
			target, err := url.Parse(strings.TrimSuffix(strings.TrimPrefix(parts[0], "<"), ">"))
			if err != nil || !target.IsAbs() || target.Opaque != "" {
				return false, ErrInvalidReleaseResponse
			}
			rel := ""
			for _, parameter := range parts[1:] {
				name, value, ok := strings.Cut(strings.TrimSpace(parameter), "=")
				if !ok || name == "" || value == "" {
					return false, ErrInvalidReleaseResponse
				}
				if strings.EqualFold(name, "rel") {
					if rel != "" {
						return false, ErrInvalidReleaseResponse
					}
					if strings.HasPrefix(value, "\"") {
						var quoted bool
						value, quoted = strings.CutSuffix(value[1:], "\"")
						if !quoted {
							return false, ErrInvalidReleaseResponse
						}
					}
					if value == "" || strings.ContainsAny(value, "\"\t") {
						return false, ErrInvalidReleaseResponse
					}
					rel = value
				}
			}
			if !strings.Contains(" "+rel+" ", " next ") {
				continue
			}
			if nextFound {
				return false, ErrInvalidReleaseResponse
			}
			nextFound = true
			validNamePath := strings.EqualFold(target.Path, "/repos/"+repo.FullName()+"/releases")
			validIDPath := target.Path == "/repositories/"+strconv.FormatInt(repositoryID, 10)+"/releases"
			if target.Scheme != "https" || target.Host != "api.github.com" || target.User != nil ||
				target.Fragment != "" || target.RawPath != "" || !(validNamePath || validIDPath) {
				return false, ErrInvalidReleaseResponse
			}
			query, err := url.ParseQuery(target.RawQuery)
			if err != nil {
				return false, ErrInvalidReleaseResponse
			}
			pageValues, pagePresent := query["page"]
			perPageValues, perPagePresent := query["per_page"]
			page, err := strconv.Atoi(query.Get("page"))
			if err != nil || !pagePresent || !perPagePresent || len(pageValues) != 1 || len(perPageValues) != 1 ||
				page != currentPage+1 || query.Get("per_page") != strconv.Itoa(ReleasePageSize) || len(query) != 2 {
				return false, ErrInvalidReleaseResponse
			}
		}
	}
	return nextFound, nil
}
