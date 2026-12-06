package scraper

import (
	"errors"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
)

const attrDataTimestamp = "data-timestamp"

var (
	categoryURLRegexp = regexp.MustCompile(`/\?c=([0-9]+)_([0-9]+)`)
	viewURLRegexp     = regexp.MustCompile(`/view/([0-9]+)`)
)

// Parser extracts domain models from raw HTML response streams.
type Parser interface {
	ParseTorrentList(r io.Reader) (SearchResult, error)
	ParseTorrentInfo(r io.Reader) (*TorrentInfo, error)
}

// HTMLParser parses Nyaa/Sukebei HTML pages using goquery for a configured Site.
type HTMLParser struct {
	site Site
}

// NewHTMLParser creates an HTMLParser bound to the given Site configuration.
func NewHTMLParser(site Site) *HTMLParser {
	return &HTMLParser{site: site}
}

// ParseTorrentList parses a search results HTML page into a SearchResult slice.
func (p *HTMLParser) ParseTorrentList(r io.Reader) (SearchResult, error) {
	doc, err := goquery.NewDocumentFromReader(r)
	if err != nil {
		return nil, err
	}

	table := doc.Find("table.torrent-list > tbody")
	if table.Length() == 0 {
		html, _ := doc.Html()
		if strings.Contains(strings.ToLower(html), "no torrents found") {
			return SearchResult{}, nil
		}
		return nil, errors.New("cannot find torrent-list table")
	}

	var results SearchResult
	table.Find("tr").Each(func(_ int, row *goquery.Selection) {
		if preview, ok := p.parseRow(row); ok {
			results = append(results, preview)
		}
	})

	return results, nil
}

// ParseTorrentInfo parses a torrent detail HTML page into a TorrentInfo struct.
func (p *HTMLParser) ParseTorrentInfo(r io.Reader) (*TorrentInfo, error) {
	doc, err := goquery.NewDocumentFromReader(r)
	if err != nil {
		return nil, err
	}

	var panel *goquery.Selection
	doc.Find("div.panel").Each(func(_ int, s *goquery.Selection) {
		if s.Find("div.panel-footer").Length() > 0 {
			panel = s
		}
	})

	if panel == nil {
		return nil, errors.New("cannot find main panel")
	}

	info := &TorrentInfo{
		TorrentState: parsePanelState(panel),
		Title:        strings.TrimSpace(panel.Find("div.panel-heading .panel-title").First().Text()),
	}

	p.parsePanelBody(panel.Find("div.panel-body"), info)
	p.parsePanelFooter(panel.Find("div.panel-footer"), info)

	if descDiv := doc.Find("div#torrent-description"); descDiv.Length() > 0 {
		info.Description = strings.TrimSpace(descDiv.Text())
	}

	parseTorrentComments(doc, info)

	return info, nil
}

func (p *HTMLParser) parseRow(row *goquery.Selection) (TorrentPreview, bool) {
	cells := row.Find("td")
	if cells.Length() < 8 {
		return TorrentPreview{}, false
	}

	catLink, _ := cells.Eq(0).Find("a").Attr("href")
	cat := p.parseCategoryFromURL(catLink)

	titleCell := cells.Eq(1)
	titleLink := titleCell.Find("a:not(.comments)").First()
	title := strings.TrimSpace(titleLink.Text())
	href, _ := titleLink.Attr("href")
	torrentID := parseTorrentIDFromURL(href)

	commentCount := 0
	if commentTag := titleCell.Find("a.comments").First(); commentTag.Length() > 0 {
		commentCount, _ = strconv.Atoi(strings.TrimSpace(commentTag.Text()))
	}

	links := cells.Eq(2).Find("a")
	downloadHref, _ := links.Eq(0).Attr("href")
	magnetHref, _ := links.Eq(1).Attr("href")

	dateTS, _ := cells.Eq(4).Attr(attrDataTimestamp)
	seeders, _ := strconv.Atoi(strings.TrimSpace(cells.Eq(5).Text()))
	leechers, _ := strconv.Atoi(strings.TrimSpace(cells.Eq(6).Text()))
	completed, _ := strconv.Atoi(strings.TrimSpace(cells.Eq(7).Text()))

	return TorrentPreview{
		ID:           torrentID,
		TorrentState: parseRowState(row),
		Category:     cat,
		Title:        title,
		ViewURL:      p.site.ViewURL(torrentID),
		CommentCount: commentCount,
		DownloadLink: p.site.ResolveLink(downloadHref),
		MagnetLink:   magnetHref,
		Size:         strings.TrimSpace(cells.Eq(3).Text()),
		Date:         parseTimestamp(dateTS),
		Seeders:      seeders,
		Leechers:     leechers,
		Completed:    completed,
	}, true
}

func (p *HTMLParser) parseCategoryFromURL(href string) Category {
	matches := categoryURLRegexp.FindStringSubmatch(href)
	if len(matches) == 3 {
		mainID, _ := strconv.Atoi(matches[1])
		subID, _ := strconv.Atoi(matches[2])
		return p.site.Taxonomy.ResolveByID(mainID, subID)
	}
	return Category{}
}

