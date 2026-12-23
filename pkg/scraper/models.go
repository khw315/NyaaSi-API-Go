package scraper

import (
	"net/url"
	"strconv"
	"strings"
	"time"
)

// TorrentState indicates the trust/remake classification of a torrent.
type TorrentState string

const (
	StateNormal  TorrentState = "normal"
	StateRemake  TorrentState = "remake"
	StateTrusted TorrentState = "trusted"
)

// Filter restricts search results by torrent trust level.
type Filter int

const (
	FilterNone Filter = iota
	FilterNoRemakes
	FilterTrustedOnly
)

var filterLookup = map[string]Filter{
	"0":            FilterNone,
	"none":         FilterNone,
	"1":            FilterNoRemakes,
	"no_remakes":   FilterNoRemakes,
	"no-remakes":   FilterNoRemakes,
	"2":            FilterTrustedOnly,
	"trusted_only": FilterTrustedOnly,
	"trusted-only": FilterTrustedOnly,
}

// ParseFilter parses a case-insensitive filter name or numeric code into a Filter value.
func ParseFilter(raw string) (Filter, bool) {
	f, ok := filterLookup[strings.ToLower(strings.TrimSpace(raw))]
	return f, ok
}

// Ordering specifies ascending or descending sort direction.
type Ordering string

const (
	OrderAscending  Ordering = "asc"
	OrderDescending Ordering = "desc"
)

// ParseOrdering parses a case-insensitive ordering string ("asc" or "desc").
func ParseOrdering(raw string) (Ordering, bool) {
	switch strings.ToLower(raw) {
	case string(OrderAscending):
		return OrderAscending, true
	case string(OrderDescending):
		return OrderDescending, true
	default:
		return "", false
	}
}

// Sort specifies the torrent attribute used for sorting search results.
type Sort string

const (
	SortComments  Sort = "comments"
	SortSize      Sort = "size"
	SortDate      Sort = "id"
	SortSeeders   Sort = "seeders"
	SortLeechers  Sort = "leechers"
	SortDownloads Sort = "downloads"
)

var sortLookup = map[string]Sort{
	"comments":  SortComments,
	"size":      SortSize,
	"id":        SortDate,
	"date":      SortDate,
	"seeders":   SortSeeders,
	"leechers":  SortLeechers,
	"downloads": SortDownloads,
}

// ParseSort parses a case-insensitive sort field name into a Sort value.
func ParseSort(raw string) (Sort, bool) {
	s, ok := sortLookup[strings.ToLower(raw)]
	return s, ok
}

// SearchRequest holds query parameters for searching Nyaa or Sukebei.
type SearchRequest struct {
	Term     string
	Category *Category
	Filter   Filter
	User     string
	Page     int
	Ordering Ordering
	SortedBy Sort
}

// ToQuery encodes the SearchRequest into URL query parameters.
func (r SearchRequest) ToQuery() url.Values {
	params := url.Values{}

	if r.Term != "" {
		params.Set("q", r.Term)
	}
	if r.Category != nil {
		params.Set("c", r.Category.QueryCode())
	}
	if r.Filter != FilterNone {
		params.Set("f", strconv.Itoa(int(r.Filter)))
	}
	if r.User != "" {
		params.Set("u", r.User)
	}
	if r.Page > 0 {
		params.Set("p", strconv.Itoa(r.Page))
	}
	if r.Ordering != "" {
		params.Set("o", string(r.Ordering))
	}
	if r.SortedBy != "" {
		params.Set("s", string(r.SortedBy))
	}

	return params
}

// TorrentPreview represents a single row in search results.
type TorrentPreview struct {
	ID           int
	TorrentState TorrentState
	Category     Category
	Title        string
	ViewURL      string
	CommentCount int
	DownloadLink string
	MagnetLink   string
	Size         string
	Date         time.Time
	Seeders      int
	Leechers     int
	Completed    int
}

// SearchResult is a collection of torrent previews returned by a search query.
type SearchResult []TorrentPreview

// PaginationInfo describes search result pagination metadata from Nyaa/Sukebei.
type PaginationInfo struct {
	Page         int
	PerPage      int
	TotalResults int
	TotalPages   int
	HasNext      bool
	HasPrev      bool
	Capped       bool
}

// SearchPage bundles search results with pagination and user-level metadata.
type SearchPage struct {
	Items       SearchResult
	Pagination  *PaginationInfo
	UserTrusted *bool
}

// RSSItem represents a single item parsed from a Nyaa/Sukebei RSS feed.
type RSSItem struct {
	Title       string
	Link        string
	GUID        string
	PubDate     string
	Seeders     int
	Leechers    int
	Downloads   int
	InfoHash    string
	CategoryID  string
	Category    string
	Size        string
	Description string
}

// RSSFeed represents a parsed Nyaa/Sukebei RSS feed.
type RSSFeed struct {
	Title       string
	Description string
	Link        string
	Items       []RSSItem
}

// TorrentComment represents a user comment on a torrent detail page.
type TorrentComment struct {
	CommentID int
	Username  string
	IsTrusted bool
	Avatar    string
	Date      time.Time
	Text      string
}

// TorrentFile represents a single file entry inside a torrent's file list.
type TorrentFile struct {
	Path string
	Name string
	Size string
}

// TorrentInfo represents the full metadata of a single torrent detail page.
type TorrentInfo struct {
	Title        string
	Description  string
	Category     *Category
	Size         string
	Date         *time.Time
	Uploader     string
	TorrentState TorrentState
	Seeders      int
	Leechers     int
	Completed    int
	Information  string
	Hash         string
	DownloadLink string
	MagnetLink   string
	Files        []TorrentFile
	Comments     []TorrentComment
}
