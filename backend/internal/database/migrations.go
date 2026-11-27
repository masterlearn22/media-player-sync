package database

import (
	"database/sql"
	"fmt"
)

const schemaSQL = `
CREATE TABLE IF NOT EXISTS libraries (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL,
    folder_path TEXT NOT NULL UNIQUE,
    media_type TEXT CHECK(media_type IN ('movies', 'series', 'mixed')) DEFAULT 'mixed',
    last_scanned_at DATETIME
);

CREATE TABLE IF NOT EXISTS collections (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL UNIQUE,
    sort_mode TEXT CHECK(sort_mode IN ('chronological', 'release', 'alphabetical')) DEFAULT 'release',
    poster_path TEXT
);

CREATE TABLE IF NOT EXISTS media_items (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    library_id INTEGER NOT NULL,
    collection_id INTEGER,
    title TEXT NOT NULL,
    release_year INTEGER,
    chronological_order INTEGER DEFAULT 0,
    season_number INTEGER,
    episode_number INTEGER,
    file_path TEXT NOT NULL UNIQUE,
    file_size_bytes INTEGER,
    container_format TEXT,
    video_codec TEXT,
    audio_codec TEXT,
    duration_sec REAL DEFAULT 0,
    poster_url TEXT,
    backdrop_url TEXT,
    overview TEXT,
    added_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (library_id) REFERENCES libraries(id) ON DELETE CASCADE,
    FOREIGN KEY (collection_id) REFERENCES collections(id) ON DELETE SET NULL
);

CREATE TABLE IF NOT EXISTS subtitles (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    media_id INTEGER NOT NULL,
    language TEXT DEFAULT 'Unknown',
    label TEXT NOT NULL,
    file_path TEXT NOT NULL,
    format TEXT CHECK(format IN ('srt', 'vtt', 'ass')),
    FOREIGN KEY (media_id) REFERENCES media_items(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS watch_progress (
    media_id INTEGER PRIMARY KEY,
    position_sec REAL NOT NULL DEFAULT 0,
    duration_sec REAL NOT NULL DEFAULT 0,
    is_completed BOOLEAN NOT NULL DEFAULT 0,
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (media_id) REFERENCES media_items(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS app_settings (
    key TEXT PRIMARY KEY,
    value TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_media_library ON media_items(library_id);
CREATE INDEX IF NOT EXISTS idx_media_collection ON media_items(collection_id);
CREATE INDEX IF NOT EXISTS idx_media_added ON media_items(added_at DESC);
CREATE INDEX IF NOT EXISTS idx_subtitles_media ON subtitles(media_id);
CREATE INDEX IF NOT EXISTS idx_progress_updated ON watch_progress(updated_at DESC);
`

func migrate(db *sql.DB) error {
	if _, err := db.Exec(schemaSQL); err != nil {
		return fmt.Errorf("apply base schema: %w", err)
	}

	hasAvailable, err := columnExists(db, "media_items", "is_available")
	if err != nil {
		return err
	}
	if !hasAvailable {
		if _, err := db.Exec(`ALTER TABLE media_items ADD COLUMN is_available BOOLEAN NOT NULL DEFAULT 1;`); err != nil {
			return fmt.Errorf("add is_available column: %w", err)
		}
	}

	return nil
}

func columnExists(db *sql.DB, tableName, colName string) (bool, error) {
	rows, err := db.Query(fmt.Sprintf("PRAGMA table_info(%s);", tableName))
	if err != nil {
		return false, fmt.Errorf("inspect table %s: %w", tableName, err)
	}
	defer rows.Close()

	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return false, fmt.Errorf("scan table_info: %w", err)
		}
		if name == colName {
			return true, nil
		}
	}
	return false, rows.Err()
}
