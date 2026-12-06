package scraper

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClient_Search(t *testing.T) {
	mockHTML := `<html><body>
	<table class="torrent-list">
		<tbody>
			<tr class="success">
				<td><a href="/?c=1_2" title="Anime - English-translated"></a></td>
				<td>
					<a href="/view/12345" title="Sample Torrent Title">Sample Torrent Title</a>
				</td>
				<td>
					<a href="/download/12345.torrent"><i class="fa-download"></i></a>
					<a href="magnet:?xt=urn:btih:1234567890abcdef"><i class="fa-magnet"></i></a>
				</td>
				<td>100.0 MiB</td>
				<td data-timestamp="1600000000">2020-09-13</td>
				<td>10</td>
				<td>5</td>
				<td>100</td>
			</tr>
		</tbody>
	</table>
	</body></html>`

	var gotUA string
	var gotQuery string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA = r.Header.Get("User-Agent")
		gotQuery = r.URL.RawQuery
		switch r.URL.Query().Get("q") {
		case "notfound":
			w.WriteHeader(http.StatusNotFound)
			return
		case "error":
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprintln(w, mockHTML)
	}))
	defer server.Close()

	client := NewClient(
		NyaaSite,
		WithBaseURL(server.URL),
		WithHTTPClient(server.Client()),
		WithUserAgent("CustomAgent/1.0"),
	)

	cat := NyaaSite.Taxonomy.ResolveByID(1, 2)
	req := SearchRequest{
		Term:     "test",
		Category: &cat,
		Filter:   FilterTrustedOnly,
		User:     "testuser",
		Page:     1,
		Ordering: OrderDescending,
		SortedBy: SortSeeders,
	}

	ctx := context.Background()
	results, err := client.Search(ctx, req)
	if err != nil {
		t.Fatalf("Unexpected error in Search: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("Expected 1 result, got %d", len(results))
	}
	if results[0].Title != "Sample Torrent Title" {
		t.Errorf("Expected title 'Sample Torrent Title', got %q", results[0].Title)
	}
	if gotUA != "CustomAgent/1.0" {
		t.Errorf("Expected custom User-Agent, got %q", gotUA)
	}
	if gotQuery == "" {
		t.Error("Expected non-empty query string")
	}

	notFoundResults, err := client.Search(ctx, SearchRequest{Term: "notfound"})
	if err != nil {
		t.Fatalf("Unexpected error on 404: %v", err)
	}
	if len(notFoundResults) != 0 {
		t.Errorf("Expected empty results on 404, got %d", len(notFoundResults))
	}

	if _, err := client.Search(ctx, SearchRequest{Term: "error"}); err == nil {
		t.Error("Expected error on status 500")
	}
}

func TestClient_GetTorrentInfo(t *testing.T) {
	mockDetailHTML := `<html><body>
	<div class="panel panel-success">
		<div class="panel-heading"><h3 class="panel-title">Detailed Torrent Title</h3></div>
		<div class="panel-body">
			<div class="row">
				<div class="col-md-5"><a href="#">Category</a><a href="/?c=1_2">Anime - English</a></div>
				<div class="col-md-5" data-timestamp="1600000000">Date</div>
			</div>
			<div class="row">
				<div class="col-md-5"><a href="#">UploaderName</a></div>
				<div class="col-md-5"><span>50</span></div>
			</div>
			<div class="row">
				<div class="col-md-5">Info text</div>
				<div class="col-md-5"><span>10</span></div>
			</div>
			<div class="row">
				<div class="col-md-5">500 MiB</div>
				<div class="col-md-5">200</div>
			</div>
			<div class="row">
				<div class="col-md-5"><kbd>1234567890ABCDEF</kbd></div>
			</div>
		</div>
		<div class="panel-footer">
			<a href="/download/12345.torrent">Download</a>
			<a href="magnet:?xt=urn:btih:12345">Magnet</a>
		</div>
	</div>
	<div id="torrent-description">Full markdown description</div>
	<div id="comments">
		<div class="comment-panel">
			<div class="panel-body">
				<a href="/user/commenter" class="username">commenter</a>
				<small data-timestamp="1600000000"></small>
				<div class="comment-content">Great release!</div>
			</div>
		</div>
	</div>
	</body></html>`

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/view/999":
			w.WriteHeader(http.StatusNotFound)
			return
		case "/view/500":
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprintln(w, mockDetailHTML)
	}))
	defer server.Close()

	client := NewClient(NyaaSite, WithBaseURL(server.URL))
	ctx := context.Background()

	info, err := client.GetTorrentInfo(ctx, 12345)
	if err != nil {
		t.Fatalf("Unexpected error in GetTorrentInfo: %v", err)
	}
	if info.Title != "Detailed Torrent Title" {
		t.Errorf("Expected title 'Detailed Torrent Title', got %q", info.Title)
	}
	if info.Uploader != "UploaderName" {
		t.Errorf("Expected uploader 'UploaderName', got %q", info.Uploader)
	}
	if info.Seeders != 50 || info.Leechers != 10 || info.Completed != 200 {
		t.Errorf("Unexpected peer stats: S=%d L=%d C=%d", info.Seeders, info.Leechers, info.Completed)
	}
	if len(info.Comments) != 1 || info.Comments[0].Text != "Great release!" {
		t.Errorf("Unexpected comments: %+v", info.Comments)
	}

	_, err404 := client.GetTorrentInfo(ctx, 999)
	if !errors.Is(err404, ErrNotFound) {
		t.Errorf("Expected ErrNotFound on 404, got %v", err404)
	}

	if _, err500 := client.GetTorrentInfo(ctx, 500); err500 == nil {
		t.Error("Expected error on status 500")
	}
}

func TestClient_SiteAndDefaults(t *testing.T) {
	nyaa := NewClient(NyaaSite)
	if nyaa.Site().Name != "nyaa" {
		t.Errorf("Expected site 'nyaa', got %q", nyaa.Site().Name)
	}

	sukebei := NewClient(SukebeiSite, WithParser(NewHTMLParser(SukebeiSite)))
	if sukebei.Site().Name != "sukebei" {
		t.Errorf("Expected site 'sukebei', got %q", sukebei.Site().Name)
	}
}
