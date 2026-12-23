package api

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"yrm_transfer/internal/auth"
	"yrm_transfer/internal/db"
	"yrm_transfer/internal/files"
)

type client struct {
	t    *testing.T
	base string
	http *http.Client
	csrf string
}

func (c *client) do(method, path string, body any, into any) int {
	c.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = strings.NewReader(string(b))
	}
	req, _ := http.NewRequest(method, c.base+path, rd)
	req.Header.Set("X-CSRF-Token", c.csrf)
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	if into != nil {
		if err := json.NewDecoder(res.Body).Decode(into); err != nil {
			c.t.Fatalf("%s %s: %v", method, path, err)
		}
	}
	return res.StatusCode
}

func start(t *testing.T) (*db.Store, func() *client) {
	t.Helper()
	store, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	fileStore, err := files.Open(filepath.Join(store.DataDir, "files"))
	if err != nil {
		t.Fatal(err)
	}
	app := New(store, auth.NewManager(store), fileStore, fstest.MapFS{"index.html": {Data: []byte("page")}}, 30*24*time.Hour, 7*24*time.Hour)
	ts := httptest.NewServer(app)
	t.Cleanup(func() { app.Close(); ts.Close(); store.Close() })
	return store, func() *client {
		jar, _ := cookiejar.New(nil)
		return &client{t: t, base: ts.URL, http: &http.Client{Jar: jar}}
	}
}

func (c *client) signIn(path string) {
	c.t.Helper()
	var out struct{ CSRFToken string }
	if code := c.do("POST", path, map[string]any{"username": "me", "password": "long-password", "remember": true}, &out); code != 200 {
		c.t.Fatalf("%s: %d", path, code)
	}
	c.csrf = out.CSRFToken
}

func (c *client) add(id, text string) db.Item {
	c.t.Helper()
	var it db.Item
	if code := c.do("POST", "/api/items", map[string]string{"clientId": id, "text": text}, &it); code != 200 {
		c.t.Fatalf("add %q: %d", text, code)
	}
	return it
}

type page struct {
	Pins, Items []db.Item
	HasMore     bool
}

func (c *client) list(query string) (p page) {
	c.t.Helper()
	if code := c.do("GET", "/api/items?"+query, nil, &p); code != 200 {
		c.t.Fatalf("list %s: %d", query, code)
	}
	return p
}

func TestAccess(t *testing.T) {
	_, dial := start(t)
	c := dial()
	for _, path := range []string{"/api/items", "/api/events"} {
		if code := c.do("GET", path, nil, nil); code != 401 {
			t.Errorf("%s without a session: %d", path, code)
		}
	}
	c.signIn("/api/auth/setup")
	if code := dial().do("POST", "/api/auth/setup", map[string]string{"username": "x", "password": "long-password"}, nil); code != 403 {
		t.Errorf("second setup: %d", code)
	}
	good := c.csrf
	c.csrf = "wrong"
	if code := c.do("POST", "/api/items", map[string]string{"text": "a"}, nil); code != 403 {
		t.Errorf("wrong csrf token: %d", code)
	}
	c.csrf = good

	d := dial()
	for i := range 6 {
		want := 401
		if i == 5 {
			want = 429
		}
		if code := d.do("POST", "/api/auth/login", map[string]string{"username": "me", "password": "nope"}, nil); code != want {
			t.Errorf("wrong password %d: %d", i, code)
		}
	}
}

func TestPasswordChangeSignsOthersOut(t *testing.T) {
	_, dial := start(t)
	a, b := dial(), dial()
	a.signIn("/api/auth/setup")
	b.signIn("/api/auth/login")
	if code := a.do("POST", "/api/auth/password", map[string]string{"currentPassword": "nope", "newPassword": "another-password"}, nil); code != 403 {
		t.Errorf("wrong current password: %d", code)
	}
	if code := a.do("POST", "/api/auth/password", map[string]string{"currentPassword": "long-password", "newPassword": "another-password"}, nil); code != 200 {
		t.Fatalf("change: %d", code)
	}
	if a.do("GET", "/api/items", nil, nil) != 200 || b.do("GET", "/api/items", nil, nil) != 401 {
		t.Error("only the other device should be signed out")
	}
}

func TestClassify(t *testing.T) {
	for in, want := range map[string][2]string{
		" https://example.com/a?b=1 \n": {"link", "https://example.com/a?b=1"},
		"HTTP://EXAMPLE.COM":            {"link", "HTTP://EXAMPLE.COM"},
		"see https://example.com":       {"text", "see https://example.com"},
		"https://a.com\nhttps://b.com":  {"text", "https://a.com\nhttps://b.com"},
		"https://":                      {"text", "https://"},
		"javascript:alert(1)":           {"text", "javascript:alert(1)"},
		"\n  indented\n  code\n\n":      {"text", "  indented\n  code"},
		" \n\t ":                        {"text", ""},
	} {
		if kind, text := classify(in); kind != want[0] || text != want[1] {
			t.Errorf("classify(%q) = %q, %q", in, kind, text)
		}
	}
}

