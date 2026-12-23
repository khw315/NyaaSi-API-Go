package httpapi

import "github.com/khw315/NyaaSi-API-Go/pkg/scraper"

const (
	previewTimeLayout = "2006-01-02 15:04"
	detailTimeLayout  = "2006-01-02 15:04:05"
)

// HomeResponse is the JSON payload returned by GET /.
type HomeResponse struct {
	Message string `json:"message"`
	Version string `json:"version"`
	Docs    string `json:"docs"`
	License string `json:"license"`
	Github  string `json:"github"`
}

// ErrorResponse is the JSON payload returned for API errors.
type ErrorResponse struct {
	Detail string `json:"detail"`
}

// HealthResponse is the JSON payload returned by GET /health.
type HealthResponse struct {
	Status string `json:"status"`
}

// TorrentPreviewResponse is the JSON representation of a single search result row.
type TorrentPreviewResponse struct {
	ID        int    `json:"id"`
	Category  string `json:"category"`
	Title     string `json:"title"`
	State     string `json:"state"`
	Link      string `json:"link"`
	Torrent   string `json:"torrent"`
	Magnet    string `json:"magnet"`
	Size      string `json:"size"`
	Time      string `json:"time"`
	Timestamp int64  `json:"timestamp"`
	Comments  int    `json:"comments"`
	Seeders   int    `json:"seeders"`
	Leechers  int    `json:"leechers"`
	Downloads int    `json:"downloads"`
}

// PaginationResponse describes pagination metadata for search responses.
type PaginationResponse struct {
	Page         int  `json:"page"`
	PerPage      int  `json:"per_page"`
	TotalResults int  `json:"total_results"`
	TotalPages   int  `json:"total_pages"`
	HasNext      bool `json:"has_next"`
	HasPrev      bool `json:"has_prev"`
	Capped       bool `json:"capped,omitempty"`
}

// UserSummaryResponse describes user metadata when browsing a user's uploads.
type UserSummaryResponse struct {
	Username string `json:"username"`
	Trusted  *bool  `json:"trusted,omitempty"`
}

// SavedMetadataResponse describes database persistence results for POST requests.
type SavedMetadataResponse struct {
	SnapshotID int64 `json:"snapshot_id,omitempty"`
	SavedCount int   `json:"saved_count"`
}

// SearchResponse is the JSON payload returned by search endpoints.
type SearchResponse struct {
	Count      int                      `json:"count"`
	Data       []TorrentPreviewResponse `json:"data"`
	Pagination *PaginationResponse      `json:"pagination,omitempty"`
	User       *UserSummaryResponse     `json:"user,omitempty"`
	Saved      *SavedMetadataResponse   `json:"saved,omitempty"`
}

// CommentResponse is the JSON representation of a torrent comment.
type CommentResponse struct {
	CommentID int    `json:"comment_id,omitempty"`
	User      string `json:"user"`
	IsTrusted bool   `json:"is_trusted"`
	Avatar    string `json:"avatar,omitempty"`
	Date      string `json:"date"`
	Text      string `json:"text"`
}

// TorrentFileResponse is the JSON representation of a file inside a torrent.
type TorrentFileResponse struct {
	Path string `json:"path"`
	Name string `json:"name"`
	Size string `json:"size"`
}

// TorrentInfoResponse is the JSON payload returned by torrent detail endpoints.
type TorrentInfoResponse struct {
	Title        string                 `json:"title"`
	Description  string                 `json:"description"`
	Category     string                 `json:"category"`
	State        string                 `json:"state"`
	Size         string                 `json:"size"`
	Date         string                 `json:"date"`
	Uploader     string                 `json:"uploader"`
	Seeders      int                    `json:"seeders"`
	Leechers     int                    `json:"leechers"`
	Completed    int                    `json:"completed"`
	Information  string                 `json:"information"`
	Hash         string                 `json:"hash"`
	DownloadLink string                 `json:"download_link"`
	MagnetLink   string                 `json:"magnet_link"`
	Files        []TorrentFileResponse  `json:"files,omitempty"`
	Comments     []CommentResponse      `json:"comments"`
	Saved        *SavedMetadataResponse `json:"saved,omitempty"`
}

// RSSItemResponse is the JSON representation of an RSS item when ?format=json is requested.
type RSSItemResponse struct {
	Title       string `json:"title"`
	Link        string `json:"link"`
	GUID        string `json:"guid"`
	PubDate     string `json:"pub_date"`
	Seeders     int    `json:"seeders"`
	Leechers    int    `json:"leechers"`
	Downloads   int    `json:"downloads"`
	InfoHash    string `json:"info_hash"`
	CategoryID  string `json:"category_id"`
	Category    string `json:"category"`
	Size        string `json:"size"`
	Description string `json:"description"`
}

