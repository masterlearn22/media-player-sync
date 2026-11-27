package backend

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cinevault/backend/internal/database"
	ws "cinevault/backend/internal/sync"
	"github.com/gorilla/websocket"
)

func TestBackendEndToEndAPIAndWebSocket(t *testing.T) {
	tmp := t.TempDir()
	mediaDir := filepath.Join(tmp, "media")
	colDir := filepath.Join(mediaDir, "Dune Saga")
	if err := os.MkdirAll(colDir, 0o755); err != nil {
		t.Fatalf("mkdir media: %v", err)
	}

	movie1 := filepath.Join(colDir, "Dune.2021.mp4")
	movie2 := filepath.Join(colDir, "Dune.Part.Two.2024.mp4")
	_ = os.WriteFile(movie1, []byte("0123456789abcdefghij"), 0o644)
	_ = os.WriteFile(movie2, []byte("ABCDEFGHIJ0123456789"), 0o644)
	_ = os.WriteFile(filepath.Join(colDir, "Dune.2021.en.srt"), []byte("1\n00:00:00,100 --> 00:00:02,000\nArrakis\n"), 0o644)
	_ = os.WriteFile(filepath.Join(colDir, "poster.jpg"), []byte("fakejpeg"), 0o644)

	engine, err := NewEngine(Config{DataDir: filepath.Join(tmp, "data"), Port: 0})
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	defer engine.Store.Close()

	srv := httptest.NewServer(engine.Handler())
	defer srv.Close()

	lib, err := engine.Store.CreateLibrary("Movies", mediaDir, "movies")
	if err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}

	summary, err := engine.Scanner.ScanLibrary(context.Background(), lib.ID)
	if err != nil {
		t.Fatalf("ScanLibrary: %v", err)
	}
	if summary.Scanned != 2 || summary.Subtitles != 1 {
		t.Fatalf("unexpected scan summary: %+v", summary)
	}

	// Verify /api/home returns collections and recently_added.
	resp, err := http.Get(srv.URL + "/api/home")
	if err != nil {
		t.Fatalf("GET /api/home: %v", err)
	}
	var home database.HomePayload
	_ = json.NewDecoder(resp.Body).Decode(&home)
	resp.Body.Close()

	if len(home.RecentlyAdded) != 2 {
		t.Fatalf("recently_added = %d, want 2", len(home.RecentlyAdded))
	}
	if len(home.Collections) != 1 || home.Collections[0].Name != "Dune Saga" {
		t.Fatalf("unexpected collections: %+v", home.Collections)
	}

	// Verify Range streaming returns 206 Partial Content.
	mediaID := home.RecentlyAdded[0].ID
	rangeReq, _ := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/api/stream/%d?direct=1", srv.URL, mediaID), nil)
	rangeReq.Header.Set("Range", "bytes=0-4")
	rangeResp, err := http.DefaultClient.Do(rangeReq)
	if err != nil {
		t.Fatalf("stream request: %v", err)
	}
	rangeBody, _ := io.ReadAll(rangeResp.Body)
	rangeResp.Body.Close()
	if rangeResp.StatusCode != http.StatusPartialContent || len(rangeBody) != 5 {
		t.Fatalf("expected 206 with 5 bytes, got %d (%d bytes)", rangeResp.StatusCode, len(rangeBody))
	}

	// Verify /api/media/:id + subtitle VTT conversion.
	detailResp, err := http.Get(fmt.Sprintf("%s/api/media/%d", srv.URL, mediaID))
	if err != nil {
		t.Fatalf("GET /api/media: %v", err)
	}
	var detail database.MediaDetail
	_ = json.NewDecoder(detailResp.Body).Decode(&detail)
	detailResp.Body.Close()

	if len(detail.Subtitles) > 0 {
		subResp, err := http.Get(srv.URL + detail.Subtitles[0].URL)
		if err != nil {
			t.Fatalf("GET subtitle: %v", err)
		}
		subText, _ := io.ReadAll(subResp.Body)
		subResp.Body.Close()
		if !strings.HasPrefix(string(subText), "WEBVTT") {
			t.Fatalf("expected WEBVTT subtitle, got %q", string(subText))
		}
	}

	// Verify /api/progress auto-completes at >= 92%.
	progBody, _ := json.Marshal(map[string]any{
		"media_id":     mediaID,
		"position_sec": 95,
		"duration_sec": 100,
	})
	progResp, err := http.Post(srv.URL+"/api/progress", "application/json", bytes.NewReader(progBody))
	if err != nil {
		t.Fatalf("POST /api/progress: %v", err)
	}
	var prog database.WatchProgress
	_ = json.NewDecoder(progResp.Body).Decode(&prog)
	progResp.Body.Close()
	if !prog.IsCompleted {
		t.Fatalf("expected progress at 95/100 to be completed")
	}

	// Verify WebSocket /ws/sync Watch-Party broadcast between two peers.
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws/sync?room=ROOM-101&device="
	c1, _, err := websocket.DefaultDialer.Dial(wsURL+"desktop", nil)
	if err != nil {
		t.Fatalf("dial ws1: %v", err)
	}
	defer c1.Close()

	c2, _, err := websocket.DefaultDialer.Dial(wsURL+"mobile", nil)
	if err != nil {
		t.Fatalf("dial ws2: %v", err)
	}
	defer c2.Close()

	// Drain initial ROOM_INFO messages.
	_ = c2.SetReadDeadline(time.Now().Add(2 * time.Second))

	if err := c1.WriteJSON(ws.Message{
		Type:     "PLAY",
		MediaID:  mediaID,
		Position: 42.5,
	}); err != nil {
		t.Fatalf("write PLAY: %v", err)
	}

	foundPlay := false
	for i := 0; i < 5; i++ {
		var msg ws.Message
		if err := c2.ReadJSON(&msg); err != nil {
			break
		}
		if msg.Type == "PLAY" && msg.MediaID == mediaID && msg.Position == 42.5 {
			foundPlay = true
			break
		}
	}
	if !foundPlay {
		t.Fatalf("expected peer c2 to receive PLAY watch-party broadcast")
	}
}
