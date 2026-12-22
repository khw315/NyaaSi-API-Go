package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/khw315/NyaaSi-API-Go/internal/storage"
	"github.com/khw315/NyaaSi-API-Go/pkg/scraper"
)

type richMockService struct {
	mockTorrentService
	searchPageFunc func(ctx context.Context, req scraper.SearchRequest) (*scraper.SearchPage, error)
	fetchRSSFunc   func(ctx context.Context, req scraper.SearchRequest) ([]byte, error)
}

func (m *richMockService) SearchPage(ctx context.Context, req scraper.SearchRequest) (*scraper.SearchPage, error) {
	m.lastSearchReq = req
	if m.searchPageFunc != nil {
		return m.searchPageFunc(ctx, req)
	}
	return &scraper.SearchPage{Items: scraper.SearchResult{}}, nil
}

func (m *richMockService) FetchRSS(ctx context.Context, req scraper.SearchRequest) ([]byte, error) {
	m.lastSearchReq = req
	if m.fetchRSSFunc != nil {
		return m.fetchRSSFunc(ctx, req)
	}
	return nil, scraper.ErrNotFound
}

func TestSukebeiParity_PostPersistAndSavedRead(t *testing.T) {
	store, err := storage.NewSQLiteStore(":memory:")
	if err != nil {
		t.Fatalf("NewSQLiteStore failed: %v", err)
	}
	defer func() { _ = store.Close() }()

	trusted := true
	sukebeiMock := &richMockService{
		mockTorrentService: mockTorrentService{site: scraper.SukebeiSite},
		searchPageFunc: func(_ context.Context, req scraper.SearchRequest) (*scraper.SearchPage, error) {
			return &scraper.SearchPage{
				UserTrusted: &trusted,
				Pagination: &scraper.PaginationInfo{
					Page: 1, PerPage: 75, TotalResults: 1000, TotalPages: 14, HasNext: true, Capped: true,
				},
				Items: scraper.SearchResult{
					{
						ID:           4505820,
						TorrentState: scraper.StateTrusted,
						Category:     *scraper.SukebeiSite.Taxonomy.ResolveByCode("2_2"),
						Title:        "MIDA-512 Example",
						ViewURL:      "https://sukebei.nyaa.si/view/4505820",
						DownloadLink: "https://sukebei.nyaa.si/download/4505820.torrent",
						MagnetLink:   "magnet:?xt=urn:btih:abc",
						Size:         "5.0 GiB",
						Date:         time.Unix(1797090086, 0).UTC(),
						Seeders:      17,
						Leechers:     64,
						Completed:    2488,
						CommentCount: 1,
					},
				},
			}, nil
		},
		fetchRSSFunc: func(_ context.Context, _ scraper.SearchRequest) ([]byte, error) {
			return []byte(`<?xml version="1.0"?><rss version="2.0"><channel><title>Sukebei</title><item><title>MIDA-512</title></item></channel></rss>`), nil
		},
	}

	h := NewHandler(&mockTorrentService{site: scraper.NyaaSite}, sukebeiMock, WithStore(store))
	router := h.Routes()

	// 1. POST with both query param (?c=2_2) and JSON body override
	postReq := httptest.NewRequest(
		http.MethodPost,
		"/sukebei/user/offkab?c=2_2",
		bytes.NewBufferString(`{"q":"MIDA","filter":"none"}`),
	)
	postW := httptest.NewRecorder()
	router.ServeHTTP(postW, postReq)
	if postW.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created, got %d: %s", postW.Code, postW.Body.String())
	}
	if sukebeiMock.lastSearchReq.Term != "MIDA" || sukebeiMock.lastSearchReq.Category == nil || sukebeiMock.lastSearchReq.Category.QueryCode() != "2_2" {
		t.Errorf("unexpected parsed POST request: %+v", sukebeiMock.lastSearchReq)
	}

	var searchResp SearchResponse
	if err := json.NewDecoder(postW.Body).Decode(&searchResp); err != nil {
		t.Fatalf("decode SearchResponse failed: %v", err)
	}
	if searchResp.Pagination == nil || searchResp.Pagination.TotalPages != 14 || searchResp.Saved == nil || searchResp.Saved.SavedCount != 1 {
		t.Errorf("unexpected SearchResponse metadata: %+v", searchResp)
	}

	// 2. GET /saved/torrents returns persisted record from SQLite
	savedReq := httptest.NewRequest(http.MethodGet, "/saved/torrents?site=sukebei&q=MIDA", nil)
	savedW := httptest.NewRecorder()
	router.ServeHTTP(savedW, savedReq)
	if savedW.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from /saved/torrents, got %d", savedW.Code)
	}

	// 3. GET /sukebei/user/offkab/rss returns XML by default and JSON with ?format=json
	rssReq := httptest.NewRequest(http.MethodGet, "/sukebei/user/offkab/rss?q=MIDA", nil)
	rssW := httptest.NewRecorder()
	router.ServeHTTP(rssW, rssReq)
	if rssW.Code != http.StatusOK || rssW.Header().Get("Content-Type") != "application/rss+xml; charset=utf-8" {
		t.Errorf("unexpected RSS XML response: code=%d ct=%s", rssW.Code, rssW.Header().Get("Content-Type"))
	}

	rssJSONReq := httptest.NewRequest(http.MethodGet, "/sukebei/user/offkab/rss?q=MIDA&format=json", nil)
	rssJSONW := httptest.NewRecorder()
	router.ServeHTTP(rssJSONW, rssJSONReq)
	if rssJSONW.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for RSS JSON, got %d", rssJSONW.Code)
	}
}

