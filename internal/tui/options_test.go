package tui

import (
	"strings"
	"testing"

	"psx/internal/api"
)

func testConfig() *api.PublicConfig {
	return &api.PublicConfig{
		AppURL:            "https://share.example.com",
		ChunkSize:         10_000_000,
		MaxSize:           1_000_000_000,
		ShareIDLength:     8,
		DefaultExpiration: api.Timespan{Value: 7, Unit: "day"},
		MaxExpiration:     api.Timespan{Value: 0, Unit: "day"},
	}
}

func newTestOptions(cfg *api.PublicConfig) optionsModel {
	sel := selection{
		Files:     []selectedFile{{Path: "/tmp/file.txt", Name: "file.txt", Size: 1234}},
		TotalSize: 1234,
		Roots:     []string{"/tmp/file.txt"},
	}
	o := newOptionsModel(cfg, sel, 80)
	o.link.SetValue("my-share")
	return o
}

func TestOptionsValidateDefaults(t *testing.T) {
	o := newTestOptions(testConfig())
	if o.expN.Value() != "" {
		t.Errorf("expiration should start empty, got %q", o.expN.Value())
	}
	req, err := o.validate()
	if err != nil {
		t.Fatal(err)
	}
	if req.ID != "my-share" || req.Expiration != "7-days" || req.Size != 1234 {
		t.Errorf("request = %+v", req)
	}
	if req.Security != nil {
		t.Errorf("security should be nil, got %+v", req.Security)
	}
	if req.Name != "" || req.Description != "" {
		t.Errorf("optional fields should be empty: %+v", req)
	}
	if req.Recipients == nil {
		t.Error("recipients should be an empty array, not nil")
	}
}

func TestOptionsValidateNever(t *testing.T) {
	cfg := testConfig()
	o := newTestOptions(cfg)
	o.never = true
	req, err := o.validate()
	if err != nil {
		t.Fatal(err)
	}
	if req.Expiration != "never" {
		t.Errorf("expiration = %q", req.Expiration)
	}

	cfg.MaxExpiration = api.Timespan{Value: 30, Unit: "day"}
	o = newTestOptions(cfg)
	o.never = true
	if _, err := o.validate(); err == nil {
		t.Error("never should be rejected when the server sets a maximum")
	}
}

func TestOptionsValidateExpirationLimit(t *testing.T) {
	cfg := testConfig()
	cfg.MaxExpiration = api.Timespan{Value: 7, Unit: "day"}
	o := newTestOptions(cfg)
	o.expN.SetValue("8")
	o.unit = unitIndex("day")
	if _, err := o.validate(); err == nil {
		t.Error("8 days should exceed a 7 day maximum")
	}

	o.expN.SetValue("7")
	if _, err := o.validate(); err != nil {
		t.Errorf("7 days should be allowed: %v", err)
	}

	o.expN.SetValue("0")
	if _, err := o.validate(); err == nil {
		t.Error("zero should be rejected")
	}
}

func TestOptionsValidateBlankExpirationUsesDefault(t *testing.T) {
	cfg := testConfig()
	o := newTestOptions(cfg)
	o.expN.SetValue("")
	req, err := o.validate()
	if err != nil {
		t.Fatal(err)
	}
	if req.Expiration != "7-days" {
		t.Errorf("expiration = %q, want 7-days", req.Expiration)
	}

	cfg.DefaultExpiration = api.Timespan{Value: 30, Unit: "day"}
	cfg.MaxExpiration = api.Timespan{Value: 7, Unit: "day"}
	o = newTestOptions(cfg)
	o.expN.SetValue("")
	if _, err := o.validate(); err == nil {
		t.Error("default expiration above the server maximum should be rejected")
	}
}

func TestOptionsValidatePassword(t *testing.T) {
	o := newTestOptions(testConfig())
	o.password.SetValue("ab")
	o.password2.SetValue("ab")
	if _, err := o.validate(); err == nil {
		t.Error("short password should be rejected")
	}

	o.password.SetValue("abc")
	o.password2.SetValue("abd")
	if _, err := o.validate(); err == nil {
		t.Error("mismatched passwords should be rejected")
	}

	o.password2.SetValue("abc")
	req, err := o.validate()
	if err != nil {
		t.Fatal(err)
	}
	if req.Security == nil || req.Security.Password != "abc" {
		t.Errorf("security = %+v", req.Security)
	}
}

func TestOptionsValidateMaxViewsAndName(t *testing.T) {
	o := newTestOptions(testConfig())
	o.maxViews.SetValue("-1")
	if _, err := o.validate(); err == nil {
		t.Error("negative views should be rejected")
	}
	o.maxViews.SetValue("3")
	req, err := o.validate()
	if err != nil {
		t.Fatal(err)
	}
	if req.Security == nil || req.Security.MaxViews != 3 {
		t.Errorf("security = %+v", req.Security)
	}

	o = newTestOptions(testConfig())
	o.name.SetValue("ab")
	if _, err := o.validate(); err == nil {
		t.Error("short name should be rejected")
	}
	o.name.SetValue("abc")
	if _, err := o.validate(); err != nil {
		t.Errorf("valid name rejected: %v", err)
	}
}

func TestOptionsValidateReservedID(t *testing.T) {
	o := newTestOptions(testConfig())
	o.link.SetValue("all")
	if _, err := o.validate(); err == nil {
		t.Error("reserved id should be rejected")
	}
}

func TestOptionsDescriptionLimitedByInput(t *testing.T) {
	o := newTestOptions(testConfig())
	o.description.SetValue(strings.Repeat("a", 513))
	if got := len([]rune(o.description.Value())); got != 512 {
		t.Errorf("description length = %d, want 512 (input should cap it)", got)
	}
	if _, err := o.validate(); err != nil {
		t.Errorf("capped description should validate: %v", err)
	}
}

func TestHumanBytes(t *testing.T) {
	tests := map[int64]string{
		0:       "0 B",
		999:     "999 B",
		1024:    "1.0 KiB",
		1536:    "1.5 KiB",
		1 << 20: "1.0 MiB",
	}
	for in, want := range tests {
		if got := humanBytes(in); got != want {
			t.Errorf("humanBytes(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestWrapText(t *testing.T) {
	got := wrapText("hello world this is long", 10)
	for _, line := range strings.Split(got, "\n") {
		if len([]rune(line)) > 10 {
			t.Errorf("line too long: %q", line)
		}
	}
}
