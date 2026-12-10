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
	Category  string `json:"category"`
	Title     string `json:"title"`
	Link      string `json:"link"`
	Torrent   string `json:"torrent"`
	Magnet    string `json:"magnet"`
	Size      string `json:"size"`
	Time      string `json:"time"`
	Seeders   int    `json:"seeders"`
	Leechers  int    `json:"leechers"`
	Downloads int    `json:"downloads"`
}

// SearchResponse is the JSON payload returned by search endpoints.
type SearchResponse struct {
	Count int                      `json:"count"`
	Data  []TorrentPreviewResponse `json:"data"`
}

// CommentResponse is the JSON representation of a torrent comment.
type CommentResponse struct {
	User string `json:"user"`
	Date string `json:"date"`
	Text string `json:"text"`
}

// TorrentInfoResponse is the JSON payload returned by torrent detail endpoints.
type TorrentInfoResponse struct {
	Title        string            `json:"title"`
	Description  string            `json:"description"`
	Category     string            `json:"category"`
	Size         string            `json:"size"`
	Date         string            `json:"date"`
	Uploader     string            `json:"uploader"`
	Seeders      int               `json:"seeders"`
	Leechers     int               `json:"leechers"`
	Completed    int               `json:"completed"`
	Information  string            `json:"information"`
	Hash         string            `json:"hash"`
	DownloadLink string            `json:"download_link"`
	MagnetLink   string            `json:"magnet_link"`
	Comments     []CommentResponse `json:"comments"`
}

// NewSearchResponse maps domain SearchResult items into the REST API SearchResponse DTO.
func NewSearchResponse(results scraper.SearchResult) SearchResponse {
	data := make([]TorrentPreviewResponse, 0, len(results))
	for _, item := range results {
		data = append(data, TorrentPreviewResponse{
			Category:  item.Category.String(),
			Title:     item.Title,
			Link:      item.ViewURL,
			Torrent:   item.DownloadLink,
			Magnet:    item.MagnetLink,
			Size:      item.Size,
			Time:      item.Date.Format(previewTimeLayout),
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
			User: c.Username,
			Date: cDate,
			Text: c.Text,
		})
	}

	return TorrentInfoResponse{
		Title:        info.Title,
		Description:  info.Description,
		Category:     catName,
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
		Comments:     comments,
	}
}
