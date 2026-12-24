package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/khw315/NyaaSi-API-Go/internal/storage"
	"github.com/khw315/NyaaSi-API-Go/pkg/scraper"
	httpSwagger "github.com/swaggo/http-swagger/v2"
)

const (
	defaultVersion     = "dev"
	errNoTorrentFound  = "No torrent/magnet link found"
	errTorrentNotFound = "Torrent not found"
	errUpstreamFailure = "Upstream service error"
	errUpstreamTimeout = "Upstream request timed out"
	errInvalidBody     = "Invalid JSON request body"
	errStorageDisabled = "Embedded storage is disabled"
	errStorageFailure  = "Database operation failed"
)

// HandlerOption configures a Handler instance.
type HandlerOption func(*Handler)

// WithVersion sets the API version reported by the home endpoint.
func WithVersion(version string) HandlerOption {
	return func(h *Handler) {
		if version != "" {
			h.version = version
		}
	}
}

// WithStore attaches an optional TorrentStore for persistence, read-through caching, and /saved/* queries.
func WithStore(store storage.TorrentStore) HandlerOption {
	return func(h *Handler) {
		h.store = store
	}
}

// WithDBCacheTTL sets the maximum age of SQLite snapshots/details served by GET read-through.
// Zero means persisted entries do not expire automatically on GET.
func WithDBCacheTTL(ttl time.Duration) HandlerOption {
	return func(h *Handler) {
		if ttl > 0 {
			h.dbCacheTTL = ttl
		}
	}
}

// Handler serves REST API endpoints backed by injected TorrentService implementations.
type Handler struct {
	nyaa       TorrentService
	sukebei    TorrentService
	store      storage.TorrentStore
	mcpHandler http.Handler
	dbCacheTTL time.Duration
	version    string
}

// WithMCPHandler mounts an optional MCP Streamable HTTP handler at /mcp.
func WithMCPHandler(h http.Handler) HandlerOption {
	return func(handler *Handler) {
		handler.mcpHandler = h
	}
}

// NewHandler creates a Handler with injected Nyaa and Sukebei services.
func NewHandler(nyaa, sukebei TorrentService, opts ...HandlerOption) *Handler {
	h := &Handler{
		nyaa:    nyaa,
		sukebei: sukebei,
		version: defaultVersion,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(h)
		}
	}
	return h
}

