package scanner

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// ParsedFilename represents structured metadata extracted from a media filename.
type ParsedFilename struct {
	Title       string
	Year        *int
	Season      *int
	Episode     *int
	OrderPrefix int
	IsSeries    bool
	Extension   string
}

var (
	// Leading chronological/order prefix e.g. "1 WandaVision", "04 Black-Widow", "16 The-Guardians..."
	leadingNumberRegex = regexp.MustCompile(`^\s*(?P<num>\d{1,4})[\.\s_-]+(?P<rest>.+)$`)
	// Series patterns: S01E01, Season 1 Episode 1, or Episode 1
	seriesRegex      = regexp.MustCompile(`(?i)^(?P<title>.+?)[\.\s_-]+S(?P<season>\d{1,2})[\.\s_-]*E(?P<episode>\d{1,2})`)
	longSeriesRegex  = regexp.MustCompile(`(?i)^(?P<title>.+?)[\.\s_-]+Season[\.\s_-]+(?P<season>\d{1,2})[\.\s_-]+Episode[\.\s_-]+(?P<episode>\d{1,2})`)
	episodeOnlyRegex = regexp.MustCompile(`(?i)^(?P<title>.+?)[\.\s_-]+(?:Episode[\.\s_-]*|Ep[\.\s_-]*|E)(?P<episode>\d{1,3})(?:[\.\s_-]|$)`)
	// Movie pattern: title + separator + release year (supports dots, spaces, parens, underscores, hyphens)
	movieRegex        = regexp.MustCompile(`^(?P<title>.+?)[\.\s\(_-]+(?P<year>(?:19|20)\d{2})(?:[\.\s\)\-_]|$)`)
	trailingYearRegex = regexp.MustCompile(`^(?P<title>.+?)[\.\s\(_-]+(?P<year>(?:19|20)\d{2})[\.\s\)\-_]*$`)
)

// SupportedVideoExtensions maps lowercase video file extensions to canonical container names.
var SupportedVideoExtensions = map[string]string{
	".mp4":  "mp4",
	".mkv":  "mkv",
	".avi":  "avi",
	".mov":  "mov",
	".webm": "webm",
}

// SupportedSubtitleExtensions maps lowercase subtitle extensions to canonical format names.
var SupportedSubtitleExtensions = map[string]string{
	".srt": "srt",
	".vtt": "vtt",
	".ass": "ass",
}

var languageNames = map[string]string{
	"en":  "English",
	"eng": "English",
	"id":  "Indonesian",
	"ind": "Indonesian",
	"ja":  "Japanese",
	"jpn": "Japanese",
	"ko":  "Korean",
	"kor": "Korean",
	"zh":  "Chinese",
	"chi": "Chinese",
	"zho": "Chinese",
	"es":  "Spanish",
	"spa": "Spanish",
	"fr":  "French",
	"fre": "French",
	"fra": "French",
	"de":  "German",
	"ger": "German",
	"deu": "German",
	"ar":  "Arabic",
	"ara": "Arabic",
	"pt":  "Portuguese",
	"por": "Portuguese",
	"ru":  "Russian",
	"rus": "Russian",
	"ms":  "Malay",
	"may": "Malay",
}

// ExtractLeadingNumber extracts a leading sequence index (< 1900 so years are excluded) from a file or folder name.
func ExtractLeadingNumber(raw string) (int, string, bool) {
	m := leadingNumberRegex.FindStringSubmatch(strings.TrimSpace(raw))
	if len(m) == 0 {
		return 0, raw, false
	}
	n, err := strconv.Atoi(m[leadingNumberRegex.SubexpIndex("num")])
	if err != nil || n <= 0 || n >= 1900 {
		return 0, raw, false
	}
	return n, m[leadingNumberRegex.SubexpIndex("rest")], true
}

