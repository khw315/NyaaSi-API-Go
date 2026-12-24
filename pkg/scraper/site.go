package scraper

import (
	"fmt"
	"sort"
	"strings"
)

const (
	catEnglish    = "English-translated"
	catNonEnglish = "Non-English-translated"
	catRaw        = "Raw"
	catGames      = "Games"
	subNonEnglish = "non-english"
)

// Category represents a resolved Nyaa/Sukebei main and sub category pair.
type Category struct {
	MainID   int
	SubID    int
	MainName string
	SubName  string
}

// String formats the category as "Main - Sub", falling back to whichever name is populated.
func (c Category) String() string {
	if c.MainName != "" && c.SubName != "" {
		return fmt.Sprintf("%s - %s", c.MainName, c.SubName)
	}
	if c.SubName != "" {
		return c.SubName
	}
	return c.MainName
}

// QueryCode returns the Nyaa query parameter format "{mainID}_{subID}".
func (c Category) QueryCode() string {
	return fmt.Sprintf("%d_%d", c.MainID, c.SubID)
}

// IsZero reports whether the category has no main or sub ID assigned.
func (c Category) IsZero() bool {
	return c.MainID == 0 && c.SubID == 0
}

type mainCategoryDef struct {
	id         int
	name       string
	aliases    []string
	subByID    map[int]string
	subByAlias map[string]int
}

// CategoryTaxonomy maps between numeric category IDs, display names, and query aliases for a site.
type CategoryTaxonomy struct {
	byID    map[int]mainCategoryDef
	byAlias map[string]int
}

func newCategoryTaxonomy(defs ...mainCategoryDef) CategoryTaxonomy {
	byID := make(map[int]mainCategoryDef, len(defs))
	byAlias := make(map[string]int, len(defs))
	for _, def := range defs {
		byID[def.id] = def
		for _, alias := range def.aliases {
			byAlias[alias] = def.id
		}
	}
	return CategoryTaxonomy{
		byID:    byID,
		byAlias: byAlias,
	}
}

// SubCategoryInfo describes a subcategory ID, display name, and query aliases.
type SubCategoryInfo struct {
	ID      int      `json:"id"`
	Name    string   `json:"name"`
	Aliases []string `json:"aliases"`
}

// MainCategoryInfo describes a main category ID, display name, aliases, and subcategories.
type MainCategoryInfo struct {
	ID            int               `json:"id"`
	Name          string            `json:"name"`
	Aliases       []string          `json:"aliases"`
	SubCategories []SubCategoryInfo `json:"sub_categories"`
}

// ListCategories returns all main and sub categories in deterministic ID order.
func (t CategoryTaxonomy) ListCategories() []MainCategoryInfo {
	mainIDs := make([]int, 0, len(t.byID))
	for id := range t.byID {
		mainIDs = append(mainIDs, id)
	}
	sort.Ints(mainIDs)

	out := make([]MainCategoryInfo, 0, len(mainIDs))
	for _, mainID := range mainIDs {
		def := t.byID[mainID]
		subIDs := make([]int, 0, len(def.subByID))
		for subID := range def.subByID {
			subIDs = append(subIDs, subID)
		}
		sort.Ints(subIDs)

		subs := make([]SubCategoryInfo, 0, len(subIDs))
		for _, subID := range subIDs {
			var subAliases []string
			for alias, mappedID := range def.subByAlias {
				if mappedID == subID {
					subAliases = append(subAliases, alias)
				}
			}
			sort.Strings(subAliases)
			subs = append(subs, SubCategoryInfo{
				ID:      subID,
				Name:    def.subByID[subID],
				Aliases: subAliases,
			})
		}

		aliases := append([]string(nil), def.aliases...)
		sort.Strings(aliases)
		out = append(out, MainCategoryInfo{
			ID:            def.id,
			Name:          def.name,
			Aliases:       aliases,
			SubCategories: subs,
		})
	}
	return out
}

// ResolveByID constructs a Category from numeric main and sub IDs.
func (t CategoryTaxonomy) ResolveByID(mainID, subID int) Category {
	cat := Category{
		MainID: mainID,
		SubID:  subID,
	}
	if def, ok := t.byID[mainID]; ok {
		cat.MainName = def.name
		cat.SubName = def.subByID[subID]
	}
	return cat
}

// ResolveByName resolves case-insensitive category and subcategory query names to a Category.
// Returns nil if category is empty or unknown.
func (t CategoryTaxonomy) ResolveByName(category, subCategory string) *Category {
	if category == "" {
		return nil
	}
	mainID, ok := t.byAlias[strings.ToLower(category)]
	if !ok {
		return nil
	}
	def := t.byID[mainID]
	subID := def.subByAlias[strings.ToLower(subCategory)]
	resolved := t.ResolveByID(mainID, subID)
	return &resolved
}

