package server

import (
	"bytes"
	"encoding/json"
	"io"
	"io/fs"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"tinyrss/internal/feeds"
	"tinyrss/internal/repository"
	"tinyrss/internal/store"
)

const token = "secret-token"

const testRSS = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0"><channel>
<title>Example Blog</title>
<link>https://example.com/</link>
<description>desc</description>
<item><title>Hello</title><link>https://example.com/1</link><guid>g1</guid>
<pubDate>Mon, 02 Jan 2006 15:04:05 +0000</pubDate><description>sum</description></item>
</channel></rss>`

func newTestServer(t *testing.T) (*httptest.Server, *repository.Repo) {
	t.Helper()
	return newTestServerWithSPA(t, fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("<h1>tinyrss</h1>")}})
}

func newTestServerWithSPA(t *testing.T, spa fs.FS) (*httptest.Server, *repository.Repo) {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	repo := repository.NewRepo(st.DB)
	fetcher := feeds.NewFetcher(repo)
	s := New(repo, fetcher, token, spa)
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(func() {
		ts.Close()
		st.Close()
	})
	return ts, repo
}

func do(t *testing.T, ts *httptest.Server, method, path, token string, body io.Reader) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, ts.URL+path, body)
	if err != nil {
		t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp, data
}

func decode[T any](t *testing.T, data []byte) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(data, &v); err != nil {
		t.Fatalf("decode %s: %v", data, err)
	}
	return v
}

func TestAuthGuard(t *testing.T) {
	ts, _ := newTestServer(t)

	// Health is auth-exempt.
	resp, _ := do(t, ts, "GET", "/api/health", "", nil)
	if resp.StatusCode != 200 {
		t.Fatalf("health status = %d", resp.StatusCode)
	}

	// Everything else requires a token.
	resp, body := do(t, ts, "GET", "/api/feeds", "", nil)
	if resp.StatusCode != 401 {
		t.Fatalf("no-token status = %d, body=%s", resp.StatusCode, body)
	}
	if decode[map[string]string](t, body)["error"] != "unauthorized" {
		t.Fatalf("unexpected body %s", body)
	}
	if decode[map[string]string](t, body)["code"] != "unauthorized" {
		t.Fatalf("unexpected error code %s", body)
	}

	if resp, _ := do(t, ts, "GET", "/api/feeds", "wrong", nil); resp.StatusCode != 401 {
		t.Fatalf("wrong-token status = %d", resp.StatusCode)
	}
	if resp, _ := do(t, ts, "GET", "/api/feeds", token, nil); resp.StatusCode != 200 {
		t.Fatalf("valid-token status = %d", resp.StatusCode)
	}
}

func TestAPIErrorCodes(t *testing.T) {
	ts, _ := newTestServer(t)

	type errorBody struct {
		Error  string         `json:"error"`
		Code   string         `json:"code"`
		Params map[string]any `json:"params"`
	}
	check := func(code string, body []byte) {
		t.Helper()
		got := decode[errorBody](t, body)
		if got.Code != code || got.Error == "" {
			t.Fatalf("error body = %+v, want code %q", got, code)
		}
	}

	resp, body := do(t, ts, "POST", "/api/feeds", token, strings.NewReader(`{}`))
	if resp.StatusCode != 400 {
		t.Fatalf("missing feed url status = %d", resp.StatusCode)
	}
	check("feed_url_required", body)

	resp, body = do(t, ts, "POST", "/api/folders", token, strings.NewReader(`{"name":""}`))
	if resp.StatusCode != 400 {
		t.Fatalf("missing folder name status = %d", resp.StatusCode)
	}
	check("folder_name_required", body)

	resp, body = do(t, ts, "GET", "/api/feeds/99999", token, nil)
	if resp.StatusCode != 404 {
		t.Fatalf("missing feed status = %d", resp.StatusCode)
	}
	check("feed_not_found", body)

	resp, body = do(t, ts, "GET", "/api/render?item_id=0", token, nil)
	if resp.StatusCode != 400 {
		t.Fatalf("missing item id status = %d", resp.StatusCode)
	}
	check("item_id_required", body)

	resp, body = do(t, ts, "POST", "/api/feeds", token, strings.NewReader(`{"feed_url":"https://example.com/rss","proxy_url":"ftp://x"}`))
	if resp.StatusCode != 400 {
		t.Fatalf("invalid proxy status = %d", resp.StatusCode)
	}
	check("proxy_invalid", body)
	if decode[errorBody](t, body).Params["detail"] == nil {
		t.Fatal("proxy error missing detail param")
	}

	resp, body = do(t, ts, "PUT", "/api/settings", token, strings.NewReader(`{"refresh_interval_seconds":0}`))
	if resp.StatusCode != 400 {
		t.Fatalf("invalid refresh interval status = %d", resp.StatusCode)
	}
	check("settings_refresh_interval_invalid", body)

	resp, body = do(t, ts, "POST", "/api/folders", token, strings.NewReader(`{"name":"Tech"}`))
	if resp.StatusCode != 200 {
		t.Fatalf("create folder status = %d", resp.StatusCode)
	}
	resp, body = do(t, ts, "POST", "/api/folders", token, strings.NewReader(`{"name":"Tech"}`))
	if resp.StatusCode != 409 {
		t.Fatalf("duplicate folder status = %d", resp.StatusCode)
	}
	check("folder_name_conflict", body)
}

func TestFeedLifecycleAndItems(t *testing.T) {
	ts, _ := newTestServer(t)
	feedSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-None-Match") == `"e1"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"e1"`)
		_, _ = w.Write([]byte(testRSS))
	}))
	defer feedSrv.Close()

	resp, body := do(t, ts, "POST", "/api/folders", token, strings.NewReader(`{"name":"Tech"}`))
	if resp.StatusCode != 200 {
		t.Fatalf("create folder: %d %s", resp.StatusCode, body)
	}
	folder := decode[repository.Folder](t, body)
	if folder.ID == 0 || folder.Name != "Tech" {
		t.Fatalf("unexpected folder %+v", folder)
	}

	resp, body = do(t, ts, "POST", "/api/feeds", token, strings.NewReader(`{"feed_url":"`+feedSrv.URL+`/feed"}`))
	if resp.StatusCode != 200 {
		t.Fatalf("create feed: %d %s", resp.StatusCode, body)
	}
	feed := decode[repository.Feed](t, body)
	// No content is fetched on create: the title falls back to the URL and the
	// feed has no items yet.
	if feed.ID == 0 || feed.Title != feedSrv.URL+"/feed" || feed.Unread != 0 {
		t.Fatalf("unexpected feed %+v", feed)
	}

	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("<html>not a feed</html>"))
	}))
	defer bad.Close()
	// An unverified URL is stored as-is; create performs no fetch.
	resp, body = do(t, ts, "POST", "/api/feeds", token, strings.NewReader(`{"feed_url":"`+bad.URL+`/x"}`))
	if resp.StatusCode != 200 {
		t.Fatalf("unverified feed create status = %d, body=%s", resp.StatusCode, body)
	}

	// A manual refresh ingests the item.
	resp, body = do(t, ts, "POST", "/api/feeds/"+itoa(feed.ID)+"/refresh", token, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("refresh: %d %s", resp.StatusCode, body)
	}
	ref := decode[map[string]any](t, body)
	if ref["new_items"].(float64) != 1 {
		t.Fatalf("refresh new_items = %v", ref["new_items"])
	}

	// Items list has the one unread item, detail includes content.
	resp, body = do(t, ts, "GET", "/api/items", token, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("items: %d %s", resp.StatusCode, body)
	}
	list := decode[struct {
		Items []repository.FeedItem `json:"items"`
		Total int          `json:"total"`
	}](t, body)
	if list.Total != 1 || len(list.Items) != 1 {
		t.Fatalf("list total=%d len=%d", list.Total, len(list.Items))
	}
	item := list.Items[0]
	if item.Content != "" || item.Summary != "" {
		t.Error("list items must not include content/summary")
	}
	var rawList struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(body, &rawList); err != nil {
		t.Fatalf("decode raw items: %v", err)
	}
	rawItem := rawList.Items[0]
	for _, key := range []string{"feed_id", "feed_title", "feed_site_url", "feed_url", "folder_id"} {
		if _, ok := rawItem[key]; ok {
			t.Errorf("item JSON still has flat field %q", key)
		}
	}
	feedJSON, ok := rawItem["feed"].(map[string]any)
	if !ok {
		t.Fatalf("item feed is not an object: %s", body)
	}
	for _, key := range []string{"id", "title", "feed_url", "site_url", "description", "proxy_url", "render_mode",
		"folder_id", "etag", "last_modified", "last_fetched_at", "fetch_error", "unread", "created_at", "updated_at"} {
		if _, ok := feedJSON[key]; !ok {
			t.Errorf("item feed JSON missing %q", key)
		}
	}
	resp, body = do(t, ts, "GET", "/api/feeds/"+itoa(feed.ID), token, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("get feed: %d %s", resp.StatusCode, body)
	}
	apiFeed := decode[repository.Feed](t, body)
	if !reflect.DeepEqual(item.Feed, apiFeed) {
		t.Fatalf("item feed = %+v, want %+v", item.Feed, apiFeed)
	}
	resp, body = do(t, ts, "GET", "/api/items/"+itoa(item.ID), token, nil)
	detail := decode[repository.FeedItem](t, body)
	if detail.Summary != "sum" {
		t.Fatalf("detail summary = %q", detail.Summary)
	}

	resp, _ = do(t, ts, "POST", "/api/items/"+itoa(item.ID)+"/read", token, nil)
	if resp.StatusCode != 204 {
		t.Fatalf("mark read status = %d", resp.StatusCode)
	}
	resp, body = do(t, ts, "GET", "/api/feeds/"+itoa(feed.ID), token, nil)
	if decode[repository.Feed](t, body).Unread != 0 {
		t.Fatalf("unread after read: %s", body)
	}

	// Creating a feed with a folder_id attaches it to that group.
	resp, body = do(t, ts, "POST", "/api/feeds", token, strings.NewReader(
		`{"feed_url":"`+feedSrv.URL+`/feed2","folder_id":`+itoa(folder.ID)+`}`))
	if resp.StatusCode != 200 {
		t.Fatalf("create feed in folder: %d %s", resp.StatusCode, body)
	}
	folderFeed := decode[repository.Feed](t, body)
	if folderFeed.FolderID == nil || *folderFeed.FolderID != folder.ID {
		t.Fatalf("feed folder_id = %v, want %d", folderFeed.FolderID, folder.ID)
	}
}

func TestUpdateFeed(t *testing.T) {
	ts, _ := newTestServer(t)
	feedSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write([]byte(testRSS))
	}))
	defer feedSrv.Close()

	resp, body := do(t, ts, "POST", "/api/feeds", token, strings.NewReader(`{"feed_url":"`+feedSrv.URL+`/feed"}`))
	if resp.StatusCode != 200 {
		t.Fatalf("create feed: %d %s", resp.StatusCode, body)
	}
	feed := decode[repository.Feed](t, body)

	resp, body = do(t, ts, "POST", "/api/folders", token, strings.NewReader(`{"name":"Down"}`))
	if resp.StatusCode != 200 {
		t.Fatalf("create folder: %d %s", resp.StatusCode, body)
	}
	folder := decode[repository.Folder](t, body)

	resp, body = do(t, ts, "PUT", "/api/feeds/"+itoa(feed.ID), token, strings.NewReader(
		`{"title":"Renamed","site_url":"https://news.example/","description":"new desc","folder_id":`+itoa(folder.ID)+`}`))
	if resp.StatusCode != 200 {
		t.Fatalf("update feed: %d %s", resp.StatusCode, body)
	}
	updated := decode[repository.Feed](t, body)
	if updated.Title != "Renamed" || updated.SiteURL != "https://news.example/" ||
		updated.Description != "new desc" || updated.FolderID == nil || *updated.FolderID != folder.ID {
		t.Fatalf("unexpected updated feed %+v", updated)
	}

	// Change the URL (distinct path) and clear the group; probe must succeed.
	altered := `{"title":"Renamed","feed_url":"` + feedSrv.URL + `/feed2","site_url":"https://site2.example/","description":"d2","folder_id":null}`
	resp, body = do(t, ts, "PUT", "/api/feeds/"+itoa(feed.ID), token, strings.NewReader(altered))
	if resp.StatusCode != 200 {
		t.Fatalf("update feed url: %d %s", resp.StatusCode, body)
	}
	updated = decode[repository.Feed](t, body)
	if updated.FeedURL != feedSrv.URL+"/feed2" || updated.SiteURL != "https://site2.example/" || updated.Description != "d2" {
		t.Fatalf("unexpected url update %+v", updated)
	}
	if updated.FolderID != nil {
		t.Fatalf("folder_id should be NULL, got %v", updated.FolderID)
	}

	// Re-assign the folder, then a description-only PUT must leave the omitted
	// title and folder_id untouched.
	resp, body = do(t, ts, "PUT", "/api/feeds/"+itoa(feed.ID), token, strings.NewReader(`{"folder_id":`+itoa(folder.ID)+`}`))
	if resp.StatusCode != 200 {
		t.Fatalf("re-assign folder: %d %s", resp.StatusCode, body)
	}
	resp, body = do(t, ts, "PUT", "/api/feeds/"+itoa(feed.ID), token, strings.NewReader(`{"description":"d3"}`))
	if resp.StatusCode != 200 {
		t.Fatalf("description-only update: %d %s", resp.StatusCode, body)
	}
	updated = decode[repository.Feed](t, body)
	if updated.Title != "Renamed" || updated.FolderID == nil || *updated.FolderID != folder.ID || updated.Description != "d3" {
		t.Fatalf("omitted title/folder_id regressed: %+v", updated)
	}

	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("<html>not a feed</html>"))
	}))
	defer bad.Close()
	resp, body = do(t, ts, "PUT", "/api/feeds/"+itoa(feed.ID), token, strings.NewReader(`{"title":"Renamed","feed_url":"`+bad.URL+`/x"}`))
	if resp.StatusCode != 200 {
		t.Fatalf("changed feed url status = %d, body=%s", resp.StatusCode, body)
	}
	if decode[repository.Feed](t, body).FeedURL != bad.URL+"/x" {
		t.Fatalf("feed_url not stored as-is: %s", body)
	}

	resp, body = do(t, ts, "POST", "/api/feeds", token, strings.NewReader(`{"feed_url":"`+feedSrv.URL+`/feed3"}`))
	if resp.StatusCode != 200 {
		t.Fatalf("create second feed: %d %s", resp.StatusCode, body)
	}
	resp, body = do(t, ts, "PUT", "/api/feeds/"+itoa(feed.ID), token, strings.NewReader(`{"title":"Renamed","feed_url":"`+feedSrv.URL+`/feed3"}`))
	if resp.StatusCode != 409 {
		t.Fatalf("duplicate feed url status = %d, body=%s", resp.StatusCode, body)
	}
}

func TestDiscoverFeed(t *testing.T) {
	ts, _ := newTestServer(t)
	feedSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write([]byte(testRSS))
	}))
	defer feedSrv.Close()

	resp, body := do(t, ts, "POST", "/api/feeds/discover", token, strings.NewReader(`{"url":"`+feedSrv.URL+`/feed"}`))
	if resp.StatusCode != 200 {
		t.Fatalf("discover: %d %s", resp.StatusCode, body)
	}
	d := decode[feeds.Discovered](t, body)
	if d.Title != "Example Blog" || d.SiteURL != "https://example.com/" || d.Description != "desc" {
		t.Fatalf("unexpected discover result %+v", d)
	}
	if d.FeedURL != feedSrv.URL+"/feed" {
		t.Fatalf("feed_url = %q", d.FeedURL)
	}

	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("<html>not a feed</html>"))
	}))
	defer bad.Close()
	if resp, _ := do(t, ts, "POST", "/api/feeds/discover", token, strings.NewReader(`{"url":"`+bad.URL+`/x"}`)); resp.StatusCode != 422 {
		t.Fatalf("bad discover status = %d", resp.StatusCode)
	}
}

func TestStatsAndReadAll(t *testing.T) {
	ts, repo := newTestServer(t)
	folder, _ := repo.CreateFolder("F")
	feed, _ := repo.CreateFeed(repository.Feed{Title: "B", FeedURL: "https://b.example/rss", FolderID: &folder.ID})
	repo.AddItems(feed.ID, []repository.FeedItem{
		{GUID: "a", Title: "one"},
		{GUID: "b", Title: "two"},
	})

	resp, body := do(t, ts, "GET", "/api/stats", token, nil)
	stats := decode[map[string]any](t, body)
	if stats["feeds"].(float64) != 1 || stats["items"].(float64) != 2 || stats["unread"].(float64) != 2 {
		t.Fatalf("stats = %s", body)
	}

	resp, body = do(t, ts, "POST", "/api/items/read-all?feed_id="+itoa(feed.ID), token, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("read-all: %d %s", resp.StatusCode, body)
	}
	if decode[map[string]any](t, body)["count"].(float64) != 2 {
		t.Fatalf("read-all body %s", body)
	}
	if _, body := do(t, ts, "GET", "/api/stats", token, nil); decode[map[string]any](t, body)["unread"].(float64) != 0 {
		t.Fatalf("unread after read-all: %s", body)
	}
}

func TestOPMLOverHTTP(t *testing.T) {
	ts, _ := newTestServer(t)

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "subs.opml")
	fw.Write([]byte(`<?xml version="1.0"?><opml version="2.0"><body>
		<outline text="News"><outline type="rss" text="NYT" xmlUrl="https://www.nytimes.com/services/xml/rss/nyt/HomePage.xml"/></outline>
	</body></opml>`))
	mw.Close()

	req, _ := http.NewRequest("POST", ts.URL+"/api/opml/import", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("import: %d %s", resp.StatusCode, data)
	}
	if decode[map[string]any](t, data)["added"].(float64) != 1 {
		t.Fatalf("import body %s", data)
	}

	resp, data = do(t, ts, "GET", "/api/opml/export", token, nil)
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "application/xml" {
		t.Fatalf("export: %d ct=%q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	if !bytes.Contains(data, []byte("News")) || !bytes.Contains(data, []byte("xmlUrl")) {
		t.Fatalf("export body missing feeds: %s", data)
	}
}

func TestSetRenderMode(t *testing.T) {
	ts, repo := newTestServer(t)
	feed, _ := repo.CreateFeed(repository.Feed{Title: "B", FeedURL: "https://b.example/rss"})

	resp, body := do(t, ts, "POST", "/api/feeds/"+itoa(feed.ID)+"/render-mode", token, strings.NewReader(`{"render_mode":2}`))
	if resp.StatusCode != 200 {
		t.Fatalf("set render-mode: %d %s", resp.StatusCode, body)
	}
	if decode[repository.Feed](t, body).RenderMode != 2 {
		t.Fatalf("render_mode not persisted: %s", body)
	}

	if resp, _ := do(t, ts, "POST", "/api/feeds/"+itoa(feed.ID)+"/render-mode", token, strings.NewReader(`{"render_mode":3}`)); resp.StatusCode != 400 {
		t.Fatalf("invalid render_mode status = %d", resp.StatusCode)
	}
	if resp, _ := do(t, ts, "POST", "/api/feeds/99999/render-mode", token, strings.NewReader(`{"render_mode":1}`)); resp.StatusCode != 404 {
		t.Fatalf("missing feed status = %d", resp.StatusCode)
	}
}

func TestRenderEndpoint(t *testing.T) {
	ts, repo := newTestServer(t)

	page := `<html><head><title>Art</title><script>window.evil=1</script></head>
		<body><p onclick="evil()">Hello article</p><img src="/pic.png"></body></html>`
	var hits int
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if r.URL.Path == "/err" {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		_, _ = w.Write([]byte(page))
	}))
	defer upstream.Close()

	feed, err := repo.CreateFeed(repository.Feed{Title: "F", FeedURL: upstream.URL + "/feed"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.AddItems(feed.ID, []repository.FeedItem{
		{GUID: "art", Title: "Art", URL: upstream.URL + "/art"},
		{GUID: "err", Title: "Err", URL: upstream.URL + "/err"},
		{GUID: "bad", Title: "Bad", URL: "file:///etc/passwd"},
	}); err != nil {
		t.Fatal(err)
	}
	items, _, err := repo.ListItems(repository.ItemFilter{FeedID: feed.ID})
	if err != nil {
		t.Fatal(err)
	}
	byTitle := map[string]int{}
	for _, it := range items {
		byTitle[it.Title] = it.ID
	}

	// Auth required.
	if resp, _ := do(t, ts, "GET", "/api/render?item_id="+itoa(byTitle["Art"]), "", nil); resp.StatusCode != 401 {
		t.Fatalf("no-token status = %d", resp.StatusCode)
	}

	resp, body := do(t, ts, "GET", "/api/render?item_id="+itoa(byTitle["Art"]), token, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("render: %d %s", resp.StatusCode, body)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Fatalf("content-type = %q", ct)
	}
	if csp := resp.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "sandbox") {
		t.Fatalf("missing sandbox CSP: %q", csp)
	}
	if csp := resp.Header.Get("Content-Security-Policy"); strings.Contains(csp, "allow-scripts") {
		t.Fatalf("CSP must not allow scripts: %q", csp)
	}
	if !strings.Contains(string(body), `<base href="`+upstream.URL+`/art">`) {
		t.Fatalf("base not injected: %s", body)
	}
	if !strings.Contains(string(body), "Hello article") {
		t.Fatalf("page body missing: %s", body)
	}
	if !strings.Contains(string(body), `class="tinyrss-article"`) {
		t.Fatalf("custom styled wrapper missing: %s", body)
	}
	if strings.Contains(string(body), "<script") || strings.Contains(string(body), "onclick") {
		t.Fatalf("scripts not stripped from rendered page: %s", body)
	}

	// A second render of the same item is served from the DB cache.
	do(t, ts, "GET", "/api/render?item_id="+itoa(byTitle["Art"]), token, nil)
	if hits != 1 {
		t.Fatalf("upstream hits = %d, want 1 (cached)", hits)
	}

	if resp, _ := do(t, ts, "GET", "/api/render?item_id="+itoa(byTitle["Bad"]), token, nil); resp.StatusCode != 502 {
		t.Fatalf("bad scheme status = %d", resp.StatusCode)
	}

	if resp, _ := do(t, ts, "GET", "/api/render?item_id="+itoa(byTitle["Err"]), token, nil); resp.StatusCode != 502 {
		t.Fatalf("upstream error status = %d", resp.StatusCode)
	}

	if resp, _ := do(t, ts, "GET", "/api/render", token, nil); resp.StatusCode != 400 {
		t.Fatalf("missing item_id status = %d", resp.StatusCode)
	}
}

func TestRefreshAllProgressEndpoints(t *testing.T) {
	ts, repo := newTestServer(t)
	feedSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(testRSS))
	}))
	defer feedSrv.Close()
	if _, err := repo.CreateFeed(repository.Feed{Title: "F", FeedURL: feedSrv.URL + "/feed"}); err != nil {
		t.Fatal(err)
	}

	resp, body := do(t, ts, "POST", "/api/refresh", token, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("POST /api/refresh status = %d, body=%s", resp.StatusCode, body)
	}
	_ = decode[feeds.RefreshJob](t, body)

	// Poll until the job finishes; progress then reports the completed job.
	var job feeds.RefreshJob
	for i := 0; i < 200; i++ {
		resp, body = do(t, ts, "GET", "/api/refresh/progress", token, nil)
		if resp.StatusCode != 200 {
			t.Fatalf("progress status = %d", resp.StatusCode)
		}
		job = decode[feeds.RefreshJob](t, body)
		if !job.Running {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if job.Total != 1 || job.Done != 1 || job.Failed != 0 {
		t.Fatalf("job = %+v, want total=1 done=1 failed=0", job)
	}
}

func TestSettingsAndFetchLogsEndpoints(t *testing.T) {
	ts, repo := newTestServer(t)
	feed, _ := repo.CreateFeed(repository.Feed{Title: "B", FeedURL: "https://b.example/rss"})
	if _, err := repo.DB.Exec(`INSERT INTO fetch_logs(feed_id, success, error) VALUES (?, 0, ?)`,
		feed.ID, "upstream returned 500"); err != nil {
		t.Fatal(err)
	}

	resp, body := do(t, ts, "GET", "/api/settings", token, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("get settings: %d %s", resp.StatusCode, body)
	}
	if s := decode[repository.Settings](t, body); s.FetchLogCleanupSeconds != 30*86400 || s.RenderCacheCleanupSeconds != 30*86400 {
		t.Fatalf("default settings = %+v, want both 30*86400", s)
	}
	// Partial updates apply only the present field and keep the other.
	resp, body = do(t, ts, "PUT", "/api/settings", token, strings.NewReader(`{"fetch_log_cleanup_seconds":604800}`))
	if resp.StatusCode != 200 {
		t.Fatalf("put settings: %d", resp.StatusCode)
	}
	if s := decode[repository.Settings](t, body); s.FetchLogCleanupSeconds != 604800 || s.RenderCacheCleanupSeconds != 30*86400 {
		t.Fatalf("settings after fetch update = %+v", s)
	}
	resp, body = do(t, ts, "PUT", "/api/settings", token, strings.NewReader(`{"render_cache_cleanup_seconds":1209600}`))
	if resp.StatusCode != 200 {
		t.Fatalf("put render settings: %d", resp.StatusCode)
	}
	if s := decode[repository.Settings](t, body); s.FetchLogCleanupSeconds != 604800 || s.RenderCacheCleanupSeconds != 1209600 {
		t.Fatalf("settings after render update = %+v", s)
	}
	if resp, _ = do(t, ts, "PUT", "/api/settings", token, strings.NewReader(`{"fetch_log_cleanup_seconds":-1}`)); resp.StatusCode != 400 {
		t.Fatalf("negative fetch seconds status = %d, want 400", resp.StatusCode)
	}
	if resp, _ = do(t, ts, "PUT", "/api/settings", token, strings.NewReader(`{"render_cache_cleanup_seconds":-1}`)); resp.StatusCode != 400 {
		t.Fatalf("negative render seconds status = %d, want 400", resp.StatusCode)
	}

	// Refresh interval & gap: default, persist valid values, reject invalid ones.
	resp, body = do(t, ts, "GET", "/api/settings", token, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("get settings: %d %s", resp.StatusCode, body)
	}
	if s := decode[repository.Settings](t, body); s.RefreshIntervalSeconds != 900 {
		t.Fatalf("default refresh interval = %d, want 900", s.RefreshIntervalSeconds)
	}
	if s := decode[repository.Settings](t, body); s.MinRefreshGapSeconds != 600 {
		t.Fatalf("default min refresh gap = %d, want 600", s.MinRefreshGapSeconds)
	}
	resp, body = do(t, ts, "PUT", "/api/settings", token, strings.NewReader(`{"refresh_interval_seconds":30}`))
	if resp.StatusCode != 200 {
		t.Fatalf("put refresh interval: %d %s", resp.StatusCode, body)
	}
	if s := decode[repository.Settings](t, body); s.RefreshIntervalSeconds != 30 {
		t.Fatalf("refresh interval after update = %d, want 30", s.RefreshIntervalSeconds)
	}
	if resp, _ = do(t, ts, "PUT", "/api/settings", token, strings.NewReader(`{"refresh_interval_seconds":0}`)); resp.StatusCode != 400 {
		t.Fatalf("zero refresh interval status = %d, want 400", resp.StatusCode)
	}
	resp, body = do(t, ts, "PUT", "/api/settings", token, strings.NewReader(`{"min_refresh_gap_seconds":60}`))
	if resp.StatusCode != 200 {
		t.Fatalf("put min refresh gap: %d %s", resp.StatusCode, body)
	}
	if s := decode[repository.Settings](t, body); s.MinRefreshGapSeconds != 60 {
		t.Fatalf("min refresh gap after update = %d, want 60", s.MinRefreshGapSeconds)
	}
	if resp, _ = do(t, ts, "PUT", "/api/settings", token, strings.NewReader(`{"min_refresh_gap_seconds":0}`)); resp.StatusCode != 400 {
		t.Fatalf("zero min refresh gap status = %d, want 400", resp.StatusCode)
	}

	resp, body = do(t, ts, "GET", "/api/fetch-logs", token, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("fetch-logs: %d %s", resp.StatusCode, body)
	}
	logs := decode[[]repository.FetchLog](t, body)
	if len(logs) != 1 || logs[0].Success || logs[0].FeedTitle != "B" || logs[0].Error == "" {
		t.Fatalf("fetch logs = %+v", logs)
	}
}

func TestNotFoundAndSPA(t *testing.T) {
	ts, _ := newTestServer(t)
	if resp, body := do(t, ts, "GET", "/api/feeds/999", token, nil); resp.StatusCode != 404 {
		t.Fatalf("missing feed status=%d body=%s", resp.StatusCode, body)
	}
	// SPA fallback serves index.html for any non-API route, and needs no token.
	if resp, body := do(t, ts, "GET", "/some/history/route", "", nil); resp.StatusCode != 200 || !bytes.Contains(body, []byte("tinyrss")) {
		t.Fatalf("spa fallback status=%d body=%s", resp.StatusCode, body)
	}
}

func TestFeedStatsEndpoint(t *testing.T) {
	ts, repo := newTestServer(t)
	feed, err := repo.CreateFeed(repository.Feed{Title: "A", FeedURL: "https://a.example/rss"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.AddItems(feed.ID, []repository.FeedItem{
		{GUID: "a1", Title: "t", PublishedAt: "2024-05-01 10:00:00"},
	}); err != nil {
		t.Fatal(err)
	}

	type statsBody struct {
		Days  int                   `json:"days"`
		Feeds []repository.FeedStat `json:"feeds"`
	}

	resp, body := do(t, ts, "GET", "/api/stats/feeds", token, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("status=%d body=%s", resp.StatusCode, body)
	}
	out := decode[statsBody](t, body)
	if out.Days != 30 {
		t.Fatalf("default days = %d, want 30", out.Days)
	}
	found := false
	for _, s := range out.Feeds {
		if s.FeedID == feed.ID && s.Total == 1 && len(s.Series) == 1 && s.LatestAt == "2024-05-01 10:00:00" {
			found = true
		}
	}
	if !found {
		t.Fatalf("feed A not found with expected stats: %+v", out.Feeds)
	}

	// days param is clamped to [1, 365].
	resp, body = do(t, ts, "GET", "/api/stats/feeds?days=9999", token, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("clamp-high status=%d", resp.StatusCode)
	}
	if d := decode[statsBody](t, body).Days; d != 365 {
		t.Fatalf("clamped-high days = %d, want 365", d)
	}
	resp, body = do(t, ts, "GET", "/api/stats/feeds?days=0", token, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("clamp-low status=%d", resp.StatusCode)
	}
	if d := decode[statsBody](t, body).Days; d != 1 {
		t.Fatalf("clamped-low days = %d, want 1", d)
	}
}

func TestFeedProxyConfig(t *testing.T) {
	ts, _ := newTestServer(t)
	feedSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(testRSS))
	}))
	defer feedSrv.Close()

	resp, body := do(t, ts, "POST", "/api/feeds", token, strings.NewReader(
		`{"feed_url":"`+feedSrv.URL+`/feed","proxy_url":"socks5://127.0.0.1:1080"}`))
	if resp.StatusCode != 200 {
		t.Fatalf("create with proxy: %d %s", resp.StatusCode, body)
	}
	feed := decode[repository.Feed](t, body)
	if feed.ProxyURL != "socks5://127.0.0.1:1080" {
		t.Fatalf("created proxy = %q", feed.ProxyURL)
	}

	resp, body = do(t, ts, "PUT", "/api/feeds/"+itoa(feed.ID), token, strings.NewReader(`{"proxy_url":"http://127.0.0.1:3128"}`))
	if resp.StatusCode != 200 {
		t.Fatalf("update proxy: %d %s", resp.StatusCode, body)
	}
	if decode[repository.Feed](t, body).ProxyURL != "http://127.0.0.1:3128" {
		t.Fatalf("updated proxy: %s", body)
	}

	resp, body = do(t, ts, "PUT", "/api/feeds/"+itoa(feed.ID), token, strings.NewReader(`{"proxy_url":""}`))
	if resp.StatusCode != 200 {
		t.Fatalf("clear proxy: %d %s", resp.StatusCode, body)
	}
	if decode[repository.Feed](t, body).ProxyURL != "" {
		t.Fatalf("proxy not cleared: %s", body)
	}

	if resp, _ := do(t, ts, "POST", "/api/feeds", token, strings.NewReader(
		`{"feed_url":"`+feedSrv.URL+`/x","proxy_url":"ftp://host:21"}`)); resp.StatusCode != 400 {
		t.Fatalf("invalid create proxy status = %d", resp.StatusCode)
	}
	if resp, _ := do(t, ts, "PUT", "/api/feeds/"+itoa(feed.ID), token, strings.NewReader(`{"proxy_url":"nope"}`)); resp.StatusCode != 400 {
		t.Fatalf("invalid update proxy status = %d", resp.StatusCode)
	}
}

func TestDiscoverFeedThroughProxy(t *testing.T) {
	ts, _ := newTestServer(t)
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(testRSS))
	}))
	defer proxySrv.Close()

	resp, body := do(t, ts, "POST", "/api/feeds/discover", token, strings.NewReader(
		`{"url":"http://feed.invalid/feed","proxy_url":"`+proxySrv.URL+`"}`))
	if resp.StatusCode != 200 {
		t.Fatalf("discover via proxy: %d %s", resp.StatusCode, body)
	}
	if d := decode[feeds.Discovered](t, body); d.Title != "Example Blog" {
		t.Fatalf("discover via proxy result = %+v", d)
	}
}

func TestRenderUsesFeedProxy(t *testing.T) {
	ts, repo := newTestServer(t)
	var hits int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		_, _ = w.Write([]byte("<html><body><p>Proxied article</p></body></html>"))
	}))
	defer upstream.Close()
	upstreamAddr := strings.TrimPrefix(upstream.URL, "http://")

	// The browser-impersonating render client tunnels through an HTTP proxy with
	// CONNECT even for plain HTTP, so the test proxy must answer CONNECT with a
	// tunnel to the upstream instead of returning an HTML body directly.
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		target, err := net.Dial("tcp", upstreamAddr)
		if err != nil {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		client, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			target.Close()
			return
		}
		_, _ = io.WriteString(client, "HTTP/1.1 200 Connection Established\r\n\r\n")
		go func() {
			defer client.Close()
			defer target.Close()
			_, _ = io.Copy(target, client)
		}()
		_, _ = io.Copy(client, target)
	}))
	defer proxySrv.Close()

	feed, err := repo.CreateFeed(repository.Feed{Title: "F", FeedURL: "http://feed.invalid/rss", ProxyURL: proxySrv.URL})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.AddItems(feed.ID, []repository.FeedItem{{GUID: "art", Title: "Art", URL: "http://feed.invalid/art"}}); err != nil {
		t.Fatal(err)
	}
	items, _, err := repo.ListItems(repository.ItemFilter{FeedID: feed.ID})
	if err != nil || len(items) == 0 {
		t.Fatalf("seed item: %v", err)
	}

	resp, body := do(t, ts, "GET", "/api/render?item_id="+itoa(items[0].ID), token, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("render via feed proxy: %d %s", resp.StatusCode, body)
	}
	if !strings.Contains(string(body), "Proxied article") {
		t.Fatalf("proxied content missing: %s", body)
	}
	if atomic.LoadInt32(&hits) == 0 {
		t.Fatal("render did not go through the feed proxy")
	}
}

func itoa(n int) string { return strconv.Itoa(n) }
func TestHandleFavicon(t *testing.T) {
	ts, _ := newTestServer(t)

	var lastQuery string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lastQuery = r.URL.RawQuery
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write([]byte("pngbytes"))
	}))
	defer upstream.Close()
	restore := feeds.SetFaviconBaseURL(upstream.URL)
	defer restore()

	// Missing domain -> 400.
	resp, _ := do(t, ts, "GET", "/api/favicon", token, nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("missing domain: %d", resp.StatusCode)
	}

	// Invalid domains -> 400.
	for _, badDomain := range []string{"a/b", "x%20y", "a@b"} {
		resp, _ := do(t, ts, "GET", "/api/favicon?domain="+badDomain, token, nil)
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("invalid domain %q: %d", badDomain, resp.StatusCode)
		}
	}

	// Happy path: proxies the image, forwards clamped size, sets cache headers.
	resp, body := do(t, ts, "GET", "/api/favicon?domain=example.com&sz=999", token, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("favicon: %d %s", resp.StatusCode, body)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "image/png" {
		t.Fatalf("content type = %q", ct)
	}
	if cc := resp.Header.Get("Cache-Control"); !strings.Contains(cc, "max-age") {
		t.Fatalf("cache-control = %q", cc)
	}
	if string(body) != "pngbytes" {
		t.Fatalf("body = %q", body)
	}
	if !strings.Contains(lastQuery, "sz=256") {
		t.Fatalf("size not clamped to 256: query %q", lastQuery)
	}
	if !strings.Contains(lastQuery, "domain=example.com") {
		t.Fatalf("domain not forwarded: query %q", lastQuery)
	}

	// Default size is 32 when omitted.
	_, _ = do(t, ts, "GET", "/api/favicon?domain=example.com", token, nil)
	if !strings.Contains(lastQuery, "sz=32") {
		t.Fatalf("default size not 32: query %q", lastQuery)
	}

	// The route is reachable without a token even though auth is enabled.
	resp, _ = do(t, ts, "GET", "/api/favicon?domain=example.com", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("favicon without token: %d", resp.StatusCode)
	}
}

func TestHandleFaviconUpstreamFailure(t *testing.T) {
	ts, _ := newTestServer(t)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer upstream.Close()
	restore := feeds.SetFaviconBaseURL(upstream.URL)
	defer restore()

	resp, _ := do(t, ts, "GET", "/api/favicon?domain=example.com", token, nil)
	if resp.StatusCode != http.StatusBadGateway {
		t.Fatalf("expected 502, got %d", resp.StatusCode)
	}
}

func TestReorderFoldersEndpoint(t *testing.T) {
	ts, _ := newTestServer(t)
	mk := func(name string) repository.Folder {
		t.Helper()
		resp, body := do(t, ts, "POST", "/api/folders", token, strings.NewReader(`{"name":"`+name+`"}`))
		if resp.StatusCode != 200 {
			t.Fatalf("create folder %s: %d %s", name, resp.StatusCode, body)
		}
		return decode[repository.Folder](t, body)
	}
	a, b, c := mk("A"), mk("B"), mk("C")

	resp, body := do(t, ts, "PUT", "/api/folders/reorder", token,
		strings.NewReader(`{"ids":[`+itoa(c.ID)+`,`+itoa(a.ID)+`,`+itoa(b.ID)+`]}`))
	if resp.StatusCode != 200 {
		t.Fatalf("reorder status = %d %s", resp.StatusCode, body)
	}
	got := decode[[]repository.Folder](t, body)
	if len(got) != 3 || got[0].ID != c.ID || got[1].ID != a.ID || got[2].ID != b.ID {
		t.Fatalf("unexpected order: %+v", got)
	}

	resp, body = do(t, ts, "PUT", "/api/folders/reorder", token, strings.NewReader(`{"ids":[`+itoa(a.ID)+`]}`))
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("invalid order status = %d %s", resp.StatusCode, body)
	}
	if decode[map[string]string](t, body)["code"] != "folder_order_invalid" {
		t.Fatalf("unexpected error body %s", body)
	}
}
