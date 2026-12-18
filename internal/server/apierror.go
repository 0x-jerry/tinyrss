package server

import "net/http"

const (
	codeUnauthorized       = "unauthorized"
	codeInternal           = "internal_error"
	codeNotFound           = "not_found"
	codeConflict           = "conflict"
	codeInvalidJSON        = "invalid_json"
	codeInvalidID          = "invalid_id"
	codeURLRequired        = "url_required"
	codeFeedURLRequired    = "feed_url_required"
	codeFeedURLEmpty       = "feed_url_empty"
	codeFeedDiscoverFailed = "feed_discover_failed"
	codeFeedURLConflict    = "feed_url_conflict"
	codeFeedNotFound       = "feed_not_found"
	codeFolderNotFound     = "folder_not_found"
	codeFolderNameRequired = "folder_name_required"
	codeFolderNameConflict = "folder_name_conflict"
	codeFolderOrderInvalid = "folder_order_invalid"
	codeItemIDRequired     = "item_id_required"
	codeItemNotFound       = "item_not_found"
	codeRenderModeInvalid  = "render_mode_invalid"
	codeProxyInvalid       = "proxy_invalid"
	codePageLoadFailed     = "page_load_failed"
	codeDomainRequired     = "domain_required"
	codeDomainInvalid      = "domain_invalid"
	codeFaviconUnavailable = "favicon_unavailable"
	codeOPMLFileRequired   = "opml_file_required"
	codeOPMLInvalid        = "opml_invalid"
	codeSettingsFetchLog   = "settings_fetch_log_cleanup_invalid"
	codeSettingsRender     = "settings_render_cache_cleanup_invalid"
	codeSettingsRefresh    = "settings_refresh_interval_invalid"
	codeSettingsMinGap     = "settings_min_refresh_gap_invalid"
)

type apiErrorBody struct {
	Error  string         `json:"error"`
	Code   string         `json:"code,omitempty"`
	Params map[string]any `json:"params,omitempty"`
}

func writeAPIError(w http.ResponseWriter, status int, code, msg string) {
	writeAPIErrorParams(w, status, code, msg, nil)
}

func writeAPIErrorParams(w http.ResponseWriter, status int, code, msg string, params map[string]any) {
	writeJSON(w, status, apiErrorBody{Error: msg, Code: code, Params: params})
}

func writeError(w http.ResponseWriter, status int, code, msg string) {
	writeAPIError(w, status, code, msg)
}
