package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestValidateShareID(t *testing.T) {
	valid := []string{"my-share", "abc_123", "A1b2C3", strings.Repeat("a", 50)}
	for _, id := range valid {
		if err := ValidateShareID(id); err != nil {
			t.Errorf("ValidateShareID(%q): %v", id, err)
		}
	}

	invalid := []string{"", "ab", strings.Repeat("a", 51), "has space", "bad/slash", "all", "received", "中文"}
	for _, id := range invalid {
		if err := ValidateShareID(id); err == nil {
			t.Errorf("ValidateShareID(%q) expected error", id)
		}
	}
}

func TestGenerateShareID(t *testing.T) {
	id := GenerateShareID(12)
	if len(id) != 12 {
		t.Fatalf("len = %d", len(id))
	}
	for _, r := range id {
		if !strings.ContainsRune(shareIDAlphabet, r) {
			t.Errorf("unexpected rune %q", r)
		}
	}
	if GenerateShareID(1) == "" || len(GenerateShareID(1)) < 3 {
		t.Error("short ids should be raised to 3")
	}
}

func TestNewUUID(t *testing.T) {
	id := NewUUID()
	if len(id) != 36 || id[8] != '-' || id[13] != '-' || id[18] != '-' || id[23] != '-' {
		t.Errorf("not a UUID: %q", id)
	}
	if id[14] != '4' {
		t.Errorf("version nibble = %c", id[14])
	}
}

