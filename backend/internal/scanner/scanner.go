package scanner

import (
	"context"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"cinevault/backend/internal/database"
	"github.com/fsnotify/fsnotify"
)

var seasonDirRegex = regexp.MustCompile(`(?i)^season\s*\d+$|^s\d{1,2}$|^specials$`)

// Scanner scans library directories, extracts media/subtitle metadata, and watches for changes.
type Scanner struct {
	store          *database.Store
	posterCacheDir string

	mu       sync.Mutex
	scanning map[int64]bool
	watcher  *fsnotify.Watcher
	watched  map[string]int64
}

// ScanSummary describes the result of scanning a library directory.
type ScanSummary struct {
	LibraryID   int64 `json:"library_id"`
	Scanned     int   `json:"scanned"`
	Subtitles   int   `json:"subtitles"`
	Unavailable bool  `json:"unavailable"`
}

// New creates a Scanner backed by Store and a local poster cache directory.
func New(store *database.Store, posterCacheDir string) *Scanner {
	return &Scanner{
		store:          store,
		posterCacheDir: posterCacheDir,
		scanning:       make(map[int64]bool),
		watched:        make(map[string]int64),
	}
}

// StartWatcher runs a recursive fsnotify watcher across registered libraries until ctx is cancelled.
func (s *Scanner) StartWatcher(ctx context.Context) error {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return fmt.Errorf("create fsnotify watcher: %w", err)
	}
	s.mu.Lock()
	s.watcher = w
	s.mu.Unlock()

	if err := s.RefreshWatches(); err != nil {
		log.Printf("scanner: initial watch refresh warning: %v", err)
	}

	go func() {
		defer func() {
			_ = w.Close()
		}()

		pending := make(map[int64]time.Time)
		ticker := time.NewTicker(1500 * time.Millisecond)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case ev, ok := <-w.Events:
				if !ok {
					return
				}
				if ev.Op&(fsnotify.Create|fsnotify.Remove|fsnotify.Rename|fsnotify.Write) == 0 {
					continue
				}
				isDirCreate := false
				if ev.Op&fsnotify.Create != 0 {
					if info, err := os.Stat(ev.Name); err == nil && info.IsDir() {
						isDirCreate = true
						_ = s.addWatchRecursive(ev.Name, s.findLibraryIDForPath(ev.Name))
					}
				}
				if libID := s.findLibraryIDForPath(ev.Name); libID > 0 {
					if isDirCreate || isRelevantFile(ev.Name) || ev.Op&(fsnotify.Remove|fsnotify.Rename) != 0 {
						pending[libID] = time.Now()
					}
				}
			case err, ok := <-w.Errors:
				if !ok {
					return
				}
				log.Printf("scanner watcher error: %v", err)
			case now := <-ticker.C:
				for libID, at := range pending {
					if now.Sub(at) >= 2*time.Second {
						delete(pending, libID)
						go func(id int64) {
							if _, err := s.ScanLibrary(ctx, id); err != nil {
								log.Printf("scanner watch rescan library %d error: %v", id, err)
							}
						}(libID)
					}
				}
			}
		}
	}()

	return nil
}

// RefreshWatches ensures all existing library roots and subdirectories are registered with fsnotify.
func (s *Scanner) RefreshWatches() error {
	s.mu.Lock()
	w := s.watcher
	s.mu.Unlock()
	if w == nil {
		return nil
	}

	libs, err := s.store.ListLibraries()
	if err != nil {
		return err
	}
	for _, lib := range libs {
		if info, err := os.Stat(lib.FolderPath); err == nil && info.IsDir() {
			_ = s.addWatchRecursive(lib.FolderPath, lib.ID)
		}
	}
	return nil
}

func (s *Scanner) addWatchRecursive(root string, libID int64) error {
	if libID == 0 {
		return nil
	}
	return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return nil
		}
		clean := filepath.Clean(path)
		s.mu.Lock()
		_, already := s.watched[clean]
		w := s.watcher
		if !already && w != nil {
			if addErr := w.Add(clean); addErr == nil {
				s.watched[clean] = libID
			}
		}
		s.mu.Unlock()
		return nil
	})
}

