package storage

import (
	"context"
	"testing"
	"time"

	"github.com/khw315/NyaaSi-API-Go/pkg/scraper"
)

func TestSQLiteStore_SaveAndQuery(t *testing.T) {
	store, err := NewSQLiteStore(":memory:")
	if err != nil {
		t.Fatalf("NewSQLiteStore failed: %v", err)
	}
	defer func() { _ = store.Close() }()

	ctx := context.Background()
	cat := scraper.SukebeiSite.Taxonomy.ResolveByCode("2_2")
	req := scraper.SearchRequest{
		Term:     "MIDA",
		Category: cat,
		User:     "offkab",
		Page:     1,
	}

	items := []scraper.TorrentPreview{
		{
			ID:           4505820,
			TorrentState: scraper.StateTrusted,
			Category:     *cat,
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
	}

	trusted := true
	page := &scraper.SearchPage{
		Items:       items,
		UserTrusted: &trusted,
		Pagination: &scraper.PaginationInfo{
			Page: 1, PerPage: 75, TotalResults: 1000, TotalPages: 14, HasNext: true, Capped: true,
		},
	}

	snapID, err := store.SaveSearchSnapshot(ctx, "sukebei", req, page)
	if err != nil {
		t.Fatalf("SaveSearchSnapshot failed: %v", err)
	}
	if snapID <= 0 {
		t.Fatalf("expected positive snapshot ID, got %d", snapID)
	}

	// Upsert detail for the same torrent ID.
	now := time.Now().UTC()
	detail := &scraper.TorrentInfo{
		Title:        "MIDA-512 Example",
		Description:  "Full description",
		Category:     cat,
		Size:         "5.0 GiB",
		Date:         &now,
		Uploader:     "offkab",
		TorrentState: scraper.StateTrusted,
		Seeders:      20,
		Leechers:     60,
		Completed:    2500,
		Hash:         "deadbeef",
		DownloadLink: "https://sukebei.nyaa.si/download/4505820.torrent",
		MagnetLink:   "magnet:?xt=urn:btih:abc",
		Files: []scraper.TorrentFile{
			{Path: "MIDA-512/video.mp4", Name: "video.mp4", Size: "5.0 GiB"},
		},
		Comments: []scraper.TorrentComment{
			{CommentID: 1, Username: "viewer", IsTrusted: true, Avatar: "https://sukebei.nyaa.si/static/img/avatar/default.png", Date: now, Text: "Great!"},
		},
	}
	if err := store.SaveTorrentDetail(ctx, "sukebei", 4505820, detail); err != nil {
		t.Fatalf("SaveTorrentDetail failed: %v", err)
	}

	torrents, err := store.ListTorrents(ctx, TorrentFilter{Site: "sukebei", Query: "MIDA", Uploader: "offkab"})
	if err != nil {
		t.Fatalf("ListTorrents failed: %v", err)
	}
	if len(torrents) != 1 {
		t.Fatalf("expected 1 torrent, got %d", len(torrents))
	}
	if torrents[0].Seeders != 20 || torrents[0].InfoHash != "deadbeef" || torrents[0].State != "trusted" {
		t.Errorf("unexpected torrent record: %+v", torrents[0])
	}

	snaps, err := store.ListSnapshots(ctx, "sukebei", 10)
	if err != nil {
		t.Fatalf("ListSnapshots failed: %v", err)
	}
	if len(snaps) != 1 || snaps[0].UserName != "offkab" || snaps[0].ResultCount != 1 {
		t.Errorf("unexpected snapshot record: %+v", snaps)
	}

	// Verify read-through lookup for search snapshot and torrent detail.
	foundPage, ok, err := store.FindSearchSnapshot(ctx, "sukebei", req, 15*time.Minute)
	if err != nil || !ok || foundPage == nil || len(foundPage.Items) != 1 {
		t.Fatalf("FindSearchSnapshot failed: ok=%v err=%v page=%+v", ok, err, foundPage)
	}
	if foundPage.Pagination == nil || foundPage.Pagination.TotalPages != 14 || foundPage.UserTrusted == nil || !*foundPage.UserTrusted {
		t.Errorf("unexpected restored pagination/user metadata: %+v", foundPage)
	}

	foundDetail, ok, err := store.FindTorrentDetail(ctx, "sukebei", 4505820, 15*time.Minute)
	if err != nil || !ok || foundDetail == nil || foundDetail.Hash != "deadbeef" || len(foundDetail.Comments) != 1 {
		t.Fatalf("FindTorrentDetail failed: ok=%v err=%v detail=%+v", ok, err, foundDetail)
	}
	if len(foundDetail.Files) != 1 || foundDetail.Files[0].Path != "MIDA-512/video.mp4" {
		t.Errorf("unexpected restored Files: %+v", foundDetail.Files)
	}
	if foundDetail.Comments[0].Avatar != "https://sukebei.nyaa.si/static/img/avatar/default.png" {
		t.Errorf("unexpected restored comment Avatar: %+v", foundDetail.Comments[0])
	}
}