func TestTimeline(t *testing.T) {
	_, dial := start(t)
	c := dial()
	c.signIn("/api/auth/setup")

	first := c.add("client-0001", "hello 100%")
	if again := c.add("client-0001", "hello 100%"); again.ID != first.ID {
		t.Error("a retry added the item twice")
	}
	c.add("client-0002", "https://example.com/x")
	for i := range 60 {
		c.add(fmt.Sprintf("client-1%03d", i), fmt.Sprint("note ", i))
	}

	p := c.list("")
	if len(p.Items) != 50 || !p.HasMore || p.Items[0].Text != "note 59" {
		t.Fatalf("first page: %d items, more=%v", len(p.Items), p.HasMore)
	}
	p2 := c.list(fmt.Sprint("before=", p.Items[49].ID))
	if len(p2.Items) != 12 || p2.HasMore || p2.Items[11].ID != first.ID {
		t.Fatalf("second page: %d items, more=%v", len(p2.Items), p2.HasMore)
	}
	if n := len(c.list("filter=link").Items); n != 1 {
		t.Errorf("links: %d", n)
	}
	if n := len(c.list("q=100%25").Items); n != 1 {
		t.Errorf("search for 100%%: %d", n)
	}
	if n := len(c.list("q=%25").Items); n != 1 {
		t.Errorf("%% must not match everything: %d", n)
	}

	path := fmt.Sprint("/api/items/", first.ID)
	var it db.Item
	if c.do("POST", path+"/pin", map[string]bool{"pinned": true}, &it); it.PinnedAt == nil || it.ExpiresAt != nil {
		t.Errorf("pinned: %+v", it)
	}
	if p := c.list("filter=pin"); len(p.Pins) != 1 || len(p.Items) != 0 {
		t.Errorf("pin filter: %+v", p)
	}
	it = db.Item{}
	if c.do("POST", path+"/pin", map[string]bool{"pinned": false}, &it); it.PinnedAt != nil || it.ExpiresAt == nil {
		t.Errorf("unpinned: %+v", it)
	}
	if code := c.do("DELETE", path, nil, nil); code != 200 {
		t.Errorf("delete: %d", code)
	}
	if code := c.do("POST", path+"/pin", map[string]bool{"pinned": true}, nil); code != 404 {
		t.Errorf("pin after delete: %d", code)
	}
	if code := c.do("POST", path+"/restore", nil, nil); code != 200 {
		t.Errorf("restore: %d", code)
	}
	if n := len(c.list("q=hello").Items); n != 1 {
		t.Errorf("after restore: %d", n)
	}

	big := map[string]string{"clientId": "client-big1", "text": strings.Repeat("a", maxText+1)}
	if code := c.do("POST", "/api/items", big, nil); code != 413 {
		t.Errorf("too long: %d", code)
	}
}

func TestPurge(t *testing.T) {
	store, dial := start(t)
	c := dial()
	c.signIn("/api/auth/setup")
	old, pinned, deleted, fresh := c.add("client-0001", "old"), c.add("client-0002", "pinned"), c.add("client-0003", "deleted"), c.add("client-0004", "fresh")
	c.do("POST", fmt.Sprint("/api/items/", pinned.ID, "/pin"), map[string]bool{"pinned": true}, nil)
	c.do("DELETE", fmt.Sprint("/api/items/", deleted.ID), nil, nil)
	past := time.Now().Add(-time.Hour).UnixMilli()
	store.DB.Exec(`UPDATE items SET expires_at = ? WHERE id = ?`, past, old.ID)
	store.DB.Exec(`UPDATE items SET deleted_at = ? WHERE id = ?`, past, deleted.ID)

	if p := c.list(""); len(p.Items) != 1 || p.Items[0].ID != fresh.ID {
		t.Errorf("an expired item is still listed: %+v", p.Items)
	}
	removed, expired, err := store.Purge()
	if err != nil || len(removed) != 2 || len(expired) != 1 || expired[0] != old.ID {
		t.Errorf("purge: %v %v %v", removed, expired, err)
	}
	var n int
	store.DB.QueryRow(`SELECT COUNT(*) FROM items`).Scan(&n)
	if n != 2 {
		t.Errorf("%d rows left, want pinned and fresh", n)
	}
}

func TestEvents(t *testing.T) {
	_, dial := start(t)
	a, b := dial(), dial()
	a.signIn("/api/auth/setup")
	b.signIn("/api/auth/login")

	res, err := b.http.Get(b.base + "/api/events")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	lines := make(chan string, 20)
	go func() {
		defer close(lines)
		for sc := bufio.NewScanner(res.Body); sc.Scan(); {
			if strings.HasPrefix(sc.Text(), "event: ") {
				lines <- strings.TrimPrefix(sc.Text(), "event: ")
			}
		}
	}()
	next := func() string {
		select {
		case l, ok := <-lines:
			if !ok {
				return "closed"
			}
			return l
		case <-time.After(3 * time.Second):
			return "timeout"
		}
	}
	if got := next(); got != "hello" {
		t.Fatal(got)
	}
	it := a.add("client-0001", "hi")
	if got := next(); got != "item" {
		t.Error(got)
	}
	a.add("client-0001", "hi") // a retry is not news
	a.do("DELETE", fmt.Sprint("/api/items/", it.ID), nil, nil)
	if got := next(); got != "remove" {
		t.Error(got)
	}
	a.do("POST", "/api/auth/logout-all", nil, nil)
	if got := next(); got != "closed" {
		t.Errorf("stream of an ended session: %s", got)
	}
}

func TestFrameAncestors(t *testing.T) {
	for list, want := range map[string]string{
		"":                                      "",
		"http://10.0.0.2:10443/":                " http://10.0.0.2:10443",
		"https://a.example, http://b.example:1": " https://a.example http://b.example:1",
		"* http://* a.example javascript:x http://a;script-src": "",
	} {
		if got := readFrameAncestors(list); got != want {
			t.Errorf("%q = %q, want %q", list, got, want)
		}
	}
}
