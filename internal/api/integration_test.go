package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// TestIntegrationAgainstRealServer runs only when PSX_TEST_SERVER is set,
// for example PSX_TEST_SERVER=http://localhost:3100 go test ./internal/api -run Integration -v
func TestIntegrationAgainstRealServer(t *testing.T) {
	server := os.Getenv("PSX_TEST_SERVER")
	if server == "" {
		t.Skip("PSX_TEST_SERVER not set")
	}

	ctx := context.Background()
	client, err := NewClient(server)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := client.FetchConfigs(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.AllowUnauthenticatedShares {
		t.Fatal("test server must enable security.allowUnauthenticatedShares")
	}

	id := "psx-" + GenerateShareID(8)
	content := []byte("integration test payload \x00\x01\xff 中文內容 " + time.Now().String())
	path := filepath.Join(t.TempDir(), "整合 test.bin")
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}

	name := "整合 test.bin"
	_, err = client.CreateShare(ctx, CreateShareRequest{
		ID:          id,
		Name:        "psx 整合測試",
		Expiration:  "7-days",
		Description: "created by integration test",
		Recipients:  []string{},
		Security:    &Security{Password: "secret", MaxViews: 1},
		Size:        int64(len(content)),
	})
	if err != nil {
		t.Fatalf("CreateShare: %v", err)
	}

	// Reusing the same id must fail.
	if _, err := client.CreateShare(ctx, CreateShareRequest{
		ID:         id,
		Expiration: "7-days",
		Recipients: []string{},
	}); err == nil {
		t.Error("creating a duplicate id should fail")
	}

	if err := client.UploadFile(ctx, UploadOptions{
		ShareID:   id,
		FilePath:  path,
		FileName:  name,
		Size:      int64(len(content)),
		ChunkSize: cfg.ChunkSize,
	}); err != nil {
		t.Fatalf("UploadFile: %v", err)
	}
	if err := client.CompleteShare(ctx, id); err != nil {
		t.Fatalf("CompleteShare: %v", err)
	}

	// Wrong password is rejected.
	if _, err := requestShareToken(client, id, "wrong"); err == nil {
		t.Error("wrong password should be rejected")
	}

	// Anonymous users cannot delete.
	delReq, _ := http.NewRequest(http.MethodDelete, client.BaseURL+"/shares/"+id, nil)
	delResp, err := client.http.Do(delReq)
	if err != nil {
		t.Fatal(err)
	}
	delResp.Body.Close()
	if delResp.StatusCode < 400 {
		t.Errorf("anonymous delete returned %d, want an error", delResp.StatusCode)
	}

	// First token request with the right password succeeds and consumes the
	// single allowed view.
	cookie, err := requestShareToken(client, id, "secret")
	if err != nil {
		t.Fatalf("requestShareToken: %v", err)
	}
	if _, err := requestShareToken(client, id, "secret"); err == nil {
		t.Error("second view should be blocked by maxViews=1")
	}

	// Read share metadata with the token cookie.
	shareBody, err := getWithCookie(client, client.BaseURL+"/shares/"+id, cookie)
	if err != nil {
		t.Fatal(err)
	}
	var share struct {
		ID    string `json:"id"`
		Name  string `json:"name"`
		Files []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
			Size string `json:"size"`
		} `json:"files"`
		Expiration time.Time `json:"expiration"`
	}
	if err := json.Unmarshal(shareBody, &share); err != nil {
		t.Fatalf("decode share: %v (%s)", err, shareBody)
	}
	if share.ID != id || share.Name != "psx 整合測試" {
		t.Errorf("share = %+v", share)
	}
	if len(share.Files) != 1 || share.Files[0].Name != name {
		t.Fatalf("files = %+v", share.Files)
	}
	if share.Files[0].Size != strconv.Itoa(len(content)) {
		t.Errorf("size = %s, want %d", share.Files[0].Size, len(content))
	}

	// Download the file through the same visitor path.
	downloadURL := client.BaseURL + "/shares/" + id + "/files/" + share.Files[0].ID
	downloaded, err := getWithCookie(client, downloadURL, cookie)
	if err != nil {
		t.Fatalf("download: %v", err)
	}
	if !bytes.Equal(downloaded, content) {
		t.Errorf("downloaded %d bytes, want %d", len(downloaded), len(content))
	}

	t.Logf("share %s verified at %s/s/%s", id, cfg.AppURL, id)
}

func requestShareToken(client *Client, id, password string) (*http.Cookie, error) {
	body, _ := json.Marshal(map[string]string{"password": password})
	req, err := http.NewRequest(http.MethodPost, client.BaseURL+"/shares/"+id+"/token", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, decodeError(resp.StatusCode, data)
	}
	for _, c := range resp.Cookies() {
		if c.Name == "share_"+id+"_token" {
			return c, nil
		}
	}
	return nil, decodeError(resp.StatusCode, data)
}

func getWithCookie(client *Client, url string, cookie *http.Cookie) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.AddCookie(cookie)
	resp, err := client.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, decodeError(resp.StatusCode, data)
	}
	return data, nil
}