// Routes registers all API routes, Swagger UI endpoints, and CORS middleware.
func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", h.handleHome)
	mux.HandleFunc("GET /health", h.handleHealth)
	mux.HandleFunc("GET /nyaa", h.handleSearchNyaa)
	mux.HandleFunc("POST /nyaa", h.handlePostNyaa)
	mux.HandleFunc("GET /nyaa/rss", h.handleRSSNyaa)
	mux.HandleFunc("GET /sukebei", h.handleSearchSukebei)
	mux.HandleFunc("POST /sukebei", h.handlePostSukebei)
	mux.HandleFunc("GET /sukebei/rss", h.handleRSSSukebei)
	mux.HandleFunc("GET /nyaa/id/{torrent_id}", h.handleGetNyaaID)
	mux.HandleFunc("POST /nyaa/id/{torrent_id}", h.handlePostNyaaID)
	mux.HandleFunc("GET /sukebei/id/{torrent_id}", h.handleGetSukebeiID)
	mux.HandleFunc("POST /sukebei/id/{torrent_id}", h.handlePostSukebeiID)
	mux.HandleFunc("GET /nyaa/user/{user_name}", h.handleSearchNyaaUser)
	mux.HandleFunc("POST /nyaa/user/{user_name}", h.handlePostNyaaUser)
	mux.HandleFunc("GET /nyaa/user/{user_name}/rss", h.handleRSSNyaaUser)
	mux.HandleFunc("GET /sukebei/user/{user_name}", h.handleSearchSukebeiUser)
	mux.HandleFunc("POST /sukebei/user/{user_name}", h.handlePostSukebeiUser)
	mux.HandleFunc("GET /sukebei/user/{user_name}/rss", h.handleRSSSukebeiUser)
	mux.HandleFunc("GET /saved/torrents", h.handleSavedTorrents)
	mux.HandleFunc("GET /saved/snapshots", h.handleSavedSnapshots)

	if h.mcpHandler != nil {
		mux.Handle("/mcp", h.mcpHandler)
	}

	mux.Handle("GET /docs/", httpSwagger.WrapHandler)
	mux.HandleFunc("GET /docs", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/docs/index.html", http.StatusMovedPermanently)
	})

	return CORSMiddleware(mux)
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(data); err != nil {
		log.Printf("Error writing JSON response: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, detail string) {
	writeJSON(w, status, ErrorResponse{Detail: detail})
}

func writeUpstreamError(w http.ResponseWriter, err error) {
	if errors.Is(err, context.DeadlineExceeded) {
		writeError(w, http.StatusGatewayTimeout, errUpstreamTimeout)
		return
	}
	writeError(w, http.StatusBadGateway, errUpstreamFailure)
}

func executeSearch(ctx context.Context, svc TorrentService, req scraper.SearchRequest) (*scraper.SearchPage, error) {
	if pager, ok := svc.(SearchPager); ok {
		return pager.SearchPage(ctx, req)
	}
	items, err := svc.Search(ctx, req)
	if err != nil {
		return nil, err
	}
	return &scraper.SearchPage{Items: items}, nil
}

func (h *Handler) search(w http.ResponseWriter, r *http.Request, svc TorrentService, user string) {
	req := ParseSearchRequest(r, svc.Site().Taxonomy)
	if user != "" {
		req.User = user
	}

	if h.store != nil {
		if cachedPage, found, err := h.store.FindSearchSnapshot(r.Context(), svc.Site().Name, req, h.dbCacheTTL); err != nil {
			log.Printf("SQLite read-through lookup failed: %v", err)
		} else if found {
			writeJSON(w, http.StatusOK, NewSearchPageResponse(cachedPage, req.User))
			return
		}
	}

	page, err := executeSearch(r.Context(), svc, req)
	if err != nil {
		writeUpstreamError(w, err)
		return
	}
	if len(page.Items) == 0 {
		writeError(w, http.StatusNotFound, errNoTorrentFound)
		return
	}
	if h.store != nil {
		if _, err := h.store.SaveSearchSnapshot(r.Context(), svc.Site().Name, req, page); err != nil {
			log.Printf("SQLite write-through save failed: %v", err)
		}
	}
	writeJSON(w, http.StatusOK, NewSearchPageResponse(page, req.User))
}

func (h *Handler) postSearch(w http.ResponseWriter, r *http.Request, svc TorrentService, user string) {
	req, err := ParseSearchPostRequest(r, svc.Site().Taxonomy)
	if err != nil {
		writeError(w, http.StatusBadRequest, errInvalidBody)
		return
	}
	if user != "" {
		req.User = user
	}

	page, err := executeSearch(r.Context(), svc, req)
	if err != nil {
		writeUpstreamError(w, err)
		return
	}
	if len(page.Items) == 0 {
		writeError(w, http.StatusNotFound, errNoTorrentFound)
		return
	}

	resp := NewSearchPageResponse(page, req.User)
	status := http.StatusOK
	if h.store != nil {
		snapID, err := h.store.SaveSearchSnapshot(r.Context(), svc.Site().Name, req, page)
		if err != nil {
			log.Printf("Failed to persist search snapshot: %v", err)
			writeError(w, http.StatusInternalServerError, errStorageFailure)
			return
		}
		resp.Saved = &SavedMetadataResponse{
			SnapshotID: snapID,
			SavedCount: len(page.Items),
		}
		status = http.StatusCreated
	}
	writeJSON(w, status, resp)
}

func (h *Handler) searchUser(w http.ResponseWriter, r *http.Request, svc TorrentService) {
	userName := r.PathValue("user_name")
	if userName == "" {
		writeError(w, http.StatusNotFound, errNoTorrentFound)
		return
	}
	h.search(w, r, svc, userName)
}

func (h *Handler) postSearchUser(w http.ResponseWriter, r *http.Request, svc TorrentService) {
	userName := r.PathValue("user_name")
	if userName == "" {
		writeError(w, http.StatusNotFound, errNoTorrentFound)
		return
	}
	h.postSearch(w, r, svc, userName)
}

func (h *Handler) serveRSS(w http.ResponseWriter, r *http.Request, svc TorrentService, user string) {
	fetcher, ok := svc.(RSSFetcher)
	if !ok {
		writeError(w, http.StatusNotImplemented, "RSS is not supported by this service")
		return
	}
	req := ParseSearchRequest(r, svc.Site().Taxonomy)
	if user != "" {
		req.User = user
	}

	rawXML, err := fetcher.FetchRSS(r.Context(), req)
	if err != nil {
		if errors.Is(err, scraper.ErrNotFound) {
			writeError(w, http.StatusNotFound, errNoTorrentFound)
			return
		}
		writeUpstreamError(w, err)
		return
	}

	if r.URL.Query().Get("format") == "json" {
		feed, err := scraper.ParseRSS(bytes.NewReader(rawXML))
		if err != nil {
			writeUpstreamError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, NewRSSFeedResponse(feed))
		return
	}

	w.Header().Set("Content-Type", "application/rss+xml; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(rawXML); err != nil {
		log.Printf("Error writing RSS response: %v", err)
	}
}

func (h *Handler) getByID(w http.ResponseWriter, r *http.Request, svc TorrentService) {
	torrentID, err := strconv.Atoi(r.PathValue("torrent_id"))
	if err != nil {
		writeError(w, http.StatusNotFound, errTorrentNotFound)
		return
	}

	if h.store != nil {
		if cachedInfo, found, err := h.store.FindTorrentDetail(r.Context(), svc.Site().Name, torrentID, h.dbCacheTTL); err != nil {
			log.Printf("SQLite detail read-through failed: %v", err)
		} else if found {
			writeJSON(w, http.StatusOK, NewTorrentInfoResponse(cachedInfo))
			return
		}
	}

	info, err := svc.GetTorrentInfo(r.Context(), torrentID)
	if err != nil {
		if errors.Is(err, scraper.ErrNotFound) {
			writeError(w, http.StatusNotFound, errTorrentNotFound)
			return
		}
		writeUpstreamError(w, err)
		return
	}
	if h.store != nil {
		if err := h.store.SaveTorrentDetail(r.Context(), svc.Site().Name, torrentID, info); err != nil {
			log.Printf("SQLite detail write-through failed: %v", err)
		}
	}
	writeJSON(w, http.StatusOK, NewTorrentInfoResponse(info))
}

func (h *Handler) postByID(w http.ResponseWriter, r *http.Request, svc TorrentService) {
	torrentID, err := strconv.Atoi(r.PathValue("torrent_id"))
	if err != nil {
		writeError(w, http.StatusNotFound, errTorrentNotFound)
		return
	}

	info, err := svc.GetTorrentInfo(r.Context(), torrentID)
	if err != nil {
		if errors.Is(err, scraper.ErrNotFound) {
			writeError(w, http.StatusNotFound, errTorrentNotFound)
			return
		}
		writeUpstreamError(w, err)
		return
	}

	resp := NewTorrentInfoResponse(info)
	status := http.StatusOK
	if h.store != nil {
		if err := h.store.SaveTorrentDetail(r.Context(), svc.Site().Name, torrentID, info); err != nil {
			log.Printf("Failed to persist torrent detail: %v", err)
			writeError(w, http.StatusInternalServerError, errStorageFailure)
			return
		}
		resp.Saved = &SavedMetadataResponse{SavedCount: 1}
		status = http.StatusCreated
	}
	writeJSON(w, status, resp)
}

// handleHome godoc
// @Summary      Home
// @Description  Home Route: Returns app details and health status.
// @Tags         Home
// @Produce      json
// @Success      200  {object}  HomeResponse
// @Router       / [get]
func (h *Handler) handleHome(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, HomeResponse{
		Message: "Welcome to the (Unofficial) Nyaa API",
		Version: h.version,
		Docs:    "/docs",
		License: "GPL-3.0 License",
		Github:  "https://github.com/khw315/NyaaSi-API-Go",
	})
}