func (s *Scanner) findLibraryIDForPath(path string) int64 {
	clean := filepath.Clean(path)
	s.mu.Lock()
	defer s.mu.Unlock()

	var bestPrefix string
	var bestID int64
	for dir, id := range s.watched {
		if clean == dir || strings.HasPrefix(strings.ToLower(clean), strings.ToLower(dir)+string(filepath.Separator)) {
			if len(dir) > len(bestPrefix) {
				bestPrefix = dir
				bestID = id
			}
		}
	}
	return bestID
}

// ScanAll scans every registered media library sequentially.
func (s *Scanner) ScanAll(ctx context.Context) ([]ScanSummary, error) {
	libs, err := s.store.ListLibraries()
	if err != nil {
		return nil, err
	}
	summaries := make([]ScanSummary, 0, len(libs))
	for _, lib := range libs {
		sum, err := s.ScanLibrary(ctx, lib.ID)
		if err != nil {
			return summaries, err
		}
		summaries = append(summaries, sum)
	}
	return summaries, nil
}

// ScanSingleFile probes and upserts one video file into the given library.
// It runs the full poster/metadata enrichment pipeline inline (no walk).
// Returns the media item ID on success.
func (s *Scanner) ScanSingleFile(ctx context.Context, libraryID int64, filePath string, posterCacheDir string) (int64, error) {
	cleanPath := filepath.Clean(filePath)
	info, err := os.Stat(cleanPath)
	if err != nil {
		return 0, fmt.Errorf("stat %q: %w", cleanPath, err)
	}

	ext := strings.ToLower(filepath.Ext(cleanPath))
	container, isVideo := SupportedVideoExtensions[ext]
	if !isVideo {
		return 0, fmt.Errorf("unsupported file type: %s", ext)
	}

	parsed := ParseFilename(filepath.Base(cleanPath))
	if parsed.Extension != "" {
		container = parsed.Extension
	}

	probe := ProbeMedia(ctx, cleanPath)

	item := database.MediaItem{
		LibraryID:     libraryID,
		Title:         parsed.Title,
		ReleaseYear:   parsed.Year,
		FilePath:      cleanPath,
		FileSizeBytes: info.Size(),
		ContainerFormat: container,
		VideoCodec:    probe.VideoCodec,
		AudioCodec:    probe.AudioCodec,
		DurationSec:   probe.DurationSec,
	}

	mediaID, err := s.store.UpsertMediaItem(item)
	if err != nil {
		return 0, fmt.Errorf("upsert: %w", err)
	}

	// Poster enrichment.
	posterURL := FindLocalPosterFile(cleanPath)
	var overview string
	if posterURL == "" {
		tmdbKey, _ := s.store.GetSetting("tmdb_api_key")
		queryTitle := stripSeasonSuffix(parsed.Title)
		if tmdbKey != "" {
			if meta, e := FetchTMDBMetadata(ctx, tmdbKey, posterCacheDir, queryTitle, parsed.Year, parsed.IsSeries); e == nil {
				posterURL = meta.PosterURL
				overview = meta.Overview
			}
		}
		if posterURL == "" {
			meta := FetchPublicMetadata(ctx, posterCacheDir, queryTitle, parsed.Year, parsed.IsSeries)
			posterURL = meta.PosterURL
			if overview == "" {
				overview = meta.Overview
			}
		}
		if posterURL == "" {
			posterURL = GenerateVideoThumbnail(ctx, cleanPath, probe.DurationSec, posterCacheDir)
		}
	}

	if posterURL != "" || overview != "" {
		_ = s.store.UpdateMediaEnrichment(mediaID, posterURL, "", overview, nil)
	}

	// Discover matching external subtitle files in the same directory or ./Subs subdirectory.
	videoDir := filepath.Dir(cleanPath)
	videoStem := strings.TrimSuffix(filepath.Base(cleanPath), filepath.Ext(cleanPath))
	subs := make([]database.Subtitle, 0)
	for _, subPath := range collectSubFiles(videoDir) {
		lang, label, format, matches := ParseSubtitleMeta(videoStem, filepath.Base(subPath))
		if !matches {
			continue
		}
		subs = append(subs, database.Subtitle{
			MediaID:  mediaID,
			Language: lang,
			Label:    label,
			FilePath: subPath,
			Format:   format,
		})
	}
	_ = s.store.ReplaceSubtitlesForMedia(mediaID, subs)

	return mediaID, nil
}

