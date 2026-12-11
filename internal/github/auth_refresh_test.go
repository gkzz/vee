package github

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gkzz/vee/internal/githubrepo"
	"github.com/gkzz/vee/internal/testutil"
)

func TestGetRepositoryRefreshesTokenAfterUnauthorizedResponse(t *testing.T) {
	t.Setenv("GH_TOKEN", "")
	t.Setenv("GITHUB_TOKEN", "")
	tokenCalls := filepath.Join(t.TempDir(), "gh-calls")
	payload, err := json.Marshal(struct {
		Marker string `json:"marker"`
		First  string `json:"first"`
		Next   string `json:"next"`
	}{tokenCalls, "expired-token", "fresh-token"})
	if err != nil {
		t.Fatal(err)
	}
	testutil.InstallFakeGH(t, "sequence", string(payload))

	client := NewClient(Authenticated, "")
	requestTokens := make([]string, 0, 2)
	client.http.Transport = clientRoundTripFunc(func(request *http.Request) (*http.Response, error) {
		requestTokens = append(requestTokens, request.Header.Get("Authorization"))
		if len(requestTokens) == 1 {
			return clientResponse(http.StatusUnauthorized, nil, ""), nil
		}
		body, err := os.ReadFile("testdata/repository.json")
		if err != nil {
			return nil, err
		}
		return clientResponse(http.StatusOK, nil, string(body)), nil
	})
	repository := githubrepo.Repository{Owner: "golang", Name: "go"}

	_, err = client.GetRepository(context.Background(), repository)
	if !errors.Is(err, ErrAuthentication) {
		t.Fatalf("first GetRepository() error = %v, want ErrAuthentication", err)
	}
	if got := len(requestTokens); got != 1 {
		t.Fatalf("HTTP requests after first lookup = %d, want 1 without automatic retry", got)
	}
	if _, err := os.Stat(tokenCalls); err != nil {
		t.Fatalf("gh was not called for the first lookup: %v", err)
	}

	got, err := client.GetRepository(context.Background(), repository)
	if err != nil {
		t.Fatalf("second GetRepository() error = %v", err)
	}
	if got.FullName != "golang/go" {
		t.Fatalf("second GetRepository() repository = %q, want golang/go", got.FullName)
	}
	if len(requestTokens) != 2 {
		t.Fatalf("total HTTP requests = %d, want 2", len(requestTokens))
	}
	if !strings.EqualFold(requestTokens[0], "Bearer expired-token") ||
		!strings.EqualFold(requestTokens[1], "Bearer fresh-token") {
		t.Fatalf("request Authorization headers = %q, want expired then refreshed token", requestTokens)
	}

	callCount, err := os.ReadFile(tokenCalls)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(callCount)); got != "2" {
		t.Fatalf("gh token lookup count = %q, want 2", got)
	}
}

func TestLateUnauthorizedResponseDoesNotDiscardNewerToken(t *testing.T) {
	t.Setenv("GH_TOKEN", "")
	t.Setenv("GITHUB_TOKEN", "")
	tokenCalls := filepath.Join(t.TempDir(), "gh-calls")
	payload, err := json.Marshal(struct {
		Marker string `json:"marker"`
		First  string `json:"first"`
		Next   string `json:"next"`
	}{tokenCalls, "expired-token", "fresh-token"})
	if err != nil {
		t.Fatal(err)
	}
	testutil.InstallFakeGH(t, "sequence", string(payload))
	client := NewClient(Authenticated, "")
	oldRequests := make(chan struct{}, 2)
	oldResponses := make(chan *http.Response, 2)
	freshRequests := 0
	client.http.Transport = clientRoundTripFunc(func(request *http.Request) (*http.Response, error) {
		switch request.Header.Get("Authorization") {
		case "Bearer expired-token":
			oldRequests <- struct{}{}
			select {
			case response := <-oldResponses:
				return response, nil
			case <-request.Context().Done():
				return nil, request.Context().Err()
			}
		case "Bearer fresh-token":
			freshRequests++
			body, err := os.ReadFile("testdata/repository.json")
			if err != nil {
				return nil, err
			}
			return clientResponse(http.StatusOK, nil, string(body)), nil
		default:
			return nil, errors.New("unexpected Authorization value")
		}
	})
	repository := githubrepo.Repository{Owner: "golang", Name: "go"}
	results := make(chan error, 2)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for range 2 {
		go func() {
			_, err := client.GetRepository(ctx, repository)
			results <- err
		}()
	}
	for range 2 {
		select {
		case <-oldRequests:
		case <-time.After(2 * time.Second):
			t.Fatal("both requests did not use the original token")
		}
	}

	oldResponses <- clientResponse(http.StatusUnauthorized, nil, "")
	select {
	case err := <-results:
		if !errors.Is(err, ErrAuthentication) {
			t.Fatalf("first old-token response error = %v, want ErrAuthentication", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("first unauthorized response was not returned")
	}

	if _, err := client.GetRepository(ctx, repository); err != nil {
		t.Fatalf("lookup with refreshed token failed: %v", err)
	}
	oldResponses <- clientResponse(http.StatusUnauthorized, nil, "")
	select {
	case err := <-results:
		if !errors.Is(err, ErrAuthentication) {
			t.Fatalf("late old-token response error = %v, want ErrAuthentication", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("late unauthorized response was not returned")
	}

	if _, err := client.GetRepository(ctx, repository); err != nil {
		t.Fatalf("lookup after late unauthorized response failed: %v", err)
	}
	if freshRequests != 2 {
		t.Fatalf("requests with refreshed token = %d, want 2", freshRequests)
	}
	callCount, err := os.ReadFile(tokenCalls)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(callCount)); got != "2" {
		t.Fatalf("gh token lookup count = %q, want one initial and one refresh lookup", got)
	}
}
