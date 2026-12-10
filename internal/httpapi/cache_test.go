package httpapi

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/khw315/NyaaSi-API-Go/pkg/scraper"
)

func TestCachedTorrentService_SearchHitMissAndExpiry(t *testing.T) {
	var calls atomic.Int32
	mock := &mockTorrentService{
		site: scraper.NyaaSite,
		searchFunc: func(_ context.Context, _ scraper.SearchRequest) (scraper.SearchResult, error) {
			calls.Add(1)
			return scraper.SearchResult{{ID: 1, Title: "Test"}}, nil
		},
	}

	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	cached := NewCachedTorrentService(mock, 15*time.Minute, 10)
	cached.now = func() time.Time { return now }

	if cached.Site().Name != scraper.NyaaSite.Name {
		t.Fatalf("Expected site %q, got %q", scraper.NyaaSite.Name, cached.Site().Name)
	}

	req := scraper.SearchRequest{Term: "anime", Page: 1}

	if _, err := cached.Search(context.Background(), req); err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if _, err := cached.Search(context.Background(), req); err != nil {
		t.Fatalf("Unexpected error on cached call: %v", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("Expected 1 upstream call, got %d", calls.Load())
	}

	// Advance past TTL
	now = now.Add(16 * time.Minute)
	if _, err := cached.Search(context.Background(), req); err != nil {
		t.Fatalf("Unexpected error after expiry: %v", err)
	}
	if calls.Load() != 2 {
		t.Fatalf("Expected 2 upstream calls after expiry, got %d", calls.Load())
	}
}

func TestCachedTorrentService_DetailHitMissAndErrorsNotCached(t *testing.T) {
	var calls atomic.Int32
	failNext := true
	mock := &mockTorrentService{
		site: scraper.NyaaSite,
		getInfoFunc: func(_ context.Context, id int) (*scraper.TorrentInfo, error) {
			calls.Add(1)
			if failNext {
				return nil, errors.New("temporary failure")
			}
			return &scraper.TorrentInfo{Title: "Detail"}, nil
		},
	}

	cached := NewCachedTorrentService(mock, 15*time.Minute, 10)

	if _, err := cached.GetTorrentInfo(context.Background(), 42); err == nil {
		t.Fatal("Expected error on first call")
	}

	failNext = false
	if info, err := cached.GetTorrentInfo(context.Background(), 42); err != nil || info.Title != "Detail" {
		t.Fatalf("Expected successful retry after error, got (%+v, %v)", info, err)
	}
	if _, err := cached.GetTorrentInfo(context.Background(), 42); err != nil {
		t.Fatalf("Unexpected error on cached detail call: %v", err)
	}
	if calls.Load() != 2 {
		t.Fatalf("Expected 2 upstream calls (1 failed + 1 cached), got %d", calls.Load())
	}
}

func TestCachedTorrentService_DisabledWhenTTLZero(t *testing.T) {
	var searchCalls, detailCalls atomic.Int32
	mock := &mockTorrentService{
		site: scraper.NyaaSite,
		searchFunc: func(_ context.Context, _ scraper.SearchRequest) (scraper.SearchResult, error) {
			searchCalls.Add(1)
			return scraper.SearchResult{{ID: 1}}, nil
		},
		getInfoFunc: func(_ context.Context, _ int) (*scraper.TorrentInfo, error) {
			detailCalls.Add(1)
			return &scraper.TorrentInfo{Title: "Item"}, nil
		},
	}

	cached := NewCachedTorrentService(mock, 0, 0)
	req := scraper.SearchRequest{Term: "test", Page: 1}

	_, _ = cached.Search(context.Background(), req)
	_, _ = cached.Search(context.Background(), req)
	_, _ = cached.GetTorrentInfo(context.Background(), 1)
	_, _ = cached.GetTorrentInfo(context.Background(), 1)

	if searchCalls.Load() != 2 || detailCalls.Load() != 2 {
		t.Fatalf("Expected pass-through calls (2, 2), got (%d, %d)", searchCalls.Load(), detailCalls.Load())
	}
}

func TestCachedTorrentService_EvictionAndConcurrency(t *testing.T) {
	mock := &mockTorrentService{
		site: scraper.NyaaSite,
		searchFunc: func(_ context.Context, _ scraper.SearchRequest) (scraper.SearchResult, error) {
			return scraper.SearchResult{{ID: 1}}, nil
		},
	}

	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	var nowMu sync.Mutex
	cached := NewCachedTorrentService(mock, 15*time.Minute, 2)
	cached.now = func() time.Time {
		nowMu.Lock()
		defer nowMu.Unlock()
		return now
	}

	_, _ = cached.Search(context.Background(), scraper.SearchRequest{Term: "a", Page: 1})
	nowMu.Lock()
	now = now.Add(time.Minute)
	nowMu.Unlock()
	_, _ = cached.Search(context.Background(), scraper.SearchRequest{Term: "b", Page: 1})
	nowMu.Lock()
	now = now.Add(time.Minute)
	nowMu.Unlock()
	_, _ = cached.Search(context.Background(), scraper.SearchRequest{Term: "c", Page: 1})

	cached.mu.RLock()
	size := len(cached.searchCache)
	cached.mu.RUnlock()
	if size > 2 {
		t.Fatalf("Expected cache size <= 2 after eviction, got %d", size)
	}

	// Concurrent access check for -race
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			_, _ = cached.Search(context.Background(), scraper.SearchRequest{Term: "concurrent", Page: idx % 3})
		}(i)
	}
	wg.Wait()
}