func TestUploadProxied(t *testing.T) {
	content := []byte("hello 世界 with spaces and more bytes")
	chunkSize := int64(10)
	wantChunks := 4

	var received []byte
	var queryNames []string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/shares/s1/files/upload-init":
			_ = json.NewEncoder(w).Encode(map[string]any{"directToS3": false})
		case r.URL.Path == "/api/shares/s1/files":
			body, _ := io.ReadAll(r.Body)
			received = append(received, body...)
			queryNames = append(queryNames, r.URL.Query().Get("name"))
			if r.URL.Query().Get("id") == "" {
				t.Error("missing file id")
			}
			if r.URL.Query().Get("totalChunks") != strconv.Itoa(wantChunks) {
				t.Errorf("totalChunks = %s", r.URL.Query().Get("totalChunks"))
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"id": r.URL.Query().Get("id")})
		case r.URL.Path == "/api/shares/s1/complete":
			if r.Method != "POST" {
				t.Errorf("complete method = %s", r.Method)
			}
			w.WriteHeader(http.StatusAccepted)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client, err := NewClient(srv.URL)
	if err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(t.TempDir(), "a b.txt")
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}

	var progress []int64
	err = client.UploadFile(context.Background(), UploadOptions{
		ShareID:   "s1",
		FilePath:  path,
		FileName:  "a b 檔.txt",
		Size:      int64(len(content)),
		ChunkSize: chunkSize,
		Progress: func(sent int64) {
			progress = append(progress, sent)
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	if string(received) != string(content) {
		t.Errorf("received %q, want %q", received, content)
	}
	for _, name := range queryNames {
		if name != "a b 檔.txt" {
			t.Errorf("name query = %q", name)
		}
	}
	if len(progress) == 0 || progress[len(progress)-1] != int64(len(content)) {
		t.Errorf("progress = %v", progress)
	}

	if err := client.CompleteShare(context.Background(), "s1"); err != nil {
		t.Fatal(err)
	}
}

func TestUploadZeroByte(t *testing.T) {
	chunks := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/shares/s0/files/upload-init":
			_ = json.NewEncoder(w).Encode(map[string]any{"directToS3": false})
		case "/api/shares/s0/files":
			chunks++
			body, _ := io.ReadAll(r.Body)
			if len(body) != 0 {
				t.Errorf("expected empty chunk, got %d bytes", len(body))
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"id": "f"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client, _ := NewClient(srv.URL)
	path := filepath.Join(t.TempDir(), "empty")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := client.UploadFile(context.Background(), UploadOptions{
		ShareID:   "s0",
		FilePath:  path,
		FileName:  "empty",
		Size:      0,
		ChunkSize: 10,
	}); err != nil {
		t.Fatal(err)
	}
	if chunks != 1 {
		t.Errorf("chunks = %d, want 1", chunks)
	}
}

func TestUploadS3(t *testing.T) {
	content := []byte("0123456789abcdefghij")
	chunkSize := int64(8)

	var parts []map[string]any
	var uploaded []byte
	uploadID := "upload-1"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/shares/s3/files/upload-init":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"directToS3": true,
				"uploadId":   uploadID,
				"fileId":     "file-1",
				"urls": []string{
					"http://" + r.Host + "/s3/0",
					"http://" + r.Host + "/s3/1",
					"http://" + r.Host + "/s3/2",
				},
			})
		case strings.HasPrefix(r.URL.Path, "/s3/"):
			idx := strings.TrimPrefix(r.URL.Path, "/s3/")
			body, _ := io.ReadAll(r.Body)
			uploaded = append(uploaded, body...)
			w.Header().Set("ETag", fmt.Sprintf(`"etag-%s"`, idx))
			w.WriteHeader(http.StatusOK)
		case r.URL.Path == "/api/shares/s3/files/upload-complete":
			var body struct {
				UploadID string           `json:"uploadId"`
				Parts    []map[string]any `json:"parts"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body.UploadID != uploadID {
				t.Errorf("uploadId = %q", body.UploadID)
			}
			parts = body.Parts
			w.WriteHeader(http.StatusCreated)
		case r.URL.Path == "/api/shares/s3/complete":
			w.WriteHeader(http.StatusAccepted)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client, _ := NewClient(srv.URL)
	path := filepath.Join(t.TempDir(), "s3.bin")
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}

	if err := client.UploadFile(context.Background(), UploadOptions{
		ShareID:   "s3",
		FilePath:  path,
		FileName:  "s3.bin",
		Size:      int64(len(content)),
		ChunkSize: chunkSize,
	}); err != nil {
		t.Fatal(err)
	}
	if string(uploaded) != string(content) {
		t.Errorf("uploaded %q, want %q", uploaded, content)
	}
	if len(parts) != 3 {
		t.Fatalf("parts = %d", len(parts))
	}
	for i, p := range parts {
		if p["PartNumber"].(float64) != float64(i+1) {
			t.Errorf("part %d number = %v", i, p["PartNumber"])
		}
		if p["ETag"] != fmt.Sprintf(`"etag-%d"`, i) {
			t.Errorf("part %d etag = %v", i, p["ETag"])
		}
	}
}

func TestUploadFilesSequential(t *testing.T) {
	dir := t.TempDir()
	f1 := filepath.Join(dir, "one.txt")
	f2 := filepath.Join(dir, "two.txt")
	if err := os.WriteFile(f1, []byte("0123456789"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f2, []byte("abcde"), 0o600); err != nil {
		t.Fatal(err)
	}

	received := map[string]string{}
	var order []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/shares/sm/files/upload-init":
			_ = json.NewEncoder(w).Encode(map[string]any{"directToS3": false})
		case "/api/shares/sm/files":
			body, _ := io.ReadAll(r.Body)
			name := r.URL.Query().Get("name")
			if _, ok := received[name]; !ok {
				order = append(order, name)
			}
			received[name] += string(body)
			_ = json.NewEncoder(w).Encode(map[string]string{"id": r.URL.Query().Get("id")})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client, _ := NewClient(srv.URL)
	var finalTotal int64
	var maxIndex int
	err := client.UploadFiles(context.Background(), "sm", []FileUpload{
		{Path: f1, Name: "dir/one.txt", Size: 10},
		{Path: f2, Name: "dir/two.txt", Size: 5},
	}, 4, func(p FilesProgress) {
		finalTotal = p.TotalSent
		if p.Index > maxIndex {
			maxIndex = p.Index
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if received["dir/one.txt"] != "0123456789" || received["dir/two.txt"] != "abcde" {
		t.Errorf("received = %v", received)
	}
	if len(order) != 2 || order[0] != "dir/one.txt" || order[1] != "dir/two.txt" {
		t.Errorf("order = %v", order)
	}
	if finalTotal != 15 || maxIndex != 1 {
		t.Errorf("progress finalTotal=%d maxIndex=%d", finalTotal, maxIndex)
	}
}
