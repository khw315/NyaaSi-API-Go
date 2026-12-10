package scraper

import "testing"

func TestCategory_FormattingAndHelpers(t *testing.T) {
	full := Category{MainID: 1, SubID: 2, MainName: "Anime", SubName: "English-translated"}
	if full.String() != "Anime - English-translated" {
		t.Errorf("Expected 'Anime - English-translated', got %q", full.String())
	}
	if full.QueryCode() != "1_2" {
		t.Errorf("Expected '1_2', got %q", full.QueryCode())
	}
	if full.IsZero() {
		t.Error("Expected non-zero category")
	}

	mainOnly := Category{MainName: "MainOnly"}
	if mainOnly.String() != "MainOnly" {
		t.Errorf("Expected 'MainOnly', got %q", mainOnly.String())
	}

	subOnly := Category{SubName: "SubOnly"}
	if subOnly.String() != "SubOnly" {
		t.Errorf("Expected 'SubOnly', got %q", subOnly.String())
	}

	if !(Category{}).IsZero() {
		t.Error("Expected zero value Category to report IsZero() == true")
	}
}

func TestTaxonomy_ResolveByID(t *testing.T) {
	cat := NyaaSite.Taxonomy.ResolveByID(1, 2)
	if cat.MainName != "Anime" || cat.SubName != "English-translated" {
		t.Errorf("Unexpected Nyaa category: %+v", cat)
	}

	for mainID := 1; mainID <= 6; mainID++ {
		for subID := 1; subID <= 4; subID++ {
			resolved := NyaaSite.Taxonomy.ResolveByID(mainID, subID)
			if resolved.MainName == "" {
				t.Errorf("Expected non-empty MainName for Nyaa mainID=%d", mainID)
			}
		}
	}

	for mainID := 1; mainID <= 2; mainID++ {
		for subID := 1; subID <= 5; subID++ {
			resolved := SukebeiSite.Taxonomy.ResolveByID(mainID, subID)
			if resolved.MainName == "" {
				t.Errorf("Expected non-empty MainName for Sukebei mainID=%d", mainID)
			}
		}
	}

	unknown := NyaaSite.Taxonomy.ResolveByID(99, 99)
	if unknown.MainName != "" || unknown.SubName != "" {
		t.Errorf("Expected empty names for unknown IDs, got %+v", unknown)
	}
}

func TestTaxonomy_ResolveByName(t *testing.T) {
	tests := []struct {
		name     string
		site     Site
		cat      string
		sub      string
		wantStr  string
		wantCode string
	}{
		{"nyaa anime english", NyaaSite, "anime", "english", "Anime - English-translated", "1_2"},
		{"nyaa anime case-insensitive", NyaaSite, "ANIME", "RAW", "Anime - Raw", "1_4"},
		{"nyaa audio lossless", NyaaSite, "audio", "lossless", "Audio - Lossless", "2_1"},
		{"nyaa literature", NyaaSite, "literature", "non-english", "Literature - Non-English-translated", "3_2"},
		{"nyaa live action", NyaaSite, "live_action", "idol_pv", "Live Action - Idol/Promotional Video", "4_2"},
		{"nyaa pictures", NyaaSite, "pictures", "photos", "Pictures - Photos", "5_2"},
		{"nyaa software", NyaaSite, "software", "games", "Software - Games", "6_2"},
		{"nyaa main only", NyaaSite, "anime", "", "Anime", "1_0"},
		{"sukebei art manga", SukebeiSite, "art", "manga", "Art - Manga", "1_4"},
		{"sukebei real videos", SukebeiSite, "real", "videos", "Real Life - Videos", "2_2"},
		{"sukebei real_life photobooks", SukebeiSite, "real_life", "photobooks", "Real Life - Photobooks and Pictures", "2_1"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.site.Taxonomy.ResolveByName(tc.cat, tc.sub)
			if got == nil {
				t.Fatalf("Expected non-nil category for %s/%s", tc.cat, tc.sub)
			}
			if got.String() != tc.wantStr {
				t.Errorf("Expected %q, got %q", tc.wantStr, got.String())
			}
			if got.QueryCode() != tc.wantCode {
				t.Errorf("Expected code %q, got %q", tc.wantCode, got.QueryCode())
			}
		})
	}

	if NyaaSite.Taxonomy.ResolveByName("", "") != nil {
		t.Error("Expected nil for empty category")
	}
	if NyaaSite.Taxonomy.ResolveByName("invalid", "raw") != nil {
		t.Error("Expected nil for unknown category")
	}
}

func TestSite_URLHelpers(t *testing.T) {
	if got := NyaaSite.ViewURL(12345); got != "https://nyaa.si/view/12345" {
		t.Errorf("Unexpected ViewURL: %q", got)
	}
	if got := SukebeiSite.ResolveLink("/download/99.torrent"); got != "https://sukebei.nyaa.si/download/99.torrent" {
		t.Errorf("Unexpected ResolveLink: %q", got)
	}
	if got := NyaaSite.ResolveLink("https://cdn.example.com/file.torrent"); got != "https://cdn.example.com/file.torrent" {
		t.Errorf("Expected absolute URL untouched, got %q", got)
	}
	if got := NyaaSite.ResolveLink(""); got != "" {
		t.Errorf("Expected empty string untouched, got %q", got)
	}
}

func TestModels_ParseSortAndOrdering(t *testing.T) {
	if s, ok := ParseSort("date"); !ok || s != SortDate {
		t.Errorf("Expected SortDate for 'date', got %q (%v)", s, ok)
	}
	if _, ok := ParseSort("unknown"); ok {
		t.Error("Expected false for unknown sort")
	}
	if o, ok := ParseOrdering("ASC"); !ok || o != OrderAscending {
		t.Errorf("Expected OrderAscending, got %q (%v)", o, ok)
	}
	if o, ok := ParseOrdering("desc"); !ok || o != OrderDescending {
		t.Errorf("Expected OrderDescending, got %q (%v)", o, ok)
	}
	if _, ok := ParseOrdering("sideways"); ok {
		t.Error("Expected false for unknown ordering")
	}
}

func TestModels_ParseFilter(t *testing.T) {
	tests := []struct {
		raw  string
		want Filter
		ok   bool
	}{
		{"0", FilterNone, true},
		{"none", FilterNone, true},
		{"1", FilterNoRemakes, true},
		{"no_remakes", FilterNoRemakes, true},
		{"NO-REMAKES", FilterNoRemakes, true},
		{"2", FilterTrustedOnly, true},
		{"trusted_only", FilterTrustedOnly, true},
		{" trusted-only ", FilterTrustedOnly, true},
		{"unknown", FilterNone, false},
		{"", FilterNone, false},
	}

	for _, tc := range tests {
		got, ok := ParseFilter(tc.raw)
		if ok != tc.ok || got != tc.want {
			t.Errorf("ParseFilter(%q) = (%v, %v), want (%v, %v)", tc.raw, got, ok, tc.want, tc.ok)
		}
	}
}
