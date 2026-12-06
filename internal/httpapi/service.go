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
