package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/khw315/NyaaSi-API-Go/pkg/scraper"
)

type mockTorrentService struct {
	site          scraper.Site
	searchFunc    func(ctx context.Context, req scraper.SearchRequest) (scraper.SearchResult, error)
	getInfoFunc   func(ctx context.Context, torrentID int) (*scraper.TorrentInfo, error)
	lastSearchReq scraper.SearchRequest
}

func (m *mockTorrentService) Site() scraper.Site {
	return m.site
}

func (m *mockTorrentService) Search(ctx context.Context, req scraper.SearchRequest) (scraper.SearchResult, error) {
	m.lastSearchReq = req
	if m.searchFunc != nil {
		return m.searchFunc(ctx, req)
	}
	return nil, errors.New("not implemented")
}

func (m *mockTorrentService) GetTorrentInfo(ctx context.Context, torrentID int) (*scraper.TorrentInfo, error) {
	if m.getInfoFunc != nil {
		return m.getInfoFunc(ctx, torrentID)
	}
	return nil, scraper.ErrNotFound
}

func TestHandleHome(t *testing.T) {
	h := NewHandler(
		&mockTorrentService{site: scraper.NyaaSite},
		&mockTorrentService{site: scraper.SukebeiSite},
		WithVersion("2.2.0"),
	)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()

	h.Routes().ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("Expected status 200, got %d", w.Code)
	}

	var body HomeResponse
	if err := json.NewDecoder(w.Body).Decode(&body); err != nil {
		t.Fatalf("Failed to decode response: %v", err)
	}
	if body.Version != "2.2.0" || body.Docs != "/docs" {
		t.Errorf("Unexpected home response: %+v", body)
	}
}

func TestHandleHealth(t *testing.T) {
	h := NewHandler(&mockTorrentService{site: scraper.NyaaSite}, &mockTorrentService{site: scraper.SukebeiSite})
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	w := httptest.NewRecorder()

	h.Routes().ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("Expected status 200, got %d", w.Code)
	}

	var body HealthResponse
	if err := json.NewDecoder(w.Body).Decode(&body); err != nil {
		t.Fatalf("Failed to decode health response: %v", err)
	}
	if body.Status != "ok" {
		t.Errorf("Expected status 'ok', got %q", body.Status)
	}
}

func TestCORSMiddleware(t *testing.T) {
	mw := CORSMiddleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	reqOptions := httptest.NewRequest(http.MethodOptions, "/nyaa", nil)
	wOptions := httptest.NewRecorder()
	mw.ServeHTTP(wOptions, reqOptions)
	if wOptions.Code != http.StatusOK {
		t.Errorf("Expected 200 for OPTIONS, got %d", wOptions.Code)
	}
	if wOptions.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Error("Expected Access-Control-Allow-Origin: *")
	}

	reqGet := httptest.NewRequest(http.MethodGet, "/nyaa", nil)
	wGet := httptest.NewRecorder()
	mw.ServeHTTP(wGet, reqGet)
	if wGet.Code != http.StatusOK {
		t.Errorf("Expected 200 for GET, got %d", wGet.Code)
	}
}

func TestParseSearchRequest_AllOptions(t *testing.T) {
	sortOptions := []string{"comments", "size", "id", "date", "seeders", "leechers", "downloads"}
	for _, sortOpt := range sortOptions {
		url := fmt.Sprintf("/nyaa?q=test&category=anime&sub_category=english&sort=%s&order=asc&page=3", sortOpt)
		req := httptest.NewRequest(http.MethodGet, url, nil)
		searchReq := ParseSearchRequest(req, scraper.NyaaSite.Taxonomy)

		if searchReq.Term != "test" {
			t.Errorf("Expected term 'test', got %q", searchReq.Term)
		}
		if searchReq.Page != 3 {
			t.Errorf("Expected page 3, got %d", searchReq.Page)
		}
		if searchReq.Ordering != scraper.OrderAscending {
			t.Errorf("Expected asc ordering, got %q", searchReq.Ordering)
		}
		if searchReq.SortedBy == "" {
			t.Errorf("Expected SortedBy set for %q", sortOpt)
		}
		if searchReq.Category == nil || searchReq.Category.QueryCode() != "1_2" {
			t.Errorf("Expected category 1_2, got %+v", searchReq.Category)
		}
	}

	reqDesc := httptest.NewRequest(http.MethodGet, "/nyaa?order=desc&page=abc&filter=trusted_only", nil)
	searchReqDesc := ParseSearchRequest(reqDesc, scraper.NyaaSite.Taxonomy)
	if searchReqDesc.Ordering != scraper.OrderDescending {
		t.Errorf("Expected desc ordering, got %q", searchReqDesc.Ordering)
	}
	if searchReqDesc.Page != 1 {
		t.Errorf("Expected default page 1, got %d", searchReqDesc.Page)
	}
	if searchReqDesc.Filter != scraper.FilterTrustedOnly {
		t.Errorf("Expected FilterTrustedOnly, got %v", searchReqDesc.Filter)
	}
}

