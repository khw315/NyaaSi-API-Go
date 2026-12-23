package scraper

import (
	"encoding/xml"
	"errors"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
)

const (
	attrDataTimestamp = "data-timestamp"
	defaultPerPage    = 75
	maxCappedResults  = 1000
)

var (
	categoryURLRegexp  = regexp.MustCompile(`/\?c=([0-9]+)_([0-9]+)`)
	viewURLRegexp      = regexp.MustCompile(`/view/([0-9]+)`)
	pageInfoRegexp     = regexp.MustCompile(`Displaying results\s+(\d+)-(\d+)\s+out of\s+(\d+)\s+results`)
	commentIDAttrRegex = regexp.MustCompile(`com-(\d+)`)
)

// Parser extracts domain models from raw HTML response streams.
type Parser interface {
	ParseTorrentList(r io.Reader) (SearchResult, error)
	ParseTorrentInfo(r io.Reader) (*TorrentInfo, error)
}

// SearchPageParser optionally extends Parser with pagination and user-level metadata extraction.
type SearchPageParser interface {
	Parser
	ParseSearchPage(r io.Reader) (*SearchPage, error)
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
	page, err := p.ParseSearchPage(r)
	if err != nil {
		return nil, err
	}
	return page.Items, nil
}

// ParseSearchPage parses a search results HTML page including pagination and user trust metadata.
func (p *HTMLParser) ParseSearchPage(r io.Reader) (*SearchPage, error) {
	doc, err := goquery.NewDocumentFromReader(r)
	if err != nil {
		return nil, err
	}

	userTrusted := parseUserTrusted(doc)

	table := doc.Find("table.torrent-list > tbody")
	if table.Length() == 0 {
		html, _ := doc.Html()
		lowerHTML := strings.ToLower(html)
		if strings.Contains(lowerHTML, "no results found") || strings.Contains(lowerHTML, "no torrents found") {
			return &SearchPage{
				Items:       SearchResult{},
				UserTrusted: userTrusted,
			}, nil
		}
		return nil, errors.New("cannot find torrent-list table")
	}

	var results SearchResult
	table.Find("tr").Each(func(_ int, row *goquery.Selection) {
		if preview, ok := p.parseRow(row); ok {
			results = append(results, preview)
		}
	})

	return &SearchPage{
		Items:       results,
		Pagination:  parsePagination(doc, len(results)),
		UserTrusted: userTrusted,
	}, nil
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

	parseTorrentFiles(doc, info)
	p.parseTorrentComments(doc, info)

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

	linksCell := cells.Eq(2)
	downloadHref, _ := linksCell.Find(`a[href^="/download/"], a[href$=".torrent"]`).First().Attr("href")
	magnetHref, _ := linksCell.Find(`a[href^="magnet:"]`).First().Attr("href")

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
		} else {
			info.Uploader = strings.TrimSpace(cell.Text())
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

func (p *HTMLParser) parseTorrentComments(doc *goquery.Document, info *TorrentInfo) {
	commentDiv := doc.Find("div#comments")
	if commentDiv.Length() == 0 {
		return
	}

	commentDiv.Find("div.comment-panel").Each(func(_ int, s *goquery.Selection) {
		commentID := 0
		if idAttr, ok := s.Attr("id"); ok {
			if matches := commentIDAttrRegex.FindStringSubmatch(idAttr); len(matches) == 2 {
				commentID, _ = strconv.Atoi(matches[1])
			}
		}

		userLink := s.Find(`a[href^="/user/"]`).First()
		username := strings.TrimSpace(userLink.Text())
		isTrusted := userLink.HasClass("text-success") || s.HasClass("panel-success")

		avatarSrc, _ := s.Find("img.avatar").First().Attr("src")
		avatar := p.site.ResolveLink(strings.TrimSpace(avatarSrc))

		var cDate time.Time
		if tsTag := s.Find("small[" + attrDataTimestamp + "]").First(); tsTag.Length() > 0 {
			tsStr, _ := tsTag.Attr(attrDataTimestamp)
			cDate = parseTimestamp(tsStr)
		}

		contentDiv := s.Find("div.comment-content").First()
		text := strings.TrimSpace(contentDiv.Text())

		info.Comments = append(info.Comments, TorrentComment{
			CommentID: commentID,
			Username:  username,
			IsTrusted: isTrusted,
			Avatar:    avatar,
			Date:      cDate,
			Text:      text,
		})
	})
}

func parseTorrentFiles(doc *goquery.Document, info *TorrentInfo) {
	fileList := doc.Find("div.torrent-file-list").First()
	if fileList.Length() == 0 {
		return
	}
	fileList.ChildrenFiltered("ul").Each(func(_ int, ul *goquery.Selection) {
		parseFileListUL(ul, "", &info.Files)
	})
}

func parseFileListUL(ul *goquery.Selection, prefix string, out *[]TorrentFile) {
	ul.ChildrenFiltered("li").Each(func(_ int, li *goquery.Selection) {
		folderLink := li.ChildrenFiltered("a.folder").First()
		if folderLink.Length() > 0 {
			folderName := strings.TrimSpace(folderLink.Text())
			nextPrefix := folderName
			if prefix != "" && folderName != "" {
				nextPrefix = prefix + "/" + folderName
			} else if prefix != "" {
				nextPrefix = prefix
			}
			li.ChildrenFiltered("ul").Each(func(_ int, childUL *goquery.Selection) {
				parseFileListUL(childUL, nextPrefix, out)
			})
			return
		}

		sizeSpan := li.ChildrenFiltered("span.file-size").First()
		size := strings.TrimSpace(sizeSpan.Text())
		size = strings.TrimPrefix(size, "(")
		size = strings.TrimSuffix(size, ")")

		liClone := li.Clone()
		liClone.Find("span.file-size, i, ul").Remove()
		name := strings.TrimSpace(liClone.Text())
		if name == "" {
			return
		}

		fullPath := name
		if prefix != "" {
			fullPath = prefix + "/" + name
		}
		*out = append(*out, TorrentFile{
			Path: fullPath,
			Name: name,
			Size: size,
		})
	})
}

func parseUserTrusted(doc *goquery.Document) *bool {
	var trusted *bool
	doc.Find("h3").EachWithBreak(func(_ int, h *goquery.Selection) bool {
		text := strings.TrimSpace(h.Text())
		if !strings.HasPrefix(text, "Browsing ") {
			return true
		}
		val := h.Find("span.text-success[title='Trusted']").Length() > 0
		trusted = &val
		return false
	})
	return trusted
}

func parsePagination(doc *goquery.Document, rowCount int) *PaginationInfo {
	infoText := strings.TrimSpace(doc.Find(".pagination-page-info").First().Text())
	pag := doc.Find("ul.pagination").First()
	if infoText == "" && pag.Length() == 0 {
		return nil
	}

	p := &PaginationInfo{
		Page:    1,
		PerPage: defaultPerPage,
	}

	if matches := pageInfoRegexp.FindStringSubmatch(infoText); len(matches) == 4 {
		start, _ := strconv.Atoi(matches[1])
		end, _ := strconv.Atoi(matches[2])
		total, _ := strconv.Atoi(matches[3])
		p.TotalResults = total
		if end >= start && start > 0 {
			p.Page = ((start - 1) / defaultPerPage) + 1
		}
		if total > 0 {
			p.TotalPages = (total + defaultPerPage - 1) / defaultPerPage
		}
		if total >= maxCappedResults || strings.Contains(strings.ToLower(infoText), "refine your search") {
			p.Capped = true
		}
	} else if rowCount > 0 {
		p.TotalResults = rowCount
		p.TotalPages = 1
	}

	if pag.Length() > 0 {
		if activeText := strings.TrimSpace(pag.Find("li.active a, li.active span").First().Text()); activeText != "" {
			if activePage, err := strconv.Atoi(activeText); err == nil && activePage > 0 {
				p.Page = activePage
			}
		}
		maxPage := p.TotalPages
		pag.Find("li a").Each(func(_ int, a *goquery.Selection) {
			if num, err := strconv.Atoi(strings.TrimSpace(a.Text())); err == nil && num > maxPage {
				maxPage = num
			}
		})
		p.TotalPages = maxPage
		if p.TotalPages > 0 {
			p.HasPrev = p.Page > 1
			p.HasNext = p.Page < p.TotalPages
		}
	} else if p.TotalPages > 0 {
		p.HasPrev = p.Page > 1
		p.HasNext = p.Page < p.TotalPages
	}

	return p
}

type rssEnvelope struct {
	Channel struct {
		Title       string `xml:"title"`
		Description string `xml:"description"`
		Link        string `xml:"link"`
		Items       []struct {
			Title       string `xml:"title"`
			Link        string `xml:"link"`
			GUID        string `xml:"guid"`
			PubDate     string `xml:"pubDate"`
			Seeders     int    `xml:"seeders"`
			Leechers    int    `xml:"leechers"`
			Downloads   int    `xml:"downloads"`
			InfoHash    string `xml:"infoHash"`
			CategoryID  string `xml:"categoryId"`
			Category    string `xml:"category"`
			Size        string `xml:"size"`
			Description string `xml:"description"`
		} `xml:"item"`
	} `xml:"channel"`
}

// ParseRSS parses a Nyaa/Sukebei RSS 2.0 XML stream into an RSSFeed.
func ParseRSS(r io.Reader) (*RSSFeed, error) {
	var env rssEnvelope
	if err := xml.NewDecoder(r).Decode(&env); err != nil {
		return nil, err
	}
	feed := &RSSFeed{
		Title:       strings.TrimSpace(env.Channel.Title),
		Description: strings.TrimSpace(env.Channel.Description),
		Link:        strings.TrimSpace(env.Channel.Link),
		Items:       make([]RSSItem, 0, len(env.Channel.Items)),
	}
	for _, it := range env.Channel.Items {
		feed.Items = append(feed.Items, RSSItem{
			Title:       strings.TrimSpace(it.Title),
			Link:        strings.TrimSpace(it.Link),
			GUID:        strings.TrimSpace(it.GUID),
			PubDate:     strings.TrimSpace(it.PubDate),
			Seeders:     it.Seeders,
			Leechers:    it.Leechers,
			Downloads:   it.Downloads,
			InfoHash:    strings.TrimSpace(it.InfoHash),
			CategoryID:  strings.TrimSpace(it.CategoryID),
			Category:    strings.TrimSpace(it.Category),
			Size:        strings.TrimSpace(it.Size),
			Description: strings.TrimSpace(it.Description),
		})
	}
	return feed, nil
}