// RSSFeedResponse is the JSON representation of a parsed RSS feed.
type RSSFeedResponse struct {
	Title       string            `json:"title"`
	Description string            `json:"description"`
	Link        string            `json:"link"`
	Count       int               `json:"count"`
	Items       []RSSItemResponse `json:"items"`
}

// NewSearchResponse maps domain SearchResult items into the REST API SearchResponse DTO.
func NewSearchResponse(results scraper.SearchResult) SearchResponse {
	data := make([]TorrentPreviewResponse, 0, len(results))
	for _, item := range results {
		ts := int64(0)
		if !item.Date.IsZero() {
			ts = item.Date.Unix()
		}
		data = append(data, TorrentPreviewResponse{
			ID:        item.ID,
			Category:  item.Category.String(),
			Title:     item.Title,
			State:     string(item.TorrentState),
			Link:      item.ViewURL,
			Torrent:   item.DownloadLink,
			Magnet:    item.MagnetLink,
			Size:      item.Size,
			Time:      item.Date.Format(previewTimeLayout),
			Timestamp: ts,
			Comments:  item.CommentCount,
			Seeders:   item.Seeders,
			Leechers:  item.Leechers,
			Downloads: item.Completed,
		})
	}
	return SearchResponse{
		Count: len(results),
		Data:  data,
	}
}

// NewSearchPageResponse maps a domain SearchPage into a SearchResponse with pagination and user metadata.
func NewSearchPageResponse(page *scraper.SearchPage, username string) SearchResponse {
	resp := NewSearchResponse(page.Items)
	if page.Pagination != nil {
		resp.Pagination = &PaginationResponse{
			Page:         page.Pagination.Page,
			PerPage:      page.Pagination.PerPage,
			TotalResults: page.Pagination.TotalResults,
			TotalPages:   page.Pagination.TotalPages,
			HasNext:      page.Pagination.HasNext,
			HasPrev:      page.Pagination.HasPrev,
			Capped:       page.Pagination.Capped,
		}
	}
	if username != "" {
		resp.User = &UserSummaryResponse{
			Username: username,
			Trusted:  page.UserTrusted,
		}
	}
	return resp
}

// NewRSSFeedResponse maps a parsed scraper.RSSFeed into an RSSFeedResponse DTO.
func NewRSSFeedResponse(feed *scraper.RSSFeed) RSSFeedResponse {
	items := make([]RSSItemResponse, 0, len(feed.Items))
	for _, it := range feed.Items {
		items = append(items, RSSItemResponse{
			Title:       it.Title,
			Link:        it.Link,
			GUID:        it.GUID,
			PubDate:     it.PubDate,
			Seeders:     it.Seeders,
			Leechers:    it.Leechers,
			Downloads:   it.Downloads,
			InfoHash:    it.InfoHash,
			CategoryID:  it.CategoryID,
			Category:    it.Category,
			Size:        it.Size,
			Description: it.Description,
		})
	}
	return RSSFeedResponse{
		Title:       feed.Title,
		Description: feed.Description,
		Link:        feed.Link,
		Count:       len(items),
		Items:       items,
	}
}

// NewTorrentInfoResponse maps a domain TorrentInfo into the REST API TorrentInfoResponse DTO.
func NewTorrentInfoResponse(info *scraper.TorrentInfo) TorrentInfoResponse {
	catName := ""
	if info.Category != nil {
		catName = info.Category.String()
	}

	dateStr := ""
	if info.Date != nil {
		dateStr = info.Date.Format(detailTimeLayout)
	}

	comments := make([]CommentResponse, 0, len(info.Comments))
	for _, c := range info.Comments {
		cDate := ""
		if !c.Date.IsZero() {
			cDate = c.Date.Format(detailTimeLayout)
		}
		comments = append(comments, CommentResponse{
			CommentID: c.CommentID,
			User:      c.Username,
			IsTrusted: c.IsTrusted,
			Avatar:    c.Avatar,
			Date:      cDate,
			Text:      c.Text,
		})
	}

	var files []TorrentFileResponse
	if len(info.Files) > 0 {
		files = make([]TorrentFileResponse, 0, len(info.Files))
		for _, f := range info.Files {
			files = append(files, TorrentFileResponse{
				Path: f.Path,
				Name: f.Name,
				Size: f.Size,
			})
		}
	}

	return TorrentInfoResponse{
		Title:        info.Title,
		Description:  info.Description,
		Category:     catName,
		State:        string(info.TorrentState),
		Size:         info.Size,
		Date:         dateStr,
		Uploader:     info.Uploader,
		Seeders:      info.Seeders,
		Leechers:     info.Leechers,
		Completed:    info.Completed,
		Information:  info.Information,
		Hash:         info.Hash,
		DownloadLink: info.DownloadLink,
		MagnetLink:   info.MagnetLink,
		Files:        files,
		Comments:     comments,
	}
}