func (p *HTMLParser) parsePanelBody(body *goquery.Selection, info *TorrentInfo) {
	rows := body.Find("div.row")
	p.parsePanelBodyLeftCol(rows, info)
	parsePanelBodyRightCol(rows, info)
}

func (p *HTMLParser) parsePanelBodyLeftCol(rows *goquery.Selection, info *TorrentInfo) {
	if cell := parsePanelBodyCell(rows, 0, 0); cell != nil {
		if catLinks := cell.Find("a"); catLinks.Length() >= 2 {
			href, _ := catLinks.Eq(1).Attr("href")
			cat := p.parseCategoryFromURL(href)
			info.Category = &cat
		}
	}
	if cell := parsePanelBodyCell(rows, 1, 0); cell != nil {
		if uploaderTag := cell.Find("a").First(); uploaderTag.Length() > 0 {
			info.Uploader = strings.TrimSpace(uploaderTag.Text())
		}
	}
	if cell := parsePanelBodyCell(rows, 2, 0); cell != nil {
		info.Information = strings.TrimSpace(cell.Text())
	}
	if cell := parsePanelBodyCell(rows, 3, 0); cell != nil {
		info.Size = strings.TrimSpace(cell.Text())
	}
	if cell := parsePanelBodyCell(rows, 4, 0); cell != nil {
		info.Hash = strings.TrimSpace(cell.Find("kbd").Text())
	}
}

func (p *HTMLParser) parsePanelFooter(footer *goquery.Selection, info *TorrentInfo) {
	if dlTag := footer.Find(`a[href^="/download/"]`).First(); dlTag.Length() > 0 {
		dlHref, _ := dlTag.Attr("href")
		info.DownloadLink = p.site.ResolveLink(dlHref)
	}

	magnetTag := footer.Find(`a[href^="magnet:"]`).First()
	if magnetTag.Length() == 0 {
		magnetTag = footer.Find("a.card-footer-item").First()
	}
	if magnetTag.Length() > 0 {
		info.MagnetLink, _ = magnetTag.Attr("href")
	}
}

func parseRowState(row *goquery.Selection) TorrentState {
	if row.HasClass("danger") {
		return StateRemake
	}
	if row.HasClass("success") {
		return StateTrusted
	}
	return StateNormal
}

func parsePanelState(panel *goquery.Selection) TorrentState {
	if panel.HasClass("panel-danger") {
		return StateRemake
	}
	if panel.HasClass("panel-success") {
		return StateTrusted
	}
	return StateNormal
}

func parseTorrentIDFromURL(href string) int {
	matches := viewURLRegexp.FindStringSubmatch(href)
	if len(matches) == 2 {
		id, _ := strconv.Atoi(matches[1])
		return id
	}
	return 0
}

func parseTimestamp(tsStr string) time.Time {
	ts, err := strconv.ParseInt(tsStr, 10, 64)
	if err != nil {
		return time.Time{}
	}
	return time.Unix(ts, 0).UTC()
}

func parsePanelBodyCell(rows *goquery.Selection, rowIdx, colIdx int) *goquery.Selection {
	if rowIdx < rows.Length() {
		cols := rows.Eq(rowIdx).Find("div.col-md-5")
		if colIdx < cols.Length() {
			return cols.Eq(colIdx)
		}
	}
	return nil
}

func parsePanelBodyRightCol(rows *goquery.Selection, info *TorrentInfo) {
	if cell := parsePanelBodyCell(rows, 0, 1); cell != nil {
		tsStr, _ := cell.Attr(attrDataTimestamp)
		t := parseTimestamp(tsStr)
		info.Date = &t
	}
	if cell := parsePanelBodyCell(rows, 1, 1); cell != nil {
		val, _ := strconv.Atoi(strings.TrimSpace(cell.Find("span").Text()))
		info.Seeders = val
	}
	if cell := parsePanelBodyCell(rows, 2, 1); cell != nil {
		val, _ := strconv.Atoi(strings.TrimSpace(cell.Find("span").Text()))
		info.Leechers = val
	}
	if cell := parsePanelBodyCell(rows, 3, 1); cell != nil {
		val, _ := strconv.Atoi(strings.TrimSpace(cell.Text()))
		info.Completed = val
	}
}

func parseTorrentComments(doc *goquery.Document, info *TorrentInfo) {
	commentDiv := doc.Find("div#comments")
	if commentDiv.Length() == 0 {
		return
	}

	commentDiv.Find("div.comment-panel").Each(func(_ int, s *goquery.Selection) {
		userLink := s.Find(`a[href^="/user/"]`).First()
		username := strings.TrimSpace(userLink.Text())

		var cDate time.Time
		if tsTag := s.Find("small[" + attrDataTimestamp + "]").First(); tsTag.Length() > 0 {
			tsStr, _ := tsTag.Attr(attrDataTimestamp)
			cDate = parseTimestamp(tsStr)
		}

		contentDiv := s.Find("div.comment-content").First()
		text := strings.TrimSpace(contentDiv.Text())

		info.Comments = append(info.Comments, TorrentComment{
			Username: username,
			Date:     cDate,
			Text:     text,
		})
	})
}
