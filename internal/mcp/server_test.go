package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/khw315/NyaaSi-API-Go/internal/storage"
	"github.com/khw315/NyaaSi-API-Go/pkg/scraper"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

type mockService struct {
	site           scraper.Site
	searchPageFunc func(ctx context.Context, req scraper.SearchRequest) (*scraper.SearchPage, error)
	getInfoFunc    func(ctx context.Context, torrentID int) (*scraper.TorrentInfo, error)
	fetchRSSFunc   func(ctx context.Context, req scraper.SearchRequest) ([]byte, error)
}

func (m *mockService) Site() scraper.Site { return m.site }

func (m *mockService) Search(ctx context.Context, req scraper.SearchRequest) (scraper.SearchResult, error) {
	p, err := m.SearchPage(ctx, req)
	if err != nil {
		return nil, err
	}
	return p.Items, nil
}

func (m *mockService) SearchPage(ctx context.Context, req scraper.SearchRequest) (*scraper.SearchPage, error) {
	if m.searchPageFunc != nil {
		return m.searchPageFunc(ctx, req)
	}
	return &scraper.SearchPage{Items: scraper.SearchResult{}}, nil
}

func (m *mockService) GetTorrentInfo(ctx context.Context, torrentID int) (*scraper.TorrentInfo, error) {
	if m.getInfoFunc != nil {
		return m.getInfoFunc(ctx, torrentID)
	}
	return nil, scraper.ErrNotFound
}

func (m *mockService) FetchRSS(ctx context.Context, req scraper.SearchRequest) ([]byte, error) {
	if m.fetchRSSFunc != nil {
		return m.fetchRSSFunc(ctx, req)
	}
	return nil, scraper.ErrNotFound
}

