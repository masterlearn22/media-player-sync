package scanner

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"cinevault/backend/internal/procutil"
)

// ProbeInfo holds container stream details returned by ffprobe.
type ProbeInfo struct {
	DurationSec float64
	VideoCodec  string
	AudioCodec  string
}

type ffprobeOutput struct {
	Streams []struct {
		CodecType string `json:"codec_type"`
		CodecName string `json:"codec_name"`
	} `json:"streams"`
	Format struct {
		Duration string `json:"duration"`
	} `json:"format"`
}

// ProbeMedia extracts duration and codecs using ffprobe when available in PATH.
func ProbeMedia(ctx context.Context, filePath string) ProbeInfo {
	ffprobePath, err := exec.LookPath("ffprobe")
	if err != nil {
		return ProbeInfo{}
	}

	probeCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	cmd := exec.CommandContext(
		probeCtx,
		ffprobePath,
		"-v", "quiet",
		"-print_format", "json",
		"-show_format",
		"-show_streams",
		filePath,
	)
	procutil.HideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return ProbeInfo{}
	}

	var parsed ffprobeOutput
	if err := json.Unmarshal(out, &parsed); err != nil {
		return ProbeInfo{}
	}

	var info ProbeInfo
	if d, err := strconv.ParseFloat(parsed.Format.Duration, 64); err == nil && d > 0 {
		info.DurationSec = d
	}
	for _, st := range parsed.Streams {
		if st.CodecType == "video" && info.VideoCodec == "" {
			info.VideoCodec = strings.ToLower(st.CodecName)
		}
		if st.CodecType == "audio" && info.AudioCodec == "" {
			info.AudioCodec = strings.ToLower(st.CodecName)
		}
	}
	return info
}

// FindLocalPosterFile locates an adjacent poster image next to the video file.
func FindLocalPosterFile(videoPath string) string {
	dir := filepath.Dir(videoPath)
	stem := strings.TrimSuffix(filepath.Base(videoPath), filepath.Ext(videoPath))

	candidates := []string{
		stem + ".jpg",
		stem + ".jpeg",
		stem + ".png",
		stem + ".webp",
		stem + "-poster.jpg",
		stem + "-poster.png",
		"poster.jpg",
		"poster.jpeg",
		"poster.png",
		"poster.webp",
		"folder.jpg",
		"folder.png",
	}

	for _, name := range candidates {
		full := filepath.Join(dir, name)
		if info, err := os.Stat(full); err == nil && !info.IsDir() {
			return full
		}
	}
	return ""
}

// FindLocalBackdropFile locates an adjacent backdrop/fanart image next to the video file.
func FindLocalBackdropFile(videoPath string) string {
	dir := filepath.Dir(videoPath)
	stem := strings.TrimSuffix(filepath.Base(videoPath), filepath.Ext(videoPath))

	candidates := []string{
		stem + "-backdrop.jpg",
		stem + "-fanart.jpg",
		"backdrop.jpg",
		"backdrop.png",
		"fanart.jpg",
		"fanart.png",
	}

	for _, name := range candidates {
		full := filepath.Join(dir, name)
		if info, err := os.Stat(full); err == nil && !info.IsDir() {
			return full
		}
	}
	return ""
}

// TMDBMetadata holds optional metadata fetched from TMDB and cached locally.
type TMDBMetadata struct {
	PosterURL      string
	BackdropURL    string
	Overview       string
	CollectionName string
}