// handleHealth godoc
// @Summary      Health Check
// @Description  Returns service liveness status without scraping upstream sites.
// @Tags         Home
// @Produce      json
// @Success      200  {object}  HealthResponse
// @Router       /health [get]
func (h *Handler) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, HealthResponse{Status: "ok"})
}

// handleSearchNyaa godoc
// @Summary      Nyaa Category Search
// @Description  Search nyaa.si and return results as JSON
// @Tags         Search
// @Produce      json
// @Param        q             query     string  false  "The search query for torrents."  example(sword art online)
// @Param        category      query     string  false  "Filter torrents by category (e.g., anime, audio, literature, pictures, software)."  example(anime)
// @Param        sub_category  query     string  false  "Filter torrents by subcategory (e.g., english, raw, non-english)."  example(english)
// @Param        filter        query     string  false  "Filter torrents by trust level (none, no_remakes, trusted_only)."  example(trusted_only)
// @Param        sort          query     string  false  "Sort torrents by attribute (comments, size, date, seeders, leechers, downloads)."  example(seeders)
// @Param        order         query     string  false  "Order in which torrents should be sorted (asc or desc)."  example(desc)
// @Param        page          query     int     false  "Page number for pagination."  default(1)
// @Success      200           {object}  SearchResponse
// @Failure      404           {object}  ErrorResponse
// @Failure      502           {object}  ErrorResponse
// @Failure      504           {object}  ErrorResponse
// @Router       /nyaa [get]
func (h *Handler) handleSearchNyaa(w http.ResponseWriter, r *http.Request) {
	h.search(w, r, h.nyaa, "")
}

