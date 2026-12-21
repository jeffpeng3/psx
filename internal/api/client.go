package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Client talks to a Pingvin Share X instance.
type Client struct {
	BaseURL string
	http    *http.Client
	ua      string
}

// Error is an error returned by the Pingvin Share X API.
type Error struct {
	StatusCode         int
	Code               string
	Message            string
	ExpectedChunkIndex int
}

func (e *Error) Error() string {
	if e.Message != "" {
		return e.Message
	}
	if e.Code != "" {
		return e.Code
	}
	return fmt.Sprintf("HTTP %d", e.StatusCode)
}

// NewClient creates a client for the given server URL. The URL may be an
// origin such as https://share.example.com or already include the /api path.
func NewClient(raw string) (*Client, error) {
	base, err := NormalizeBaseURL(raw)
	if err != nil {
		return nil, err
	}
	return &Client{
		BaseURL: base,
		ua:      "psx/0.1",
		http: &http.Client{
			Transport: &http.Transport{
				Proxy:                 http.ProxyFromEnvironment,
				ForceAttemptHTTP2:     true,
				MaxIdleConns:          10,
				IdleConnTimeout:       90 * time.Second,
				TLSHandshakeTimeout:   15 * time.Second,
				ResponseHeaderTimeout: 60 * time.Second,
				ExpectContinueTimeout: 1 * time.Second,
			},
		},
	}, nil
}

// NormalizeBaseURL validates a server URL and appends /api when missing.
func NormalizeBaseURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("請輸入伺服器網址")
	}
	if !strings.Contains(raw, "://") {
		host := raw
		if i := strings.IndexByte(host, '/'); i >= 0 {
			host = host[:i]
		}
		scheme := "https"
		if host == "localhost" || strings.HasPrefix(host, "localhost:") ||
			host == "127.0.0.1" || strings.HasPrefix(host, "127.0.0.1:") ||
			host == "[::1]" || strings.HasPrefix(host, "[::1]:") {
			scheme = "http"
		}
		raw = scheme + "://" + raw
	}

	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("網址格式錯誤: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", fmt.Errorf("只支援 http 或 https，收到 %q", u.Scheme)
	}
	if u.Host == "" {
		return "", errors.New("網址缺少主機名稱")
	}

	u.Path = strings.TrimRight(u.Path, "/")
	if !strings.HasSuffix(u.Path, "/api") {
		u.Path += "/api"
	}
	u.RawQuery = ""
	u.Fragment = ""
	u.RawPath = ""
	return u.String(), nil
}

// AppURL returns the base URL without the /api suffix.
func (c *Client) AppURL() string {
	return strings.TrimSuffix(c.BaseURL, "/api")
}

func (c *Client) newRequest(ctx context.Context, method, path string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(c.BaseURL, "/")+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", c.ua)
	req.Header.Set("Accept", "application/json")
	return req, nil
}

func (c *Client) doJSON(ctx context.Context, method, path string, in any, out any) error {
	var body io.Reader
	if in != nil {
		buf, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(buf)
	}
	req, err := c.newRequest(ctx, method, path, body)
	if err != nil {
		return err
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return c.send(req, out)
}

func (c *Client) send(req *http.Request, out any) error {
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return err
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return decodeError(resp.StatusCode, data)
	}
	if out != nil && len(bytes.TrimSpace(data)) > 0 {
		if err := json.Unmarshal(data, out); err != nil {
			return fmt.Errorf("解析伺服器回應失敗: %w", err)
		}
	}
	return nil
}

func decodeError(status int, data []byte) error {
	apiErr := &Error{StatusCode: status}

	var body struct {
		StatusCode         int             `json:"statusCode"`
		Message            json.RawMessage `json:"message"`
		Error              string          `json:"error"`
		ExpectedChunkIndex int             `json:"expectedChunkIndex"`
	}
	if json.Unmarshal(data, &body) == nil {
		apiErr.Code = body.Error
		apiErr.ExpectedChunkIndex = body.ExpectedChunkIndex
		apiErr.Message = decodeMessage(body.Message)
	}
	if apiErr.Message == "" {
		snippet := strings.TrimSpace(string(data))
		if len(snippet) > 200 {
			snippet = snippet[:200] + "..."
		}
		if snippet != "" {
			apiErr.Message = fmt.Sprintf("HTTP %d: %s", status, snippet)
		} else {
			apiErr.Message = fmt.Sprintf("HTTP %d %s", status, http.StatusText(status))
		}
	}
	return apiErr
}

func decodeMessage(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var list []string
	if json.Unmarshal(raw, &list) == nil {
		return strings.Join(list, "; ")
	}
	return ""
}
