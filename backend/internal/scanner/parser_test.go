package scanner

import (
	"context"
	"net/url"
	"testing"
)

func TestParseFilenameMoviesAndSeries(t *testing.T) {
	tests := []struct {
		name     string
		filename string
		title    string
		year     int
		hasYear  bool
		isSeries bool
		season   int
		episode  int
	}{
		{
			name:     "dot-separated movie",
			filename: "Dune.Part.Two.2024.1080p.BluRay.x264.mkv",
			title:    "Dune Part Two",
			year:     2024,
			hasYear:  true,
		},
		{
			name:     "parentheses movie",
			filename: "Iron Man (2008).mp4",
			title:    "Iron Man",
			year:     2008,
			hasYear:  true,
		},
		{
			name:     "series SxxExx dot-separated",
			filename: "Breaking.Bad.S02E10.Over.mkv",
			title:    "Breaking Bad",
			isSeries: true,
			season:   2,
			episode:  10,
		},
		{
			name:     "series lowercase with spaces",
			filename: "The Bear s01e04 Review.mp4",
			title:    "The Bear",
			isSeries: true,
			season:   1,
			episode:  4,
		},
		{
			name:     "series with year",
			filename: "Doctor.Who.2005.S01E01.Rose.mp4",
			title:    "Doctor Who",
			year:     2005,
			hasYear:  true,
			isSeries: true,
			season:   1,
			episode:  1,
		},
		{
			name:     "plain movie fallback",
			filename: "My_Vacation_Clip.webm",
			title:    "My Vacation Clip",
			hasYear:  false,
		},
		{
			name:     "hyphenated movie with leading order prefix",
			filename: "4 Black-Widow-2021-BluRay-1727495464.mp4",
			title:    "Black Widow",
			year:     2021,
			hasYear:  true,
		},
		{
			name:     "hyphenated movie with double-digit prefix",
			filename: "10 Doctor-Strange-In-The-Multiverse-Of-Madness-2022.mp4",
			title:    "Doctor Strange In The Multiverse Of Madness",
			year:     2022,
			hasYear:  true,
		},
		{
			name:     "long Season X Episode Y format",
			filename: "WandaVision - Season 1 Episode 1.mp4",
			title:    "WandaVision",
			isSeries: true,
			season:   1,
			episode:  1,
		},
		{
			name:     "year before EXX episode format",
			filename: "Echo-2024-E01.mp4",
			title:    "Echo",
			year:     2024,
			hasYear:  true,
			isSeries: true,
			season:   1,
			episode:  1,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ParseFilename(tc.filename)
			if got.Title != tc.title {
				t.Fatalf("title = %q, want %q", got.Title, tc.title)
			}
			if got.IsSeries != tc.isSeries {
				t.Fatalf("isSeries = %v, want %v", got.IsSeries, tc.isSeries)
			}
			if tc.hasYear {
				if got.Year == nil || *got.Year != tc.year {
					t.Fatalf("year = %v, want %d", got.Year, tc.year)
				}
			} else if got.Year != nil {
				t.Fatalf("expected nil year, got %d", *got.Year)
			}
			if tc.isSeries {
				if got.Season == nil || *got.Season != tc.season {
					t.Fatalf("season = %v, want %d", got.Season, tc.season)
				}
				if got.Episode == nil || *got.Episode != tc.episode {
					t.Fatalf("episode = %v, want %d", got.Episode, tc.episode)
				}
			}
		})
	}
}

func TestParseSubtitleMeta(t *testing.T) {
	lang, label, format, ok := ParseSubtitleMeta("Dune.2021", "Dune.2021.id.srt")
	if !ok || lang != "id" || label != "Indonesian" || format != "srt" {
		t.Fatalf("unexpected result: ok=%v lang=%q label=%q format=%q", ok, lang, label, format)
	}

	lang, label, format, ok = ParseSubtitleMeta("Dune.2021", "Dune.2021.en.forced.vtt")
	if !ok || lang != "en" || label != "English (forced)" || format != "vtt" {
		t.Fatalf("unexpected forced result: ok=%v lang=%q label=%q format=%q", ok, lang, label, format)
	}

	_, _, _, ok = ParseSubtitleMeta("Dune.2021", "OtherMovie.en.srt")
	if ok {
		t.Fatalf("expected non-matching subtitle to return false")
	}
}

