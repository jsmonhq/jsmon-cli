package api

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestGetSecrets(t *testing.T) {
	tests := []struct {
		name           string
		workspaceID    string
		page           int
		options        SecretsQueryOptions
		wantSecretType string
		wantHasParam   bool
		wantParams     map[string]string
	}{
		{
			name:        "omits secretType when empty",
			workspaceID: "wksp-1",
			page:        1,
			options: SecretsQueryOptions{
				Limit: "100",
			},
			wantHasParam: false,
			wantParams: map[string]string{
				"wkspId": "wksp-1",
				"page":   "1",
				"limit":  "100",
			},
		},
		{
			name:        "omits secretType when whitespace only",
			workspaceID: "wksp-1",
			page:        1,
			options: SecretsQueryOptions{
				Limit:      "100",
				SecretType: "   \t  ",
			},
			wantHasParam: false,
		},
		{
			name:        "includes url-encoded secretType with spaces",
			workspaceID: "wksp-1",
			page:        2,
			options: SecretsQueryOptions{
				Limit:      "50",
				SecretType: "  Stripe Secret Key  ",
			},
			wantHasParam:   true,
			wantSecretType: "Stripe Secret Key",
			wantParams: map[string]string{
				"wkspId":     "wksp-1",
				"page":       "2",
				"limit":      "50",
				"secretType": "Stripe Secret Key",
			},
		},
		{
			name:        "includes secretType with slashes and combines all filters",
			workspaceID: "wksp-2",
			page:        1,
			options: SecretsQueryOptions{
				RunID:         "run-123",
				Version:       "3",
				LastScannedOn: "7d",
				FormDate:      "2026-04-01",
				ToDate:        "2026-04-14",
				Limit:         "25",
				Search:        "sk_live",
				SecretType:    "Azure AI / Search / Cognitive Services Key",
			},
			wantHasParam:   true,
			wantSecretType: "Azure AI / Search / Cognitive Services Key",
			wantParams: map[string]string{
				"wkspId":        "wksp-2",
				"page":          "1",
				"runId":         "run-123",
				"version":       "3",
				"lastScannedOn": "7d",
				"formDate":      "2026-04-01",
				"toDate":        "2026-04-14",
				"limit":         "25",
				"search":        "sk_live",
				"secretType":    "Azure AI / Search / Cognitive Services Key",
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var capturedReq *http.Request
			client := NewClient("test-key", map[string]string{"X-Custom": "val"})
			client.HTTPClient = &http.Client{
				Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
					capturedReq = req
					body := `{"data":[{"moduleName":"Stripe Secret Key","matchedWord":"redacted","severity":"high","createdAt":"2026-04-01T00:00:00Z"}],"secretTypes":[{"category":"payment_services","label":"Payment Services","items":[{"value":"Stripe Secret Key","label":"Stripe Secret Key","category":"payment_services"}]}],"pagination":{"currentPage":1,"totalItems":1,"totalPages":1,"itemsPerPage":50,"hasNextPage":false,"hasPreviousPage":false}}`
					return &http.Response{
						StatusCode: http.StatusOK,
						Header:     make(http.Header),
						Body:       io.NopCloser(strings.NewReader(body)),
					}, nil
				}),
			}

			resp, err := client.GetSecrets(tc.workspaceID, tc.page, tc.options)
			if err != nil {
				t.Fatalf("GetSecrets returned unexpected error: %v", err)
			}
			if capturedReq == nil {
				t.Fatal("expected HTTP request to be sent")
			}

			if capturedReq.Header.Get("X-Jsmon-Key") != "test-key" {
				t.Errorf("X-Jsmon-Key = %q, want %q", capturedReq.Header.Get("X-Jsmon-Key"), "test-key")
			}
			if capturedReq.Header.Get("X-Custom") != "val" {
				t.Errorf("X-Custom = %q, want %q", capturedReq.Header.Get("X-Custom"), "val")
			}

			query, err := url.ParseQuery(capturedReq.URL.RawQuery)
			if err != nil {
				t.Fatalf("failed to parse query: %v", err)
			}

			hasSecretType := query.Has("secretType")
			if hasSecretType != tc.wantHasParam {
				t.Errorf("query.Has(secretType) = %v, want %v (raw query: %s)", hasSecretType, tc.wantHasParam, capturedReq.URL.RawQuery)
			}
			if tc.wantHasParam && query.Get("secretType") != tc.wantSecretType {
				t.Errorf("secretType = %q, want %q", query.Get("secretType"), tc.wantSecretType)
			}
			for key, want := range tc.wantParams {
				if got := query.Get(key); got != want {
					t.Errorf("query[%q] = %q, want %q", key, got, want)
				}
			}

			if len(resp.Data) != 1 || resp.Data[0].ModuleName != "Stripe Secret Key" {
				t.Errorf("unexpected response data: %+v", resp.Data)
			}
		})
	}
}

func TestGetSecretsAPIError(t *testing.T) {
	client := NewClient("bad-key", nil)
	client.HTTPClient = &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusUnauthorized,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(`{"message":"Invalid API key"}`)),
			}, nil
		}),
	}

	_, err := client.GetSecrets("wksp-1", 1, SecretsQueryOptions{SecretType: "Stripe Secret Key"})
	if err == nil {
		t.Fatal("expected error for 401 response")
	}
	apiErr, ok := err.(*APIError)
	if !ok {
		t.Fatalf("expected *APIError, got %T", err)
	}
	if !apiErr.IsAuthError() {
		t.Errorf("expected IsAuthError() = true for status %d", apiErr.Status)
	}
}
