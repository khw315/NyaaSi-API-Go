package main

import (
	"testing"
	"time"

	"github.com/khw315/NyaaSi-API-Go/internal/httpapi"
	"github.com/khw315/NyaaSi-API-Go/pkg/scraper"
)

func TestParseCacheTTL(t *testing.T) {
	tests := []struct {
		raw  string
		want time.Duration
	}{
		{"", defaultCacheTTL},
		{"0", 0},
		{"-5s", 0},
		{"5m", 5 * time.Minute},
		{"30s", 30 * time.Second},
		{"invalid", defaultCacheTTL},
	}

	for _, tc := range tests {
		if got := parseCacheTTL(tc.raw); got != tc.want {
			t.Errorf("parseCacheTTL(%q) = %s, want %s", tc.raw, got, tc.want)
		}
	}
}

func TestNewService(t *testing.T) {
	cached := newService(scraper.NyaaSite, "https://mirror.example.com", 15*time.Minute)
	if _, ok := cached.(*httpapi.CachedTorrentService); !ok {
		t.Errorf("Expected *httpapi.CachedTorrentService when cacheTTL > 0, got %T", cached)
	}
	if cached.Site().Name != scraper.NyaaSite.Name {
		t.Errorf("Expected site %q, got %q", scraper.NyaaSite.Name, cached.Site().Name)
	}

	uncached := newService(scraper.SukebeiSite, "", 0)
	if _, ok := uncached.(*scraper.Client); !ok {
		t.Errorf("Expected *scraper.Client when cacheTTL == 0, got %T", uncached)
	}
}
