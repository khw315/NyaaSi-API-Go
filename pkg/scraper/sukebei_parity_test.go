package scraper

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestParseSearchPage_SukebeiUserAndPagination(t *testing.T) {
	html := `<!DOCTYPE html>
<html>
<body>
<h3>Browsing <span class="text-success" data-toggle="tooltip" title="Trusted">offkab</span>'s torrents</h3>
<table class="torrent-list">
<tbody>
  <tr class="success">
    <td><a href="/?c=2_2" title="Real Life - Videos"></a></td>
    <td colspan="2">
      <a href="/view/4505820#comments" class="comments" title="1 comment">1</a>
      <a href="/view/4505820" title="MIDA-512 Example">MIDA-512 Example</a>
    </td>
    <td class="text-center">
      <a href="/download/4505820.torrent">dl</a>
      <a href="magnet:?xt=urn:btih:abc">mag</a>
    </td>
    <td class="text-center">5.0 GiB</td>
    <td class="text-center" data-timestamp="1797090086">2026-12-12 22:41</td>
    <td class="text-center">17</td>
    <td class="text-center">64</td>
    <td class="text-center">2488</td>
  </tr>
</tbody>
</table>
<div class="center">
  <div class="pagination-page-info">Displaying results 1-75 out of 1000 results. Please refine your search results if you can't find what you were looking for.</div>
  <ul class="pagination">
    <li class="active"><span>1</span></li>
    <li><a href="/user/offkab?f=0&c=0_0&q=MIDA&p=2">2</a></li>
    <li><a href="/user/offkab?f=0&c=0_0&q=MIDA&p=14">14</a></li>
  </ul>
</div>
</body>
</html>`

	parser := NewHTMLParser(SukebeiSite)
	page, err := parser.ParseSearchPage(strings.NewReader(html))
	if err != nil {
		t.Fatalf("ParseSearchPage failed: %v", err)
	}
	if page.UserTrusted == nil || !*page.UserTrusted {
		t.Fatalf("expected UserTrusted=true, got %v", page.UserTrusted)
	}
	if page.Pagination == nil {
		t.Fatalf("expected non-nil Pagination")
	}
	if page.Pagination.Page != 1 || page.Pagination.TotalResults != 1000 || page.Pagination.TotalPages != 14 || !page.Pagination.HasNext || page.Pagination.HasPrev || !page.Pagination.Capped {
		t.Errorf("unexpected Pagination: %+v", page.Pagination)
	}
	if len(page.Items) != 1 || page.Items[0].ID != 4505820 || page.Items[0].TorrentState != StateTrusted || page.Items[0].CommentCount != 1 {
		t.Errorf("unexpected Items: %+v", page.Items)
	}
}

func TestResolveByCode(t *testing.T) {
	if cat := SukebeiSite.Taxonomy.ResolveByCode("0_0"); cat != nil {
		t.Errorf("expected nil for 0_0, got %+v", cat)
	}
	cat := SukebeiSite.Taxonomy.ResolveByCode("2_2")
	if cat == nil || cat.MainID != 2 || cat.SubID != 2 || cat.String() != "Real Life - Videos" {
		t.Errorf("unexpected category for 2_2: %+v", cat)
	}
}

func TestClient_UserPathAndRSS(t *testing.T) {
	const sampleRSS = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0" xmlns:nyaa="https://nyaa.si/xmlns/nyaa">
  <channel>
    <title>Sukebei - offkab - RSS</title>
    <description>RSS Feed</description>
    <link>https://sukebei.nyaa.si/</link>
    <item>
      <title>MIDA-512</title>
      <link>https://sukebei.nyaa.si/download/4505820.torrent</link>
      <guid>https://sukebei.nyaa.si/view/4505820</guid>
      <pubDate>Sat, 12 Dec 2026 22:41:00 -0000</pubDate>
      <nyaa:seeders>17</nyaa:seeders>
      <nyaa:leechers>64</nyaa:leechers>
      <nyaa:downloads>2488</nyaa:downloads>
      <nyaa:infoHash>deadbeef</nyaa:infoHash>
      <nyaa:categoryId>2_2</nyaa:categoryId>
      <nyaa:category>Real Life - Videos</nyaa:category>
      <nyaa:size>5.0 GiB</nyaa:size>
    </item>
  </channel>
</rss>`

	var seenPath, seenQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenPath = r.URL.Path
		seenQuery = r.URL.RawQuery
		if r.URL.Query().Get("page") == "rss" {
			_, _ = w.Write([]byte(sampleRSS))
			return
		}
		_, _ = w.Write([]byte(`<table class="torrent-list"><tbody></tbody></table>`))
	}))
	defer srv.Close()

	client := NewClient(SukebeiSite, WithBaseURL(srv.URL))
	if _, err := client.SearchPage(context.Background(), SearchRequest{User: "offkab", Term: "MIDA"}); err != nil {
		t.Fatalf("SearchPage failed: %v", err)
	}
	if seenPath != "/user/offkab" || !strings.Contains(seenQuery, "q=MIDA") {
		t.Errorf("expected /user/offkab?q=MIDA, got %s?%s", seenPath, seenQuery)
	}

	rawRSS, err := client.FetchRSS(context.Background(), SearchRequest{User: "offkab", Term: "MIDA"})
	if err != nil {
		t.Fatalf("FetchRSS failed: %v", err)
	}
	feed, err := ParseRSS(strings.NewReader(string(rawRSS)))
	if err != nil {
		t.Fatalf("ParseRSS failed: %v", err)
	}
	if len(feed.Items) != 1 || feed.Items[0].Seeders != 17 || feed.Items[0].CategoryID != "2_2" {
		t.Errorf("unexpected RSS feed: %+v", feed)
	}
}
