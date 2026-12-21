package api

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"time"
)

// UploadOptions describes a single file upload.
type UploadOptions struct {
	ShareID   string
	FilePath  string
	FileName  string
	Size      int64
	ChunkSize int64
	Progress  func(sent int64)
}

type uploadInitResponse struct {
	DirectToS3 bool     `json:"directToS3"`
	UploadID   string   `json:"uploadId"`
	URLs       []string `json:"urls"`
	FileID     string   `json:"fileId"`
}

type s3Part struct {
	ETag       string `json:"ETag"`
	PartNumber int    `json:"PartNumber"`
}

type s3Session struct {
	uploadID string
	urls     []string
	parts    []s3Part
}

// UploadFile uploads one file in chunks and finalizes S3 multipart uploads
// when the server asks for direct uploads.
func (c *Client) UploadFile(ctx context.Context, opt UploadOptions) error {
	if opt.ChunkSize <= 0 {
		opt.ChunkSize = defaultChunkSize
	}
	if opt.FileName == "" {
		opt.FileName = "file"
	}
	if opt.Progress == nil {
		opt.Progress = func(int64) {}
	}

	f, err := os.Open(opt.FilePath)
	if err != nil {
		return fmt.Errorf("開啟檔案失敗: %w", err)
	}
	defer f.Close()

	total := totalChunks(opt.Size, opt.ChunkSize)
	fileID := NewUUID()

	var s3 *s3Session
	initialized := false
	success := false
	defer func() {
		if s3 != nil && !success {
			c.abortS3(opt.ShareID, fileID, opt.FileName, s3.uploadID)
		}
	}()

	for i := int64(0); i < total; {
		data, err := readChunk(f, i, opt.Size, opt.ChunkSize)
		if err != nil {
			return err
		}

		if !initialized {
			initialized = true
			initResp, initErr := c.uploadInit(ctx, opt.ShareID, fileID, opt.FileName, total)
			if initErr == nil && initResp.DirectToS3 {
				s3 = &s3Session{uploadID: initResp.UploadID, urls: initResp.URLs}
				if int64(len(initResp.URLs)) < total {
					return fmt.Errorf("伺服器回傳的 S3 上傳網址數量不足")
				}
			}
			// Any init failure falls back to proxied upload, matching the web UI.
		}

		if s3 != nil {
			etag, putErr := c.putS3Chunk(ctx, s3.urls[i], data, opt.ChunkSize, i, opt.Progress)
			if putErr != nil {
				return putErr
			}
			s3.parts = append(s3.parts, s3Part{ETag: etag, PartNumber: int(i) + 1})
		} else {
			err = c.putProxiedChunkWithRetry(ctx, opt.ShareID, fileID, opt.FileName, i, total, data, opt.ChunkSize, opt.Progress)
			if err != nil {
				var apiErr *Error
				if errors.As(err, &apiErr) && apiErr.Code == "unexpected_chunk_index" {
					next := int64(apiErr.ExpectedChunkIndex)
					if next == total {
						i = total
						opt.Progress(opt.Size)
						continue
					}
					if next >= 0 && next < total && next != i {
						i = next
						opt.Progress(minInt64(i*opt.ChunkSize, opt.Size))
						continue
					}
				}
				return err
			}
		}

		i++
		opt.Progress(minInt64(i*opt.ChunkSize, opt.Size))
	}

	if s3 != nil {
		if err := c.completeS3(ctx, opt.ShareID, fileID, opt.FileName, s3); err != nil {
			return err
		}
	}
	success = true
	return nil
}

func totalChunks(size, chunkSize int64) int64 {
	if size <= 0 {
		return 1
	}
	return (size + chunkSize - 1) / chunkSize
}

func readChunk(f *os.File, index, size, chunkSize int64) ([]byte, error) {
	offset := index * chunkSize
	if offset >= size {
		return nil, nil
	}
	n := chunkSize
	if offset+n > size {
		n = size - offset
	}
	buf := make([]byte, n)
	if n == 0 {
		return buf, nil
	}
	if _, err := io.ReadFull(io.NewSectionReader(f, offset, n), buf); err != nil {
		return nil, fmt.Errorf("讀取檔案失敗: %w", err)
	}
	return buf, nil
}

func (c *Client) uploadInit(ctx context.Context, shareID, fileID, name string, total int64) (uploadInitResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	var resp uploadInitResponse
	body := map[string]any{
		"id":          fileID,
		"name":        name,
		"totalChunks": total,
	}
	err := c.doJSON(ctx, "POST", "/shares/"+url.PathEscape(shareID)+"/files/upload-init", body, &resp)
	return resp, err
}