// ScanLibrary recursively scans a single library folder, preserving watch progress on missing drives.
func (s *Scanner) ScanLibrary(ctx context.Context, libraryID int64) (ScanSummary, error) {
	s.mu.Lock()
	if s.scanning[libraryID] {
		s.mu.Unlock()
		return ScanSummary{LibraryID: libraryID}, nil
	}
	s.scanning[libraryID] = true
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		delete(s.scanning, libraryID)
		s.mu.Unlock()
	}()

	lib, err := s.store.GetLibrary(libraryID)
	if err != nil {
		return ScanSummary{}, err
	}
	if lib.FolderPath == "__openwith__" {
		return ScanSummary{LibraryID: libraryID}, nil
	}

	rootInfo, statErr := os.Stat(lib.FolderPath)
	if statErr != nil || !rootInfo.IsDir() {
		// External drive disconnected or path temporarily unreachable: preserve watch_progress!
		if err := s.store.MarkLibraryPathsAvailability(libraryID, map[string]struct{}{}); err != nil {
			return ScanSummary{}, err
		}
		return ScanSummary{LibraryID: libraryID, Unavailable: true}, nil
	}

	_ = s.addWatchRecursive(lib.FolderPath, lib.ID)
	tmdbKey, _ := s.store.GetSetting("tmdb_api_key")
	existingSnapshots, _ := s.store.GetLibraryFileSnapshots(libraryID)
	tmdbCache := make(map[string]TMDBMetadata)

	type dirEntryIndex struct {
		subFiles []string
	}
	dirSubsCache := make(map[string]dirEntryIndex)

	seenPaths := make(map[string]struct{})
	summary := ScanSummary{LibraryID: libraryID}

	walkErr := filepath.WalkDir(lib.FolderPath, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		if d.IsDir() {
			return nil
		}

		ext := strings.ToLower(filepath.Ext(d.Name()))
		container, isVideo := SupportedVideoExtensions[ext]
		if !isVideo {
			return nil
		}

		cleanPath := filepath.Clean(path)
		seenPaths[cleanPath] = struct{}{}

		info, err := d.Info()
		if err != nil {
			return nil
		}

		parsed := ParseFilename(d.Name())
		if parsed.Extension != "" {
			container = parsed.Extension
		}

		var probe ProbeInfo
		if snap, ok := existingSnapshots[cleanPath]; ok && snap.FileSizeBytes == info.Size() && snap.DurationSec > 0 {
			probe = ProbeInfo{
				DurationSec: snap.DurationSec,
				VideoCodec:  snap.VideoCodec,
				AudioCodec:  snap.AudioCodec,
			}
		} else {
			probe = ProbeMedia(ctx, cleanPath)
		}

		var collectionID *int64
		colName, chronoOrder, folderYear := inferCollectionAndOrder(lib.FolderPath, cleanPath, parsed)
		if parsed.Year == nil && folderYear != nil {
			parsed.Year = folderYear
		}
		if colName != "" {
			if col, err := s.store.GetOrCreateCollection(colName, ""); err == nil {
				collectionID = &col.ID
			}
		}

		localPoster := FindLocalPosterFile(cleanPath)
		localBackdrop := FindLocalBackdropFile(cleanPath)

		item := database.MediaItem{
			LibraryID:          libraryID,
			CollectionID:       collectionID,
			Title:              parsed.Title,
			ReleaseYear:        parsed.Year,
			ChronologicalOrder: chronoOrder,
			SeasonNumber:       parsed.Season,
			EpisodeNumber:      parsed.Episode,
			FilePath:           cleanPath,
			FileSizeBytes:      info.Size(),
			ContainerFormat:    container,
			VideoCodec:         probe.VideoCodec,
			AudioCodec:         probe.AudioCodec,
			DurationSec:        probe.DurationSec,
		}

		mediaID, err := s.store.UpsertMediaItem(item)
		if err != nil {
			log.Printf("scanner: upsert %q failed: %v", cleanPath, err)
			return nil
		}
		summary.Scanned++

		var posterURL, backdropURL, overview string
		if localPoster != "" {
			posterURL = fmt.Sprintf("/api/media/%d/poster", mediaID)
		}
		if localBackdrop != "" {
			backdropURL = fmt.Sprintf("/api/media/%d/backdrop", mediaID)
		}

		snap := existingSnapshots[cleanPath]
		existingPoster := snap.PosterURL
		isThumbOnly := strings.HasPrefix(existingPoster, "/api/posters/thumb_")
		needsOnlinePoster := posterURL == "" && (existingPoster == "" || isThumbOnly)

		queryTitle := stripSeasonSuffix(parsed.Title)
		yrKey := 0
		if parsed.Year != nil {
			yrKey = *parsed.Year
		}
		cacheKey := fmt.Sprintf("%s|%d|%t", strings.ToLower(queryTitle), yrKey, parsed.IsSeries)

		if tmdbKey != "" && (needsOnlinePoster || (snap.Overview == "" && overview == "")) {
			meta, cached := tmdbCache[cacheKey]
			if !cached {
				if fetched, err := FetchTMDBMetadata(ctx, tmdbKey, s.posterCacheDir, queryTitle, parsed.Year, parsed.IsSeries); err == nil {
					meta = fetched
					tmdbCache[cacheKey] = fetched
				}
			}
			if posterURL == "" && meta.PosterURL != "" {
				posterURL = meta.PosterURL
			}
			if backdropURL == "" && meta.BackdropURL != "" {
				backdropURL = meta.BackdropURL
			}
			if meta.Overview != "" {
				overview = meta.Overview
			}
			if collectionID == nil && meta.CollectionName != "" {
				if col, cErr := s.store.GetOrCreateCollection(meta.CollectionName, posterURL); cErr == nil {
					collectionID = &col.ID
				}
			}
		}

		// Automatic zero-key internet poster lookup (TVMaze + IMDb) when no local or TMDB poster was obtained.
		if posterURL == "" && (existingPoster == "" || isThumbOnly) {
			meta, cached := tmdbCache["pub|"+cacheKey]
			if !cached {
				meta = FetchPublicMetadata(ctx, s.posterCacheDir, queryTitle, parsed.Year, parsed.IsSeries)
				tmdbCache["pub|"+cacheKey] = meta
			}
			if meta.PosterURL != "" {
				posterURL = meta.PosterURL
			}
			if overview == "" && meta.Overview != "" {
				overview = meta.Overview
			}
		}

		if posterURL == "" && existingPoster == "" {
			posterURL = GenerateVideoThumbnail(ctx, cleanPath, probe.DurationSec, s.posterCacheDir)
		}

		if posterURL != "" || backdropURL != "" || overview != "" {
			_ = s.store.UpdateMediaEnrichment(mediaID, posterURL, backdropURL, overview, collectionID)
		}

		// Discover matching external subtitle files in the same directory or ./Subs subdirectory.
		videoDir := filepath.Dir(cleanPath)
		videoStem := strings.TrimSuffix(filepath.Base(cleanPath), filepath.Ext(cleanPath))

		if _, ok := dirSubsCache[videoDir]; !ok {
			dirSubsCache[videoDir] = dirEntryIndex{subFiles: collectSubFiles(videoDir)}
		}

		subs := make([]database.Subtitle, 0)
		for _, subPath := range dirSubsCache[videoDir].subFiles {
			lang, label, format, matches := ParseSubtitleMeta(videoStem, filepath.Base(subPath))
			if !matches {
				continue
			}
			subs = append(subs, database.Subtitle{
				MediaID:  mediaID,
				Language: lang,
				Label:    label,
				FilePath: subPath,
				Format:   format,
			})
		}

		if err := s.store.ReplaceSubtitlesForMedia(mediaID, subs); err == nil {
			summary.Subtitles += len(subs)
		}

		return nil
	})
	if walkErr != nil {
		return summary, walkErr
	}

	if err := s.store.MarkLibraryPathsAvailability(libraryID, seenPaths); err != nil {
		return summary, err
	}
	_ = s.store.UpdateLibraryScannedAt(libraryID, time.Now().UTC())
	return summary, nil
}