func TestHandlers_NotFoundAndValidation(t *testing.T) {
	nyaaMock := &mockTorrentService{
		site: scraper.NyaaSite,
		searchFunc: func(_ context.Context, _ scraper.SearchRequest) (scraper.SearchResult, error) {
			return scraper.SearchResult{}, nil
		},
		getInfoFunc: func(_ context.Context, _ int) (*scraper.TorrentInfo, error) {
			return nil, scraper.ErrNotFound
		},
	}
	sukebeiMock := &mockTorrentService{
		site: scraper.SukebeiSite,
		searchFunc: func(_ context.Context, _ scraper.SearchRequest) (scraper.SearchResult, error) {
			return scraper.SearchResult{}, nil
		},
		getInfoFunc: func(_ context.Context, _ int) (*scraper.TorrentInfo, error) {
			return nil, scraper.ErrNotFound
		},
	}

	h := NewHandler(nyaaMock, sukebeiMock)
	router := h.Routes()

	paths := []string{
		"/nyaa?q=notfound",
		"/sukebei?q=notfound",
		"/nyaa/id/99999",
		"/sukebei/id/99999",
		"/nyaa/id/abc",
		"/sukebei/id/abc",
		"/nyaa/user/testuser",
		"/sukebei/user/testuser",
	}

	for _, p := range paths {
		req := httptest.NewRequest(http.MethodGet, p, nil)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusNotFound {
			t.Errorf("Expected 404 for %s, got %d", p, w.Code)
		}
	}

	// Direct empty path value guard
	reqEmpty := httptest.NewRequest(http.MethodGet, "/nyaa/user/", nil)
	wEmpty := httptest.NewRecorder()
	h.handleSearchNyaaUser(wEmpty, reqEmpty)
	if wEmpty.Code != http.StatusNotFound {
		t.Errorf("Expected 404 for empty username, got %d", wEmpty.Code)
	}
}

func TestHandlers_UpstreamErrors(t *testing.T) {
	badGatewayMock := &mockTorrentService{
		site: scraper.NyaaSite,
		searchFunc: func(_ context.Context, _ scraper.SearchRequest) (scraper.SearchResult, error) {
			return nil, errors.New("upstream 503")
		},
		getInfoFunc: func(_ context.Context, _ int) (*scraper.TorrentInfo, error) {
			return nil, errors.New("connection refused")
		},
	}
	timeoutMock := &mockTorrentService{
		site: scraper.SukebeiSite,
		searchFunc: func(_ context.Context, _ scraper.SearchRequest) (scraper.SearchResult, error) {
			return nil, fmt.Errorf("request failed: %w", context.DeadlineExceeded)
		},
		getInfoFunc: func(_ context.Context, _ int) (*scraper.TorrentInfo, error) {
			return nil, context.DeadlineExceeded
		},
	}

	router := NewHandler(badGatewayMock, timeoutMock).Routes()

	tests := []struct {
		path string
		want int
	}{
		{"/nyaa?q=test", http.StatusBadGateway},
		{"/nyaa/id/123", http.StatusBadGateway},
		{"/sukebei?q=test", http.StatusGatewayTimeout},
		{"/sukebei/id/123", http.StatusGatewayTimeout},
	}

	for _, tc := range tests {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if w.Code != tc.want {
			t.Errorf("Expected %d for %s, got %d", tc.want, tc.path, w.Code)
		}
	}
}

