package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gkzz/vee/internal/githubrepo"
)

const testRepositoryID = 1234

func releaseFixture(id int64, tag string, draft, prerelease bool) Release {
	return Release{
		ID: id, TagName: tag, Name: "Release " + tag, Body: "notes",
		PublishedAt: time.Date(2025, 12, 1, 0, 0, 0, 0, time.UTC),
		Draft:       draft, Prerelease: prerelease,
		HTMLURL: "https://github.com/klauspost/compress/releases/tag/" + url.PathEscape(tag),
	}
}

func TestListReleasesPaginatesAndDeduplicates(t *testing.T) {
	first := releaseFixture(1, "v1.8.2", false, false)
	second := releaseFixture(2, "v1.8.1", false, true)
	draft := releaseFixture(3, "v1.9.0", true, false)
	firstBody, _ := json.Marshal([]Release{first, first, draft})
	secondBody, _ := json.Marshal([]Release{second})
	requests := 0
	client := NewClient(Anonymous, "")
	client.http.Transport = clientRoundTripFunc(func(request *http.Request) (*http.Response, error) {
		requests++
		if request.URL.Scheme != "https" || request.URL.Host != "api.github.com" ||
			request.URL.Path != "/repos/klauspost/compress/releases" ||
			request.URL.Query().Get("per_page") != "10" {
			t.Errorf("request URL = %s, unexpected fixed endpoint or page size", request.URL)
		}
		if request.Header.Get("Authorization") != "" {
			t.Error("anonymous release request included authorization")
		}
		if request.URL.Query().Get("page") == "1" {
			return clientResponse(http.StatusOK, http.Header{"Link": {"<https://api.github.com/repositories/1234/releases?per_page=10&page=2>; rel=\"next\""}}, string(firstBody)), nil
		}
		return clientResponse(http.StatusOK, nil, string(secondBody)), nil
	})

	got, err := client.ListReleases(context.Background(), githubrepo.Repository{Owner: "klauspost", Name: "compress"}, testRepositoryID)
	if err != nil {
		t.Fatalf("ListReleases() error = %v", err)
	}
	if !got.Complete || got.PagesFetched != 2 || requests != 2 || len(got.Releases) != 2 {
		t.Fatalf("ListReleases() result = %#v, requests %d", got, requests)
	}
	if got.Releases[0].TagName != "v1.8.2" || got.Releases[1].TagName != "v1.8.1" || !got.Releases[1].Prerelease {
		t.Errorf("releases = %#v, want stable API order and prerelease data", got.Releases)
	}
}

func TestListReleasesStopsAtPageLimit(t *testing.T) {
	body, _ := json.Marshal([]Release{releaseFixture(1, "v1.0.0", false, false)})
	requests := 0
	client := NewClient(Anonymous, "")
	client.http.Transport = clientRoundTripFunc(func(request *http.Request) (*http.Response, error) {
		requests++
		next := requests + 1
		link := fmt.Sprintf("<https://api.github.com/repos/klauspost/compress/releases?page=%d&per_page=10>; rel=\"next\"", next)
		return clientResponse(http.StatusOK, http.Header{"Link": {link}}, string(body)), nil
	})

	got, err := client.ListReleases(context.Background(), githubrepo.Repository{Owner: "klauspost", Name: "compress"}, testRepositoryID)
	if err != nil {
		t.Fatalf("ListReleases() error = %v", err)
	}
	if got.Complete || got.PartialReason != ReleaseReasonPageLimit || got.PagesFetched != MaxReleasePages || requests != MaxReleasePages {
		t.Errorf("ListReleases() result = %#v, requests %d", got, requests)
	}
}

