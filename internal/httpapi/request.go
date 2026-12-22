package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/khw315/NyaaSi-API-Go/pkg/scraper"
)

// SearchPostBody represents optional JSON parameters accepted by POST search endpoints.
type SearchPostBody struct {
	Q           string `json:"q"`
	Category    string `json:"category"`
	SubCategory string `json:"sub_category"`
	CategoryRaw string `json:"c"`
	Filter      string `json:"filter"`
	Sort        string `json:"sort"`
	Order       string `json:"order"`
	Page        int    `json:"page"`
	User        string `json:"user"`
}

// ParseSearchRequest extracts and normalizes search query parameters from an HTTP request.
func ParseSearchRequest(r *http.Request, taxonomy scraper.CategoryTaxonomy) scraper.SearchRequest {
	q := r.URL.Query()

	cat := taxonomy.ResolveByName(q.Get("category"), q.Get("sub_category"))
	if cat == nil {
		if rawCode := q.Get("c"); rawCode != "" {
			cat = taxonomy.ResolveByCode(rawCode)
		}
	}

	user := q.Get("u")
	if user == "" {
		user = q.Get("user")
	}

	req := scraper.SearchRequest{
		Term:     q.Get("q"),
		Page:     1,
		Category: cat,
		User:     user,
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
	} else if fVal, ok := scraper.ParseFilter(q.Get("f")); ok {
		req.Filter = fVal
	}

	return req
}

// ParseSearchPostRequest merges URL query parameters with an optional JSON request body.
// Non-empty fields in the JSON body override query parameters.
func ParseSearchPostRequest(r *http.Request, taxonomy scraper.CategoryTaxonomy) (scraper.SearchRequest, error) {
	req := ParseSearchRequest(r, taxonomy)
	if r.Body == nil {
		return req, nil
	}

	var body SearchPostBody
	err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body)
	if errors.Is(err, io.EOF) {
		return req, nil
	}
	if err != nil {
		return req, err
	}

	if body.Q != "" {
		req.Term = body.Q
	}
	if body.Category != "" {
		req.Category = taxonomy.ResolveByName(body.Category, body.SubCategory)
	} else if body.CategoryRaw != "" {
		req.Category = taxonomy.ResolveByCode(body.CategoryRaw)
	}
	if body.Filter != "" {
		if filterVal, ok := scraper.ParseFilter(body.Filter); ok {
			req.Filter = filterVal
		}
	}
	if body.Sort != "" {
		if sortVal, ok := scraper.ParseSort(body.Sort); ok {
			req.SortedBy = sortVal
		}
	}
	if body.Order != "" {
		if orderVal, ok := scraper.ParseOrdering(body.Order); ok {
			req.Ordering = orderVal
		}
	}
	if body.Page > 0 {
		req.Page = body.Page
	}
	if body.User != "" {
		req.User = body.User
	}

	return req, nil
}