func collectSubFiles(dir string) []string {
	out := make([]string, 0)
	searchDirs := []string{dir, filepath.Join(dir, "Subs"), filepath.Join(dir, "Subtitles")}
	for _, d := range searchDirs {
		entries, err := os.ReadDir(d)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			ext := strings.ToLower(filepath.Ext(e.Name()))
			if _, ok := SupportedSubtitleExtensions[ext]; ok {
				out = append(out, filepath.Join(d, e.Name()))
			}
		}
	}
	return out
}

func inferCollectionAndOrder(libraryRoot, filePath string, parsed ParsedFilename) (collectionName string, chronoOrder int, folderYear *int) {
	rel, err := filepath.Rel(libraryRoot, filePath)
	if err != nil {
		if parsed.IsSeries {
			return parsed.Title, computeChronoOrder(parsed.OrderPrefix, parsed.Season, parsed.Episode), nil
		}
		return "", computeChronoOrder(parsed.OrderPrefix, parsed.Season, parsed.Episode), nil
	}

	parts := strings.Split(filepath.ToSlash(rel), "/")
	parentDir := ""
	if len(parts) >= 2 {
		parentDir = parts[len(parts)-2]
	}

	folderPrefix := 0
	if parentDir != "" {
		if seasonDirRegex.MatchString(parentDir) && len(parts) >= 3 {
			parentDir = parts[len(parts)-3]
		}
		if n, _, ok := ExtractLeadingNumber(parentDir); ok {
			folderPrefix = n
		}
		parentParsed := ParseFilename(parentDir + ".mp4")
		folderYear = parentParsed.Year
	}

	orderPrefix := parsed.OrderPrefix
	if orderPrefix == 0 {
		orderPrefix = folderPrefix
	}
	chronoOrder = computeChronoOrder(orderPrefix, parsed.Season, parsed.Episode)

	// Example: LibraryRoot/Fase 4 Era Baru/1 WandaVision (2021)/ep1.mp4 -> keep whole Fase 4 together!
	if len(parts) >= 3 && !seasonDirRegex.MatchString(parts[0]) {
		return cleanTitle(parts[0]), chronoOrder, folderYear
	}

	if parsed.IsSeries && parsed.Title != "" {
		if len(parts) == 2 && !seasonDirRegex.MatchString(parts[0]) {
			folderParsed := ParseFilename(parts[0] + ".mp4")
			if folderParsed.Title != "" && !strings.EqualFold(folderParsed.Title, parsed.Title) {
				return cleanTitle(parts[0]), chronoOrder, folderYear
			}
		}
		return parsed.Title, chronoOrder, folderYear
	}

	if len(parts) == 2 {
		folder := cleanTitle(parts[0])
		if folder != "" && !strings.EqualFold(folder, parsed.Title) {
			folderParsed := ParseFilename(parts[0] + ".mp4")
			if !strings.EqualFold(folderParsed.Title, parsed.Title) {
				return folder, chronoOrder, folderYear
			}
		}
	}
	return "", chronoOrder, folderYear
}

