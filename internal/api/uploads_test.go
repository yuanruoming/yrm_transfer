package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"yrm_transfer/internal/db"
)

func (c *client) startUpload(id, name string, size int, resume bool) (it db.Item, code int) {
	c.t.Helper()
	code = c.do("POST", "/api/uploads", map[string]any{"clientId": id, "name": name, "size": size, "resume": resume}, &it)
	return it, code
}

func (c *client) put(ctx context.Context, id int64, offset int, body io.Reader) (it db.Item, code int, err error) {
	req, _ := http.NewRequestWithContext(ctx, "PUT", fmt.Sprintf("%s/api/uploads/%d?offset=%d", c.base, id, offset), body)
	req.Header.Set("X-CSRF-Token", c.csrf)
	res, err := c.http.Do(req)
	if err != nil {
		return it, 0, err
	}
	defer res.Body.Close()
	_ = json.NewDecoder(res.Body).Decode(&it)
	return it, res.StatusCode, nil
}

func (c *client) get(path, rng string) (*http.Response, []byte) {
	c.t.Helper()
	req, _ := http.NewRequest("GET", c.base+path, nil)
	if rng != "" {
		req.Header.Set("Range", rng)
	}
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res, b
}

func TestUpload(t *testing.T) {
	_, dial := start(t)
	c := dial()
	c.signIn("/api/auth/setup")
	data := bytes.Repeat([]byte("0123456789"), 1000)
	bg := context.Background()

	it, code := c.startUpload("upload-0001", `C:\x\报告 "1".pdf`, len(data), false)
	if code != 200 || it.Ready || it.Text != `报告 "1".pdf` || it.Kind != "file" {
		t.Fatalf("start: %d %+v", code, it)
	}
	path := fmt.Sprint("/api/items/", it.ID)
	if res, _ := c.get(path+"/file", ""); res.StatusCode != 404 {
		t.Error("an unfinished file can be downloaded")
	}
	if code := c.do("POST", path+"/pin", map[string]bool{"pinned": true}, nil); code != 200 {
		t.Errorf("pin while uploading: %d", code)
	}
	if p := c.list(""); len(p.Pins) != 0 || len(p.Items) != 1 {
		t.Error("an unfinished upload was pinned")
	}
	if it, _, _ = c.put(bg, it.ID, 0, bytes.NewReader(data[:4000])); it.Received != 4000 || it.Ready {
		t.Errorf("first part: %+v", it)
	}
	if got, code, _ := c.put(bg, it.ID, 0, bytes.NewReader(data[:4000])); code != 409 || got.Received != 4000 {
		t.Errorf("the same part twice: %d %+v", code, got)
	}
	if got, code := c.startUpload("upload-0001", "x", len(data), true); code != 200 || got.ID != it.ID || got.Received != 4000 {
		t.Errorf("resume: %d %+v", code, got)
	}
	if _, code := c.startUpload("upload-0001", "x", 5, true); code != 409 {
		t.Errorf("resume with another file: %d", code)
	}
	if _, code, _ := c.put(bg, it.ID, 4000, bytes.NewReader(append(data[4000:len(data):len(data)], "too much"...))); code == 200 {
		t.Error("more data than announced was accepted")
	}
	got := c.list("").Items[0]
	it, code, _ = c.put(bg, it.ID, int(got.Received), bytes.NewReader(data[got.Received:]))
	if code != 200 || !it.Ready || it.ExpiresAt == nil {
		t.Fatalf("last part: %d %+v", code, it)
	}
	if d := time.Until(time.UnixMilli(*it.ExpiresAt)); d > 7*24*time.Hour || d < 6*24*time.Hour {
		t.Errorf("kept for %v", d)
	}

	res, body := c.get(path+"/file", "")
	if !bytes.Equal(body, data) || !strings.HasPrefix(res.Header.Get("Content-Disposition"), "attachment") {
		t.Errorf("download: %d bytes, %v", len(body), res.Header)
	}
	if res, body := c.get(path+"/file", "bytes=10-19"); res.StatusCode != 206 || string(body) != "0123456789" {
		t.Errorf("range: %d %q", res.StatusCode, body)
	}
	if res, _ := dial().get(path+"/file", ""); res.StatusCode != 401 {
		t.Errorf("download without a session: %d", res.StatusCode)
	}
	if n := len(c.list("filter=file&q=%E6%8A%A5%E5%91%8A").Items); n != 1 {
		t.Errorf("search by name: %d", n)
	}

	// Deleting keeps the file until Undo is over.
	c.do("DELETE", path, nil, nil)
	c.do("POST", path+"/restore", nil, nil)
	if _, body := c.get(path+"/file", ""); len(body) != len(data) {
		t.Error("the file is gone after Undo")
	}
}