func TestHandlers_SuccessAndJSONParity(t *testing.T) {
	sampleTime := time.Unix(1600000000, 0).UTC()
	cat := scraper.NyaaSite.Taxonomy.ResolveByID(1, 2)

	sampleResults := scraper.SearchResult{
		{
			ID:           100,
			TorrentState: scraper.StateTrusted,
			Category:     cat,
			Title:        "Item 100",
			ViewURL:      "https://nyaa.si/view/100",
			DownloadLink: "https://nyaa.si/download/100.torrent",
			MagnetLink:   "magnet:?xt=urn:btih:100",
			Size:         "10 MiB",
			Date:         sampleTime,
			Seeders:      5,
			Leechers:     1,
			Completed:    10,
		},
	}
	sampleInfo := &scraper.TorrentInfo{
		Title:        "Item 100 Title",
		Description:  "Desc",
		Category:     &cat,
		Size:         "10 MiB",
		Date:         &sampleTime,
		Uploader:     "Uploader",
		Seeders:      5,
		Leechers:     1,
		Completed:    10,
		Information:  "Info",
		Hash:         "ABCDEF",
		DownloadLink: "https://nyaa.si/download/100.torrent",
		MagnetLink:   "magnet:?xt=urn:btih:100",
		Comments: []scraper.TorrentComment{
			{Username: "alice", Date: sampleTime, Text: "Nice!"},
		},
	}

	nyaaMock := &mockTorrentService{
		site: scraper.NyaaSite,
		searchFunc: func(_ context.Context, _ scraper.SearchRequest) (scraper.SearchResult, error) {
			return sampleResults, nil
		},
		getInfoFunc: func(_ context.Context, _ int) (*scraper.TorrentInfo, error) {
			return sampleInfo, nil
		},
	}
	sukebeiMock := &mockTorrentService{
		site: scraper.SukebeiSite,
		searchFunc: func(_ context.Context, _ scraper.SearchRequest) (scraper.SearchResult, error) {
			return sampleResults, nil
		},
		getInfoFunc: func(_ context.Context, _ int) (*scraper.TorrentInfo, error) {
			return sampleInfo, nil
		},
	}

	router := NewHandler(nyaaMock, sukebeiMock).Routes()

	// 1. Search endpoints
	for _, path := range []string{"/nyaa?q=test", "/sukebei?q=test"} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusOK {
			t.Fatalf("Expected 200 for %s, got %d", path, w.Code)
		}
		var resp SearchResponse
		if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
			t.Fatalf("Failed to decode %s: %v", path, err)
		}
		if resp.Count != 1 || len(resp.Data) != 1 || resp.Data[0].Title != "Item 100" {
			t.Errorf("Unexpected search response for %s: %+v", path, resp)
		}
		if resp.Data[0].Time != "2020-09-13 12:26" {
			t.Errorf("Expected formatted preview time '2020-09-13 12:26', got %q", resp.Data[0].Time)
		}
	}

	// 2. Detail endpoints
	for _, path := range []string{"/nyaa/id/100", "/sukebei/id/100"} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusOK {
			t.Fatalf("Expected 200 for %s, got %d", path, w.Code)
		}
		var resp TorrentInfoResponse
		if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
			t.Fatalf("Failed to decode %s: %v", path, err)
		}
		if resp.Title != "Item 100 Title" || resp.Date != "2020-09-13 12:26:40" || len(resp.Comments) != 1 {
			t.Errorf("Unexpected detail response for %s: %+v", path, resp)
		}
	}

	// 3. User search endpoints
	for _, tc := range []struct {
		path string
		mock *mockTorrentService
	}{
		{"/nyaa/user/someuser?q=ep1", nyaaMock},
		{"/sukebei/user/someuser?q=ep1", sukebeiMock},
	} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if w.Code != http.StatusOK {
			t.Fatalf("Expected 200 for %s, got %d", tc.path, w.Code)
		}
		if tc.mock.lastSearchReq.User != "someuser" {
			t.Errorf("Expected user 'someuser', got %q", tc.mock.lastSearchReq.User)
		}
	}

	// 4. Docs redirect
	wDocs := httptest.NewRecorder()
	router.ServeHTTP(wDocs, httptest.NewRequest(http.MethodGet, "/docs", nil))
	if wDocs.Code != http.StatusMovedPermanently {
		t.Errorf("Expected 301 redirect for /docs, got %d", wDocs.Code)
	}
}

func TestHandleGetID_FilesAndCommentAvatar(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()
	nyaaMock := &mockTorrentService{
		site: scraper.NyaaSite,
		getInfoFunc: func(_ context.Context, _ int) (*scraper.TorrentInfo, error) {
			return &scraper.TorrentInfo{
				Title:        "Release with Files",
				TorrentState: scraper.StateNormal,
				Uploader:     "Anonymous",
				Date:         &now,
				Files: []scraper.TorrentFile{
					{Path: "Show/Ep01.mkv", Name: "Ep01.mkv", Size: "500 MiB"},
				},
				Comments: []scraper.TorrentComment{
					{
						CommentID: 42,
						Username:  "reviewer",
						IsTrusted: true,
						Avatar:    "https://nyaa.si/static/img/avatar/default.png",
						Date:      now,
						Text:      "Nice!",
					},
				},
			}, nil
		},
	}

	h := NewHandler(nyaaMock, &mockTorrentService{site: scraper.SukebeiSite})
	w := httptest.NewRecorder()
	h.Routes().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/nyaa/id/555", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("Expected 200, got %d", w.Code)
	}

	var resp TorrentInfoResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("Failed to decode response: %v", err)
	}
	if resp.Uploader != "Anonymous" {
		t.Errorf("Expected uploader Anonymous, got %q", resp.Uploader)
	}
	if len(resp.Files) != 1 || resp.Files[0].Path != "Show/Ep01.mkv" || resp.Files[0].Size != "500 MiB" {
		t.Errorf("Unexpected files in response: %+v", resp.Files)
	}
	if len(resp.Comments) != 1 || resp.Comments[0].CommentID != 42 || resp.Comments[0].Avatar != "https://nyaa.si/static/img/avatar/default.png" {
		t.Errorf("Unexpected comments in response: %+v", resp.Comments)
	}
}
