package server

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"tinyrss/internal/feeds"
	"tinyrss/internal/repository"
)

func (s *Server) routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/feeds", s.handleListFeeds)
	mux.HandleFunc("POST /api/feeds", s.handleCreateFeed)
	mux.HandleFunc("POST /api/feeds/discover", s.handleDiscoverFeed)
	mux.HandleFunc("GET /api/feeds/{id}", s.handleGetFeed)
	mux.HandleFunc("PUT /api/feeds/{id}", s.handleUpdateFeed)
	mux.HandleFunc("DELETE /api/feeds/{id}", s.handleDeleteFeed)
	mux.HandleFunc("POST /api/feeds/{id}/render-mode", s.handleSetRenderMode)
	mux.HandleFunc("POST /api/feeds/{id}/refresh", s.handleRefreshFeed)

	mux.HandleFunc("GET /api/folders", s.handleListFolders)
	mux.HandleFunc("POST /api/folders", s.handleCreateFolder)
	mux.HandleFunc("PUT /api/folders/reorder", s.handleReorderFolders)
	mux.HandleFunc("PUT /api/folders/{id}", s.handleUpdateFolder)
	mux.HandleFunc("DELETE /api/folders/{id}", s.handleDeleteFolder)

	mux.HandleFunc("GET /api/items", s.handleListItems)
	mux.HandleFunc("GET /api/items/{id}", s.handleGetItem)
	mux.HandleFunc("POST /api/items/{id}/read", s.handleMarkItem("read", true))
	mux.HandleFunc("POST /api/items/{id}/unread", s.handleMarkItem("unread", false))
	mux.HandleFunc("POST /api/items/{id}/star", s.handleMarkItem("star", true))
	mux.HandleFunc("POST /api/items/{id}/unstar", s.handleMarkItem("unstar", false))
	mux.HandleFunc("POST /api/items/read-all", s.handleReadAll)

	mux.HandleFunc("GET /api/render", s.handleRender)
	mux.HandleFunc("GET /api/favicon", s.handleFavicon)

	mux.HandleFunc("POST /api/opml/import", s.handleOpmlImport)
	mux.HandleFunc("GET /api/opml/export", s.handleOpmlExport)

	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("POST /api/refresh", s.handleRefreshAll)
	mux.HandleFunc("GET /api/refresh/progress", s.handleRefreshProgress)
	mux.HandleFunc("GET /api/stats", s.handleStats)
	mux.HandleFunc("GET /api/stats/feeds", s.handleFeedStats)
	mux.HandleFunc("GET /api/fetch-logs", s.handleListFetchLogs)
	mux.HandleFunc("GET /api/settings", s.handleGetSettings)
	mux.HandleFunc("PUT /api/settings", s.handleUpdateSettings)
}


func (s *Server) handleListFeeds(w http.ResponseWriter, r *http.Request) {
	raw := strings.TrimSpace(r.URL.Query().Get("folder_id"))
	var (
		feedsList []repository.Feed
		err       error
	)
	switch raw {
	case "":
		feedsList, err = s.repo.ListFeeds()
	case "uncategorized":
		feedsList, err = s.repo.ListFeedsByFolder(nil)
	default:
		id, convErr := strconv.Atoi(raw)
		if convErr != nil || id <= 0 {
			writeError(w, http.StatusBadRequest, codeInvalidID, "invalid id")
			return
		}
		feedsList, err = s.repo.ListFeedsByFolder(&id)
	}
	if err != nil {
		s.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, feedsList)
}

