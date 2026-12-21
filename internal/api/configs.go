package api

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const (
	defaultChunkSize     int64 = 10_000_000
	defaultMaxSize       int64 = 1_000_000_000
	defaultShareIDLength       = 8
)

// Timespan is a Pingvin Share config value such as "7 days".
type Timespan struct {
	Value int
	Unit  string // singular: minute, hour, day, week, month, year
}

func (t Timespan) IsZero() bool {
	return t.Value == 0
}

// AddTo adds the timespan to t. Months and years use calendar arithmetic.
func (t Timespan) AddTo(base time.Time) time.Time {
	switch t.Unit {
	case "minute":
		return base.Add(time.Duration(t.Value) * time.Minute)
	case "hour":
		return base.Add(time.Duration(t.Value) * time.Hour)
	case "day":
		return base.AddDate(0, 0, t.Value)
	case "week":
		return base.AddDate(0, 0, t.Value*7)
	case "month":
		return base.AddDate(0, t.Value, 0)
	case "year":
		return base.AddDate(t.Value, 0, 0)
	default:
		return base
	}
}

// APIString returns the format accepted by POST /shares, for example "7-days".
func (t Timespan) APIString() string {
	return fmt.Sprintf("%d-%s", t.Value, t.plural())
}

func (t Timespan) plural() string {
	switch t.Unit {
	case "minute":
		return "minutes"
	case "hour":
		return "hours"
	case "day":
		return "days"
	case "week":
		return "weeks"
	case "month":
		return "months"
	case "year":
		return "years"
	default:
		return t.Unit
	}
}

// Label returns a short human readable form, for example "7 天".
func (t Timespan) Label() string {
	switch t.Unit {
	case "minute":
		return fmt.Sprintf("%d 分鐘", t.Value)
	case "hour":
		return fmt.Sprintf("%d 小時", t.Value)
	case "day":
		return fmt.Sprintf("%d 天", t.Value)
	case "week":
		return fmt.Sprintf("%d 週", t.Value)
	case "month":
		return fmt.Sprintf("%d 個月", t.Value)
	case "year":
		return fmt.Sprintf("%d 年", t.Value)
	default:
		return fmt.Sprintf("%d %s", t.Value, t.Unit)
	}
}

// ParseTimespan parses a config timespan such as "7 days" or "0 days".
func ParseTimespan(s string) (Timespan, error) {
	fields := strings.Fields(strings.TrimSpace(s))
	if len(fields) != 2 {
		return Timespan{}, fmt.Errorf("無法解析時間長度 %q", s)
	}
	n, err := strconv.Atoi(fields[0])
	if err != nil {
		return Timespan{}, fmt.Errorf("無法解析時間長度 %q: %w", s, err)
	}
	unit, err := NormalizeUnit(fields[1])
	if err != nil {
		return Timespan{}, err
	}
	return Timespan{Value: n, Unit: unit}, nil
}

// NormalizeUnit maps singular and plural unit names to the canonical singular.
func NormalizeUnit(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "minute", "minutes", "min", "mins":
		return "minute", nil
	case "hour", "hours":
		return "hour", nil
	case "day", "days":
		return "day", nil
	case "week", "weeks":
		return "week", nil
	case "month", "months":
		return "month", nil
	case "year", "years":
		return "year", nil
	default:
		return "", fmt.Errorf("不支援的時間單位 %q", s)
	}
}

// PublicConfig is the subset of GET /api/configs used by the uploader.
type PublicConfig struct {
	AppURL                     string
	ChunkSize                  int64
	MaxSize                    int64
	ShareIDLength              int
	DefaultExpiration          Timespan
	MaxExpiration              Timespan
	AllowUnauthenticatedShares bool
	Raw                        map[string]string
}

type configItem struct {
	Key          string  `json:"key"`
	Value        *string `json:"value"`
	DefaultValue string  `json:"defaultValue"`
}

// FetchConfigs loads the public server configuration.
func (c *Client) FetchConfigs(ctx context.Context) (*PublicConfig, error) {
	var items []configItem
	if err := c.doJSON(ctx, "GET", "/configs", nil, &items); err != nil {
		return nil, err
	}

	raw := make(map[string]string, len(items))
	for _, item := range items {
		value := item.DefaultValue
		if item.Value != nil {
			value = *item.Value
		}
		raw[item.Key] = value
	}

	cfg := &PublicConfig{
		AppURL:            c.AppURL(),
		ChunkSize:         defaultChunkSize,
		MaxSize:           defaultMaxSize,
		ShareIDLength:     defaultShareIDLength,
		DefaultExpiration: Timespan{Value: 7, Unit: "day"},
		MaxExpiration:     Timespan{Value: 0, Unit: "day"},
		Raw:               raw,
	}

	if v := raw["general.appUrl"]; strings.TrimSpace(v) != "" {
		cfg.AppURL = strings.TrimRight(strings.TrimSpace(v), "/")
	}
	if v := parseInt(raw["share.chunkSize"]); v > 0 {
		cfg.ChunkSize = v
	}
	if v := parseInt(raw["share.maxSize"]); v > 0 {
		cfg.MaxSize = v
	}
	if v := parseInt(raw["share.shareIdLength"]); v >= 2 && v <= 50 {
		cfg.ShareIDLength = int(v)
	}
	if v, err := ParseTimespan(raw["share.defaultExpiration"]); err == nil {
		cfg.DefaultExpiration = v
	}
	if v, err := ParseTimespan(raw["share.maxExpiration"]); err == nil {
		cfg.MaxExpiration = v
	}

	allow := raw["security.allowUnauthenticatedShares"]
	if allow == "" {
		allow = raw["share.allowUnauthenticatedShares"]
	}
	cfg.AllowUnauthenticatedShares = strings.EqualFold(strings.TrimSpace(allow), "true")

	return cfg, nil
}

func parseInt(s string) int64 {
	v, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil {
		return 0
	}
	return v
}
