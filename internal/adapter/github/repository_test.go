package github

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/gkzz/vee/internal/githubrepo"
)

type repositoryTestTransport struct {
	status int
	body   string
	seen   *http.Request
}

func (transport *repositoryTestTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	transport.seen = request.Clone(request.Context())
	transport.seen.Header = request.Header.Clone()
	return &http.Response{
		StatusCode: transport.status,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(transport.body)),
		Request:    request,
	}, nil
}

func TestGetRepository(t *testing.T) {
	fixture, err := os.ReadFile("testdata/repository.json")
	if err != nil {
		t.Fatal(err)
	}
	transport := &repositoryTestTransport{status: http.StatusOK, body: string(fixture)}
	client := NewClient(Anonymous, "")
	client.http.Transport = transport

	repository, err := client.GetRepository(context.Background(), githubrepo.Repository{
		Owner: "GOLANG",
		Name:  "GO",
	})
	if err != nil {
		t.Fatalf("GetRepository() error = %v", err)
	}
	want := Repository{
		ID:            12345678,
		FullName:      "golang/go",
		Visibility:    "public",
		Private:       false,
		Archived:      true,
		Disabled:      false,
		DefaultBranch: "master",
		HTMLURL:       "https://github.com/golang/go",
	}
	if repository != want {
		t.Errorf("GetRepository() = %#v, want %#v", repository, want)
	}
	if transport.seen == nil {
		t.Fatal("transport did not receive a request")
	}
	if got, want := transport.seen.Method, http.MethodGet; got != want {
		t.Errorf("request method = %q, want %q", got, want)
	}
	if got, want := transport.seen.URL.String(), "https://api.github.com/repos/GOLANG/GO"; got != want {
		t.Errorf("request URL = %q, want %q", got, want)
	}
	if got, want := transport.seen.Header.Get("Accept"), "application/vnd.github+json"; got != want {
		t.Errorf("Accept = %q, want %q", got, want)
	}
	if got := transport.seen.Header.Get("Authorization"); got != "" {
		t.Errorf("anonymous request Authorization = %q, want empty", got)
	}
}

func TestGetRepositoryRejectsUnusableResponses(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		wantErr error
	}{
		{name: "private", body: `{"id":1,"full_name":"golang/go","private":true,"visibility":"private"}`, wantErr: ErrNotPublic},
		{name: "internal visibility", body: `{"id":1,"full_name":"golang/go","private":false,"visibility":"internal"}`, wantErr: ErrNotPublic},
		{name: "missing private", body: `{"id":1,"full_name":"golang/go","visibility":"public"}`, wantErr: ErrNotPublic},
		{name: "missing visibility", body: `{"id":1,"full_name":"golang/go","private":false}`, wantErr: ErrNotPublic},
		{name: "identity mismatch", body: `{"id":1,"full_name":"attacker/repo","private":false,"visibility":"public","archived":false,"disabled":false,"default_branch":"main","html_url":"https://github.com/attacker/repo"}`, wantErr: ErrInvalidResponse},
		{name: "invalid JSON", body: `{`, wantErr: ErrInvalidResponse},
		{name: "malformed repository", body: `null`, wantErr: ErrInvalidResponse},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			transport := &repositoryTestTransport{status: http.StatusOK, body: test.body}
			client := NewClient(Anonymous, "")
			client.http.Transport = transport
			result, err := client.GetRepository(context.Background(), githubrepo.Repository{Owner: "golang", Name: "go"})
			if !errors.Is(err, test.wantErr) {
				t.Errorf("GetRepository() error = %v, want errors.Is(_, %v)", err, test.wantErr)
			}
			if result != (Repository{}) {
				t.Error("failed lookup returned repository metadata")
			}
		})
	}
}

func TestGetRepositoryRejectsForgedIdentityBeforeRequest(t *testing.T) {
	transport := &repositoryTestTransport{status: http.StatusOK, body: `{}`}
	client := NewClient(Anonymous, "")
	client.http.Transport = transport

	_, err := client.GetRepository(context.Background(), githubrepo.Repository{
		Owner: "golang/other",
		Name:  "go?redirect=example.com",
	})
	if err == nil {
		t.Fatal("GetRepository() error = nil, want invalid identity error")
	}
	if transport.seen != nil {
		t.Fatalf("transport received request for forged identity: %s", transport.seen.URL)
	}
}

func TestGetRepositoryPublicAnonymousIntegration(t *testing.T) {
	if os.Getenv("VEE_TEST_GITHUB") != "1" {
		t.Skip("set VEE_TEST_GITHUB=1 to contact the public GitHub API")
	}

	client := NewClient(Anonymous, "")
	repository, err := client.GetRepository(context.Background(), githubrepo.Repository{
		Owner: "golang",
		Name:  "go",
	})
	if err != nil {
		t.Fatal(err)
	}
	if repository.FullName != "golang/go" || repository.Private || repository.Visibility != "public" {
		t.Errorf("unexpected public repository response: %#v", repository)
	}
}
