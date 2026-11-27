package database

import (
	"path/filepath"
	"testing"
)

func TestWatchProgressCompletionAndMissingDrivePreservation(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")
	store, err := Open(dbPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer store.Close()

	lib, err := store.CreateLibrary("Movies", `E:\Movies`, "movies")
	if err != nil {
		t.Fatalf("create library: %v", err)
	}

	year := 2021
	id, err := store.UpsertMediaItem(MediaItem{
		LibraryID:       lib.ID,
		Title:           "Dune",
		ReleaseYear:     &year,
		FilePath:        `E:\Movies\Dune.2021.mp4`,
		FileSizeBytes:   1024,
		ContainerFormat: "mp4",
		DurationSec:     1000,
	})
	if err != nil {
		t.Fatalf("upsert media: %v", err)
	}

	// Progress below 92% stays incomplete and appears in Continue Watching.
	p1, err := store.UpsertWatchProgress(id, 500, 1000)
	if err != nil {
		t.Fatalf("upsert progress 50%%: %v", err)
	}
	if p1.IsCompleted {
		t.Fatalf("expected incomplete at 50%%")
	}

	home, err := store.GetHome()
	if err != nil {
		t.Fatalf("get home: %v", err)
	}
	if len(home.ContinueWatching) != 1 {
		t.Fatalf("continue watching len = %d, want 1", len(home.ContinueWatching))
	}

	// Simulate disconnected external drive: unavailable hides item without wiping watch_progress.
	if err := store.MarkLibraryPathsAvailability(lib.ID, map[string]struct{}{}); err != nil {
		t.Fatalf("mark unavailable: %v", err)
	}
	homeDisconnected, err := store.GetHome()
	if err != nil {
		t.Fatalf("get home disconnected: %v", err)
	}
	if len(homeDisconnected.ContinueWatching) != 0 {
		t.Fatalf("expected 0 available continue watching while drive disconnected")
	}

	// Drive reconnects and re-scans -> watch_progress is intact!
	if _, err := store.UpsertMediaItem(MediaItem{
		LibraryID:       lib.ID,
		Title:           "Dune",
		ReleaseYear:     &year,
		FilePath:        `E:\Movies\Dune.2021.mp4`,
		FileSizeBytes:   1024,
		ContainerFormat: "mp4",
		DurationSec:     1000,
	}); err != nil {
		t.Fatalf("re-upsert media: %v", err)
	}
	restored, err := store.GetMediaByID(id)
	if err != nil {
		t.Fatalf("get restored media: %v", err)
	}
	if restored.Progress == nil || restored.Progress.PositionSec != 500 {
		t.Fatalf("expected preserved progress at 500s, got %+v", restored.Progress)
	}

	// Progress >= 92% marks completed and removes from Continue Watching.
	p2, err := store.UpsertWatchProgress(id, 920, 1000)
	if err != nil {
		t.Fatalf("upsert progress 92%%: %v", err)
	}
	if !p2.IsCompleted {
		t.Fatalf("expected completed at 92%%")
	}

	// DeleteWatchProgress clears history for that item cleanly.
	if err := store.DeleteWatchProgress(id); err != nil {
		t.Fatalf("delete watch progress: %v", err)
	}
	cleared, err := store.GetMediaByID(id)
	if err != nil {
		t.Fatalf("get cleared media: %v", err)
	}
	if cleared.Progress != nil {
		t.Fatalf("expected nil progress after delete, got %+v", cleared.Progress)
	}
}
