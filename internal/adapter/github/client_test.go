package github

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/gkzz/vee/internal/githubrepo"
)

type clientRoundTripFunc func(*http.Request) (*http.Response, error)

func (fn clientRoundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return fn(request)
}

func clientResponse(status int, headers http.Header, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     headers,
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    &http.Request{},
	}
}

func TestNewClientUsesBoundedDirectHTTP1Transport(t *testing.T) {
	client := NewClient(Anonymous, "")
	transport, ok := client.http.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("transport type = %T, want *http.Transport", client.http.Transport)
	}
	if !transport.DisableKeepAlives {
		t.Fatal("anonymous transport can retry on reused connections")
	}
	if transport.Proxy != nil {
		t.Fatal("transport proxy is configured, want nil")
	}
	if transport.Protocols == nil || !transport.Protocols.HTTP1() || transport.Protocols.HTTP2() {
		t.Fatal("transport must allow HTTP/1 and disable HTTP/2")
	}
	if client.http.CheckRedirect == nil {
		t.Fatal("redirect policy is unset")
	}
	if err := client.http.CheckRedirect(&http.Request{}, nil); !errors.Is(err, http.ErrUseLastResponse) {
		t.Fatalf("redirect policy error = %v, want http.ErrUseLastResponse", err)
	}
	client.http.Transport = clientRoundTripFunc(func(request *http.Request) (*http.Response, error) {
		if _, ok := request.Context().Deadline(); !ok {
			t.Error("request context has no overall deadline")
		}
		return clientResponse(http.StatusInternalServerError, nil, ""), nil
	})
	_, _ = client.GetRepository(context.Background(), githubrepo.Repository{Owner: "golang", Name: "go"})
}

func TestGetRepositoryClassifiesHTTPFailures(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		headers http.Header
		body    string
		want    error
	}{
		{name: "unauthorized", status: http.StatusUnauthorized, want: ErrAuthentication},
		{name: "primary rate limit", status: http.StatusForbidden, headers: http.Header{"X-Ratelimit-Remaining": []string{"0"}}, want: ErrRateLimit},
		{name: "secondary rate limit", status: http.StatusForbidden, body: `{"message":"You have exceeded a secondary rate limit"}`, want: ErrRateLimit},
		{name: "retry after", status: http.StatusForbidden, headers: http.Header{"Retry-After": []string{"60"}}, want: ErrRateLimit},
		{name: "too many requests", status: http.StatusTooManyRequests, want: ErrRateLimit},
		{name: "forbidden", status: http.StatusForbidden, body: `{"message":"secret-value"}`},
		{name: "other status", status: http.StatusInternalServerError, want: nil},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			client := NewClient(Anonymous, "")
			client.http.Transport = clientRoundTripFunc(func(request *http.Request) (*http.Response, error) {
				return clientResponse(test.status, test.headers, test.body), nil
			})
			_, err := client.GetRepository(context.Background(), githubrepo.Repository{Owner: "golang", Name: "go"})
			if err == nil {
				t.Fatal("GetRepository succeeded for error response")
			}
			if test.want != nil && !errors.Is(err, test.want) {
				t.Errorf("GetRepository error = %v, want errors.Is(_, %v)", err, test.want)
			}
			var httpError *HTTPError
			if !errors.As(err, &httpError) || httpError.StatusCode != test.status {
				t.Errorf("GetRepository error = %v, want HTTPError status %d", err, test.status)
			}
			if strings.Contains(err.Error(), "secret-value") {
				t.Error("GetRepository exposed upstream error text")
			}
		})
	}
}

func TestGetRepositoryRejectsRedirects(t *testing.T) {
	client := NewClient(Anonymous, "")
	for _, location := range []string{"/repos/other/repo", "https://example.invalid/secret-value"} {
		requests := 0
		client.http.Transport = clientRoundTripFunc(func(request *http.Request) (*http.Response, error) {
			requests++
			if requests != 1 {
				t.Fatal("client followed a redirect")
			}
			return clientResponse(http.StatusMovedPermanently, http.Header{"Location": {location}}, ""), nil
		})
		_, err := client.GetRepository(context.Background(), githubrepo.Repository{Owner: "golang", Name: "go"})
		var httpError *HTTPError
		if !errors.As(err, &httpError) || httpError.StatusCode != http.StatusMovedPermanently {
			t.Fatalf("GetRepository error = %v, want HTTPError status 301", err)
		}
		if strings.Contains(err.Error(), location) {
			t.Error("GetRepository exposed the redirect destination")
		}
	}
}

func TestGetRepositorySanitizesTransportErrors(t *testing.T) {
	client := NewClient(Anonymous, "")
	client.http.Transport = clientRoundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, fmt.Errorf("authorization=secret-value: %w", ErrTransport)
	})
	_, err := client.GetRepository(context.Background(), githubrepo.Repository{Owner: "golang", Name: "go"})
	if !errors.Is(err, ErrTransport) {
		t.Fatalf("GetRepository error = %v, want ErrTransport", err)
	}
	if strings.Contains(err.Error(), "secret-value") {
		t.Fatalf("GetRepository leaked transport details: %v", err)
	}
}

func TestGetRepositoryRejectsOversizedResponse(t *testing.T) {
	client := NewClient(Anonymous, "")
	client.http.Transport = clientRoundTripFunc(func(*http.Request) (*http.Response, error) {
		return clientResponse(http.StatusOK, nil, strings.Repeat("x", maxResponseBytes+1)), nil
	})
	_, err := client.GetRepository(context.Background(), githubrepo.Repository{Owner: "golang", Name: "go"})
	if !errors.Is(err, ErrResponseTooLarge) {
		t.Fatalf("GetRepository error = %v, want ErrResponseTooLarge", err)
	}
}
