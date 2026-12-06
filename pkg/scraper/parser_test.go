package scraper

import (
	"strings"
	"testing"
)

func TestHTMLParser_ParseTorrentList_Empty(t *testing.T) {
	html := `<html><body><div class="container"><p>No torrents found</p></div></body></html>`
	parser := NewHTMLParser(NyaaSite)

	results, err := parser.ParseTorrentList(strings.NewReader(html))
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if len(results) != 0 {
		t.Errorf("Expected 0 results, got %d", len(results))
	}
}

func TestHTMLParser_ParseTorrentList_MissingTable(t *testing.T) {
	html := `<html><body><div class="container"><p>Unexpected page</p></div></body></html>`
	parser := NewHTMLParser(NyaaSite)

	_, err := parser.ParseTorrentList(strings.NewReader(html))
	if err == nil {
		t.Fatal("Expected error when torrent-list table is missing")
	}
}

func TestHTMLParser_ParseTorrentList_RowsAndStates(t *testing.T) {
	html := `<html><body>
	<table class="torrent-list">
		<tbody>
			<tr class="danger">
				<td><a href="/?c=1_4"></a></td>
				<td>
					<a href="/view/101" title="Remake Item">Remake Item</a>
					<a href="/view/101#comments" class="comments">3</a>
				</td>
				<td>
					<a href="/download/101.torrent">DL</a>
					<a href="magnet:?xt=urn:btih:101">M</a>
				</td>
				<td>250 MiB</td>
				<td data-timestamp="1600000000">Date</td>
				<td>12</td>
				<td>4</td>
				<td>90</td>
			</tr>
			<tr>
				<td><a href="/invalid"></a></td>
				<td><a href="/view/102">Normal Item</a></td>
				<td>
					<a href="https://nyaa.si/download/102.torrent">DL</a>
					<a href="magnet:?xt=urn:btih:102">M</a>
				</td>
				<td>50 MiB</td>
				<td data-timestamp="bad">Date</td>
				<td>1</td>
				<td>0</td>
				<td>2</td>
			</tr>
			<tr><td>malformed row with too few cells</td></tr>
		</tbody>
	</table>
	</body></html>`

	parser := NewHTMLParser(SukebeiSite)
	results, err := parser.ParseTorrentList(strings.NewReader(html))
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("Expected 2 valid rows, got %d", len(results))
	}

	first := results[0]
	if first.TorrentState != StateRemake {
		t.Errorf("Expected StateRemake, got %q", first.TorrentState)
	}
	if first.CommentCount != 3 {
		t.Errorf("Expected 3 comments, got %d", first.CommentCount)
	}
	if first.ViewURL != "https://sukebei.nyaa.si/view/101" {
		t.Errorf("Unexpected ViewURL: %q", first.ViewURL)
	}
	if first.DownloadLink != "https://sukebei.nyaa.si/download/101.torrent" {
		t.Errorf("Unexpected DownloadLink: %q", first.DownloadLink)
	}
	if first.Category.String() != "Art - Manga" {
		t.Errorf("Expected 'Art - Manga', got %q", first.Category.String())
	}

	second := results[1]
	if second.TorrentState != StateNormal {
		t.Errorf("Expected StateNormal, got %q", second.TorrentState)
	}
	if !second.Date.IsZero() {
		t.Errorf("Expected zero time for invalid timestamp, got %v", second.Date)
	}
}

func TestHTMLParser_ParseTorrentInfo_MissingPanel(t *testing.T) {
	parser := NewHTMLParser(NyaaSite)
	_, err := parser.ParseTorrentInfo(strings.NewReader(`<html><body>No panel</body></html>`))
	if err == nil {
		t.Fatal("Expected error when main panel is missing")
	}
}

func TestHTMLParser_ParseTorrentInfo_RemakeAndFallbackMagnet(t *testing.T) {
	html := `<html><body>
	<div class="panel panel-danger">
		<div class="panel-heading"><h3 class="panel-title">Danger Title</h3></div>
		<div class="panel-body"></div>
		<div class="panel-footer">
			<a href="/download/77.torrent">DL</a>
			<a class="card-footer-item" href="https://example.com/fallback-magnet">Magnet</a>
		</div>
	</div>
	</body></html>`

	parser := NewHTMLParser(NyaaSite)
	info, err := parser.ParseTorrentInfo(strings.NewReader(html))
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if info.TorrentState != StateRemake {
		t.Errorf("Expected StateRemake, got %q", info.TorrentState)
	}
	if info.MagnetLink != "https://example.com/fallback-magnet" {
		t.Errorf("Expected fallback magnet link, got %q", info.MagnetLink)
	}
	if info.DownloadLink != "https://nyaa.si/download/77.torrent" {
		t.Errorf("Unexpected download link: %q", info.DownloadLink)
	}
}