func (c *Client) putProxiedChunkWithRetry(
	ctx context.Context,
	shareID, fileID, name string,
	index, total int64,
	data []byte,
	chunkSize int64,
	progress func(int64),
) error {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		err := c.putProxiedChunk(ctx, shareID, fileID, name, index, total, data, chunkSize, progress)
		if err == nil {
			return nil
		}
		lastErr = err
		if !retryable(err) {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(attempt+1) * time.Second):
		}
	}
	return lastErr
}

func (c *Client) putProxiedChunk(
	ctx context.Context,
	shareID, fileID, name string,
	index, total int64,
	data []byte,
	chunkSize int64,
	progress func(int64),
) error {
	q := url.Values{}
	q.Set("id", fileID)
	q.Set("name", name)
	q.Set("chunkIndex", strconv.FormatInt(index, 10))
	q.Set("totalChunks", strconv.FormatInt(total, 10))

	base := index * chunkSize
	body := &progressReader{
		r:    bytes.NewReader(data),
		base: base,
		cb:   progress,
	}

	reqCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()

	req, err := c.newRequest(reqCtx, "POST", "/shares/"+url.PathEscape(shareID)+"/files?"+q.Encode(), body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	req.ContentLength = int64(len(data))

	var resp struct {
		ID string `json:"id"`
	}
	return c.send(req, &resp)
}

func (c *Client) putS3Chunk(ctx context.Context, rawURL string, data []byte, chunkSize, index int64, progress func(int64)) (string, error) {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		etag, err := c.doPutS3(ctx, rawURL, data, chunkSize, index, progress)
		if err == nil {
			return etag, nil
		}
		lastErr = err
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(time.Duration(attempt+1) * time.Second):
		}
	}
	return "", lastErr
}

func (c *Client) doPutS3(ctx context.Context, rawURL string, data []byte, chunkSize, index int64, progress func(int64)) (string, error) {
	reqCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()

	body := &progressReader{
		r:    bytes.NewReader(data),
		base: index * chunkSize,
		cb:   progress,
	}
	req, err := http.NewRequestWithContext(reqCtx, "PUT", rawURL, body)
	if err != nil {
		return "", err
	}
	req.ContentLength = int64(len(data))
	req.Header.Set("Content-Type", "application/octet-stream")

	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("S3 上傳失敗: HTTP %d", resp.StatusCode)
	}
	etag := resp.Header.Get("ETag")
	if etag == "" {
		return "", fmt.Errorf("S3 回應缺少 ETag")
	}
	return etag, nil
}

func (c *Client) completeS3(ctx context.Context, shareID, fileID, name string, s3 *s3Session) error {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	body := map[string]any{
		"id":       fileID,
		"name":     name,
		"uploadId": s3.uploadID,
		"parts":    s3.parts,
	}
	return c.doJSON(ctx, "POST", "/shares/"+url.PathEscape(shareID)+"/files/upload-complete", body, nil)
}

func (c *Client) abortS3(shareID, fileID, name, uploadID string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	body := map[string]any{
		"id":       fileID,
		"name":     name,
		"uploadId": uploadID,
	}
	_ = c.doJSON(ctx, "POST", "/shares/"+url.PathEscape(shareID)+"/files/upload-abort", body, nil)
}

func retryable(err error) bool {
	var apiErr *Error
	if !errors.As(err, &apiErr) {
		return true
	}
	if apiErr.Code == "unexpected_chunk_index" {
		return false
	}
	if apiErr.StatusCode == http.StatusRequestTimeout || apiErr.StatusCode == http.StatusTooManyRequests {
		return true
	}
	return apiErr.StatusCode >= 500
}

type progressReader struct {
	r    io.Reader
	base int64
	read int64
	cb   func(int64)
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	if n > 0 {
		p.read += int64(n)
		if p.cb != nil {
			p.cb(p.base + p.read)
		}
	}
	return n, err
}

func minInt64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}

// FileUpload is one file in a multi-file upload.
type FileUpload struct {
	Path string
	Name string
	Size int64
}

// FilesProgress reports overall progress across several files.
type FilesProgress struct {
	Index     int
	FileSent  int64
	TotalSent int64
}

// UploadFiles uploads files sequentially and reports aggregate progress.
func (c *Client) UploadFiles(ctx context.Context, shareID string, files []FileUpload, chunkSize int64, progress func(FilesProgress)) error {
	if len(files) == 0 {
		return fmt.Errorf("沒有可上傳的檔案")
	}
	var total int64
	for i, file := range files {
		base := total
		if err := c.UploadFile(ctx, UploadOptions{
			ShareID:   shareID,
			FilePath:  file.Path,
			FileName:  file.Name,
			Size:      file.Size,
			ChunkSize: chunkSize,
			Progress: func(sent int64) {
				if progress != nil {
					progress(FilesProgress{Index: i, FileSent: sent, TotalSent: base + sent})
				}
			},
		}); err != nil {
			return err
		}
		total += file.Size
		if progress != nil {
			progress(FilesProgress{Index: i, FileSent: file.Size, TotalSent: total})
		}
	}
	return nil
}