func TestListReleasesRejectsUnsafePaginationAndMalformedRecords(t *testing.T) {
	tests := []struct {
		name string
		link string
		body string
	}{
		{name: "external host", link: "<https://example.invalid/repos/klauspost/compress/releases?page=2&per_page=10>; rel=\"next\"", body: "[]"},
		{name: "wrong repository id", link: "<https://api.github.com/repositories/999/releases?page=2&per_page=10>; rel=\"next\"", body: "[]"},
		{name: "skipped page", link: "<https://api.github.com/repos/klauspost/compress/releases?page=3&per_page=10>; rel=\"next\"", body: "[]"},
		{name: "malformed relation", link: "<https://api.github.com/repos/klauspost/compress/releases?page=2&per_page=10>; rel=\"next", body: "[]"},
		{name: "malformed query", link: "<https://api.github.com/repos/klauspost/compress/releases?page=2&per_page=10&bad=%ZZ>; rel=\"next\"", body: "[]"},
		{name: "duplicate next", link: "<https://api.github.com/repos/klauspost/compress/releases?page=2&per_page=10>; rel=\"next\", <https://api.github.com/repositories/1234/releases?page=2&per_page=10>; rel=\"next\"", body: "[]"},
		{name: "invalid release URL", body: `[ {"id":1,"tag_name":"v1.0.0","name":"x","body":"y","published_at":"2025-12-01T00:00:00Z","draft":false,"prerelease":false,"html_url":"https://example.invalid/"} ]`},
		{name: "invalid JSON", body: "{"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			client := NewClient(Anonymous, "")
			client.http.Transport = clientRoundTripFunc(func(*http.Request) (*http.Response, error) {
				headers := make(http.Header)
				if test.link != "" {
					headers.Set("Link", test.link)
				}
				return clientResponse(http.StatusOK, headers, test.body), nil
			})
			got, err := client.ListReleases(context.Background(), githubrepo.Repository{Owner: "klauspost", Name: "compress"}, testRepositoryID)
			wantReason := ReleaseReasonInvalidResponse
			if test.link != "" {
				wantReason = ReleaseReasonInvalidPagination
			}
			if !errors.Is(err, ErrInvalidReleaseResponse) || got.Complete || got.PartialReason != wantReason {
				t.Fatalf("ListReleases() = %#v, %v, want incomplete invalid response", got, err)
			}
		})
	}
}

func TestListReleasesRetainsEarlierPagesOnHTTPFailure(t *testing.T) {
	body, _ := json.Marshal([]Release{releaseFixture(1, "v1.0.0", false, false)})
	client := NewClient(Anonymous, "")
	client.http.Transport = clientRoundTripFunc(func(request *http.Request) (*http.Response, error) {
		if request.URL.Query().Get("page") == "1" {
			return clientResponse(http.StatusOK, http.Header{"Link": {"<https://api.github.com/repos/klauspost/compress/releases?page=2&per_page=10>; rel=\"next\""}}, string(body)), nil
		}
		return clientResponse(http.StatusTooManyRequests, nil, "private upstream detail"), nil
	})

	got, err := client.ListReleases(context.Background(), githubrepo.Repository{Owner: "klauspost", Name: "compress"}, testRepositoryID)
	if !errors.Is(err, ErrRateLimit) || got.Complete || got.PagesFetched != 1 || len(got.Releases) != 1 ||
		got.PartialReason != ReleaseReasonRateLimited || strings.Contains(err.Error(), "private upstream detail") {
		t.Errorf("ListReleases() = %#v, %v, want safe partial rate-limit result", got, err)
	}
}

func TestListReleasesDiscardsMalformedPageAndRetainsRecordsForBadPagination(t *testing.T) {
	repo := githubrepo.Repository{Owner: "klauspost", Name: "compress"}
	valid := releaseFixture(1, "v1.0.0", false, false)
	invalid := valid
	invalid.ID = 2
	invalid.HTMLURL = "https://example.invalid/"
	malformedBody, _ := json.Marshal([]Release{valid, invalid})
	client := NewClient(Anonymous, "")
	client.http.Transport = clientRoundTripFunc(func(*http.Request) (*http.Response, error) {
		return clientResponse(http.StatusOK, nil, string(malformedBody)), nil
	})
	got, err := client.ListReleases(context.Background(), repo, testRepositoryID)
	if !errors.Is(err, ErrInvalidReleaseResponse) || got.PagesFetched != 0 || len(got.Releases) != 0 {
		t.Errorf("malformed page result = %#v, %v, want page discarded atomically", got, err)
	}

	body, _ := json.Marshal([]Release{valid})
	client.http.Transport = clientRoundTripFunc(func(*http.Request) (*http.Response, error) {
		return clientResponse(http.StatusOK, http.Header{"Link": {"<https://example.invalid/releases?page=2&per_page=10>; rel=\"next\""}}, string(body)), nil
	})
	got, err = client.ListReleases(context.Background(), repo, testRepositoryID)
	if !errors.Is(err, ErrInvalidReleaseResponse) || got.PagesFetched != 1 || len(got.Releases) != 1 ||
		got.PartialReason != ReleaseReasonInvalidPagination {
		t.Errorf("bad pagination result = %#v, %v, want validated page retained", got, err)
	}
}