func computeChronoOrder(prefix int, season, episode *int) int {
	if prefix <= 0 {
		return 0
	}
	s := 0
	e := 0
	if season != nil && *season > 0 {
		s = *season
	}
	if episode != nil && *episode > 0 {
		e = *episode
	}
	return prefix*10000 + s*100 + e
}

// AutoOrderCollection recomputes chronological ordering from filename/folder number prefixes and natural sorting.
func (s *Scanner) AutoOrderCollection(collectionID int64) (database.CollectionDetail, error) {
	detail, err := s.store.GetCollectionDetail(collectionID, "")
	if err != nil {
		return database.CollectionDetail{}, err
	}

	type scoredItem struct {
		item  database.MediaItem
		score int
	}
	scored := make([]scoredItem, 0, len(detail.Items))
	for _, it := range detail.Items {
		parsed := ParseFilename(filepath.Base(it.FilePath))
		prefix := parsed.OrderPrefix
		if prefix == 0 {
			parent := filepath.Base(filepath.Dir(it.FilePath))
			if n, _, ok := ExtractLeadingNumber(parent); ok {
				prefix = n
			} else if seasonDirRegex.MatchString(parent) {
				grandParent := filepath.Base(filepath.Dir(filepath.Dir(it.FilePath)))
				if n2, _, ok2 := ExtractLeadingNumber(grandParent); ok2 {
					prefix = n2
				}
			}
		}
		score := computeChronoOrder(prefix, it.SeasonNumber, it.EpisodeNumber)
		scored = append(scored, scoredItem{item: it, score: score})
	}

	sort.SliceStable(scored, func(i, j int) bool {
		si, sj := scored[i].score, scored[j].score
		if si > 0 && sj > 0 && si != sj {
			return si < sj
		}
		if (si > 0) != (sj > 0) {
			return si > 0
		}
		return naturalLessPath(scored[i].item.FilePath, scored[j].item.FilePath)
	})

	entries := make([]database.OrderEntry, 0, len(scored))
	for idx, entry := range scored {
		entries = append(entries, database.OrderEntry{
			MediaID:            entry.item.ID,
			ChronologicalOrder: idx + 1,
		})
	}

	if err := s.store.UpdateCollectionOrder(collectionID, "chronological", entries); err != nil {
		return database.CollectionDetail{}, err
	}
	return s.store.GetCollectionDetail(collectionID, "chronological")
}