// FetchTMDBMetadata queries TMDB if apiKey (v3 API key or v4 Bearer token) is configured and caches images locally.
func FetchTMDBMetadata(ctx context.Context, apiKey, posterCacheDir, title string, year *int, isSeries bool) (TMDBMetadata, error) {
	apiKey = strings.TrimSpace(apiKey)
	cleanQuery := strings.TrimSpace(title)
	if apiKey == "" || cleanQuery == "" {
		return TMDBMetadata{}, nil
	}

	endpoint := "movie"
	if isSeries {
		endpoint = "tv"
	}

	reqCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()

	hit, err := searchTMDB(reqCtx, apiKey, endpoint, cleanQuery, year, isSeries)
	if err != nil {
		return TMDBMetadata{}, err
	}
	if hit.ID == 0 && year != nil {
		// Retry without year filter if year metadata slightly differs.
		hit, err = searchTMDB(reqCtx, apiKey, endpoint, cleanQuery, nil, isSeries)
		if err != nil {
			return TMDBMetadata{}, err
		}
	}
	if hit.ID == 0 {
		return TMDBMetadata{}, nil
	}

	meta := TMDBMetadata{Overview: hit.Overview}

	if hit.PosterPath != "" {
		if localName, err := downloadAndCacheImage(reqCtx, "https://image.tmdb.org/t/p/w500"+hit.PosterPath, posterCacheDir); err == nil && localName != "" {
			meta.PosterURL = "/api/posters/" + localName
		}
	}
	if hit.BackdropPath != "" {
		if localName, err := downloadAndCacheImage(reqCtx, "https://image.tmdb.org/t/p/w1280"+hit.BackdropPath, posterCacheDir); err == nil && localName != "" {
			meta.BackdropURL = "/api/posters/" + localName
		}
	}

	if !isSeries && hit.ID > 0 {
		detailURL := fmt.Sprintf("https://api.themoviedb.org/3/movie/%d", hit.ID)
		if dReq, err := buildTMDBRequest(reqCtx, apiKey, detailURL, nil); err == nil {
			if dResp, err := http.DefaultClient.Do(dReq); err == nil {
				var detail struct {
					BelongsToCollection *struct {
						Name string `json:"name"`
					} `json:"belongs_to_collection"`
				}
				if dResp.StatusCode == http.StatusOK {
					_ = json.NewDecoder(dResp.Body).Decode(&detail)
					if detail.BelongsToCollection != nil {
						meta.CollectionName = detail.BelongsToCollection.Name
					}
				}
				_ = dResp.Body.Close()
			}
		}
	}

	return meta, nil
}

type tmdbSearchHit struct {
	ID           int    `json:"id"`
	Overview     string `json:"overview"`
	PosterPath   string `json:"poster_path"`
	BackdropPath string `json:"backdrop_path"`
}

