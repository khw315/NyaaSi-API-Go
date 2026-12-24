package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/khw315/NyaaSi-API-Go/internal/httpapi"
	"github.com/khw315/NyaaSi-API-Go/internal/storage"
	"github.com/khw315/NyaaSi-API-Go/pkg/scraper"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	siteNyaa    = "nyaa"
	siteSukebei = "sukebei"
)

// ServerConfig bundles dependencies required to construct the NyaaSi MCP server.
type ServerConfig struct {
	Nyaa    httpapi.TorrentService
	Sukebei httpapi.TorrentService
	Store   storage.TorrentStore
	Version string
}

type serviceRouter struct {
	nyaa    httpapi.TorrentService
	sukebei httpapi.TorrentService
	store   storage.TorrentStore
}

func (r *serviceRouter) resolveSite(site string) (httpapi.TorrentService, error) {
	switch strings.ToLower(strings.TrimSpace(site)) {
	case "", siteNyaa:
		if r.nyaa == nil {
			return nil, errors.New("nyaa service is not configured")
		}
		return r.nyaa, nil
	case siteSukebei:
		if r.sukebei == nil {
			return nil, errors.New("sukebei service is not configured")
		}
		return r.sukebei, nil
	default:
		return nil, fmt.Errorf("unknown site %q (expected \"nyaa\" or \"sukebei\")", site)
	}
}

// SearchTorrentsInput defines input parameters for the search_torrents MCP tool.
type SearchTorrentsInput struct {
	Site        string `json:"site,omitempty" jsonschema:"Target site: 'nyaa' (default) or 'sukebei'"`
	Q           string `json:"q,omitempty" jsonschema:"Search query string"`
	Category    string `json:"category,omitempty" jsonschema:"Main category alias (e.g. anime, audio, art, real)"`
	SubCategory string `json:"sub_category,omitempty" jsonschema:"Subcategory alias (e.g. english, lossless, videos)"`
	CategoryRaw string `json:"c,omitempty" jsonschema:"Raw Nyaa/Sukebei category code (e.g. 1_2, 2_2)"`
	Filter      string `json:"filter,omitempty" jsonschema:"Trust filter: none, no_remakes, or trusted_only"`
	Sort        string `json:"sort,omitempty" jsonschema:"Sort field: comments, size, date, seeders, leechers, downloads"`
	Order       string `json:"order,omitempty" jsonschema:"Sort direction: asc or desc"`
	Page        int    `json:"page,omitempty" jsonschema:"1-indexed page number (default 1)"`
	User        string `json:"user,omitempty" jsonschema:"Optional uploader username filter"`
}

// GetTorrentDetailInput defines input parameters for the get_torrent_detail MCP tool.
type GetTorrentDetailInput struct {
	Site      string `json:"site,omitempty" jsonschema:"Target site: 'nyaa' (default) or 'sukebei'"`
	TorrentID int    `json:"torrent_id" jsonschema:"Numeric torrent ID"`
}

// GetRSSFeedInput defines input parameters for the get_rss_feed MCP tool.
type GetRSSFeedInput struct {
	Site        string `json:"site,omitempty" jsonschema:"Target site: 'nyaa' (default) or 'sukebei'"`
	Q           string `json:"q,omitempty" jsonschema:"Search query string"`
	Category    string `json:"category,omitempty" jsonschema:"Main category alias"`
	SubCategory string `json:"sub_category,omitempty" jsonschema:"Subcategory alias"`
	CategoryRaw string `json:"c,omitempty" jsonschema:"Raw Nyaa/Sukebei category code"`
	Filter      string `json:"filter,omitempty" jsonschema:"Trust filter: none, no_remakes, or trusted_only"`
	User        string `json:"user,omitempty" jsonschema:"Optional uploader username filter"`
}

// ListSavedTorrentsInput defines input parameters for the list_saved_torrents MCP tool.
type ListSavedTorrentsInput struct {
	Site   string `json:"site,omitempty" jsonschema:"Optional site filter: 'nyaa' or 'sukebei'"`
	Q      string `json:"q,omitempty" jsonschema:"Optional substring match on torrent title"`
	User   string `json:"user,omitempty" jsonschema:"Optional uploader username filter"`
	Limit  int    `json:"limit,omitempty" jsonschema:"Maximum records to return (default 75, max 200)"`
	Offset int    `json:"offset,omitempty" jsonschema:"Pagination offset"`
}

// ListSavedSnapshotsInput defines input parameters for the list_saved_snapshots MCP tool.
type ListSavedSnapshotsInput struct {
	Site  string `json:"site,omitempty" jsonschema:"Optional site filter: 'nyaa' or 'sukebei'"`
	Limit int    `json:"limit,omitempty" jsonschema:"Maximum snapshots to return"`
}