func TestInferCollectionAndPrefixOrder(t *testing.T) {
	root := `D:\Film\Marvel Cinematic Universe`

	wanda := ParseFilename("WandaVision - Season 1 Episode 1.mp4")
	col1, ord1, yr1 := inferCollectionAndOrder(root, `D:\Film\Marvel Cinematic Universe\Fase 4 Era Baru\1 WandaVision (2021)\WandaVision - Season 1 Episode 1.mp4`, wanda)

	loki := ParseFilename("Loki.S01E01.mkv")
	col3, ord3, _ := inferCollectionAndOrder(root, `D:\Film\Marvel Cinematic Universe\Fase 4 Era Baru\3 Loki Season 1 (2021)\Loki.S01E01.mkv`, loki)

	bw := ParseFilename("4 Black-Widow-2021-BluRay-1727495464.mp4")
	col4, ord4, _ := inferCollectionAndOrder(root, `D:\Film\Marvel Cinematic Universe\Fase 4 Era Baru\4 Black-Widow-2021-BluRay-1727495464.mp4`, bw)

	ds := ParseFilename("10 Doctor-Strange-In-The-Multiverse-Of-Madness-2022.mp4")
	col10, ord10, _ := inferCollectionAndOrder(root, `D:\Film\Marvel Cinematic Universe\Fase 4 Era Baru\10 Doctor-Strange-In-The-Multiverse-Of-Madness-2022.mp4`, ds)

	if col1 != "Fase 4 Era Baru" || col3 != "Fase 4 Era Baru" || col4 != "Fase 4 Era Baru" || col10 != "Fase 4 Era Baru" {
		t.Fatalf("expected all items grouped in Fase 4 Era Baru, got %q %q %q %q", col1, col3, col4, col10)
	}
	if yr1 == nil || *yr1 != 2021 {
		t.Fatalf("expected inherited year 2021 from parent folder, got %v", yr1)
	}
	if !(ord1 < ord3 && ord3 < ord4 && ord4 < ord10) {
		t.Fatalf("expected strict chronological order 1 < 3 < 4 < 10, got %d, %d, %d, %d", ord1, ord3, ord4, ord10)
	}
}

func TestBuildTMDBRequestAndQueryCleaning(t *testing.T) {
	if got := stripSeasonSuffix("Loki Season 1"); got != "Loki" {
		t.Fatalf("stripSeasonSuffix = %q, want Loki", got)
	}
	if got := stripSeasonSuffix("Black Widow BluRay 1080p"); got != "Black Widow" {
		t.Fatalf("stripSeasonSuffix = %q, want Black Widow", got)
	}

	reqV3, err := buildTMDBRequest(context.Background(), "abc123v3key", "https://api.themoviedb.org/3/search/movie", url.Values{"query": {"Dune"}})
	if err != nil {
		t.Fatalf("v3 request: %v", err)
	}
	if reqV3.URL.Query().Get("api_key") != "abc123v3key" {
		t.Fatalf("expected api_key query param for v3 key")
	}

	reqV4, err := buildTMDBRequest(context.Background(), "eyJhbGciOiJIUzI1NiJ9.payload.sig", "https://api.themoviedb.org/3/search/movie", url.Values{"query": {"Dune"}})
	if err != nil {
		t.Fatalf("v4 request: %v", err)
	}
	if reqV4.Header.Get("Authorization") != "Bearer eyJhbGciOiJIUzI1NiJ9.payload.sig" {
		t.Fatalf("expected Bearer Authorization header for v4 token")
	}
	if reqV4.URL.Query().Get("api_key") != "" {
		t.Fatalf("did not expect api_key query param for v4 Bearer token")
	}
}