// handleSearchSukebei godoc
// @Summary      Sukebei Category Search
// @Description  Search sukebei.nyaa.si and return results as JSON
// @Tags         Search
// @Produce      json
// @Param        q             query     string  false  "The search query for torrents."  example(MIDA-512)
// @Param        category      query     string  false  "Filter torrents by category (e.g., art, real)."  example(real)
// @Param        sub_category  query     string  false  "Filter torrents by subcategory (e.g., anime, doujinshi, games, manga, pictures, photobooks, videos)."  example(videos)
// @Param        filter        query     string  false  "Filter torrents by trust level (none, no_remakes, trusted_only)."  example(trusted_only)
// @Param        sort          query     string  false  "Sort torrents by attribute (comments, size, date, seeders, leechers, downloads)."  example(downloads)
// @Param        order         query     string  false  "Order in which torrents should be sorted (asc or desc)."  example(desc)
// @Param        page          query     int     false  "Page number for pagination."  default(1)
// @Success      200           {object}  SearchResponse
// @Failure      404           {object}  ErrorResponse
// @Failure      502           {object}  ErrorResponse
// @Failure      504           {object}  ErrorResponse
// @Router       /sukebei [get]
func (h *Handler) handleSearchSukebei(w http.ResponseWriter, r *http.Request) {
	h.search(w, r, h.sukebei, "")
}

// handleGetNyaaID godoc
// @Summary      Nyaa Id Search
// @Description  Fetch full details for a specific Nyaa torrent.
// @Tags         ID Search
// @Produce      json
// @Param        torrent_id  path      int  true  "The unique numeric ID of the torrent on nyaa.si."  example(12345)
// @Success      200         {object}  TorrentInfoResponse
// @Failure      404         {object}  ErrorResponse
// @Failure      502         {object}  ErrorResponse
// @Failure      504         {object}  ErrorResponse
// @Router       /nyaa/id/{torrent_id} [get]
func (h *Handler) handleGetNyaaID(w http.ResponseWriter, r *http.Request) {
	h.getByID(w, r, h.nyaa)
}

// handleGetSukebeiID godoc
// @Summary      Sukebei Id Search
// @Description  Fetch full details for a specific Sukebei torrent.
// @Tags         ID Search
// @Produce      json
// @Param        torrent_id  path      int  true  "The unique numeric ID of the torrent on sukebei.nyaa.si."  example(4505820)
// @Success      200         {object}  TorrentInfoResponse
// @Failure      404         {object}  ErrorResponse
// @Failure      502         {object}  ErrorResponse
// @Failure      504         {object}  ErrorResponse
// @Router       /sukebei/id/{torrent_id} [get]
func (h *Handler) handleGetSukebeiID(w http.ResponseWriter, r *http.Request) {
	h.getByID(w, r, h.sukebei)
}

// handleSearchNyaaUser godoc
// @Summary      Nyaa User Search
// @Description  Search for torrents uploaded by a specific user on nyaa.si.
// @Tags         User Search
// @Produce      json
// @Param        user_name     path      string  true   "The Nyaa user name whose uploads you want to search."  example(HorribleSubs)
// @Param        q             query     string  false  "The search query for torrents."
// @Param        category      query     string  false  "Filter torrents by category."
// @Param        sub_category  query     string  false  "Filter torrents by subcategory."
// @Param        filter        query     string  false  "Filter torrents by trust level (none, no_remakes, trusted_only)."
// @Param        sort          query     string  false  "Sort torrents by attribute."
// @Param        order         query     string  false  "Sorting order."
// @Param        page          query     int     false  "Page number."  default(1)
// @Success      200           {object}  SearchResponse
// @Failure      404           {object}  ErrorResponse
// @Failure      502           {object}  ErrorResponse
// @Failure      504           {object}  ErrorResponse
// @Router       /nyaa/user/{user_name} [get]
func (h *Handler) handleSearchNyaaUser(w http.ResponseWriter, r *http.Request) {
	h.searchUser(w, r, h.nyaa)
}