func searchTMDB(ctx context.Context, apiKey, endpoint, title string, year *int, isSeries bool) (tmdbSearchHit, error) {
	params := url.Values{}
	params.Set("query", title)
	if year != nil && *year > 0 {
		if isSeries {
			params.Set("first_air_date_year", strconv.Itoa(*year))
		} else {
			params.Set("year", strconv.Itoa(*year))
		}
	}

	searchURL := fmt.Sprintf("https://api.themoviedb.org/3/search/%s", endpoint)
	req, err := buildTMDBRequest(ctx, apiKey, searchURL, params)
	if err != nil {
		return tmdbSearchHit{}, err
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return tmdbSearchHit{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return tmdbSearchHit{}, fmt.Errorf("tmdb search status %d", resp.StatusCode)
	}

	var searchResp struct {
		Results []tmdbSearchHit `json:"results"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&searchResp); err != nil {
		return tmdbSearchHit{}, err
	}
	if len(searchResp.Results) == 0 {
		return tmdbSearchHit{}, nil
	}
	return searchResp.Results[0], nil
}

func buildTMDBRequest(ctx context.Context, apiKey, baseURL string, params url.Values) (*http.Request, error) {
	if params == nil {
		params = url.Values{}
	}
	isBearer := strings.HasPrefix(apiKey, "eyJ") || strings.Count(apiKey, ".") == 2
	if !isBearer {
		params.Set("api_key", apiKey)
	}
	fullURL := baseURL
	if encoded := params.Encode(); encoded != "" {
		fullURL += "?" + encoded
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fullURL, nil)
	if err != nil {
		return nil, err
	}
	if isBearer {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	return req, nil
}

var htmlTagRegex = regexp.MustCompile(`<[^>]*>`)

// FetchPublicMetadata fetches official posters and synopses without requiring any API key (TVMaze + IMDb suggest).
func FetchPublicMetadata(ctx context.Context, posterCacheDir, title string, year *int, isSeries bool) TMDBMetadata {
	cleanQuery := strings.TrimSpace(title)
	if cleanQuery == "" {
		return TMDBMetadata{}
	}

	reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	var meta TMDBMetadata

	// 1. Try TVMaze for TV series (returns clean vertical poster + synopsis).
	if isSeries {
		if tvMeta := fetchTVMazeMetadata(reqCtx, posterCacheDir, cleanQuery); tvMeta.PosterURL != "" || tvMeta.Overview != "" {
			meta = tvMeta
			if meta.PosterURL != "" {
				return meta
			}
		}
	}

	// 2. Try IMDb public suggestion endpoint (works for movies, specials, and series).
	if imgURL := fetchIMDbPosterURL(reqCtx, cleanQuery, year, isSeries); imgURL != "" {
		if localName, err := downloadAndCacheImage(reqCtx, imgURL, posterCacheDir); err == nil && localName != "" {
			meta.PosterURL = "/api/posters/" + localName
		}
	}

	// 3. Fallback to TVMaze even if isSeries wasn't detected (e.g. series folder without SxxExx).
	if meta.PosterURL == "" && !isSeries {
		if tvMeta := fetchTVMazeMetadata(reqCtx, posterCacheDir, cleanQuery); tvMeta.PosterURL != "" {
			return tvMeta
		}
	}

	return meta
}

func fetchTVMazeMetadata(ctx context.Context, posterCacheDir, title string) TMDBMetadata {
	endpoint := "https://api.tvmaze.com/singlesearch/shows?q=" + url.QueryEscape(title)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return TMDBMetadata{}
	}
	req.Header.Set("User-Agent", "CineVault/1.0")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return TMDBMetadata{}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return TMDBMetadata{}
	}

	var show struct {
		Summary string `json:"summary"`
		Image   *struct {
			Medium   string `json:"medium"`
			Original string `json:"original"`
		} `json:"image"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&show); err != nil {
		return TMDBMetadata{}
	}

	var meta TMDBMetadata
	if show.Summary != "" {
		meta.Overview = strings.TrimSpace(htmlTagRegex.ReplaceAllString(show.Summary, ""))
	}
	if show.Image != nil {
		imgURL := show.Image.Medium
		if imgURL == "" {
			imgURL = show.Image.Original
		}
		if imgURL != "" {
			if localName, err := downloadAndCacheImage(ctx, imgURL, posterCacheDir); err == nil && localName != "" {
				meta.PosterURL = "/api/posters/" + localName
			}
		}
	}
	return meta
}

func fetchIMDbPosterURL(ctx context.Context, title string, year *int, isSeries bool) string {
	lower := strings.ToLower(strings.TrimSpace(title))
	var firstRune rune
	for _, r := range lower {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			firstRune = r
			break
		}
	}
	if firstRune == 0 {
		return ""
	}

	endpoint := fmt.Sprintf("https://v3.sg.media-imdb.com/suggestion/%c/%s.json", firstRune, url.PathEscape(lower))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return ""
	}
	req.Header.Set("User-Agent", "CineVault/1.0")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ""
	}

	var payload struct {
		D []struct {
			Label string `json:"l"`
			QID   string `json:"qid"`
			Year  int    `json:"y"`
			Image *struct {
				URL string `json:"imageUrl"`
			} `json:"i"`
		} `json:"d"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return ""
	}

	bestScore := -1
	bestURL := ""
	for idx, entry := range payload.D {
		if entry.Image == nil || entry.Image.URL == "" {
			continue
		}
		switch entry.QID {
		case "videoGame", "podcastSeries", "podcastEpisode", "musicVideo":
			continue
		}
		score := 100 - idx
		if year != nil && *year > 0 {
			if entry.Year == *year {
				score += 50
			} else if entry.Year > 0 && absInt(entry.Year-*year) <= 1 {
				score += 20
			}
		}
		if isSeries && (entry.QID == "tvSeries" || entry.QID == "tvMiniSeries") {
			score += 25
		} else if !isSeries && (entry.QID == "movie" || entry.QID == "tvMovie" || entry.QID == "tvSpecial") {
			score += 25
		}
		if strings.EqualFold(entry.Label, title) {
			score += 30
		}
		if score > bestScore {
			bestScore = score
			bestURL = entry.Image.URL
		}
	}

	if bestURL == "" {
		return ""
	}
	// Request a crisp ~500px wide JPEG from Amazon CDN instead of multi-megabyte raw image.
	bestURL = strings.Replace(bestURL, "._V1_.jpg", "._V1_FMjpg_UX500_.jpg", 1)
	return bestURL
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// GenerateVideoThumbnail extracts a cached JPEG frame from a video file using FFmpeg when no poster exists.
func GenerateVideoThumbnail(ctx context.Context, videoPath string, durationSec float64, posterCacheDir string) string {
	ffmpegPath, err := exec.LookPath("ffmpeg")
	if err != nil || strings.TrimSpace(posterCacheDir) == "" {
		return ""
	}
	if err := os.MkdirAll(posterCacheDir, 0o755); err != nil {
		return ""
	}

	sum := sha1.Sum([]byte(videoPath))
	filename := "thumb_" + hex.EncodeToString(sum[:]) + ".jpg"
	target := filepath.Join(posterCacheDir, filename)
	if info, err := os.Stat(target); err == nil && info.Size() > 0 {
		return "/api/posters/" + filename
	}

	seekSec := 0.0
	switch {
	case durationSec > 120:
		seekSec = 90
	case durationSec > 20:
		seekSec = durationSec * 0.25
	case durationSec > 2:
		seekSec = durationSec * 0.5
	}

	if runThumbnailFFmpeg(ctx, ffmpegPath, videoPath, seekSec, target) {
		return "/api/posters/" + filename
	}
	if seekSec > 0 && runThumbnailFFmpeg(ctx, ffmpegPath, videoPath, 0, target) {
		return "/api/posters/" + filename
	}
	return ""
}

func runThumbnailFFmpeg(ctx context.Context, ffmpegPath, videoPath string, seekSec float64, target string) bool {
	thumbCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	tmp := target + ".tmp.jpg"
	args := make([]string, 0, 12)
	args = append(args, "-y")
	if seekSec > 0 {
		args = append(args, "-ss", fmt.Sprintf("%.2f", seekSec))
	}
	args = append(args,
		"-i", videoPath,
		"-frames:v", "1",
		"-vf", "scale=480:-1",
		"-q:v", "4",
		tmp,
	)

	cmd := exec.CommandContext(thumbCtx, ffmpegPath, args...)
	procutil.HideWindow(cmd)
	if err := cmd.Run(); err != nil {
		_ = os.Remove(tmp)
		return false
	}

	info, err := os.Stat(tmp)
	if err != nil || info.Size() == 0 {
		_ = os.Remove(tmp)
		return false
	}
	if err := os.Rename(tmp, target); err != nil {
		_ = os.Remove(tmp)
		return false
	}
	return true
}

func downloadAndCacheImage(ctx context.Context, imageURL, cacheDir string) (string, error) {
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return "", err
	}

	sum := sha1.Sum([]byte(imageURL))
	ext := filepath.Ext(imageURL)
	if ext == "" || len(ext) > 5 {
		ext = ".jpg"
	}
	filename := hex.EncodeToString(sum[:]) + ext
	target := filepath.Join(cacheDir, filename)

	if info, err := os.Stat(target); err == nil && info.Size() > 0 {
		return filename, nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, imageURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "CineVault/1.0")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download poster status %d", resp.StatusCode)
	}

	tmp := target + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return "", err
	}
	_, copyErr := io.Copy(f, io.LimitReader(resp.Body, 15<<20))
	closeErr := f.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(tmp)
		if copyErr != nil {
			return "", copyErr
		}
		return "", closeErr
	}

	if err := os.Rename(tmp, target); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	return filename, nil
}