// NewServer constructs an MCP Server exposing NyaaSi search, detail, RSS, SQLite, and taxonomy features.
func NewServer(cfg ServerConfig) *sdkmcp.Server {
	version := cfg.Version
	if version == "" {
		version = "dev"
	}

	srv := sdkmcp.NewServer(&sdkmcp.Implementation{
		Name:    "nyaasi-api-go",
		Version: version,
	}, nil)

	router := &serviceRouter{
		nyaa:    cfg.Nyaa,
		sukebei: cfg.Sukebei,
		store:   cfg.Store,
	}

	readOnlyAnn := &sdkmcp.ToolAnnotations{
		ReadOnlyHint: true,
	}

	sdkmcp.AddTool(srv, &sdkmcp.Tool{
		Name:        "search_torrents",
		Description: "Search nyaa.si or sukebei.nyaa.si torrents with optional category, trust filter, sort, user, and pagination.",
		Annotations: readOnlyAnn,
	}, router.handleSearchTorrents)

	sdkmcp.AddTool(srv, &sdkmcp.Tool{
		Name:        "get_torrent_detail",
		Description: "Fetch full metadata, file list, magnet link, info hash, and comments for a specific torrent ID.",
		Annotations: readOnlyAnn,
	}, router.handleGetTorrentDetail)

	sdkmcp.AddTool(srv, &sdkmcp.Tool{
		Name:        "get_rss_feed",
		Description: "Fetch and parse the Nyaa or Sukebei RSS feed into structured JSON items.",
		Annotations: readOnlyAnn,
	}, router.handleGetRSSFeed)

	sdkmcp.AddTool(srv, &sdkmcp.Tool{
		Name:        "list_saved_torrents",
		Description: "Query torrents persisted in the local SQLite database without hitting upstream.",
		Annotations: readOnlyAnn,
	}, router.handleListSavedTorrents)

	sdkmcp.AddTool(srv, &sdkmcp.Tool{
		Name:        "list_saved_snapshots",
		Description: "List saved search snapshots from the local SQLite database.",
		Annotations: readOnlyAnn,
	}, router.handleListSavedSnapshots)

	registerTaxonomyResource(srv, "nyaa://taxonomy", "Nyaa Taxonomy", "Valid category and subcategory codes for nyaa.si", scraper.NyaaSite)
	registerTaxonomyResource(srv, "sukebei://taxonomy", "Sukebei Taxonomy", "Valid category and subcategory codes for sukebei.nyaa.si", scraper.SukebeiSite)

	return srv
}

// NewHTTPHandler returns a Streamable HTTP handler for mounting at /mcp.
func NewHTTPHandler(cfg ServerConfig) http.Handler {
	return sdkmcp.NewStreamableHTTPHandler(func(_ *http.Request) *sdkmcp.Server {
		return NewServer(cfg)
	}, nil)
}

// RunStdio serves the MCP server over stdin/stdout until ctx is cancelled or the transport closes.
func RunStdio(ctx context.Context, srv *sdkmcp.Server) error {
	return srv.Run(ctx, &sdkmcp.StdioTransport{})
}

func (r *serviceRouter) handleSearchTorrents(
	ctx context.Context,
	_ *sdkmcp.CallToolRequest,
	in SearchTorrentsInput,
) (*sdkmcp.CallToolResult, httpapi.SearchResponse, error) {
	svc, err := r.resolveSite(in.Site)
	if err != nil {
		return nil, httpapi.SearchResponse{}, err
	}

	req := buildSearchRequest(svc.Site().Taxonomy, in)
	var page *scraper.SearchPage
	if pager, ok := svc.(httpapi.SearchPager); ok {
		page, err = pager.SearchPage(ctx, req)
	} else {
		var items scraper.SearchResult
		items, err = svc.Search(ctx, req)
		if err == nil {
			page = &scraper.SearchPage{Items: items}
		}
	}
	if err != nil {
		return nil, httpapi.SearchResponse{}, err
	}

	return nil, httpapi.NewSearchPageResponse(page, req.User), nil
}

func (r *serviceRouter) handleGetTorrentDetail(
	ctx context.Context,
	_ *sdkmcp.CallToolRequest,
	in GetTorrentDetailInput,
) (*sdkmcp.CallToolResult, httpapi.TorrentInfoResponse, error) {
	if in.TorrentID <= 0 {
		return nil, httpapi.TorrentInfoResponse{}, errors.New("torrent_id must be a positive integer")
	}
	svc, err := r.resolveSite(in.Site)
	if err != nil {
		return nil, httpapi.TorrentInfoResponse{}, err
	}

	info, err := svc.GetTorrentInfo(ctx, in.TorrentID)
	if err != nil {
		return nil, httpapi.TorrentInfoResponse{}, err
	}
	return nil, httpapi.NewTorrentInfoResponse(info), nil
}