func TestUploadCancelAndEmpty(t *testing.T) {
	store, dial := start(t)
	c := dial()
	c.signIn("/api/auth/setup")
	it, _ := c.startUpload("upload-0001", "a.bin", 100, false)
	if code := c.do("DELETE", fmt.Sprint("/api/items/", it.ID), nil, nil); code != 200 {
		t.Fatalf("cancel: %d", code)
	}
	if left, _ := os.ReadDir(filepath.Join(store.DataDir, "files")); len(left) != 0 {
		t.Errorf("left after cancel: %v", left)
	}
	if _, code := c.startUpload("upload-0001", "a.bin", 100, true); code != 404 {
		t.Errorf("resume after cancel: %d", code)
	}
	if it, code := c.startUpload("upload-0002", "empty.txt", 0, false); code != 200 || !it.Ready {
		t.Errorf("empty file: %d %+v", code, it)
	}
	if _, code := c.startUpload("upload-0003", "big", maxFile+1, false); code != 413 {
		t.Errorf("too big: %d", code)
	}
}

// A connection that died without a word must not block the one that continues.
func TestUploadTakeover(t *testing.T) {
	_, dial := start(t)
	c := dial()
	c.signIn("/api/auth/setup")
	it, _ := c.startUpload("upload-0001", "a.bin", 10, false)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	pr, pw := io.Pipe()
	defer pw.Close()
	go c.put(ctx, it.ID, 0, pr)
	pw.Write([]byte("01234"))
	var got db.Item
	for range 100 {
		if got, _ = c.startUpload("upload-0001", "a.bin", 10, true); got.Received == 5 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if got.Received != 5 {
		t.Fatalf("received %d", got.Received)
	}
	begin := time.Now()
	got, code, err := c.put(context.Background(), it.ID, 5, strings.NewReader("56789"))
	if err != nil || code != 200 || !got.Ready || time.Since(begin) > 3*time.Second {
		t.Errorf("takeover after %v: %d %v %+v", time.Since(begin), code, err, got)
	}
	if _, body := c.get(fmt.Sprintf("/api/items/%d/file", it.ID), ""); string(body) != "0123456789" {
		t.Errorf("content %q", body)
	}
}

func TestPicture(t *testing.T) {
	_, dial := start(t)
	c := dial()
	c.signIn("/api/auth/setup")
	var buf bytes.Buffer
	jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 800, 400)), nil)
	it, _ := c.startUpload("upload-0001", "IMG.JPG", buf.Len(), false)
	c.put(context.Background(), it.ID, 0, bytes.NewReader(buf.Bytes()))
	path := fmt.Sprintf("/api/items/%d", it.ID)
	res, body := c.get(path+"/thumb", "")
	cfg, _, err := image.DecodeConfig(bytes.NewReader(body))
	if err != nil || cfg.Width != 240 || cfg.Height != 120 {
		t.Errorf("thumb: %d %v %+v", res.StatusCode, err, cfg)
	}
	res, _ = c.get(path+"/file", "")
	if res.Header.Get("Content-Type") != "image/jpeg" || !strings.HasPrefix(res.Header.Get("Content-Disposition"), "inline") {
		t.Errorf("view: %v", res.Header)
	}
}

func TestVideoThumb(t *testing.T) {
	_, dial := start(t)
	c := dial()
	c.signIn("/api/auth/setup")
	send := func(id int64, body []byte) int {
		t.Helper()
		req, _ := http.NewRequest("PUT", fmt.Sprintf("%s/api/items/%d/thumb", c.base, id), bytes.NewReader(body))
		req.Header.Set("X-CSRF-Token", c.csrf)
		res, err := c.http.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	var buf bytes.Buffer
	jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 480, 270)), nil)

	it, _ := c.startUpload("upload-0001", "a.mp4", 5, false)
	if code := send(it.ID, []byte("<script>")); code != 400 {
		t.Errorf("not a picture: %d", code)
	}
	if code := send(it.ID, make([]byte, maxVideoThumb+1)); code != 413 {
		t.Errorf("too large: %d", code)
	}
	path := fmt.Sprintf("/api/items/%d/thumb", it.ID)
	c.put(context.Background(), it.ID, 0, strings.NewReader("video"))
	if res, _ := c.get(path, ""); res.StatusCode != 404 {
		t.Errorf("without a preview: %d", res.StatusCode)
	}
	if code := send(it.ID, buf.Bytes()); code != 200 {
		t.Errorf("send: %d", code)
	}
	res, body := c.get(path, "")
	cfg, _, err := image.DecodeConfig(bytes.NewReader(body))
	if err != nil || cfg.Width != 240 {
		t.Errorf("preview: %d %v %+v", res.StatusCode, err, cfg)
	}
	other, _ := c.startUpload("upload-0002", "a.pdf", 5, false)
	if code := send(other.ID, buf.Bytes()); code != 404 {
		t.Errorf("preview of a document: %d", code)
	}
}

func TestClassifyFile(t *testing.T) {
	for _, c := range [][3]string{
		{"a.MP4", "", "video"}, {"a.svg", "image/svg+xml", "file"}, {"a.html", "text/html", "file"},
		{"image:123", "image/jpeg", "image"}, {"a.heic", "image/heic", "file"}, {"noext", "text/html", "file"},
	} {
		if kind, _ := classifyFile(c[0], c[1]); kind != c[2] {
			t.Errorf("%s (%s) = %s", c[0], c[1], kind)
		}
	}
}
