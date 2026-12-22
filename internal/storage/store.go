package storage

import (
	"context"
	"time"

	"github.com/khw315/NyaaSi-API-Go/pkg/scraper"
)

// SavedTorrent represents a persisted torrent record in the embedded database.
type SavedTorrent struct {
	Site         string    `json:"site"`
	ID           int       `json:"id"`
	Title        string    `json:"title"`
	Category     string    `json:"category"`
	State        string    `json:"state"`
	ViewURL      string    `json:"view_url"`
	DownloadLink string    `json:"download_link"`
	MagnetLink   string    `json:"magnet_link"`
	Size         string    `json:"size"`
	Timestamp    int64     `json:"timestamp"`
	Seeders      int       `json:"seeders"`
	Leechers     int       `json:"leechers"`
	Completed    int       `json:"completed"`
	CommentCount int       `json:"comment_count"`
	Uploader     string    `json:"uploader,omitempty"`
	Description  string    `json:"description,omitempty"`
	Information  string    `json:"information,omitempty"`
	InfoHash     string    `json:"info_hash,omitempty"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// SavedSnapshot represents a persisted search execution record.
type SavedSnapshot struct {
	ID           int64     `json:"id"`
	Site         string    `json:"site"`
	QueryTerm    string    `json:"query_term"`
	CategoryCode string    `json:"category_code"`
	FilterLevel  int       `json:"filter_level"`
	UserName     string    `json:"user_name,omitempty"`
	Page         int       `json:"page"`
	SortBy       string    `json:"sort_by,omitempty"`
	Ordering     string    `json:"ordering,omitempty"`
	ResultCount  int       `json:"result_count"`
	CreatedAt    time.Time `json:"created_at"`
}

// TorrentFilter filters persisted torrents when querying the embedded database.
type TorrentFilter struct {
	Site     string
	Query    string
	Uploader string
	Limit    int
	Offset   int
}

// TorrentStore defines persistence operations for scraped Nyaa/Sukebei data.
type TorrentStore interface {
	SaveSearchSnapshot(ctx context.Context, site string, req scraper.SearchRequest, page *scraper.SearchPage) (int64, error)
	FindSearchSnapshot(ctx context.Context, site string, req scraper.SearchRequest, maxAge time.Duration) (*scraper.SearchPage, bool, error)
	SaveTorrentDetail(ctx context.Context, site string, torrentID int, info *scraper.TorrentInfo) error
	FindTorrentDetail(ctx context.Context, site string, torrentID int, maxAge time.Duration) (*scraper.TorrentInfo, bool, error)
	ListTorrents(ctx context.Context, filter TorrentFilter) ([]SavedTorrent, error)
	ListSnapshots(ctx context.Context, site string, limit int) ([]SavedSnapshot, error)
	Close() error
}
