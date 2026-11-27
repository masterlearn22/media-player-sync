package database

import (
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// ErrNotFound is returned when a requested entity does not exist in SQLite.
var ErrNotFound = errors.New("record not found")

// ListLibraries returns all configured media libraries with their available item counts.
func (s *Store) ListLibraries() ([]Library, error) {
	rows, err := s.db.Query(`
		SELECT l.id, l.name, l.folder_path, l.media_type, l.last_scanned_at,
		       COUNT(CASE WHEN m.is_available = 1 THEN 1 END) AS item_count
		FROM libraries l
		LEFT JOIN media_items m ON m.library_id = l.id
		WHERE l.folder_path != '__openwith__'
		GROUP BY l.id
		ORDER BY l.name ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("list libraries: %w", err)
	}
	defer rows.Close()

	libs := make([]Library, 0)
	for rows.Next() {
		var lib Library
		var lastScanned sql.NullTime
		if err := rows.Scan(&lib.ID, &lib.Name, &lib.FolderPath, &lib.MediaType, &lastScanned, &lib.ItemCount); err != nil {
			return nil, err
		}
		if lastScanned.Valid {
			t := lastScanned.Time
			lib.LastScannedAt = &t
		}
		libs = append(libs, lib)
	}
	return libs, rows.Err()
}

// CreateLibrary inserts a new media library folder or returns the existing one if the path already exists.
func (s *Store) CreateLibrary(name, folderPath, mediaType string) (Library, error) {
	if mediaType != "movies" && mediaType != "series" && mediaType != "mixed" {
		mediaType = "mixed"
	}

	res, err := s.db.Exec(
		`INSERT INTO libraries (name, folder_path, media_type) VALUES (?, ?, ?)
		 ON CONFLICT(folder_path) DO UPDATE SET name = excluded.name, media_type = excluded.media_type`,
		name, folderPath, mediaType,
	)
	if err != nil {
		return Library{}, fmt.Errorf("create library: %w", err)
	}

	id, err := res.LastInsertId()
	if err != nil || id == 0 {
		return s.GetLibraryByPath(folderPath)
	}
	return s.GetLibrary(id)
}

// GetLibrary returns a single library by ID.
func (s *Store) GetLibrary(id int64) (Library, error) {
	var lib Library
	var lastScanned sql.NullTime
	err := s.db.QueryRow(`
		SELECT l.id, l.name, l.folder_path, l.media_type, l.last_scanned_at,
		       COUNT(CASE WHEN m.is_available = 1 THEN 1 END)
		FROM libraries l
		LEFT JOIN media_items m ON m.library_id = l.id
		WHERE l.id = ?
		GROUP BY l.id
	`, id).Scan(&lib.ID, &lib.Name, &lib.FolderPath, &lib.MediaType, &lastScanned, &lib.ItemCount)
	if errors.Is(err, sql.ErrNoRows) {
		return Library{}, ErrNotFound
	}
	if err != nil {
		return Library{}, err
	}
	if lastScanned.Valid {
		t := lastScanned.Time
		lib.LastScannedAt = &t
	}
	return lib, nil
}

// GetLibraryByPath returns a single library by its folder path.
func (s *Store) GetLibraryByPath(folderPath string) (Library, error) {
	var id int64
	err := s.db.QueryRow(`SELECT id FROM libraries WHERE folder_path = ?`, folderPath).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return Library{}, ErrNotFound
	}
	if err != nil {
		return Library{}, err
	}
	return s.GetLibrary(id)
}

// DeleteLibrary removes a library and cascades to its media items.
func (s *Store) DeleteLibrary(id int64) error {
	res, err := s.db.Exec(`DELETE FROM libraries WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// UpdateLibraryScannedAt records the timestamp of the latest scan.
func (s *Store) UpdateLibraryScannedAt(id int64, scannedAt time.Time) error {
	_, err := s.db.Exec(`UPDATE libraries SET last_scanned_at = ? WHERE id = ?`, scannedAt.UTC(), id)
	return err
}

// GetOrCreateCollection looks up a collection by name or creates it if absent.
func (s *Store) GetOrCreateCollection(name, posterPath string) (Collection, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Collection{}, fmt.Errorf("collection name cannot be empty")
	}

	_, err := s.db.Exec(
		`INSERT INTO collections (name, sort_mode, poster_path) VALUES (?, 'release', ?)
		 ON CONFLICT(name) DO UPDATE SET poster_path = CASE
		     WHEN COALESCE(collections.poster_path, '') = '' THEN excluded.poster_path
		     ELSE collections.poster_path
		 END`,
		name, nullString(posterPath),
	)
	if err != nil {
		return Collection{}, fmt.Errorf("upsert collection: %w", err)
	}

	var col Collection
	var pPath sql.NullString
	err = s.db.QueryRow(`
		SELECT c.id, c.name, c.sort_mode, c.poster_path,
		       COUNT(CASE WHEN m.is_available = 1 THEN 1 END)
		FROM collections c
		LEFT JOIN media_items m ON m.collection_id = c.id
		WHERE c.name = ?
		GROUP BY c.id
	`, name).Scan(&col.ID, &col.Name, &col.SortMode, &pPath, &col.ItemCount)
	if err != nil {
		return Collection{}, err
	}
	col.PosterPath = pPath.String
	return col, nil
}

// ListCollections returns all collections that currently contain items or were explicitly created.
func (s *Store) ListCollections() ([]Collection, error) {
	rows, err := s.db.Query(`
		SELECT c.id, c.name, c.sort_mode,
		       COALESCE(NULLIF(c.poster_path, ''), MIN(NULLIF(m.poster_url, '')), '') AS cover,
		       COUNT(CASE WHEN m.is_available = 1 THEN 1 END) AS item_count
		FROM collections c
		LEFT JOIN media_items m ON m.collection_id = c.id
		GROUP BY c.id
		HAVING item_count > 0 OR COALESCE(c.poster_path, '') != ''
		ORDER BY c.name ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("list collections: %w", err)
	}
	defer rows.Close()

	cols := make([]Collection, 0)
	for rows.Next() {
		var col Collection
		if err := rows.Scan(&col.ID, &col.Name, &col.SortMode, &col.PosterPath, &col.ItemCount); err != nil {
			return nil, err
		}
		cols = append(cols, col)
	}
	return cols, rows.Err()
}

// GetCollectionDetail returns a collection and its items sorted by the requested or stored mode.
func (s *Store) GetCollectionDetail(id int64, sortOverride string) (CollectionDetail, error) {
	var col Collection
	var poster sql.NullString
	err := s.db.QueryRow(`
		SELECT c.id, c.name, c.sort_mode,
		       COALESCE(NULLIF(c.poster_path, ''), MIN(NULLIF(m.poster_url, '')), ''),
		       COUNT(CASE WHEN m.is_available = 1 THEN 1 END)
		FROM collections c
		LEFT JOIN media_items m ON m.collection_id = c.id
		WHERE c.id = ?
		GROUP BY c.id
	`, id).Scan(&col.ID, &col.Name, &col.SortMode, &poster, &col.ItemCount)
	if errors.Is(err, sql.ErrNoRows) {
		return CollectionDetail{}, ErrNotFound
	}
	if err != nil {
		return CollectionDetail{}, err
	}
	col.PosterPath = poster.String

	mode := col.SortMode
	if sortOverride == "chronological" || sortOverride == "release" || sortOverride == "alphabetical" {
		mode = sortOverride
	}

	orderClause := "COALESCE(m.release_year, 9999) ASC, CASE WHEN m.chronological_order > 0 THEN 0 ELSE 1 END ASC, m.chronological_order ASC, m.title ASC, COALESCE(m.season_number, 0) ASC, COALESCE(m.episode_number, 0) ASC"
	switch mode {
	case "chronological":
		orderClause = "CASE WHEN m.chronological_order > 0 THEN 0 ELSE 1 END ASC, m.chronological_order ASC, COALESCE(m.release_year, 9999) ASC, m.title ASC, COALESCE(m.season_number, 0) ASC, COALESCE(m.episode_number, 0) ASC"
	case "alphabetical":
		orderClause = "m.title ASC, COALESCE(m.season_number, 0) ASC, COALESCE(m.episode_number, 0) ASC"
	}

	query := mediaSelectBase + ` WHERE m.collection_id = ? AND m.is_available = 1 ORDER BY ` + orderClause
	items, err := s.queryMediaItems(query, id)
	if err != nil {
		return CollectionDetail{}, err
	}

	if mode == "alphabetical" {
		sort.SliceStable(items, func(i, j int) bool {
			if items[i].Title != items[j].Title {
				return naturalLess(items[i].Title, items[j].Title)
			}
			si := derefInt(items[i].SeasonNumber)
			sj := derefInt(items[j].SeasonNumber)
			if si != sj {
				return si < sj
			}
			ei := derefInt(items[i].EpisodeNumber)
			ej := derefInt(items[j].EpisodeNumber)
			if ei != ej {
				return ei < ej
			}
			return naturalLess(items[i].FilePath, items[j].FilePath)
		})
	}

	return CollectionDetail{
		Collection: col,
		Items:      items,
	}, nil
}

// UpdateCollectionOrder persists a collection's sort mode and custom chronological indices.
func (s *Store) UpdateCollectionOrder(id int64, sortMode string, entries []OrderEntry) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var exists int
	if err := tx.QueryRow(`SELECT 1 FROM collections WHERE id = ?`, id).Scan(&exists); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}

	if sortMode == "chronological" || sortMode == "release" || sortMode == "alphabetical" {
		if _, err := tx.Exec(`UPDATE collections SET sort_mode = ? WHERE id = ?`, sortMode, id); err != nil {
			return err
		}
	}

	for _, entry := range entries {
		if _, err := tx.Exec(
			`UPDATE media_items SET chronological_order = ? WHERE id = ? AND collection_id = ?`,
			entry.ChronologicalOrder, entry.MediaID, id,
		); err != nil {
			return err
		}
	}

	return tx.Commit()
}

// AssignMediaToCollection links or unlinks a media item to/from a collection.
func (s *Store) AssignMediaToCollection(mediaID int64, collectionID *int64) error {
	res, err := s.db.Exec(`UPDATE media_items SET collection_id = ? WHERE id = ?`, collectionID, mediaID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// UpsertMediaItem inserts or updates a scanned video file while preserving user watch progress and ordering.
func (s *Store) UpsertMediaItem(item MediaItem) (int64, error) {
	_, err := s.db.Exec(`
		INSERT INTO media_items (
			library_id, collection_id, title, release_year, chronological_order,
			season_number, episode_number, file_path, file_size_bytes,
			container_format, video_codec, audio_codec, duration_sec,
			poster_url, backdrop_url, overview, is_available
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1)
		ON CONFLICT(file_path) DO UPDATE SET
			library_id = excluded.library_id,
			collection_id = COALESCE(excluded.collection_id, media_items.collection_id),
			title = excluded.title,
			release_year = COALESCE(excluded.release_year, media_items.release_year),
			chronological_order = CASE
				WHEN media_items.chronological_order = 0 THEN excluded.chronological_order
				ELSE media_items.chronological_order
			END,
			season_number = COALESCE(excluded.season_number, media_items.season_number),
			episode_number = COALESCE(excluded.episode_number, media_items.episode_number),
			file_size_bytes = excluded.file_size_bytes,
			container_format = excluded.container_format,
			video_codec = CASE WHEN excluded.video_codec != '' THEN excluded.video_codec ELSE media_items.video_codec END,
			audio_codec = CASE WHEN excluded.audio_codec != '' THEN excluded.audio_codec ELSE media_items.audio_codec END,
			duration_sec = CASE WHEN excluded.duration_sec > 0 THEN excluded.duration_sec ELSE media_items.duration_sec END,
			poster_url = CASE WHEN COALESCE(media_items.poster_url, '') = '' THEN excluded.poster_url ELSE media_items.poster_url END,
			backdrop_url = CASE WHEN COALESCE(media_items.backdrop_url, '') = '' THEN excluded.backdrop_url ELSE media_items.backdrop_url END,
			overview = CASE WHEN COALESCE(media_items.overview, '') = '' THEN excluded.overview ELSE media_items.overview END,
			is_available = 1
	`,
		item.LibraryID,
		item.CollectionID,
		item.Title,
		item.ReleaseYear,
		item.ChronologicalOrder,
		item.SeasonNumber,
		item.EpisodeNumber,
		item.FilePath,
		item.FileSizeBytes,
		item.ContainerFormat,
		item.VideoCodec,
		item.AudioCodec,
		item.DurationSec,
		nullString(item.PosterURL),
		nullString(item.BackdropURL),
		nullString(item.Overview),
	)
	if err != nil {
		return 0, fmt.Errorf("upsert media item: %w", err)
	}

	var id int64
	if err := s.db.QueryRow(`SELECT id FROM media_items WHERE file_path = ?`, item.FilePath).Scan(&id); err != nil {
		return 0, err
	}
	return id, nil
}

// UpdateMediaEnrichment updates poster, backdrop, and overview metadata (e.g., from TMDB or local poster upgrade).
func (s *Store) UpdateMediaEnrichment(id int64, posterURL, backdropURL, overview string, collectionID *int64) error {
	_, err := s.db.Exec(`
		UPDATE media_items SET
			poster_url = CASE
				WHEN ? != '' AND (
					COALESCE(poster_url, '') = ''
					OR (poster_url LIKE '/api/posters/thumb_%' AND ? NOT LIKE '/api/posters/thumb_%')
					OR ? LIKE '/api/media/%'
				) THEN ?
				ELSE poster_url
			END,
			backdrop_url = CASE WHEN ? != '' THEN ? ELSE backdrop_url END,
			overview = CASE WHEN ? != '' THEN ? ELSE overview END,
			collection_id = COALESCE(collection_id, ?)
		WHERE id = ?
	`, posterURL, posterURL, posterURL, posterURL, backdropURL, backdropURL, overview, overview, collectionID, id)
	return err
}

// MarkLibraryPathsAvailability marks missing files as unavailable without deleting watch_progress.
func (s *Store) MarkLibraryPathsAvailability(libraryID int64, seenPaths map[string]struct{}) error {
	if len(seenPaths) == 0 {
		_, err := s.db.Exec(`UPDATE media_items SET is_available = 0 WHERE library_id = ?`, libraryID)
		return err
	}

	rows, err := s.db.Query(`SELECT id, file_path FROM media_items WHERE library_id = ?`, libraryID)
	if err != nil {
		return err
	}

	var missingIDs []int64
	for rows.Next() {
		var id int64
		var fp string
		if err := rows.Scan(&id, &fp); err != nil {
			_ = rows.Close()
			return err
		}
		if _, ok := seenPaths[fp]; !ok {
			missingIDs = append(missingIDs, id)
		}
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	for _, id := range missingIDs {
		if _, err := s.db.Exec(`UPDATE media_items SET is_available = 0 WHERE id = ?`, id); err != nil {
			return err
		}
	}
	return nil
}

// ReplaceSubtitlesForMedia synchronizes external subtitle rows for a media item.
func (s *Store) ReplaceSubtitlesForMedia(mediaID int64, subs []Subtitle) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.Exec(`DELETE FROM subtitles WHERE media_id = ?`, mediaID); err != nil {
		return err
	}
	for _, sub := range subs {
		if _, err := tx.Exec(
			`INSERT INTO subtitles (media_id, language, label, file_path, format) VALUES (?, ?, ?, ?, ?)`,
			mediaID, sub.Language, sub.Label, sub.FilePath, sub.Format,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ListSubtitlesByMedia returns all subtitle tracks linked to a media item.
func (s *Store) ListSubtitlesByMedia(mediaID int64) ([]Subtitle, error) {
	rows, err := s.db.Query(
		`SELECT id, media_id, language, label, file_path, format FROM subtitles WHERE media_id = ? ORDER BY id ASC`,
		mediaID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	subs := make([]Subtitle, 0)
	for rows.Next() {
		var sub Subtitle
		if err := rows.Scan(&sub.ID, &sub.MediaID, &sub.Language, &sub.Label, &sub.FilePath, &sub.Format); err != nil {
			return nil, err
		}
		sub.URL = fmt.Sprintf("/api/subtitles/%d.vtt", sub.ID)
		subs = append(subs, sub)
	}
	return subs, rows.Err()
}

// GetSubtitleByID returns a single subtitle entry.
func (s *Store) GetSubtitleByID(subID int64) (Subtitle, error) {
	var sub Subtitle
	err := s.db.QueryRow(
		`SELECT id, media_id, language, label, file_path, format FROM subtitles WHERE id = ?`,
		subID,
	).Scan(&sub.ID, &sub.MediaID, &sub.Language, &sub.Label, &sub.FilePath, &sub.Format)
	if errors.Is(err, sql.ErrNoRows) {
		return Subtitle{}, ErrNotFound
	}
	if err != nil {
		return Subtitle{}, err
	}
	sub.URL = fmt.Sprintf("/api/subtitles/%d.vtt", sub.ID)
	return sub, nil
}

// UpsertWatchProgress saves playback position and auto-completes items at >= 92% progress.
func (s *Store) UpsertWatchProgress(mediaID int64, positionSec, durationSec float64) (WatchProgress, error) {
	if positionSec < 0 {
		positionSec = 0
	}
	if durationSec < 0 {
		durationSec = 0
	}

	// If client sent 0 duration, fall back to the media item's stored duration.
	if durationSec == 0 {
		var storedDur float64
		if err := s.db.QueryRow(`SELECT duration_sec FROM media_items WHERE id = ?`, mediaID).Scan(&storedDur); err == nil {
			durationSec = storedDur
		} else if errors.Is(err, sql.ErrNoRows) {
			return WatchProgress{}, ErrNotFound
		}
	}

	isCompleted := durationSec > 0 && (positionSec/durationSec) >= 0.92
	now := time.Now().UTC()

	_, err := s.db.Exec(`
		INSERT INTO watch_progress (media_id, position_sec, duration_sec, is_completed, updated_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(media_id) DO UPDATE SET
			position_sec = excluded.position_sec,
			duration_sec = CASE WHEN excluded.duration_sec > 0 THEN excluded.duration_sec ELSE watch_progress.duration_sec END,
			is_completed = excluded.is_completed,
			updated_at = excluded.updated_at
	`, mediaID, positionSec, durationSec, isCompleted, now)
	if err != nil {
		return WatchProgress{}, fmt.Errorf("upsert progress: %w", err)
	}

	if durationSec > 0 {
		_, _ = s.db.Exec(`UPDATE media_items SET duration_sec = ? WHERE id = ? AND duration_sec = 0`, durationSec, mediaID)
	}

	return WatchProgress{
		MediaID:     mediaID,
		PositionSec: positionSec,
		DurationSec: durationSec,
		IsCompleted: isCompleted,
		UpdatedAt:   now,
	}, nil
}

// DeleteWatchProgress removes watch history for a single media item.
func (s *Store) DeleteWatchProgress(mediaID int64) error {
	_, err := s.db.Exec(`DELETE FROM watch_progress WHERE media_id = ?`, mediaID)
	return err
}

// GetHome builds the dashboard payload: continue watching, collections, and recently added.
func (s *Store) GetHome() (HomePayload, error) {
	cwQuery := mediaSelectBase + `
		WHERE m.is_available = 1
		  AND wp.media_id IS NOT NULL
		  AND wp.is_completed = 0
		  AND wp.position_sec > 0
		ORDER BY wp.updated_at DESC
		LIMIT 20`
	cw, err := s.queryMediaItems(cwQuery)
	if err != nil {
		return HomePayload{}, err
	}

	cols, err := s.ListCollections()
	if err != nil {
		return HomePayload{}, err
	}

	recentQuery := mediaSelectBase + `
		WHERE m.is_available = 1
		ORDER BY m.added_at DESC, m.id DESC
		LIMIT 24`
	recent, err := s.queryMediaItems(recentQuery)
	if err != nil {
		return HomePayload{}, err
	}

	return HomePayload{
		ContinueWatching: cw,
		Collections:      cols,
		RecentlyAdded:    recent,
	}, nil
}

// ListMedia returns media items optionally filtered by library, media type, or search query.
func (s *Store) ListMedia(libraryID int64, mediaType, search string, includeUnavailable bool) ([]MediaItem, error) {
	clauses := make([]string, 0)
	args := make([]any, 0)

	if !includeUnavailable {
		clauses = append(clauses, "m.is_available = 1")
	}
	if libraryID > 0 {
		clauses = append(clauses, "m.library_id = ?")
		args = append(args, libraryID)
	}
	switch mediaType {
	case "movies":
		clauses = append(clauses, "m.season_number IS NULL")
	case "series":
		clauses = append(clauses, "m.season_number IS NOT NULL")
	}
	if strings.TrimSpace(search) != "" {
		like := "%" + strings.TrimSpace(search) + "%"
		clauses = append(clauses, "(m.title LIKE ? OR COALESCE(c.name, '') LIKE ?)")
		args = append(args, like, like)
	}

	where := ""
	if len(clauses) > 0 {
		where = " WHERE " + strings.Join(clauses, " AND ")
	}
	query := mediaSelectBase + where + " ORDER BY m.title ASC, COALESCE(m.season_number, 0) ASC, COALESCE(m.episode_number, 0) ASC"
	return s.queryMediaItems(query, args...)
}

// GetMediaByID returns a single media item with its progress if present.
func (s *Store) GetMediaByID(id int64) (MediaItem, error) {
	items, err := s.queryMediaItems(mediaSelectBase+` WHERE m.id = ?`, id)
	if err != nil {
		return MediaItem{}, err
	}
	if len(items) == 0 {
		return MediaItem{}, ErrNotFound
	}
	return items[0], nil
}

// GetMediaByPath returns a media item by its absolute file path.
func (s *Store) GetMediaByPath(filePath string) (MediaItem, error) {
	items, err := s.queryMediaItems(mediaSelectBase+` WHERE LOWER(m.file_path) = LOWER(?)`, filePath)
	if err != nil {
		return MediaItem{}, err
	}
	if len(items) == 0 {
		return MediaItem{}, ErrNotFound
	}
	return items[0], nil
}

// Search performs quick title and collection matching for the Command Palette.
func (s *Store) Search(query string) (SearchResult, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return SearchResult{Media: []MediaItem{}, Collections: []Collection{}}, nil
	}
	like := "%" + q + "%"

	media, err := s.queryMediaItems(
		mediaSelectBase+` WHERE m.is_available = 1 AND (m.title LIKE ? OR COALESCE(c.name, '') LIKE ?) ORDER BY m.title ASC LIMIT 20`,
		like, like,
	)
	if err != nil {
		return SearchResult{}, err
	}

	rows, err := s.db.Query(`
		SELECT c.id, c.name, c.sort_mode,
		       COALESCE(NULLIF(c.poster_path, ''), MIN(NULLIF(m.poster_url, '')), ''),
		       COUNT(CASE WHEN m.is_available = 1 THEN 1 END) AS item_count
		FROM collections c
		LEFT JOIN media_items m ON m.collection_id = c.id
		WHERE c.name LIKE ?
		GROUP BY c.id
		ORDER BY c.name ASC
		LIMIT 10
	`, like)
	if err != nil {
		return SearchResult{}, err
	}
	defer rows.Close()

	cols := make([]Collection, 0)
	for rows.Next() {
		var col Collection
		if err := rows.Scan(&col.ID, &col.Name, &col.SortMode, &col.PosterPath, &col.ItemCount); err != nil {
			return SearchResult{}, err
		}
		cols = append(cols, col)
	}
	if err := rows.Err(); err != nil {
		return SearchResult{}, err
	}

	return SearchResult{Media: media, Collections: cols}, nil
}

// GetSetting reads a key from app_settings.
func (s *Store) GetSetting(key string) (string, error) {
	var val string
	err := s.db.QueryRow(`SELECT value FROM app_settings WHERE key = ?`, key).Scan(&val)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return val, err
}

// SetSetting stores or updates a setting in app_settings.
func (s *Store) SetSetting(key, value string) error {
	_, err := s.db.Exec(
		`INSERT INTO app_settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
		key, value,
	)
	return err
}

// GetAllSettings returns all persisted application settings.
func (s *Store) GetAllSettings() (map[string]string, error) {
	rows, err := s.db.Query(`SELECT key, value FROM app_settings`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[string]string)
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

const mediaSelectBase = `
	SELECT m.id, m.library_id, m.collection_id, COALESCE(c.name, ''),
	       m.title, m.release_year, m.chronological_order,
	       m.season_number, m.episode_number, m.file_path, m.file_size_bytes,
	       COALESCE(m.container_format, ''), COALESCE(m.video_codec, ''), COALESCE(m.audio_codec, ''),
	       m.duration_sec, COALESCE(m.poster_url, ''), COALESCE(m.backdrop_url, ''),
	       COALESCE(m.overview, ''), m.is_available, m.added_at,
	       wp.media_id, wp.position_sec, wp.duration_sec, wp.is_completed, wp.updated_at
	FROM media_items m
	LEFT JOIN collections c ON c.id = m.collection_id
	LEFT JOIN watch_progress wp ON wp.media_id = m.id
`

func (s *Store) queryMediaItems(query string, args ...any) ([]MediaItem, error) {
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("query media items: %w", err)
	}
	defer rows.Close()

	items := make([]MediaItem, 0)
	for rows.Next() {
		var item MediaItem
		var colID, wpMediaID sql.NullInt64
		var year, season, episode sql.NullInt64
		var wpPos, wpDur sql.NullFloat64
		var wpDone sql.NullBool
		var wpUpdated sql.NullTime

		if err := rows.Scan(
			&item.ID, &item.LibraryID, &colID, &item.CollectionName,
			&item.Title, &year, &item.ChronologicalOrder,
			&season, &episode, &item.FilePath, &item.FileSizeBytes,
			&item.ContainerFormat, &item.VideoCodec, &item.AudioCodec,
			&item.DurationSec, &item.PosterURL, &item.BackdropURL,
			&item.Overview, &item.IsAvailable, &item.AddedAt,
			&wpMediaID, &wpPos, &wpDur, &wpDone, &wpUpdated,
		); err != nil {
			return nil, err
		}

		if colID.Valid {
			v := colID.Int64
			item.CollectionID = &v
		}
		if year.Valid {
			v := int(year.Int64)
			item.ReleaseYear = &v
		}
		if season.Valid {
			v := int(season.Int64)
			item.SeasonNumber = &v
		}
		if episode.Valid {
			v := int(episode.Int64)
			item.EpisodeNumber = &v
		}
		if wpMediaID.Valid {
			item.Progress = &WatchProgress{
				MediaID:     wpMediaID.Int64,
				PositionSec: wpPos.Float64,
				DurationSec: wpDur.Float64,
				IsCompleted: wpDone.Bool,
				UpdatedAt:   wpUpdated.Time,
			}
		}

		items = append(items, item)
	}
	return items, rows.Err()
}

// MediaFileSnapshot holds lightweight cached probe and poster info to skip redundant work on rescans.
type MediaFileSnapshot struct {
	FileSizeBytes int64
	DurationSec   float64
	VideoCodec    string
	AudioCodec    string
	PosterURL     string
	Overview      string
}

// GetLibraryFileSnapshots returns existing file size, probe, and poster metadata keyed by file_path.
func (s *Store) GetLibraryFileSnapshots(libraryID int64) (map[string]MediaFileSnapshot, error) {
	rows, err := s.db.Query(
		`SELECT file_path, file_size_bytes, duration_sec, COALESCE(video_codec, ''), COALESCE(audio_codec, ''), COALESCE(poster_url, ''), COALESCE(overview, '')
		 FROM media_items WHERE library_id = ?`,
		libraryID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[string]MediaFileSnapshot)
	for rows.Next() {
		var fp string
		var snap MediaFileSnapshot
		if err := rows.Scan(&fp, &snap.FileSizeBytes, &snap.DurationSec, &snap.VideoCodec, &snap.AudioCodec, &snap.PosterURL, &snap.Overview); err != nil {
			return nil, err
		}
		out[fp] = snap
	}
	return out, rows.Err()
}

func derefInt(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

func naturalLess(a, b string) bool {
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

func nullString(s string) sql.NullString {
	if strings.TrimSpace(s) == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: s, Valid: true}
}