func (s *Server) handleCreateFeed(w http.ResponseWriter, r *http.Request) {
	var body struct {
		FeedURL     string `json:"feed_url"`
		URL         string `json:"url"`
		Title       string `json:"title"`
		SiteURL     string `json:"site_url"`
		Description string `json:"description"`
		ProxyURL    string `json:"proxy_url"`
		FolderID    *int   `json:"folder_id"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return
	}
	feedURL := strings.TrimSpace(body.FeedURL)
	if feedURL == "" {
		feedURL = strings.TrimSpace(body.URL)
	}
	if feedURL == "" {
		writeError(w, http.StatusBadRequest, codeFeedURLRequired, "feed_url is required")
		return
	}
	proxyURL := strings.TrimSpace(body.ProxyURL)
	if err := feeds.ValidateProxyURL(proxyURL); err != nil {
		writeAPIErrorParams(w, http.StatusBadRequest, codeProxyInvalid, err.Error(), map[string]any{"detail": err.Error()})
		return
	}
	title := strings.TrimSpace(body.Title)
	if title == "" {
		title = feedURL
	}
	feed, err := s.repo.CreateFeed(repository.Feed{
		Title:       title,
		FeedURL:     feedURL,
		SiteURL:     strings.TrimSpace(body.SiteURL),
		Description: body.Description,
		ProxyURL:    proxyURL,
		FolderID:    body.FolderID,
	})
	if err != nil {
		s.repoError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, feed)
}

func (s *Server) handleDiscoverFeed(w http.ResponseWriter, r *http.Request) {
	var body struct {
		URL      string `json:"url"`
		ProxyURL string `json:"proxy_url"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return
	}
	body.URL = strings.TrimSpace(body.URL)
	if body.URL == "" {
		writeError(w, http.StatusBadRequest, codeURLRequired, "url is required")
		return
	}
	d, err := s.fetcher.Discover(body.URL, strings.TrimSpace(body.ProxyURL))
	if err != nil {
		writeAPIErrorParams(w, http.StatusUnprocessableEntity, codeFeedDiscoverFailed,
			"feed URL is not parseable as RSS/Atom: "+err.Error(), map[string]any{"detail": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (s *Server) handleGetFeed(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	feed, err := s.repo.GetFeed(id)
	if err != nil {
		s.repoError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, feed)
}

func (s *Server) handleUpdateFeed(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var body struct {
		Title       *string               `json:"title"`
		FeedURL     *string               `json:"feed_url"`
		SiteURL     *string               `json:"site_url"`
		Description *string               `json:"description"`
		ProxyURL    *string               `json:"proxy_url"`
		FolderID    repository.FolderField `json:"folder_id"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return
	}
	feedURL := body.FeedURL
	if body.FeedURL != nil {
		trimmed := strings.TrimSpace(*body.FeedURL)
		if trimmed == "" {
			writeError(w, http.StatusBadRequest, codeFeedURLEmpty, "feed_url cannot be empty")
			return
		}
		feedURL = &trimmed
	}
	proxyURL := body.ProxyURL
	if body.ProxyURL != nil {
		trimmed := strings.TrimSpace(*body.ProxyURL)
		if err := feeds.ValidateProxyURL(trimmed); err != nil {
			writeAPIErrorParams(w, http.StatusBadRequest, codeProxyInvalid, err.Error(), map[string]any{"detail": err.Error()})
			return
		}
		proxyURL = &trimmed
	}
	feed, err := s.repo.UpdateFeed(id, body.Title, feedURL, body.SiteURL, body.Description, proxyURL, body.FolderID)
	if err != nil {
		s.repoError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, feed)
}

func (s *Server) handleDeleteFeed(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := s.repo.DeleteFeed(id); err != nil {
		s.repoError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleSetRenderMode(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var body struct {
		RenderMode int `json:"render_mode"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return
	}
	if body.RenderMode != 0 && body.RenderMode != 1 && body.RenderMode != 2 {
		writeError(w, http.StatusBadRequest, codeRenderModeInvalid, "render_mode must be 0, 1 or 2")
		return
	}
	feed, err := s.repo.SetRenderMode(id, body.RenderMode)
	if err != nil {
		s.repoError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, feed)
}

func (s *Server) handleRefreshFeed(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	newItems, err := s.fetcher.RefreshFeed(id)
	if err != nil {
		var nf repository.ErrNotFound
		if errors.As(err, &nf) {
			s.repoError(w, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"new_items": newItems,
		"error":     errorString(err),
	})
}

func (s *Server) handleListFolders(w http.ResponseWriter, r *http.Request) {
	folders, err := s.repo.ListFolders()
	if err != nil {
		s.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, folders)
}

func (s *Server) handleCreateFolder(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return
	}
	body.Name = strings.TrimSpace(body.Name)
	if body.Name == "" {
		writeError(w, http.StatusBadRequest, codeFolderNameRequired, "name is required")
		return
	}
	folder, err := s.repo.CreateFolder(body.Name)
	if err != nil {
		s.repoError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, folder)
}

func (s *Server) handleUpdateFolder(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var body struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return
	}
	if body.Name == "" {
		writeError(w, http.StatusBadRequest, codeFolderNameRequired, "name is required")
		return
	}
	if err := s.repo.UpdateFolder(id, body.Name); err != nil {
		s.repoError(w, err)
		return
	}
	folder, err := s.repo.GetFolder(id)
	if err != nil {
		s.repoError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, folder)
}

func (s *Server) handleReorderFolders(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs []int `json:"ids"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return
	}
	folders, err := s.repo.ReorderFolders(body.IDs)
	if err != nil {
		s.repoError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, folders)
}

func (s *Server) handleDeleteFolder(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := s.repo.DeleteFolder(id); err != nil {
		s.repoError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleListItems(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	filter := repository.ItemFilter{
		FeedID:  atoiDefault(q.Get("feed_id"), 0),
		Unread:  truthy(q.Get("unread")),
		Starred: truthy(q.Get("starred")),
		Search:  q.Get("search"),
		Page:    atoiDefault(q.Get("page"), 1),
		Limit:   atoiDefault(q.Get("limit"), 50),
		Asc:     q.Get("order") == "asc",
	}
	items, total, err := s.repo.ListItems(filter)
	if err != nil {
		s.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": items,
		"total": total,
		"page":  filter.Page,
		"limit": filter.Limit,
	})
}

func (s *Server) handleGetItem(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	item, err := s.repo.GetItem(id)
	if err != nil {
		s.repoError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

// handleMarkItem returns a handler that toggles read or star state then 204s.
func (s *Server) handleMarkItem(kind string, value bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		var err error
		if kind == "read" || kind == "unread" {
			err = s.repo.SetRead(id, value)
		} else {
			err = s.repo.SetStarred(id, value)
		}
		if err != nil {
			s.repoError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Server) handleReadAll(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	filter := repository.ItemFilter{
		FeedID: atoiDefault(q.Get("feed_id"), 0),
	}
	count, err := s.repo.MarkAllRead(filter)
	if err != nil {
		s.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"count": count})
}

func (s *Server) handleRender(w http.ResponseWriter, r *http.Request) {
	id := atoiDefault(r.URL.Query().Get("item_id"), 0)
	if id <= 0 {
		writeError(w, http.StatusBadRequest, codeItemIDRequired, "item_id is required")
		return
	}
	item, err := s.repo.GetItem(id)
	if err != nil {
		s.repoError(w, err)
		return
	}
	proxyURL := ""
	if feed, err := s.repo.GetFeed(item.FeedID); err == nil {
		proxyURL = feed.ProxyURL
	}
	body, err := s.fetcher.FetchRender(item.URL, proxyURL)
	if err != nil {
		writeRenderError(w, codePageLoadFailed, err.Error())
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "sandbox; referrer no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func writeRenderError(w http.ResponseWriter, code, detail string) {
	writeAPIErrorParams(w, http.StatusBadGateway, code, "Could not load page: "+detail, map[string]any{"detail": detail})
}

// clampFaviconSize snaps a requested icon size to one of the buckets the
// favicon service supports, picking the nearest.
func clampFaviconSize(size int) int {
	buckets := []int{16, 32, 64, 128, 256}
	if size <= buckets[0] {
		return buckets[0]
	}
	if size >= buckets[len(buckets)-1] {
		return buckets[len(buckets)-1]
	}
	best := buckets[0]
	for _, b := range buckets {
		if absInt(b-size) < absInt(best-size) {
			best = b
		}
	}
	return best
}

func absInt(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// handleFavicon proxies Google's favicon service so the browser can request a
// site icon from TinyRSS itself. The caller-supplied domain only parameterizes
// the upstream query (the dialed host is always the favicon service), so this
// cannot be used to reach arbitrary hosts. It is exempt from token auth: an
// <img> cannot send a bearer token, and the icons are public, non-sensitive.
func (s *Server) handleFavicon(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	domain := strings.TrimSpace(q.Get("domain"))
	if domain == "" {
		writeError(w, http.StatusBadRequest, codeDomainRequired, "domain is required")
		return
	}
	if strings.ContainsAny(domain, "/ \t\r\n@") {
		writeError(w, http.StatusBadRequest, codeDomainInvalid, "invalid domain")
		return
	}
	u, err := url.Parse("//" + domain)
	if err != nil || u.Hostname() == "" || u.Path != "" || u.RawQuery != "" {
		writeError(w, http.StatusBadRequest, codeDomainInvalid, "invalid domain")
		return
	}
	size := clampFaviconSize(atoiDefault(q.Get("sz"), 32))
	ct, body, err := s.fetcher.FetchFavicon(r.Context(), u.Hostname(), size)
	if err != nil {
		writeError(w, http.StatusBadGateway, codeFaviconUnavailable, "favicon unavailable")
		return
	}
	if ct == "" {
		ct = "image/png"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func (s *Server) handleOpmlImport(w http.ResponseWriter, r *http.Request) {
	file, _, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, codeOPMLFileRequired, "multipart field 'file' is required")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 5<<20))
	if err != nil {
		s.serverError(w, err)
		return
	}
	added, err := s.repo.ImportOPML(data)
	if err != nil {
		var syntaxErr *xml.SyntaxError
		if errors.As(err, &syntaxErr) {
			writeAPIErrorParams(w, http.StatusBadRequest, codeOPMLInvalid, err.Error(), map[string]any{"detail": err.Error()})
			return
		}
		s.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"added": added})
}

func (s *Server) handleOpmlExport(w http.ResponseWriter, r *http.Request) {
	data, err := s.repo.ExportOPML()
	if err != nil {
		s.serverError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleRefreshAll(w http.ResponseWriter, r *http.Request) {
	if err := s.fetcher.RefreshAllAsync(); err != nil {
		s.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.fetcher.Progress())
}

func (s *Server) handleRefreshProgress(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.fetcher.Progress())
}

func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	feedsCount, items, unread, err := s.repo.Counts()
	if err != nil {
		s.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"feeds":  feedsCount,
		"items":  items,
		"unread": unread,
	})
}

func (s *Server) handleFeedStats(w http.ResponseWriter, r *http.Request) {
	days := atoiDefault(r.URL.Query().Get("days"), 30)
	if days < 1 {
		days = 1
	}
	if days > 365 {
		days = 365
	}
	stats, err := s.repo.GetFeedStats(days)
	if err != nil {
		s.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"days": days, "feeds": stats})
}

func (s *Server) handleListFetchLogs(w http.ResponseWriter, r *http.Request) {
	limit := atoiDefault(r.URL.Query().Get("limit"), 100)
	logs, err := s.repo.ListFetchLogs(limit)
	if err != nil {
		s.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, logs)
}

func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := s.repo.GetSettings()
	if err != nil {
		s.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

func (s *Server) handleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	var body struct {
		FetchLogCleanupSeconds    *int `json:"fetch_log_cleanup_seconds"`
		RenderCacheCleanupSeconds *int `json:"render_cache_cleanup_seconds"`
		RefreshIntervalSeconds    *int `json:"refresh_interval_seconds"`
		MinRefreshGapSeconds      *int `json:"min_refresh_gap_seconds"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return
	}
	if body.FetchLogCleanupSeconds != nil {
		if *body.FetchLogCleanupSeconds < 0 {
			writeError(w, http.StatusBadRequest, codeSettingsFetchLog, "fetch_log_cleanup_seconds must be a non-negative integer")
			return
		}
		if err := s.repo.SetFetchLogCleanupSeconds(*body.FetchLogCleanupSeconds); err != nil {
			s.serverError(w, err)
			return
		}
	}
	if body.RenderCacheCleanupSeconds != nil {
		if *body.RenderCacheCleanupSeconds < 0 {
			writeError(w, http.StatusBadRequest, codeSettingsRender, "render_cache_cleanup_seconds must be a non-negative integer")
			return
		}
		if err := s.repo.SetRenderCacheCleanupSeconds(*body.RenderCacheCleanupSeconds); err != nil {
			s.serverError(w, err)
			return
		}
	}
	if body.RefreshIntervalSeconds != nil {
		if *body.RefreshIntervalSeconds < 1 {
			writeError(w, http.StatusBadRequest, codeSettingsRefresh, "refresh_interval_seconds must be a positive integer")
			return
		}
		if err := s.repo.SetRefreshIntervalSeconds(*body.RefreshIntervalSeconds); err != nil {
			s.serverError(w, err)
			return
		}
	}
	if body.MinRefreshGapSeconds != nil {
		if *body.MinRefreshGapSeconds < 1 {
			writeError(w, http.StatusBadRequest, codeSettingsMinGap, "min_refresh_gap_seconds must be a positive integer")
			return
		}
		if err := s.repo.SetMinRefreshGapSeconds(*body.MinRefreshGapSeconds); err != nil {
			s.serverError(w, err)
			return
		}
	}
	settings, err := s.repo.GetSettings()
	if err != nil {
		s.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, settings)
}


func decodeJSON(w http.ResponseWriter, r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(v); err != nil {
		writeAPIErrorParams(w, http.StatusBadRequest, codeInvalidJSON, "invalid JSON body: "+err.Error(), map[string]any{"detail": err.Error()})
		return err
	}
	return nil
}

func pathID(w http.ResponseWriter, r *http.Request) (int, bool) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, codeInvalidID, "invalid id")
		return 0, false
	}
	return id, true
}

func atoiDefault(s string, def int) int {
	if s == "" {
		return def
	}
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	return def
}

func truthy(s string) bool {
	return s == "1" || strings.EqualFold(s, "true")
}

func errorString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func (s *Server) repoError(w http.ResponseWriter, err error) {
	var nf repository.ErrNotFound
	if errors.As(err, &nf) {
		code := nf.Code()
		if code == "" {
			code = codeNotFound
		}
		writeError(w, http.StatusNotFound, code, err.Error())
		return
	}
	var c repository.ErrConflict
	if errors.As(err, &c) {
		code := c.Code()
		if code == "" {
			code = codeConflict
		}
		writeError(w, http.StatusConflict, code, err.Error())
		return
	}
	s.serverError(w, err)
}

func (s *Server) serverError(w http.ResponseWriter, err error) {
	log.Printf("internal error: %v", err)
	writeError(w, http.StatusInternalServerError, codeInternal, "internal error")
}