// handleSearchSukebeiUser godoc
// @Summary      Sukebei User Search
// @Description  Search for torrents uploaded by a specific user on sukebei.nyaa.si.
// @Tags         User Search
// @Produce      json
// @Param        user_name     path      string  true   "The Sukebei user name whose uploads you want to search."  example(offkab)
// @Param        q             query     string  false  "The search query for torrents."
// @Param        category      query     string  false  "Filter torrents by category."
// @Param        sub_category  query     string  false  "Filter torrents by subcategory."
// @Param        c             query     string  false  "Raw category code (e.g., 2_2)."
// @Param        filter        query     string  false  "Filter torrents by trust level (none, no_remakes, trusted_only)."
// @Param        sort          query     string  false  "Sort torrents by attribute."
// @Param        order         query     string  false  "Sorting order."
// @Param        page          query     int     false  "Page number."  default(1)
// @Success      200           {object}  SearchResponse
// @Failure      404           {object}  ErrorResponse
// @Failure      502           {object}  ErrorResponse
// @Failure      504           {object}  ErrorResponse
// @Router       /sukebei/user/{user_name} [get]
func (h *Handler) handleSearchSukebeiUser(w http.ResponseWriter, r *http.Request) {
	h.searchUser(w, r, h.sukebei)
}

// handlePostNyaa godoc
// @Summary      Scrape and Save Nyaa Search
// @Description  Search nyaa.si via query params and/or JSON body and persist results to embedded SQLite.
// @Tags         Persistence (POST)
// @Accept       json
// @Produce      json
// @Param        q             query     string          false  "Search query"
// @Param        category      query     string          false  "Main category"
// @Param        sub_category  query     string          false  "Subcategory"
// @Param        c             query     string          false  "Raw category code (e.g., 1_2)"
// @Param        filter        query     string          false  "Trust filter (none, no_remakes, trusted_only)"
// @Param        sort          query     string          false  "Sort field"
// @Param        order         query     string          false  "Sort order (asc, desc)"
// @Param        page          query     int             false  "Page number"
// @Param        body          body      SearchPostBody  false  "Optional JSON search overrides"
// @Success      201           {object}  SearchResponse
// @Failure      400           {object}  ErrorResponse
// @Failure      404           {object}  ErrorResponse
// @Failure      502           {object}  ErrorResponse
// @Router       /nyaa [post]
func (h *Handler) handlePostNyaa(w http.ResponseWriter, r *http.Request) {
	h.postSearch(w, r, h.nyaa, "")
}

// handlePostSukebei godoc
// @Summary      Scrape and Save Sukebei Search
// @Description  Search sukebei.nyaa.si via query params and/or JSON body and persist results to embedded SQLite.
// @Tags         Persistence (POST)
// @Accept       json
// @Produce      json
// @Param        q             query     string          false  "Search query"
// @Param        category      query     string          false  "Main category"
// @Param        sub_category  query     string          false  "Subcategory"
// @Param        c             query     string          false  "Raw category code (e.g., 2_2)"
// @Param        filter        query     string          false  "Trust filter (none, no_remakes, trusted_only)"
// @Param        sort          query     string          false  "Sort field"
// @Param        order         query     string          false  "Sort order (asc, desc)"
// @Param        page          query     int             false  "Page number"
// @Param        body          body      SearchPostBody  false  "Optional JSON search overrides"
// @Success      201           {object}  SearchResponse
// @Failure      400           {object}  ErrorResponse
// @Failure      404           {object}  ErrorResponse
// @Failure      502           {object}  ErrorResponse
// @Router       /sukebei [post]
func (h *Handler) handlePostSukebei(w http.ResponseWriter, r *http.Request) {
	h.postSearch(w, r, h.sukebei, "")
}

