package httpapi

import (
	"context"
	"sync"
	"time"

	"github.com/khw315/NyaaSi-API-Go/pkg/scraper"
)

// DefaultCacheMaxEntries limits the number of cached entries per cache map
// to keep memory usage bounded.
const DefaultCacheMaxEntries = 500

type cacheEntry[T any] struct {
	value     T
	expiresAt time.Time
}

// CachedTorrentService wraps a TorrentService with a bounded in-memory TTL cache.
type CachedTorrentService struct {
	next       TorrentService
	ttl        time.Duration
	maxEntries int
	now        func() time.Time

	mu          sync.RWMutex
	searchCache map[string]cacheEntry[scraper.SearchResult]
	pageCache   map[string]cacheEntry[*scraper.SearchPage]
	detailCache map[int]cacheEntry[*scraper.TorrentInfo]
}

// NewCachedTorrentService creates a TTL-cached decorator around next.
// A non-positive ttl disables caching (pass-through).
func NewCachedTorrentService(next TorrentService, ttl time.Duration, maxEntries int) *CachedTorrentService {
	if maxEntries <= 0 {
		maxEntries = DefaultCacheMaxEntries
	}
	return &CachedTorrentService{
		next:        next,
		ttl:         ttl,
		maxEntries:  maxEntries,
		now:         time.Now,
		searchCache: make(map[string]cacheEntry[scraper.SearchResult]),
		pageCache:   make(map[string]cacheEntry[*scraper.SearchPage]),
		detailCache: make(map[int]cacheEntry[*scraper.TorrentInfo]),
	}
}

// Site delegates site metadata lookup to the underlying TorrentService.
func (c *CachedTorrentService) Site() scraper.Site {
	return c.next.Site()
}

// Search returns cached results when fresh, otherwise queries the underlying service.
func (c *CachedTorrentService) Search(ctx context.Context, req scraper.SearchRequest) (scraper.SearchResult, error) {
	if c.ttl <= 0 {
		return c.next.Search(ctx, req)
	}

	key := req.ToQuery().Encode()
	now := c.now()

	c.mu.RLock()
	if entry, ok := c.searchCache[key]; ok && now.Before(entry.expiresAt) {
		c.mu.RUnlock()
		return entry.value, nil
	}
	c.mu.RUnlock()

	results, err := c.next.Search(ctx, req)
	if err != nil {
		return nil, err
	}

	c.mu.Lock()
	evictIfFull(c.searchCache, c.maxEntries, now)
	c.searchCache[key] = cacheEntry[scraper.SearchResult]{
		value:     results,
		expiresAt: now.Add(c.ttl),
	}
	c.mu.Unlock()

	return results, nil
}

// SearchPage returns cached SearchPage results when fresh, otherwise queries the underlying service.
func (c *CachedTorrentService) SearchPage(ctx context.Context, req scraper.SearchRequest) (*scraper.SearchPage, error) {
	pager, ok := c.next.(SearchPager)
	if !ok {
		items, err := c.Search(ctx, req)
		if err != nil {
			return nil, err
		}
		return &scraper.SearchPage{Items: items}, nil
	}

	if c.ttl <= 0 {
		return pager.SearchPage(ctx, req)
	}

	key := req.ToQuery().Encode()
	now := c.now()

	c.mu.RLock()
	if entry, found := c.pageCache[key]; found && now.Before(entry.expiresAt) {
		c.mu.RUnlock()
		return entry.value, nil
	}
	c.mu.RUnlock()

	page, err := pager.SearchPage(ctx, req)
	if err != nil {
		return nil, err
	}

	c.mu.Lock()
	evictIfFull(c.pageCache, c.maxEntries, now)
	c.pageCache[key] = cacheEntry[*scraper.SearchPage]{
		value:     page,
		expiresAt: now.Add(c.ttl),
	}
	c.mu.Unlock()

	return page, nil
}

// FetchRSS delegates RSS feed retrieval to the underlying service if supported.
func (c *CachedTorrentService) FetchRSS(ctx context.Context, req scraper.SearchRequest) ([]byte, error) {
	fetcher, ok := c.next.(RSSFetcher)
	if !ok {
		return nil, scraper.ErrNotFound
	}
	return fetcher.FetchRSS(ctx, req)
}

// GetTorrentInfo returns cached torrent details when fresh, otherwise queries the underlying service.
func (c *CachedTorrentService) GetTorrentInfo(ctx context.Context, torrentID int) (*scraper.TorrentInfo, error) {
	if c.ttl <= 0 {
		return c.next.GetTorrentInfo(ctx, torrentID)
	}

	now := c.now()

	c.mu.RLock()
	if entry, ok := c.detailCache[torrentID]; ok && now.Before(entry.expiresAt) {
		c.mu.RUnlock()
		return entry.value, nil
	}
	c.mu.RUnlock()

	info, err := c.next.GetTorrentInfo(ctx, torrentID)
	if err != nil {
		return nil, err
	}

	c.mu.Lock()
	evictIfFull(c.detailCache, c.maxEntries, now)
	c.detailCache[torrentID] = cacheEntry[*scraper.TorrentInfo]{
		value:     info,
		expiresAt: now.Add(c.ttl),
	}
	c.mu.Unlock()

	return info, nil
}

func evictIfFull[K comparable, V any](m map[K]cacheEntry[V], maxEntries int, now time.Time) {
	if len(m) < maxEntries {
		return
	}

	for k, v := range m {
		if !now.Before(v.expiresAt) {
			delete(m, k)
		}
	}
	if len(m) < maxEntries {
		return
	}

	var oldestKey K
	var oldestTime time.Time
	first := true
	for k, v := range m {
		if first || v.expiresAt.Before(oldestTime) {
			oldestKey = k
			oldestTime = v.expiresAt
			first = false
		}
	}
	if !first {
		delete(m, oldestKey)
	}
}
