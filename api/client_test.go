package api

import (
	"context"
	"errors"
	"net"
	"net/http"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestNewClientSetsDefaultTimeout(t *testing.T) {
	tests := []struct {
		name    string
		apiKey  string
		headers map[string]string
	}{
		{
			name:    "nil headers",
			apiKey:  "test-api-key",
			headers: nil,
		},
		{
			name:   "custom headers",
			apiKey: "test-api-key",
			headers: map[string]string{
				"X-Custom": "value",
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			client := NewClient(tc.apiKey, tc.headers)

			if client.HTTPClient == nil {
				t.Fatal("expected HTTPClient to be initialized")
			}
			if client.HTTPClient.Timeout != DefaultHTTPTimeout {
				t.Fatalf("HTTPClient.Timeout = %v, want %v", client.HTTPClient.Timeout, DefaultHTTPTimeout)
			}
			if client.HTTPClient.Timeout <= 0 {
				t.Fatalf("HTTPClient.Timeout = %v, want positive duration", client.HTTPClient.Timeout)
			}
			if client.APIKey != tc.apiKey {
				t.Fatalf("APIKey = %q, want %q", client.APIKey, tc.apiKey)
			}
			if client.Headers == nil {
				t.Fatal("expected Headers map to be non-nil")
			}
			for k, want := range tc.headers {
				if got := client.Headers[k]; got != want {
					t.Fatalf("Headers[%q] = %q, want %q", k, got, want)
				}
			}
		})
	}
}

func TestClientTimesOutOnStalledResponse(t *testing.T) {
	client := NewClient("test-api-key", nil)
	if client.HTTPClient.Timeout <= 0 {
		t.Fatalf("expected positive default timeout, got %v", client.HTTPClient.Timeout)
	}

	client.HTTPClient.Timeout = 10 * time.Millisecond
	client.HTTPClient.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		<-req.Context().Done()
		return nil, req.Context().Err()
	})

	_, err := client.GetWorkspaces()
	if err == nil {
		t.Fatal("expected timeout error from stalled response, got nil")
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected error wrapping context.DeadlineExceeded, got %v", err)
	}
	var netErr net.Error
	if !errors.As(err, &netErr) || !netErr.Timeout() {
		t.Fatalf("expected net.Error with Timeout() == true, got %v", err)
	}
}