func (r *serviceRouter) handleGetRSSFeed(
	ctx context.Context,
	_ *sdkmcp.CallToolRequest,
	in GetRSSFeedInput,
) (*sdkmcp.CallToolResult, httpapi.RSSFeedResponse, error) {
	svc, err := r.resolveSite(in.Site)
	if err != nil {
		return nil, httpapi.RSSFeedResponse{}, err
	}
	fetcher, ok := svc.(httpapi.RSSFetcher)
	if !ok {
		return nil, httpapi.RSSFeedResponse{}, errors.New("RSS is not supported by this service")
	}

	req := buildSearchRequest(svc.Site().Taxonomy, SearchTorrentsInput{
		Site:        in.Site,
		Q:           in.Q,
		Category:    in.Category,
		SubCategory: in.SubCategory,
		CategoryRaw: in.CategoryRaw,
		Filter:      in.Filter,
		User:        in.User,
	})
	rawXML, err := fetcher.FetchRSS(ctx, req)
	if err != nil {
		return nil, httpapi.RSSFeedResponse{}, err
	}
	feed, err := scraper.ParseRSS(bytes.NewReader(rawXML))
	if err != nil {
		return nil, httpapi.RSSFeedResponse{}, err
	}
	return nil, httpapi.NewRSSFeedResponse(feed), nil
}

type savedTorrentsOutput struct {
	Count int                    `json:"count"`
	Data  []storage.SavedTorrent `json:"data"`
}

func (r *serviceRouter) handleListSavedTorrents(
	ctx context.Context,
	_ *sdkmcp.CallToolRequest,
	in ListSavedTorrentsInput,
) (*sdkmcp.CallToolResult, savedTorrentsOutput, error) {
	if r.store == nil {
		return nil, savedTorrentsOutput{}, errors.New("embedded SQLite storage is disabled")
	}
	items, err := r.store.ListTorrents(ctx, storage.TorrentFilter{
		Site:     strings.TrimSpace(in.Site),
		Query:    strings.TrimSpace(in.Q),
		Uploader: strings.TrimSpace(in.User),
		Limit:    in.Limit,
		Offset:   in.Offset,
	})
	if err != nil {
		return nil, savedTorrentsOutput{}, err
	}
	return nil, savedTorrentsOutput{Count: len(items), Data: items}, nil
}

type savedSnapshotsOutput struct {
	Count int                     `json:"count"`
	Data  []storage.SavedSnapshot `json:"data"`
}

func (r *serviceRouter) handleListSavedSnapshots(
	ctx context.Context,
	_ *sdkmcp.CallToolRequest,
	in ListSavedSnapshotsInput,
) (*sdkmcp.CallToolResult, savedSnapshotsOutput, error) {
	if r.store == nil {
		return nil, savedSnapshotsOutput{}, errors.New("embedded SQLite storage is disabled")
	}
	items, err := r.store.ListSnapshots(ctx, strings.TrimSpace(in.Site), in.Limit)
	if err != nil {
		return nil, savedSnapshotsOutput{}, err
	}
	return nil, savedSnapshotsOutput{Count: len(items), Data: items}, nil
}

func buildSearchRequest(taxonomy scraper.CategoryTaxonomy, in SearchTorrentsInput) scraper.SearchRequest {
	page := in.Page
	if page <= 0 {
		page = 1
	}

	cat := taxonomy.ResolveByName(in.Category, in.SubCategory)
	if cat == nil && in.CategoryRaw != "" {
		cat = taxonomy.ResolveByCode(in.CategoryRaw)
	}

	req := scraper.SearchRequest{
		Term:     in.Q,
		Category: cat,
		User:     in.User,
		Page:     page,
	}
	if f, ok := scraper.ParseFilter(in.Filter); ok {
		req.Filter = f
	}
	if s, ok := scraper.ParseSort(in.Sort); ok {
		req.SortedBy = s
	}
	if o, ok := scraper.ParseOrdering(in.Order); ok {
		req.Ordering = o
	}
	return req
}

func registerTaxonomyResource(srv *sdkmcp.Server, uri, name, desc string, site scraper.Site) {
	srv.AddResource(&sdkmcp.Resource{
		URI:         uri,
		Name:        name,
		Description: desc,
		MIMEType:    "application/json",
	}, func(_ context.Context, _ *sdkmcp.ReadResourceRequest) (*sdkmcp.ReadResourceResult, error) {
		payload := struct {
			Site       string                     `json:"site"`
			BaseURL    string                     `json:"base_url"`
			Categories []scraper.MainCategoryInfo `json:"categories"`
		}{
			Site:       site.Name,
			BaseURL:    site.BaseURL,
			Categories: site.Taxonomy.ListCategories(),
		}
		encoded, err := json.MarshalIndent(payload, "", "  ")
		if err != nil {
			return nil, err
		}
		return &sdkmcp.ReadResourceResult{
			Contents: []*sdkmcp.ResourceContents{
				{
					URI:      uri,
					MIMEType: "application/json",
					Text:     string(encoded),
				},
			},
		}, nil
	})
}