// ResolveByCode resolves a numeric "{mainID}_{subID}" code (e.g. "2_2") to a Category.
// Returns nil for empty, invalid, or "0_0" (all categories) codes.
func (t CategoryTaxonomy) ResolveByCode(code string) *Category {
	code = strings.TrimSpace(code)
	if code == "" || code == "0_0" {
		return nil
	}
	parts := strings.Split(code, "_")
	if len(parts) != 2 {
		return nil
	}
	var mainID, subID int
	if _, err := fmt.Sscanf(code, "%d_%d", &mainID, &subID); err != nil || mainID <= 0 {
		return nil
	}
	if _, ok := t.byID[mainID]; !ok {
		return nil
	}
	resolved := t.ResolveByID(mainID, subID)
	return &resolved
}

// Site encapsulates site-specific configuration and category taxonomy.
type Site struct {
	Name     string
	BaseURL  string
	Taxonomy CategoryTaxonomy
}

// ViewURL returns the canonical torrent detail URL for the given torrent ID.
func (s Site) ViewURL(torrentID int) string {
	return fmt.Sprintf("%s/view/%d", strings.TrimRight(s.BaseURL, "/"), torrentID)
}

// ResolveLink normalizes a relative href against the site's canonical BaseURL.
func (s Site) ResolveLink(href string) string {
	if href == "" || strings.HasPrefix(href, "http://") || strings.HasPrefix(href, "https://") || strings.HasPrefix(href, "magnet:") {
		return href
	}
	return strings.TrimRight(s.BaseURL, "/") + href
}

// NyaaSite is the default site configuration for nyaa.si.
var NyaaSite = Site{
	Name:     "nyaa",
	BaseURL:  "https://nyaa.si",
	Taxonomy: newNyaaTaxonomy(),
}

// SukebeiSite is the default site configuration for sukebei.nyaa.si.
var SukebeiSite = Site{
	Name:     "sukebei",
	BaseURL:  "https://sukebei.nyaa.si",
	Taxonomy: newSukebeiTaxonomy(),
}

func newNyaaTaxonomy() CategoryTaxonomy {
	return newCategoryTaxonomy(
		mainCategoryDef{
			id:      1,
			name:    "Anime",
			aliases: []string{"anime"},
			subByID: map[int]string{
				1: "Anime Music Video",
				2: catEnglish,
				3: catNonEnglish,
				4: catRaw,
			},
			subByAlias: map[string]int{
				"amv":         1,
				"english":     2,
				subNonEnglish: 3,
				"raw":         4,
			},
		},
		mainCategoryDef{
			id:      2,
			name:    "Audio",
			aliases: []string{"audio"},
			subByID: map[int]string{
				1: "Lossless",
				2: "Lossy",
			},
			subByAlias: map[string]int{
				"lossless": 1,
				"lossy":    2,
			},
		},
		mainCategoryDef{
			id:      3,
			name:    "Literature",
			aliases: []string{"literature"},
			subByID: map[int]string{
				1: catEnglish,
				2: catNonEnglish,
				3: catRaw,
			},
			subByAlias: map[string]int{
				"english":     1,
				subNonEnglish: 2,
				"raw":         3,
			},
		},
		mainCategoryDef{
			id:      4,
			name:    "Live Action",
			aliases: []string{"live_action"},
			subByID: map[int]string{
				1: catEnglish,
				2: "Idol/Promotional Video",
				3: catNonEnglish,
				4: catRaw,
			},
			subByAlias: map[string]int{
				"english":     1,
				"idol_pv":     2,
				subNonEnglish: 3,
				"raw":         4,
			},
		},
		mainCategoryDef{
			id:      5,
			name:    "Pictures",
			aliases: []string{"pictures"},
			subByID: map[int]string{
				1: "Graphics",
				2: "Photos",
			},
			subByAlias: map[string]int{
				"graphics": 1,
				"photos":   2,
			},
		},
		mainCategoryDef{
			id:      6,
			name:    "Software",
			aliases: []string{"software"},
			subByID: map[int]string{
				1: "Applications",
				2: catGames,
			},
			subByAlias: map[string]int{
				"applications": 1,
				"games":        2,
			},
		},
	)
}

func newSukebeiTaxonomy() CategoryTaxonomy {
	return newCategoryTaxonomy(
		mainCategoryDef{
			id:      1,
			name:    "Art",
			aliases: []string{"art"},
			subByID: map[int]string{
				1: "Anime",
				2: "Doujinshi",
				3: catGames,
				4: "Manga",
				5: "Pictures",
			},
			subByAlias: map[string]int{
				"anime":     1,
				"doujinshi": 2,
				"games":     3,
				"manga":     4,
				"pictures":  5,
			},
		},
		mainCategoryDef{
			id:      2,
			name:    "Real Life",
			aliases: []string{"real", "real_life"},
			subByID: map[int]string{
				1: "Photobooks and Pictures",
				2: "Videos",
			},
			subByAlias: map[string]int{
				"photobooks": 1,
				"videos":     2,
			},
		},
	)
}
