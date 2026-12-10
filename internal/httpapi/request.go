package httpapi

import (
	"net/http"
	"strconv"

	"github.com/khw315/NyaaSi-API-Go/pkg/scraper"
)

// ParseSearchRequest extracts and normalizes search query parameters from an HTTP request.
func ParseSearchRequest(r *http.Request, taxonomy scraper.CategoryTaxonomy) scraper.SearchRequest {
	q := r.URL.Query()

	req := scraper.SearchRequest{
		Term:     q.Get("q"),
		Page:     1,
		Category: taxonomy.ResolveByName(q.Get("category"), q.Get("sub_category")),
	}

	if pageStr := q.Get("page"); pageStr != "" {
		if p, err := strconv.Atoi(pageStr); err == nil && p > 0 {
			req.Page = p
		}
	}

	if sortVal, ok := scraper.ParseSort(q.Get("sort")); ok {
		req.SortedBy = sortVal
	}

	if orderVal, ok := scraper.ParseOrdering(q.Get("order")); ok {
		req.Ordering = orderVal
	}

	if filterVal, ok := scraper.ParseFilter(q.Get("filter")); ok {
		req.Filter = filterVal
	}

	return req
}