func naturalLessPath(a, b string) bool {
	ia, ib := 0, 0
	for ia < len(a) && ib < len(b) {
		ca, cb := rune(a[ia]), rune(b[ib])
		if unicode.IsDigit(ca) && unicode.IsDigit(cb) {
			ja := ia
			for ja < len(a) && unicode.IsDigit(rune(a[ja])) {
				ja++
			}
			jb := ib
			for jb < len(b) && unicode.IsDigit(rune(b[jb])) {
				jb++
			}
			na, _ := strconv.Atoi(a[ia:ja])
			nb, _ := strconv.Atoi(b[ib:jb])
			if na != nb {
				return na < nb
			}
			ia, ib = ja, jb
			continue
		}
		la := unicode.ToLower(ca)
		lb := unicode.ToLower(cb)
		if la != lb {
			return la < lb
		}
		ia++
		ib++
	}
	return len(a) < len(b)
}

var seasonSuffixRegex = regexp.MustCompile(`(?i)\s+(?:season\s*\d+|s\d{1,2}|bluray|webrip|web[\s-]?dl|hdtv|1080p|720p|2160p|4k).*$`)

func stripSeasonSuffix(title string) string {
	cleaned := seasonSuffixRegex.ReplaceAllString(strings.TrimSpace(title), "")
	cleaned = strings.TrimSpace(cleaned)
	if cleaned == "" {
		return title
	}
	return cleaned
}

func isRelevantFile(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	if _, ok := SupportedVideoExtensions[ext]; ok {
		return true
	}
	_, ok := SupportedSubtitleExtensions[ext]
	return ok
}