func TestMCPServer_ToolsAndResources(t *testing.T) {
	store, err := storage.NewSQLiteStore(":memory:")
	if err != nil {
		t.Fatalf("NewSQLiteStore failed: %v", err)
	}
	defer func() { _ = store.Close() }()

	ctx := context.Background()
	now := time.Unix(1700000000, 0).UTC()
	cat := scraper.NyaaSite.Taxonomy.ResolveByCode("1_2")

	_, err = store.SaveSearchSnapshot(ctx, "nyaa", scraper.SearchRequest{Term: "Frieren", Page: 1}, &scraper.SearchPage{
		Items: scraper.SearchResult{
			{
				ID:           1001,
				TorrentState: scraper.StateTrusted,
				Category:     *cat,
				Title:        "[SubsPlease] Frieren - 01",
				ViewURL:      "https://nyaa.si/view/1001",
				DownloadLink: "https://nyaa.si/download/1001.torrent",
				MagnetLink:   "magnet:?xt=urn:btih:1001",
				Size:         "1.4 GiB",
				Date:         now,
				Seeders:      100,
			},
		},
	})
	if err != nil {
		t.Fatalf("SaveSearchSnapshot failed: %v", err)
	}

	nyaaMock := &mockService{
		site: scraper.NyaaSite,
		searchPageFunc: func(_ context.Context, req scraper.SearchRequest) (*scraper.SearchPage, error) {
			return &scraper.SearchPage{
				Pagination: &scraper.PaginationInfo{Page: req.Page, PerPage: 75, TotalResults: 1, TotalPages: 1},
				Items: scraper.SearchResult{
					{
						ID:           1001,
						TorrentState: scraper.StateTrusted,
						Category:     *cat,
						Title:        "[SubsPlease] Frieren - 01",
						ViewURL:      "https://nyaa.si/view/1001",
						DownloadLink: "https://nyaa.si/download/1001.torrent",
						MagnetLink:   "magnet:?xt=urn:btih:1001",
						Size:         "1.4 GiB",
						Date:         now,
						Seeders:      100,
					},
				},
			}, nil
		},
		getInfoFunc: func(_ context.Context, _ int) (*scraper.TorrentInfo, error) {
			return &scraper.TorrentInfo{
				Title:        "[SubsPlease] Frieren - 01",
				TorrentState: scraper.StateTrusted,
				Uploader:     "SubsPlease",
				Hash:         "deadbeef",
				Files:        []scraper.TorrentFile{{Path: "Frieren.mkv", Name: "Frieren.mkv", Size: "1.4 GiB"}},
			}, nil
		},
		fetchRSSFunc: func(_ context.Context, _ scraper.SearchRequest) ([]byte, error) {
			return []byte(`<?xml version="1.0"?><rss version="2.0"><channel><title>Nyaa</title><item><title>Frieren</title></item></channel></rss>`), nil
		},
	}

	srv := NewServer(ServerConfig{
		Nyaa:    nyaaMock,
		Sukebei: &mockService{site: scraper.SukebeiSite},
		Store:   store,
		Version: "2.3.0-rc.2",
	})

	clientTransport, serverTransport := sdkmcp.NewInMemoryTransports()
	serverSession, err := srv.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatalf("server.Connect failed: %v", err)
	}
	defer func() { _ = serverSession.Close() }()

	client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "test-client", Version: "1.0.0"}, nil)
	clientSession, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatalf("client.Connect failed: %v", err)
	}
	defer func() { _ = clientSession.Close() }()

	// 1. Verify tools/list
	toolsRes, err := clientSession.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("ListTools failed: %v", err)
	}
	if len(toolsRes.Tools) != 5 {
		t.Fatalf("expected 5 tools, got %d", len(toolsRes.Tools))
	}

	// 2. Call search_torrents
	searchRes, err := clientSession.CallTool(ctx, &sdkmcp.CallToolParams{
		Name:      "search_torrents",
		Arguments: map[string]any{"site": "nyaa", "q": "Frieren"},
	})
	if err != nil || searchRes.IsError {
		t.Fatalf("search_torrents failed: err=%v res=%+v", err, searchRes)
	}
	if text := searchRes.Content[0].(*sdkmcp.TextContent).Text; !strings.Contains(text, "Frieren") {
		t.Errorf("unexpected search_torrents output: %s", text)
	}

	// 3. Call get_torrent_detail
	detailRes, err := clientSession.CallTool(ctx, &sdkmcp.CallToolParams{
		Name:      "get_torrent_detail",
		Arguments: map[string]any{"site": "nyaa", "torrent_id": 1001},
	})
	if err != nil || detailRes.IsError {
		t.Fatalf("get_torrent_detail failed: err=%v res=%+v", err, detailRes)
	}
	if text := detailRes.Content[0].(*sdkmcp.TextContent).Text; !strings.Contains(text, "Frieren.mkv") {
		t.Errorf("unexpected get_torrent_detail output: %s", text)
	}

	// 4. Call get_rss_feed
	rssRes, err := clientSession.CallTool(ctx, &sdkmcp.CallToolParams{
		Name:      "get_rss_feed",
		Arguments: map[string]any{"site": "nyaa", "q": "Frieren"},
	})
	if err != nil || rssRes.IsError {
		t.Fatalf("get_rss_feed failed: err=%v res=%+v", err, rssRes)
	}

	// 5. Call list_saved_torrents & list_saved_snapshots
	savedRes, err := clientSession.CallTool(ctx, &sdkmcp.CallToolParams{
		Name:      "list_saved_torrents",
		Arguments: map[string]any{"site": "nyaa", "q": "Frieren"},
	})
	if err != nil || savedRes.IsError {
		t.Fatalf("list_saved_torrents failed: err=%v res=%+v", err, savedRes)
	}
	snapsRes, err := clientSession.CallTool(ctx, &sdkmcp.CallToolParams{
		Name:      "list_saved_snapshots",
		Arguments: map[string]any{"site": "nyaa"},
	})
	if err != nil || snapsRes.IsError {
		t.Fatalf("list_saved_snapshots failed: err=%v res=%+v", err, snapsRes)
	}

	// 6. Read nyaa://taxonomy resource
	resOut, err := clientSession.ReadResource(ctx, &sdkmcp.ReadResourceParams{URI: "nyaa://taxonomy"})
	if err != nil || len(resOut.Contents) != 1 {
		t.Fatalf("ReadResource failed: err=%v out=%+v", err, resOut)
	}
	var tax struct {
		Categories []scraper.MainCategoryInfo `json:"categories"`
	}
	if err := json.Unmarshal([]byte(resOut.Contents[0].Text), &tax); err != nil || len(tax.Categories) != 6 {
		t.Fatalf("unexpected taxonomy resource: err=%v len=%d", err, len(tax.Categories))
	}
}

func TestNewHTTPHandler_StreamableHTTP(t *testing.T) {
	h := NewHTTPHandler(ServerConfig{
		Nyaa:    &mockService{site: scraper.NyaaSite},
		Sukebei: &mockService{site: scraper.SukebeiSite},
		Version: "2.3.0-rc.2",
	})

	req := httptest.NewRequest(
		http.MethodPost,
		"/mcp",
		strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"test","version":"1.0"}}}`),
	)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from /mcp initialize, got %d: %s", w.Code, w.Body.String())
	}
}