func TestSukebei_AutoDBReadThroughWithoutFromParam(t *testing.T) {
	store, err := storage.NewSQLiteStore(":memory:")
	if err != nil {
		t.Fatalf("NewSQLiteStore failed: %v", err)
	}
	defer func() { _ = store.Close() }()

	upstreamCalls := 0
	sukebeiMock := &richMockService{
		mockTorrentService: mockTorrentService{site: scraper.SukebeiSite},
		searchPageFunc: func(_ context.Context, _ scraper.SearchRequest) (*scraper.SearchPage, error) {
			upstreamCalls++
			return &scraper.SearchPage{
				Pagination: &scraper.PaginationInfo{Page: 1, PerPage: 75, TotalResults: 1, TotalPages: 1},
				Items: scraper.SearchResult{
					{
						ID:           4505820,
						TorrentState: scraper.StateTrusted,
						Category:     *scraper.SukebeiSite.Taxonomy.ResolveByCode("2_2"),
						Title:        "MIDA-512",
						ViewURL:      "https://sukebei.nyaa.si/view/4505820",
						DownloadLink: "https://sukebei.nyaa.si/download/4505820.torrent",
						MagnetLink:   "magnet:?xt=urn:btih:abc",
						Size:         "5.0 GiB",
						Date:         time.Unix(1797090086, 0).UTC(),
					},
				},
			}, nil
		},
	}

	h := NewHandler(&mockTorrentService{site: scraper.NyaaSite}, sukebeiMock, WithStore(store), WithDBCacheTTL(15*time.Minute))
	router := h.Routes()

	// 1st GET hit -> goes to upstream, auto-saves to SQLite
	w1 := httptest.NewRecorder()
	router.ServeHTTP(w1, httptest.NewRequest(http.MethodGet, "/sukebei?q=MIDA-512", nil))
	if w1.Code != http.StatusOK || upstreamCalls != 1 {
		t.Fatalf("expected 200 and 1 upstream call on 1st GET, got code=%d calls=%d", w1.Code, upstreamCalls)
	}

	// 2nd GET hit (same query, no ?from param) -> served from SQLite, upstreamCalls stays 1
	w2 := httptest.NewRecorder()
	router.ServeHTTP(w2, httptest.NewRequest(http.MethodGet, "/sukebei?q=MIDA-512", nil))
	if w2.Code != http.StatusOK || upstreamCalls != 1 {
		t.Fatalf("expected 200 and still 1 upstream call on 2nd GET, got code=%d calls=%d", w2.Code, upstreamCalls)
	}
}
