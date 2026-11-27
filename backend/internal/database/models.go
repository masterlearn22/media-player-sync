package database

import "time"

// Library represents a registered media directory scanned by CineVault.
type Library struct {
	ID            int64      `json:"id"`
	Name          string     `json:"name"`
	FolderPath    string     `json:"folder_path"`
	MediaType     string     `json:"media_type"`
	LastScannedAt *time.Time `json:"last_scanned_at,omitempty"`
	ItemCount     int        `json:"item_count"`
}

// Collection groups franchise movies or series episodes under one saga.
type Collection struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	SortMode   string `json:"sort_mode"`
	PosterPath string `json:"poster_path,omitempty"`
	ItemCount  int    `json:"item_count"`
}

// Subtitle represents an external subtitle file linked to a media item.
type Subtitle struct {
	ID       int64  `json:"id"`
	MediaID  int64  `json:"media_id"`
	Language string `json:"language"`
	Label    string `json:"label"`
	FilePath string `json:"file_path"`
	Format   string `json:"format"`
	URL      string `json:"url,omitempty"`
}

// WatchProgress records playback resumption state and completion status.
type WatchProgress struct {
	MediaID     int64     `json:"media_id"`
	PositionSec float64   `json:"position_sec"`
	DurationSec float64   `json:"duration_sec"`
	IsCompleted bool      `json:"is_completed"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// MediaItem represents a video entry stored in SQLite with optional progress metadata.
type MediaItem struct {
	ID                 int64          `json:"id"`
	LibraryID          int64          `json:"library_id"`
	CollectionID       *int64         `json:"collection_id,omitempty"`
	CollectionName     string         `json:"collection_name,omitempty"`
	Title              string         `json:"title"`
	ReleaseYear        *int           `json:"release_year,omitempty"`
	ChronologicalOrder int            `json:"chronological_order"`
	SeasonNumber       *int           `json:"season_number,omitempty"`
	EpisodeNumber      *int           `json:"episode_number,omitempty"`
	FilePath           string         `json:"file_path"`
	FileSizeBytes      int64          `json:"file_size_bytes"`
	ContainerFormat    string         `json:"container_format"`
	VideoCodec         string         `json:"video_codec,omitempty"`
	AudioCodec         string         `json:"audio_codec,omitempty"`
	DurationSec        float64        `json:"duration_sec"`
	PosterURL          string         `json:"poster_url,omitempty"`
	BackdropURL        string         `json:"backdrop_url,omitempty"`
	Overview           string         `json:"overview,omitempty"`
	IsAvailable        bool           `json:"is_available"`
	AddedAt            time.Time      `json:"added_at"`
	Progress           *WatchProgress `json:"progress,omitempty"`
}

// HomePayload contains the curated sections rendered on the Home screen.
type HomePayload struct {
	ContinueWatching []MediaItem  `json:"continue_watching"`
	Collections      []Collection `json:"collections"`
	RecentlyAdded    []MediaItem  `json:"recently_added"`
}

// CollectionDetail contains collection metadata and its ordered media items.
type CollectionDetail struct {
	Collection Collection  `json:"collection"`
	Items      []MediaItem `json:"items"`
}

// MediaDetail contains complete playback data for a single media item.
type MediaDetail struct {
	Media       MediaItem   `json:"media"`
	StreamURL   string      `json:"stream_url"`
	NeedsRemux  bool        `json:"needs_remux"`
	Subtitles   []Subtitle  `json:"subtitles"`
	NextItem    *MediaItem  `json:"next_item,omitempty"`
	Related     []MediaItem `json:"related,omitempty"`
}

// OrderEntry defines a single media item's chronological index inside a collection.
type OrderEntry struct {
	MediaID            int64 `json:"media_id"`
	ChronologicalOrder int   `json:"chronological_order"`
}

// SearchResult aggregates media and collection search hits for the Command Palette.
type SearchResult struct {
	Media       []MediaItem  `json:"media"`
	Collections []Collection `json:"collections"`
}
