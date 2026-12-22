package scraper

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	defaultUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) NyaaSi-API-Go"
	defaultTimeout   = 30 * time.Second
)

// ErrNotFound is returned when a requested torrent does not exist (HTTP 404).
var ErrNotFound = errors.New("torrent not found")

// HTTPDoer abstracts HTTP request execution for dependency injection and testing.
type HTTPDoer interface {
	Do(req *http.Request) (*http.Response, error)
}

// Option configures a Client instance.
type Option func(*Client)

// WithBaseURL overrides the outbound request base URL (useful for mirrors or test servers).
func WithBaseURL(baseURL string) Option {
	return func(c *Client) {
		if baseURL != "" {
			c.baseURL = strings.TrimRight(baseURL, "/")
		}
	}
}

// WithHTTPClient injects a custom HTTPDoer implementation.
func WithHTTPClient(httpClient HTTPDoer) Option {
	return func(c *Client) {
		if httpClient != nil {
			c.httpClient = httpClient
		}
	}
}

// WithParser injects a custom Parser implementation.
func WithParser(parser Parser) Option {
	return func(c *Client) {
		if parser != nil {
			c.parser = parser
		}
	}
}

// WithUserAgent overrides the User-Agent header sent on outbound requests.
func WithUserAgent(userAgent string) Option {
	return func(c *Client) {
		if userAgent != "" {
			c.userAgent = userAgent
		}
	}
}

// Client scrapes torrent listings and detail pages for a configured Site.
type Client struct {
	site       Site
	baseURL    string
	httpClient HTTPDoer
	parser     Parser
	userAgent  string
}

// NewClient constructs a Client for the given Site with sensible defaults and optional overrides.
func NewClient(site Site, opts ...Option) *Client {
	c := &Client{
		site:       site,
		baseURL:    strings.TrimRight(site.BaseURL, "/"),
		httpClient: &http.Client{Timeout: defaultTimeout},
		parser:     NewHTMLParser(site),
		userAgent:  defaultUserAgent,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	return c
}

// Site returns the configured Site metadata and taxonomy for this client.
func (c *Client) Site() Site {
	return c.site
}

// Search queries the site's torrent listing page and returns parsed previews.
func (c *Client) Search(ctx context.Context, req SearchRequest) (SearchResult, error) {
	page, err := c.SearchPage(ctx, req)
	if err != nil {
		return nil, err
	}
	return page.Items, nil
}

// SearchPage queries the site's torrent listing page and returns results with pagination and user metadata.
func (c *Client) SearchPage(ctx context.Context, req SearchRequest) (*SearchPage, error) {
	reqURL := c.buildSearchURL(req)

	resp, err := c.doGet(ctx, reqURL)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusNotFound {
		return &SearchPage{Items: SearchResult{}}, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP request failed with status code %d", resp.StatusCode)
	}

	if pageParser, ok := c.parser.(SearchPageParser); ok {
		return pageParser.ParseSearchPage(resp.Body)
	}
	items, err := c.parser.ParseTorrentList(resp.Body)
	if err != nil {
		return nil, err
	}
	return &SearchPage{Items: items}, nil
}

// FetchRSS retrieves the raw RSS XML feed for the given SearchRequest.
func (c *Client) FetchRSS(ctx context.Context, req SearchRequest) ([]byte, error) {
	params := req.ToQuery()
	params.Set("page", "rss")
	params.Del("p")
	reqURL := fmt.Sprintf("%s/?%s", c.baseURL, params.Encode())

	resp, err := c.doGet(ctx, reqURL)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP request failed with status code %d", resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}

func (c *Client) buildSearchURL(req SearchRequest) string {
	params := req.ToQuery()
	if req.User != "" {
		params.Del("u")
		encoded := params.Encode()
		escapedUser := url.PathEscape(req.User)
		if encoded == "" {
			return fmt.Sprintf("%s/user/%s", c.baseURL, escapedUser)
		}
		return fmt.Sprintf("%s/user/%s?%s", c.baseURL, escapedUser, encoded)
	}
	return fmt.Sprintf("%s/?%s", c.baseURL, params.Encode())
}

// GetTorrentInfo fetches and parses the detail page for a single torrent ID.
func (c *Client) GetTorrentInfo(ctx context.Context, torrentID int) (*TorrentInfo, error) {
	reqURL := fmt.Sprintf("%s/view/%d", c.baseURL, torrentID)

	resp, err := c.doGet(ctx, reqURL)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP request failed with status code %d", resp.StatusCode)
	}

	return c.parser.ParseTorrentInfo(resp.Body)
}

func (c *Client) doGet(ctx context.Context, targetURL string) (*http.Response, error) {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("User-Agent", c.userAgent)
	return c.httpClient.Do(httpReq)
}