// handlePostNyaaUser godoc
// @Summary      Scrape and Save Nyaa User Search
// @Description  Search a Nyaa user's uploads and persist results to embedded SQLite.
// @Tags         Persistence (POST)
// @Accept       json
// @Produce      json
// @Param        user_name     path      string          true   "Nyaa username"
// @Param        q             query     string          false  "Search query"
// @Param        c             query     string          false  "Raw category code"
// @Param        filter        query     string          false  "Trust filter"
// @Param        page          query     int             false  "Page number"
// @Param        body          body      SearchPostBody  false  "Optional JSON search overrides"
// @Success      201           {object}  SearchResponse
// @Failure      400           {object}  ErrorResponse
// @Failure      404           {object}  ErrorResponse
// @Router       /nyaa/user/{user_name} [post]
func (h *Handler) handlePostNyaaUser(w http.ResponseWriter, r *http.Request) {
	h.postSearchUser(w, r, h.nyaa)
}

// handlePostSukebeiUser godoc
// @Summary      Scrape and Save Sukebei User Search
// @Description  Search a Sukebei user's uploads and persist results to embedded SQLite.
// @Tags         Persistence (POST)
// @Accept       json
// @Produce      json
// @Param        user_name     path      string          true   "Sukebei username"  example(offkab)
// @Param        q             query     string          false  "Search query"      example(MIDA)
// @Param        c             query     string          false  "Raw category code" example(0_0)
// @Param        filter        query     string          false  "Trust filter"      example(0)
// @Param        page          query     int             false  "Page number"
// @Param        body          body      SearchPostBody  false  "Optional JSON search overrides"
// @Success      201           {object}  SearchResponse
// @Failure      400           {object}  ErrorResponse
// @Failure      404           {object}  ErrorResponse
// @Router       /sukebei/user/{user_name} [post]
func (h *Handler) handlePostSukebeiUser(w http.ResponseWriter, r *http.Request) {
	h.postSearchUser(w, r, h.sukebei)
}

// handlePostNyaaID godoc
// @Summary      Scrape and Save Nyaa Torrent Detail
// @Description  Fetch full Nyaa torrent detail and persist it to embedded SQLite.
// @Tags         Persistence (POST)
// @Produce      json
// @Param        torrent_id  path      int  true  "Nyaa torrent ID"
// @Success      201         {object}  TorrentInfoResponse
// @Failure      404         {object}  ErrorResponse
// @Router       /nyaa/id/{torrent_id} [post]
func (h *Handler) handlePostNyaaID(w http.ResponseWriter, r *http.Request) {
	h.postByID(w, r, h.nyaa)
}

// handlePostSukebeiID godoc
// @Summary      Scrape and Save Sukebei Torrent Detail
// @Description  Fetch full Sukebei torrent detail and persist it to embedded SQLite.
// @Tags         Persistence (POST)
// @Produce      json
// @Param        torrent_id  path      int  true  "Sukebei torrent ID"  example(4505820)
// @Success      201         {object}  TorrentInfoResponse
// @Failure      404         {object}  ErrorResponse
// @Router       /sukebei/id/{torrent_id} [post]
func (h *Handler) handlePostSukebeiID(w http.ResponseWriter, r *http.Request) {
	h.postByID(w, r, h.sukebei)
}

// handleRSSNyaa godoc
// @Summary      Nyaa RSS Feed
// @Description  Retrieve Nyaa RSS feed (XML by default, or JSON with ?format=json).
// @Tags         RSS
// @Produce      application/rss+xml,json
// @Param        q       query     string  false  "Search query"
// @Param        c       query     string  false  "Raw category code"
// @Param        filter  query     string  false  "Trust filter"
// @Param        u       query     string  false  "Username filter"
// @Param        format  query     string  false  "Response format (xml or json)"
// @Success      200     {object}  RSSFeedResponse
// @Failure      404     {object}  ErrorResponse
// @Router       /nyaa/rss [get]
func (h *Handler) handleRSSNyaa(w http.ResponseWriter, r *http.Request) {
	h.serveRSS(w, r, h.nyaa, "")
}

// handleRSSSukebei godoc
// @Summary      Sukebei RSS Feed
// @Description  Retrieve Sukebei RSS feed (XML by default, or JSON with ?format=json).
// @Tags         RSS
// @Produce      application/rss+xml,json
// @Param        q       query     string  false  "Search query"
// @Param        c       query     string  false  "Raw category code"
// @Param        filter  query     string  false  "Trust filter"
// @Param        u       query     string  false  "Username filter"
// @Param        format  query     string  false  "Response format (xml or json)"
// @Success      200     {object}  RSSFeedResponse
// @Failure      404     {object}  ErrorResponse
// @Router       /sukebei/rss [get]
func (h *Handler) handleRSSSukebei(w http.ResponseWriter, r *http.Request) {
	h.serveRSS(w, r, h.sukebei, "")
}

