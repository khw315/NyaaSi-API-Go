package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"

	"github.com/khw315/NyaaSi-API-Go/pkg/scraper"
	httpSwagger "github.com/swaggo/http-swagger/v2"
)

const (
	defaultVersion     = "dev"
	errNoTorrentFound  = "No torrent/magnet link found"
	errTorrentNotFound = "Torrent not found"
	errUpstreamFailure = "Upstream service error"
	errUpstreamTimeout = "Upstream request timed out"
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

// Handler serves REST API endpoints backed by injected TorrentService implementations.
type Handler struct {
	nyaa    TorrentService
	sukebei TorrentService
	version string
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
	mux.HandleFunc("GET /sukebei", h.handleSearchSukebei)
	mux.HandleFunc("GET /nyaa/id/{torrent_id}", h.handleGetNyaaID)
	mux.HandleFunc("GET /sukebei/id/{torrent_id}", h.handleGetSukebeiID)
	mux.HandleFunc("GET /nyaa/user/{user_name}", h.handleSearchNyaaUser)
	mux.HandleFunc("GET /sukebei/user/{user_name}", h.handleSearchSukebeiUser)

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

func (h *Handler) search(w http.ResponseWriter, r *http.Request, svc TorrentService, user string) {
	req := ParseSearchRequest(r, svc.Site().Taxonomy)
	req.User = user

	results, err := svc.Search(r.Context(), req)
	if err != nil {
		writeUpstreamError(w, err)
		return
	}
	if len(results) == 0 {
		writeError(w, http.StatusNotFound, errNoTorrentFound)
		return
	}
	writeJSON(w, http.StatusOK, NewSearchResponse(results))
}

func (h *Handler) searchUser(w http.ResponseWriter, r *http.Request, svc TorrentService) {
	userName := r.PathValue("user_name")
	if userName == "" {
		writeError(w, http.StatusNotFound, errNoTorrentFound)
		return
	}
	h.search(w, r, svc, userName)
}

func (h *Handler) getByID(w http.ResponseWriter, r *http.Request, svc TorrentService) {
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
	writeJSON(w, http.StatusOK, NewTorrentInfoResponse(info))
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