// ParseFilename extracts title, release year, series season/episode, and optional leading index from a video filename.
func ParseFilename(filename string) ParsedFilename {
	ext := strings.ToLower(filepath.Ext(filename))
	stem := strings.TrimSuffix(filepath.Base(filename), filepath.Ext(filename))
	container := SupportedVideoExtensions[ext]
	if container == "" {
		container = strings.TrimPrefix(ext, ".")
	}

	orderPrefix, workStem, hasPrefix := ExtractLeadingNumber(stem)
	if !hasPrefix {
		orderPrefix = 0
		workStem = stem
	}

	for _, re := range []*regexp.Regexp{seriesRegex, longSeriesRegex} {
		if m := re.FindStringSubmatch(workStem); len(m) > 0 {
			rawTitle := cleanTitle(m[re.SubexpIndex("title")])
			season, _ := strconv.Atoi(m[re.SubexpIndex("season")])
			episode, _ := strconv.Atoi(m[re.SubexpIndex("episode")])
			rawTitle, yearPtr := extractTrailingYear(rawTitle)

			return ParsedFilename{
				Title:       rawTitle,
				Year:        yearPtr,
				Season:      &season,
				Episode:     &episode,
				OrderPrefix: orderPrefix,
				IsSeries:    true,
				Extension:   container,
			}
		}
	}

	if m := episodeOnlyRegex.FindStringSubmatch(workStem); len(m) > 0 {
		rawTitle := cleanTitle(m[episodeOnlyRegex.SubexpIndex("title")])
		season := 1
		episode, _ := strconv.Atoi(m[episodeOnlyRegex.SubexpIndex("episode")])
		rawTitle, yearPtr := extractTrailingYear(rawTitle)

		return ParsedFilename{
			Title:       rawTitle,
			Year:        yearPtr,
			Season:      &season,
			Episode:     &episode,
			OrderPrefix: orderPrefix,
			IsSeries:    true,
			Extension:   container,
		}
	}

	if m := movieRegex.FindStringSubmatch(workStem); len(m) > 0 {
		title := cleanTitle(m[movieRegex.SubexpIndex("title")])
		yearVal, err := strconv.Atoi(m[movieRegex.SubexpIndex("year")])
		var yearPtr *int
		if err == nil {
			yearPtr = &yearVal
		}
		return ParsedFilename{
			Title:       title,
			Year:        yearPtr,
			OrderPrefix: orderPrefix,
			IsSeries:    false,
			Extension:   container,
		}
	}

	return ParsedFilename{
		Title:       cleanTitle(workStem),
		OrderPrefix: orderPrefix,
		IsSeries:    false,
		Extension:   container,
	}
}

func extractTrailingYear(title string) (string, *int) {
	if ym := trailingYearRegex.FindStringSubmatch(title); len(ym) > 0 {
		if y, err := strconv.Atoi(ym[trailingYearRegex.SubexpIndex("year")]); err == nil {
			return cleanTitle(ym[trailingYearRegex.SubexpIndex("title")]), &y
		}
	}
	return title, nil
}

// ParseSubtitleMeta infers language code and human-readable label for an external subtitle matching videoStem.
func ParseSubtitleMeta(videoStem, subFilename string) (language, label, format string, matches bool) {
	ext := strings.ToLower(filepath.Ext(subFilename))
	fmtName, ok := SupportedSubtitleExtensions[ext]
	if !ok {
		return "", "", "", false
	}

	subStem := strings.TrimSuffix(filepath.Base(subFilename), filepath.Ext(subFilename))
	vLower := strings.ToLower(videoStem)
	sLower := strings.ToLower(subStem)

	if sLower == vLower {
		return "Unknown", "Default", fmtName, true
	}

	if !strings.HasPrefix(sLower, vLower) {
		return "", "", "", false
	}

	suffix := strings.TrimPrefix(subStem[len(videoStem):], ".")
	suffix = strings.TrimLeft(suffix, "._- ")
	if suffix == "" {
		return "Unknown", "Default", fmtName, true
	}

	parts := strings.FieldsFunc(suffix, func(r rune) bool {
		return r == '.' || r == '_' || r == '-' || r == ' '
	})

	langCode := "Unknown"
	langLabel := suffix
	extraTags := make([]string, 0)

	for i, part := range parts {
		lower := strings.ToLower(part)
		if i == 0 {
			if name, found := languageNames[lower]; found {
				langCode = lower
				langLabel = name
				continue
			}
		}
		extraTags = append(extraTags, part)
	}

	if langCode != "Unknown" && len(extraTags) > 0 {
		langLabel = langLabel + " (" + strings.Join(extraTags, " ") + ")"
	} else if langCode == "Unknown" {
		langLabel = strings.Title(strings.ToLower(suffix)) //nolint:staticcheck // simple ASCII fallback label
	}

	return langCode, langLabel, fmtName, true
}

func cleanTitle(raw string) string {
	s := strings.NewReplacer(".", " ", "_", " ", "-", " ").Replace(raw)
	s = strings.TrimSpace(s)
	s = strings.TrimRight(s, "-([ ")
	s = strings.Join(strings.Fields(s), " ")
	if s == "" {
		return raw
	}
	return s
}
