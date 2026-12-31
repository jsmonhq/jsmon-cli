package jsmoncli

import (
	"reflect"
	"testing"

	"github.com/jsmonhq/jsmon-cli/v2/api"
)

func TestParseKeyValueOptions(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want map[string]string
	}{
		{
			name: "simple unquoted options",
			raw:  "page=2 limit=50 search=token",
			want: map[string]string{
				"page":   "2",
				"limit":  "50",
				"search": "token",
			},
		},
		{
			name: "single-quoted multi-word secretType",
			raw:  "page=1 secretType='Stripe Secret Key' limit=25",
			want: map[string]string{
				"page":       "1",
				"secrettype": "Stripe Secret Key",
				"limit":      "25",
			},
		},
		{
			name: "double-quoted multi-word secretType",
			raw:  `page=1 secretType="AWS Access Key ID Value" limit=25`,
			want: map[string]string{
				"page":       "1",
				"secrettype": "AWS Access Key ID Value",
				"limit":      "25",
			},
		},
		{
			name: "unquoted multi-word secretType followed by another option",
			raw:  "page=1 secretType=Stripe Secret Key limit=50",
			want: map[string]string{
				"page":       "1",
				"secrettype": "Stripe Secret Key",
				"limit":      "50",
			},
		},
		{
			name: "quoted value with slashes and spaces",
			raw:  "secretType='Azure AI / Search / Cognitive Services Key'",
			want: map[string]string{
				"secrettype": "Azure AI / Search / Cognitive Services Key",
			},
		},
		{
			name: "value containing equals sign",
			raw:  "search='a=b c=d' page=1",
			want: map[string]string{
				"search": "a=b c=d",
				"page":   "1",
			},
		},
		{
			name: "empty and whitespace-only values are omitted",
			raw:  "secretType='' search='   ' page=1",
			want: map[string]string{
				"page": "1",
			},
		},
		{
			name: "unmatched quote does not swallow next option",
			raw:  "search=O'Brien page=1",
			want: map[string]string{
				"search": "O'Brien",
				"page":   "1",
			},
		},
		{
			name: "stray token after quoted value is ignored",
			raw:  "secretType='Stripe Secret Key' stray",
			want: map[string]string{
				"secrettype": "Stripe Secret Key",
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := parseKeyValueOptions(tc.raw)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("parseKeyValueOptions(%q) = %#v, want %#v", tc.raw, got, tc.want)
			}
		})
	}
}

func TestParseSecretsOptions(t *testing.T) {
	tests := []struct {
		name     string
		raw      string
		wantPage int
		wantOpts api.SecretsQueryOptions
		wantErr  bool
	}{
		{
			name:     "empty input uses defaults",
			raw:      "",
			wantPage: 1,
			wantOpts: api.SecretsQueryOptions{
				Limit: "100",
			},
		},
		{
			name:     "parses secretType with spaces and all filters",
			raw:      "page=2 limit=50 runId=run-1 version=3 lastScannedOn=7d dateFrom=2026-04-01 dateTo=2026-04-14 search=sk_ secretType='Stripe Secret Key'",
			wantPage: 2,
			wantOpts: api.SecretsQueryOptions{
				RunID:         "run-1",
				Version:       "3",
				LastScannedOn: "7d",
				FormDate:      "2026-04-01",
				ToDate:        "2026-04-14",
				Limit:         "50",
				Search:        "sk_",
				SecretType:    "Stripe Secret Key",
			},
		},
		{
			name:     "parses case-insensitive secretType key",
			raw:      "SECRETTYPE='Open AI API Key'",
			wantPage: 1,
			wantOpts: api.SecretsQueryOptions{
				Limit:      "100",
				SecretType: "Open AI API Key",
			},
		},
		{
			name:    "invalid page returns error",
			raw:     "page=0 secretType='Stripe Secret Key'",
			wantErr: true,
		},
		{
			name:    "invalid limit returns error",
			raw:     "limit=-5 secretType='Stripe Secret Key'",
			wantErr: true,
		},
		{
			name:    "version without runId returns error",
			raw:     "version=2 secretType='Stripe Secret Key'",
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotPage, gotOpts, err := parseSecretsOptions(tc.raw)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for %q, got nil", tc.raw)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseSecretsOptions(%q) unexpected error: %v", tc.raw, err)
			}
			if gotPage != tc.wantPage {
				t.Errorf("page = %d, want %d", gotPage, tc.wantPage)
			}
			if gotOpts != tc.wantOpts {
				t.Errorf("options = %+v, want %+v", gotOpts, tc.wantOpts)
			}
		})
	}
}