// handleRSSNyaaUser godoc
// @Summary      Nyaa User RSS Feed
// @Description  Retrieve Nyaa user RSS feed (XML by default, or JSON with ?format=json).
// @Tags         RSS
// @Produce      application/rss+xml,json
// @Param        user_name  path   string  true   "Nyaa username"
// @Param        q          query  string  false  "Search query"
// @Param        c          query  string  false  "Raw category code"
// @Param        filter     query  string  false  "Trust filter"
// @Param        format     query  string  false  "Response format (xml or json)"
// @Success      200        {object}  RSSFeedResponse
// @Failure      404        {object}  ErrorResponse
// @Router       /nyaa/user/{user_name}/rss [get]
func (h *Handler) handleRSSNyaaUser(w http.ResponseWriter, r *http.Request) {
	userName := r.PathValue("user_name")
	if userName == "" {
		writeError(w, http.StatusNotFound, errNoTorrentFound)
		return
	}
	h.serveRSS(w, r, h.nyaa, userName)
}

// handleRSSSukebeiUser godoc
// @Summary      Sukebei User RSS Feed
// @Description  Retrieve Sukebei user RSS feed (XML by default, or JSON with ?format=json).
// @Tags         RSS
// @Produce      application/rss+xml,json
// @Param        user_name  path   string  true   "Sukebei username"  example(offkab)
// @Param        q          query  string  false  "Search query"      example(MIDA)
// @Param        c          query  string  false  "Raw category code" example(0_0)
// @Param        filter     query  string  false  "Trust filter"
// @Param        format     query  string  false  "Response format (xml or json)"
// @Success      200        {object}  RSSFeedResponse
// @Failure      404        {object}  ErrorResponse
// @Router       /sukebei/user/{user_name}/rss [get]
func (h *Handler) handleRSSSukebeiUser(w http.ResponseWriter, r *http.Request) {
	userName := r.PathValue("user_name")
	if userName == "" {
		writeError(w, http.StatusNotFound, errNoTorrentFound)
		return
	}
	h.serveRSS(w, r, h.sukebei, userName)
}

// handleSavedTorrents godoc
// @Summary      List Saved Torrents
// @Description  Query torrents persisted in the embedded SQLite database without hitting upstream.
// @Tags         Saved Data
// @Produce      json
// @Param        site    query     string  false  "Filter by site (nyaa or sukebei)"
// @Param        q       query     string  false  "Filter by title substring"
// @Param        user    query     string  false  "Filter by uploader username"
// @Param        limit   query     int     false  "Max results (default 75, max 200)"
// @Param        offset  query     int     false  "Pagination offset"
// @Success      200     {object}  object
// @Failure      503     {object}  ErrorResponse
// @Router       /saved/torrents [get]
func (h *Handler) handleSavedTorrents(w http.ResponseWriter, r *http.Request) {
	if h.store == nil {
		writeError(w, http.StatusServiceUnavailable, errStorageDisabled)
		return
	}
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	items, err := h.store.ListTorrents(r.Context(), storage.TorrentFilter{
		Site:     q.Get("site"),
		Query:    q.Get("q"),
		Uploader: q.Get("user"),
		Limit:    limit,
		Offset:   offset,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, errStorageFailure)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"count": len(items),
		"data":  items,
	})
}

// handleSavedSnapshots godoc
// @Summary      List Saved Search Snapshots
// @Description  List recent search snapshots recorded in the embedded SQLite database.
// @Tags         Saved Data
// @Produce      json
// @Param        site   query     string  false  "Filter by site (nyaa or sukebei)"
// @Param        limit  query     int     false  "Max results (default 75, max 200)"
// @Success      200    {object}  object
// @Failure      503    {object}  ErrorResponse
// @Router       /saved/snapshots [get]
func (h *Handler) handleSavedSnapshots(w http.ResponseWriter, r *http.Request) {
	if h.store == nil {
		writeError(w, http.StatusServiceUnavailable, errStorageDisabled)
		return
	}
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	snaps, err := h.store.ListSnapshots(r.Context(), q.Get("site"), limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, errStorageFailure)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"count": len(snaps),
		"data":  snaps,
	})
}
