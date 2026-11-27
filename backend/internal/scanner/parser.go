package scanner

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// ParsedFilename represents structured metadata extracted from a media filename.
type ParsedFilename struct {
	Title         string
	Year          *int
	Season        *int
	Episode       *int
	IsSeries      bool
	Extension     string
}

var (
	// Series pattern from PRD: ^(?P<title>.+?)[\.\s]+S(?P<season>\d{1,2})E(?P<episode>\d{1,2})
	seriesRegex = regexp.MustCompile(`(?i)^(?P<title>.+?)[\.\s_-]+S(?P<season>\d{1,2})E(?P<episode>\d{1,2})`)
	// Movie pattern from PRD: ^(?P<title>.+?)[\.\s\(]+(?P<year>(?:19|20)\d{2})[\.\s\)]*
	movieRegex = regexp.MustCompile(`^(?P<title>.+?)[\.\s\(]+(?P<year>(?:19|20)\d{2})[\.\s\)]*`)
	// Trailing year inside series title e.g. "Doctor Who 2005"
	trailingYearRegex = regexp.MustCompile(`^(?P<title>.+?)[\.\s\(]+(?P<year>(?:19|20)\d{2})[\.\s\)]*$`)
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

// ParseFilename extracts title, release year, and series season/episode from a video filename.
func ParseFilename(filename string) ParsedFilename {
	ext := strings.ToLower(filepath.Ext(filename))
	stem := strings.TrimSuffix(filepath.Base(filename), filepath.Ext(filename))
	container := SupportedVideoExtensions[ext]
	if container == "" {
		container = strings.TrimPrefix(ext, ".")
	}

	if m := seriesRegex.FindStringSubmatch(stem); len(m) > 0 {
		rawTitle := cleanTitle(m[seriesRegex.SubexpIndex("title")])
		season, _ := strconv.Atoi(m[seriesRegex.SubexpIndex("season")])
		episode, _ := strconv.Atoi(m[seriesRegex.SubexpIndex("episode")])

		var yearPtr *int
		if ym := trailingYearRegex.FindStringSubmatch(rawTitle); len(ym) > 0 {
			if y, err := strconv.Atoi(ym[trailingYearRegex.SubexpIndex("year")]); err == nil {
				yearPtr = &y
				rawTitle = cleanTitle(ym[trailingYearRegex.SubexpIndex("title")])
			}
		}

		return ParsedFilename{
			Title:     rawTitle,
			Year:      yearPtr,
			Season:    &season,
			Episode:   &episode,
			IsSeries:  true,
			Extension: container,
		}
	}

	if m := movieRegex.FindStringSubmatch(stem); len(m) > 0 {
		title := cleanTitle(m[movieRegex.SubexpIndex("title")])
		yearVal, err := strconv.Atoi(m[movieRegex.SubexpIndex("year")])
		var yearPtr *int
		if err == nil {
			yearPtr = &yearVal
		}
		return ParsedFilename{
			Title:     title,
			Year:      yearPtr,
			IsSeries:  false,
			Extension: container,
		}
	}

	return ParsedFilename{
		Title:     cleanTitle(stem),
		IsSeries:  false,
		Extension: container,
	}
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
	s := strings.NewReplacer(".", " ", "_", " ").Replace(raw)
	s = strings.TrimSpace(s)
	s = strings.TrimRight(s, "-([ ")
	s = strings.Join(strings.Fields(s), " ")
	if s == "" {
		return raw
	}
	return s
}
