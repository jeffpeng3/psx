package api

import (
	"context"
	"crypto/rand"
	"fmt"
	"net/url"
	"regexp"
)

var shareIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{3,50}$`)

var reservedShareIDs = map[string]bool{
	// These are registered before /shares/:id on the backend and would shadow
	// a share with the same id.
	"all":      true,
	"received": true,
}

// ValidateShareID checks the rules enforced by CreateShareDTO plus the ids
// that would collide with fixed backend routes.
func ValidateShareID(id string) error {
	if !shareIDPattern.MatchString(id) {
		return fmt.Errorf("連結需為 3 到 50 個英文字母、數字、- 或 _")
	}
	if reservedShareIDs[id] {
		return fmt.Errorf("連結 %q 是保留字，請換一個", id)
	}
	return nil
}

const shareIDAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"

// GenerateShareID returns a random id using the same alphabet as the web UI.
func GenerateShareID(length int) string {
	if length < 3 {
		length = 3
	}
	buf := make([]byte, length)
	if _, err := rand.Read(buf); err != nil {
		panic(fmt.Sprintf("crypto/rand: %v", err))
	}
	for i := range buf {
		buf[i] = shareIDAlphabet[int(buf[i])%len(shareIDAlphabet)]
	}
	return string(buf)
}

// NewUUID returns a random RFC 4122 version 4 UUID.
func NewUUID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(fmt.Sprintf("crypto/rand: %v", err))
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// Security maps to ShareSecurityDTO.
type Security struct {
	Password string `json:"password,omitempty"`
	MaxViews int    `json:"maxViews,omitempty"`
}

// CreateShareRequest maps to CreateShareDTO.
type CreateShareRequest struct {
	ID          string    `json:"id"`
	Name        string    `json:"name,omitempty"`
	Expiration  string    `json:"expiration"`
	Description string    `json:"description,omitempty"`
	Recipients  []string  `json:"recipients"`
	Security    *Security `json:"security,omitempty"`
	Size        int64     `json:"size"`
}

// CheckShareID reports whether the id is still free.
func (c *Client) CheckShareID(ctx context.Context, id string) (bool, error) {
	var resp struct {
		IsAvailable bool `json:"isAvailable"`
	}
	if err := c.doJSON(ctx, "GET", "/shares/isShareIdAvailable/"+url.PathEscape(id), nil, &resp); err != nil {
		return false, err
	}
	return resp.IsAvailable, nil
}

// CreateShare creates an unfinished share and returns its id.
func (c *Client) CreateShare(ctx context.Context, req CreateShareRequest) (string, error) {
	var resp struct {
		ID string `json:"id"`
	}
	if err := c.doJSON(ctx, "POST", "/shares", req, &resp); err != nil {
		return "", err
	}
	if resp.ID == "" {
		resp.ID = req.ID
	}
	return resp.ID, nil
}

// CompleteShare locks the share so it becomes downloadable.
func (c *Client) CompleteShare(ctx context.Context, id string) error {
	return c.doJSON(ctx, "POST", "/shares/"+url.PathEscape(id)+"/complete", nil, nil)
}
