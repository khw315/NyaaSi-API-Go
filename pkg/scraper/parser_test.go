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

func TestHTMLParser_ParseTorrentList_MagnetOnlyRow(t *testing.T) {
	html := `<html><body>
	<table class="torrent-list">
		<tbody>
			<tr class="default">
				<td><a href="/?c=1_2"></a></td>
				<td colspan="2"><a href="/view/200" title="Magnet Only">Magnet Only</a></td>
				<td class="text-center"><a href="magnet:?xt=urn:btih:onlymagnet"><i class="fa fa-fw fa-magnet"></i></a></td>
				<td class="text-center">1.2 GiB</td>
				<td class="text-center" data-timestamp="1600000000">2020-09-13 12:26</td>
				<td class="text-center">5</td>
				<td class="text-center">1</td>
				<td class="text-center">42</td>
			</tr>
		</tbody>
	</table>
	</body></html>`

	parser := NewHTMLParser(NyaaSite)
	results, err := parser.ParseTorrentList(strings.NewReader(html))
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("Expected 1 row, got %d", len(results))
	}
	if results[0].DownloadLink != "" {
		t.Errorf("Expected empty DownloadLink for magnet-only row, got %q", results[0].DownloadLink)
	}
	if results[0].MagnetLink != "magnet:?xt=urn:btih:onlymagnet" {
		t.Errorf("Expected MagnetLink 'magnet:?xt=urn:btih:onlymagnet', got %q", results[0].MagnetLink)
	}
}

func TestHTMLParser_ParseTorrentInfo_AnonymousFilesAndCommentAvatar(t *testing.T) {
	html := `<html><body>
	<div class="panel panel-default">
		<div class="panel-heading"><h3 class="panel-title">Anon Release</h3></div>
		<div class="panel-body">
			<div class="row">
				<div class="col-md-1">Category:</div>
				<div class="col-md-5"><a href="/?c=1_0">Anime</a> - <a href="/?c=1_2">English-translated</a></div>
				<div class="col-md-1">Date:</div>
				<div class="col-md-5" data-timestamp="1700000000">2023-11-14 22:13 UTC</div>
			</div>
			<div class="row">
				<div class="col-md-1">Submitter:</div>
				<div class="col-md-5">Anonymous</div>
				<div class="col-md-1">Seeders:</div>
				<div class="col-md-5"><span>10</span></div>
			</div>
			<div class="row">
				<div class="col-md-1">Information:</div>
				<div class="col-md-5">No information</div>
				<div class="col-md-1">Leechers:</div>
				<div class="col-md-5"><span>2</span></div>
			</div>
			<div class="row">
				<div class="col-md-1">File size:</div>
				<div class="col-md-5">500 MiB</div>
				<div class="col-md-1">Completed:</div>
				<div class="col-md-5">100</div>
			</div>
			<div class="row">
				<div class="col-md-1">Info hash:</div>
				<div class="col-md-5"><kbd>abc123</kbd></div>
			</div>
		</div>
		<div class="panel-footer">
			<a href="magnet:?xt=urn:btih:abc123">Magnet</a>
		</div>
	</div>
	<div class="panel panel-default">
		<div class="panel-heading"><h3 class="panel-title">File list</h3></div>
		<div class="torrent-file-list panel-body">
			<ul>
				<li>
					<a href="" class="folder"><i class="fa fa-folder-open"></i>Season 1</a>
					<ul>
						<li><i class="fa fa-file"></i>Episode 01.mkv <span class="file-size">(300.0 MiB)</span></li>
						<li><i class="fa fa-file"></i>Episode 02.mkv <span class="file-size">(200.0 MiB)</span></li>
					</ul>
				</li>
				<li><i class="fa fa-file"></i>readme.txt <span class="file-size">(1.2 KiB)</span></li>
			</ul>
		</div>
	</div>
	<div id="comments" class="panel panel-default">
		<div id="com-1" class="panel panel-default comment-panel">
			<div class="panel-body">
				<div class="col-md-2">
					<p><a href="/user/tester">tester</a></p>
					<img class="avatar" src="/static/img/avatar/default.png" alt="avatar">
				</div>
				<div class="col-md-10">
					<div class="row comment-details"><small data-timestamp="1700000100">2023-11-14</small></div>
					<div class="row comment-body"><div class="comment-content">Looks good!</div></div>
				</div>
			</div>
		</div>
	</div>
	</body></html>`

	parser := NewHTMLParser(NyaaSite)
	info, err := parser.ParseTorrentInfo(strings.NewReader(html))
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if info.Uploader != "Anonymous" {
		t.Errorf("Expected Uploader 'Anonymous', got %q", info.Uploader)
	}
	if len(info.Files) != 3 {
		t.Fatalf("Expected 3 files, got %d: %+v", len(info.Files), info.Files)
	}
	if info.Files[0].Path != "Season 1/Episode 01.mkv" || info.Files[0].Name != "Episode 01.mkv" || info.Files[0].Size != "300.0 MiB" {
		t.Errorf("Unexpected first file: %+v", info.Files[0])
	}
	if info.Files[2].Path != "readme.txt" || info.Files[2].Size != "1.2 KiB" {
		t.Errorf("Unexpected third file: %+v", info.Files[2])
	}
	if len(info.Comments) != 1 || info.Comments[0].Avatar != "https://nyaa.si/static/img/avatar/default.png" {
		t.Errorf("Unexpected comment avatar: %+v", info.Comments)
	}
}