func TestListReleasesRejectsPageLargerThanRequested(t *testing.T) {
	page := make([]Release, ReleasePageSize+1)
	for index := range page {
		page[index] = releaseFixture(int64(index+1), fmt.Sprintf("v1.0.%d", index), false, false)
	}
	body, _ := json.Marshal(page)
	client := NewClient(Anonymous, "")
	client.http.Transport = clientRoundTripFunc(func(*http.Request) (*http.Response, error) {
		return clientResponse(http.StatusOK, nil, string(body)), nil
	})
	got, err := client.ListReleases(context.Background(), githubrepo.Repository{Owner: "klauspost", Name: "compress"}, testRepositoryID)
	if !errors.Is(err, ErrInvalidReleaseResponse) || got.PagesFetched != 0 || len(got.Releases) != 0 ||
		got.PartialReason != ReleaseReasonInvalidResponse {
		t.Errorf("oversized page result = %#v, %v, want invalid page rejected", got, err)
	}
}

func TestReleaseFailureReasonUsesStableCodes(t *testing.T) {
	for _, test := range []struct {
		err  error
		want string
	}{
		{err: ErrNotPublic, want: ReleaseReasonRepositoryNotPublic},
		{err: ErrRateLimit, want: ReleaseReasonRateLimited},
		{err: ErrTimeout, want: ReleaseReasonTimeout},
		{err: ErrTransport, want: ReleaseReasonTransportError},
		{err: ErrResponseTooLarge, want: ReleaseReasonResponseTooLarge},
		{err: ErrInvalidReleaseResponse, want: ReleaseReasonInvalidResponse},
		{err: ErrInvalidResponse, want: ReleaseReasonInvalidResponse},
		{err: errors.New("HTTP failure"), want: ReleaseReasonHTTPError},
	} {
		if got := ReleaseFailureReason(test.err); got != test.want {
			t.Errorf("ReleaseFailureReason(%v) = %q, want %q", test.err, got, test.want)
		}
	}
}

func TestListReleasesRejectsAuthenticatedModeAndInvalidIdentity(t *testing.T) {
	for _, test := range []struct {
		name string
		mode AuthMode
		repo githubrepo.Repository
		id   int64
		want error
	}{
		{name: "authenticated", mode: Authenticated, repo: githubrepo.Repository{Owner: "klauspost", Name: "compress"}, id: testRepositoryID, want: ErrAuthMode},
		{name: "invalid repository", mode: Anonymous, repo: githubrepo.Repository{Owner: "bad/owner", Name: "compress"}, id: testRepositoryID, want: githubrepo.ErrInvalidRepository},
		{name: "missing repository id", mode: Anonymous, repo: githubrepo.Repository{Owner: "klauspost", Name: "compress"}, id: 0, want: githubrepo.ErrInvalidRepository},
	} {
		t.Run(test.name, func(t *testing.T) {
			client := NewClient(test.mode, "")
			client.http.Transport = clientRoundTripFunc(func(*http.Request) (*http.Response, error) {
				t.Fatal("unexpected API request")
				return nil, io.EOF
			})
			_, err := client.ListReleases(context.Background(), test.repo, test.id)
			if !errors.Is(err, test.want) {
				t.Errorf("ListReleases() error = %v, want %v", err, test.want)
			}
		})
	}
}

func TestReleaseValidEnforcesMetadataBoundsAndTagURL(t *testing.T) {
	repo := githubrepo.Repository{Owner: "klauspost", Name: "compress"}
	valid := releaseFixture(1, "v1.0.0", false, false)
	if !valid.Valid(repo) {
		t.Fatal("valid release rejected")
	}
	for name, mutate := range map[string]func(*Release){
		"draft":               func(r *Release) { r.Draft = true },
		"missing publication": func(r *Release) { r.PublishedAt = time.Time{} },
		"tag mismatch":        func(r *Release) { r.HTMLURL = "https://github.com/klauspost/compress/releases/tag/v2.0.0" },
		"oversized body":      func(r *Release) { r.Body = strings.Repeat("x", MaxReleaseBodyBytes+1) },
		"invalid UTF-8":       func(r *Release) { r.Body = string([]byte{0xff}) },
	} {
		t.Run(name, func(t *testing.T) {
			got := valid
			mutate(&got)
			if got.Valid(repo) {
				t.Error("invalid release accepted")
			}
		})
	}
}
