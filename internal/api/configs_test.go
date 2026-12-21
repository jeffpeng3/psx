package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestNormalizeBaseURL(t *testing.T) {
	tests := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"https://share.example.com", "https://share.example.com/api", false},
		{"https://share.example.com/", "https://share.example.com/api", false},
		{"https://share.example.com/api", "https://share.example.com/api", false},
		{"https://share.example.com/api/", "https://share.example.com/api", false},
		{"share.example.com", "https://share.example.com/api", false},
		{"localhost:3000", "http://localhost:3000/api", false},
		{"http://127.0.0.1:8080", "http://127.0.0.1:8080/api", false},
		{"ftp://share.example.com", "", true},
		{"", "", true},
	}
	for _, tt := range tests {
		got, err := NormalizeBaseURL(tt.in)
		if tt.wantErr {
			if err == nil {
				t.Errorf("NormalizeBaseURL(%q) expected error", tt.in)
			}
			continue
		}
		if err != nil {
			t.Errorf("NormalizeBaseURL(%q): %v", tt.in, err)
			continue
		}
		if got != tt.want {
			t.Errorf("NormalizeBaseURL(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestParseTimespan(t *testing.T) {
	tests := []struct {
		in   string
		want Timespan
	}{
		{"7 days", Timespan{7, "day"}},
		{"1 day", Timespan{1, "day"}},
		{"0 days", Timespan{0, "day"}},
		{"30 minutes", Timespan{30, "minute"}},
		{"2 weeks", Timespan{2, "week"}},
		{"-1 days", Timespan{-1, "day"}},
	}
	for _, tt := range tests {
		got, err := ParseTimespan(tt.in)
		if err != nil {
			t.Errorf("ParseTimespan(%q): %v", tt.in, err)
			continue
		}
		if got != tt.want {
			t.Errorf("ParseTimespan(%q) = %+v, want %+v", tt.in, got, tt.want)
		}
	}
}

func TestTimespanAPIString(t *testing.T) {
	tests := []struct {
		ts   Timespan
		want string
	}{
		{Timespan{7, "day"}, "7-days"},
		{Timespan{1, "hour"}, "1-hours"},
		{Timespan{2, "week"}, "2-weeks"},
		{Timespan{3, "month"}, "3-months"},
	}
	for _, tt := range tests {
		if got := tt.ts.APIString(); got != tt.want {
			t.Errorf("APIString(%+v) = %q, want %q", tt.ts, got, tt.want)
		}
	}
}

func TestTimespanAddTo(t *testing.T) {
	base := time.Date(2026, 1, 31, 12, 0, 0, 0, time.UTC)
	if got := (Timespan{1, "month"}).AddTo(base); !got.Equal(time.Date(2026, 3, 3, 12, 0, 0, 0, time.UTC)) {
		t.Errorf("one month from Jan 31 = %v", got)
	}
	if got := (Timespan{2, "week"}).AddTo(base); !got.Equal(time.Date(2026, 2, 14, 12, 0, 0, 0, time.UTC)) {
		t.Errorf("two weeks from Jan 31 = %v", got)
	}
}

func TestFetchConfigs(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/configs" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		items := []map[string]any{
			{"key": "general.appUrl", "value": "https://share.example.com", "defaultValue": "http://localhost:3000"},
			{"key": "share.chunkSize", "value": "5000000", "defaultValue": "10000000"},
			{"key": "share.maxSize", "value": nil, "defaultValue": "2000000000"},
			{"key": "share.shareIdLength", "value": "12", "defaultValue": "8"},
			{"key": "share.defaultExpiration", "value": "3 days", "defaultValue": "7 days"},
			{"key": "share.maxExpiration", "value": "0 days", "defaultValue": "0 days"},
			{"key": "security.allowUnauthenticatedShares", "value": "true", "defaultValue": "false"},
		}
		_ = json.NewEncoder(w).Encode(items)
	}))
	defer srv.Close()

	client, err := NewClient(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := client.FetchConfigs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AppURL != "https://share.example.com" {
		t.Errorf("AppURL = %q", cfg.AppURL)
	}
	if cfg.ChunkSize != 5_000_000 || cfg.MaxSize != 2_000_000_000 {
		t.Errorf("sizes = %d / %d", cfg.ChunkSize, cfg.MaxSize)
	}
	if cfg.ShareIDLength != 12 {
		t.Errorf("ShareIDLength = %d", cfg.ShareIDLength)
	}
	if cfg.DefaultExpiration != (Timespan{3, "day"}) {
		t.Errorf("DefaultExpiration = %+v", cfg.DefaultExpiration)
	}
	if !cfg.AllowUnauthenticatedShares {
		t.Error("AllowUnauthenticatedShares should be true")
	}
}

func TestDecodeError(t *testing.T) {
	err := decodeError(400, []byte(`{"statusCode":400,"message":"bad thing","error":"unexpected_chunk_index","expectedChunkIndex":4}`))
	apiErr, ok := err.(*Error)
	if !ok {
		t.Fatalf("expected *Error, got %T", err)
	}
	if apiErr.Message != "bad thing" || apiErr.Code != "unexpected_chunk_index" || apiErr.ExpectedChunkIndex != 4 {
		t.Errorf("decoded %+v", apiErr)
	}

	err = decodeError(401, []byte(`{"message":["a","b"]}`))
	if err.Error() != "a; b" {
		t.Errorf("message = %q", err.Error())
	}
}

func TestNormalizeBaseURLKeepsSubpath(t *testing.T) {
	got, err := NormalizeBaseURL("https://example.com/pingvin/")
	if err != nil {
		t.Fatal(err)
	}
	if got != "https://example.com/pingvin/api" {
		t.Errorf("got %q", got)
	}
	if !strings.HasSuffix(got, "/api") {
		t.Errorf("missing /api: %q", got)
	}
}
