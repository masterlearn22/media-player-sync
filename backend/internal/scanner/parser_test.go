package scanner

import "testing"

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
