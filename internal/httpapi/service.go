package httpapi

import (
	"context"

	"github.com/khw315/NyaaSi-API-Go/pkg/scraper"
)

// TorrentSearcher queries torrent listings.
type TorrentSearcher interface {
	Search(ctx context.Context, req scraper.SearchRequest) (scraper.SearchResult, error)
}

// TorrentFetcher retrieves full metadata for a single torrent by ID.
type TorrentFetcher interface {
	GetTorrentInfo(ctx context.Context, torrentID int) (*scraper.TorrentInfo, error)
}

// TorrentService composes search, detail lookup, and site taxonomy access for an HTTP handler.
type TorrentService interface {
	TorrentSearcher
	TorrentFetcher
	Site() scraper.Site
}

// SearchPager is an optional extension of TorrentService that returns pagination and user metadata.
type SearchPager interface {
	SearchPage(ctx context.Context, req scraper.SearchRequest) (*scraper.SearchPage, error)
}

// RSSFetcher is an optional extension of TorrentService that retrieves raw RSS XML feeds.
type RSSFetcher interface {
	FetchRSS(ctx context.Context, req scraper.SearchRequest) ([]byte, error)
}
