package streamer

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestServeDirectRange206(t *testing.T) {
	dir := t.TempDir()
	videoPath := filepath.Join(dir, "sample.mp4")
	payload := []byte("0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ")
	if err := os.WriteFile(videoPath, payload, 0o644); err != nil {
		t.Fatalf("write sample video: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/stream/1", nil)
	req.Header.Set("Range", "bytes=10-19")
	rec := httptest.NewRecorder()

	ServeDirectRange(rec, req, videoPath, "mp4")

	res := rec.Result()
	defer res.Body.Close()

	if res.StatusCode != http.StatusPartialContent {
		t.Fatalf("status = %d, want %d", res.StatusCode, http.StatusPartialContent)
	}
	if got := res.Header.Get("Content-Range"); got != "bytes 10-19/36" {
		t.Fatalf("Content-Range = %q, want %q", got, "bytes 10-19/36")
	}
	if got := res.Header.Get("Content-Type"); got != "video/mp4" {
		t.Fatalf("Content-Type = %q, want video/mp4", got)
	}
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if string(body) != "ABCDEFGHIJ" {
		t.Fatalf("body = %q, want %q", string(body), "ABCDEFGHIJ")
	}
}

func TestConvertSRTToWebVTT(t *testing.T) {
	srt := "\xEF\xBB\xBF1\r\n00:00:01,250 --> 00:00:04,500\r\nHello CineVault!\r\n\r\n2\r\n00:01:05,000 --> 00:01:08,125\r\nSecond cue\r\n"
	vtt := string(ConvertSRTToWebVTT([]byte(srt)))

	if !strings.HasPrefix(vtt, "WEBVTT\n\n") {
		t.Fatalf("missing WEBVTT header: %q", vtt)
	}
	if strings.Contains(vtt, ",") {
		t.Fatalf("unexpected comma in converted VTT timestamps: %q", vtt)
	}
	if !strings.Contains(vtt, "00:00:01.250 --> 00:00:04.500") {
		t.Fatalf("missing converted first timestamp: %q", vtt)
	}
	if !strings.Contains(vtt, "00:01:05.000 --> 00:01:08.125") {
		t.Fatalf("missing converted second timestamp: %q", vtt)
	}
}

func TestServeSubtitleVTTFromSRT(t *testing.T) {
	dir := t.TempDir()
	subPath := filepath.Join(dir, "movie.en.srt")
	if err := os.WriteFile(subPath, []byte("1\n00:00:00,500 --> 00:00:02,000\nLine 1\n"), 0o644); err != nil {
		t.Fatalf("write srt: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/subtitles/1.vtt", nil)
	rec := httptest.NewRecorder()
	ServeSubtitleVTT(rec, req, subPath, "srt")

	res := rec.Result()
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", res.StatusCode)
	}
	if ct := res.Header.Get("Content-Type"); !strings.Contains(ct, "text/vtt") {
		t.Fatalf("Content-Type = %q, want text/vtt", ct)
	}
	body, _ := io.ReadAll(res.Body)
	if !strings.Contains(string(body), "00:00:00.500 --> 00:00:02.000") {
		t.Fatalf("unexpected body: %q", string(body))
	}
}
