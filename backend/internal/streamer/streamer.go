package streamer

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"cinevault/backend/internal/procutil"
)

var (
	srtTimeRegex = regexp.MustCompile(`(\d{1,2}:\d{2}:\d{2}),(\d{3})`)
	assTagRegex  = regexp.MustCompile(`\{[^}]*\}`)
)

// HasFFmpeg reports whether ffmpeg and ffprobe executables exist on PATH.
func HasFFmpeg() (ffmpegOK, ffprobeOK bool) {
	_, err1 := exec.LookPath("ffmpeg")
	_, err2 := exec.LookPath("ffprobe")
	return err1 == nil, err2 == nil
}

// NeedsRemux returns true when container or audio codec requires FFmpeg remuxing for WebView/HTML5 playback.
func NeedsRemux(container, audioCodec string) bool {
	c := strings.ToLower(strings.TrimSpace(container))
	a := strings.ToLower(strings.TrimSpace(audioCodec))

	switch c {
	case "mkv", "avi":
		return true
	}

	switch a {
	case "ac3", "eac3", "dts", "dca", "truehd", "mlp":
		return true
	}
	return false
}

// ServeDirectRange streams a media file directly using Go's http.ServeContent (206 Partial Content).
func ServeDirectRange(w http.ResponseWriter, r *http.Request, filePath, container string) {
	f, err := os.Open(filePath)
	if err != nil {
		if os.IsNotExist(err) {
			http.Error(w, "media file not found", http.StatusNotFound)
			return
		}
		http.Error(w, "failed to open media file", http.StatusInternalServerError)
		return
	}
	defer f.Close()

	stat, err := f.Stat()
	if err != nil {
		http.Error(w, "failed to stat media file", http.StatusInternalServerError)
		return
	}

	if mimeType := mimeTypeForContainer(container, filePath); mimeType != "" {
		w.Header().Set("Content-Type", mimeType)
	}
	w.Header().Set("Accept-Ranges", "bytes")
	http.ServeContent(w, r, filepath.Base(filePath), stat.ModTime(), f)
}

// ServeRemux pipes on-the-fly fragmented MP4 remuxed output from FFmpeg without re-encoding video.
func ServeRemux(w http.ResponseWriter, r *http.Request, filePath string, startSec float64) {
	ffmpegPath, err := exec.LookPath("ffmpeg")
	if err != nil {
		// Graceful fallback to direct streaming if ffmpeg is absent.
		ServeDirectRange(w, r, filePath, strings.TrimPrefix(strings.ToLower(filepath.Ext(filePath)), "."))
		return
	}

	if _, err := os.Stat(filePath); err != nil {
		http.Error(w, "media file not found", http.StatusNotFound)
		return
	}

	args := make([]string, 0, 16)
	if startSec > 0 {
		args = append(args, "-ss", fmt.Sprintf("%.3f", startSec))
	}
	args = append(args,
		"-i", filePath,
		"-c:v", "copy",
		"-c:a", "aac",
		"-b:a", "192k",
		"-movflags", "frag_keyframe+empty_moov",
		"-f", "mp4",
		"pipe:1",
	)

	cmd := exec.CommandContext(r.Context(), ffmpegPath, args...)
	procutil.HideWindow(cmd)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		http.Error(w, "failed to create ffmpeg pipe", http.StatusInternalServerError)
		return
	}
	var stderrBuf bytes.Buffer
	cmd.Stderr = &stderrBuf

	if err := cmd.Start(); err != nil {
		http.Error(w, "failed to start ffmpeg", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "video/mp4")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)

	_, _ = io.Copy(w, stdout)
	_ = cmd.Wait()
}

// ServeSubtitleVTT serves .vtt files directly or converts .srt/.ass files to WebVTT on the fly.
func ServeSubtitleVTT(w http.ResponseWriter, r *http.Request, filePath, format string) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		if os.IsNotExist(err) {
			http.Error(w, "subtitle file not found", http.StatusNotFound)
			return
		}
		http.Error(w, "failed to read subtitle file", http.StatusInternalServerError)
		return
	}

	var out []byte
	switch strings.ToLower(format) {
	case "vtt":
		out = normalizeVTT(data)
	case "ass":
		out = ConvertASSToWebVTT(data)
	default:
		out = ConvertSRTToWebVTT(data)
	}

	w.Header().Set("Content-Type", "text/vtt; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(out)
}

// ConvertSRTToWebVTT transforms SubRip (.srt) contents into valid WebVTT (.vtt).
func ConvertSRTToWebVTT(raw []byte) []byte {
	text := stripBOMAndNormalizeNewlines(string(raw))
	converted := srtTimeRegex.ReplaceAllString(text, "${1}.${2}")
	return []byte("WEBVTT\n\n" + strings.TrimLeft(converted, "\n"))
}

// ConvertASSToWebVTT extracts Dialogue events from SubStation Alpha (.ass) into WebVTT.
func ConvertASSToWebVTT(raw []byte) []byte {
	text := stripBOMAndNormalizeNewlines(string(raw))
	lines := strings.Split(text, "\n")

	var buf strings.Builder
	buf.WriteString("WEBVTT\n\n")

	for _, line := range lines {
		if !strings.HasPrefix(line, "Dialogue:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "Dialogue:"))
		// Standard ASS Dialogue has 10 comma-separated fields; text is field index 9+.
		parts := strings.SplitN(payload, ",", 10)
		if len(parts) < 10 {
			continue
		}
		start := formatASSTime(strings.TrimSpace(parts[1]))
		end := formatASSTime(strings.TrimSpace(parts[2]))
		body := assTagRegex.ReplaceAllString(parts[9], "")
		body = strings.ReplaceAll(body, `\N`, "\n")
		body = strings.ReplaceAll(body, `\n`, "\n")
		body = strings.TrimSpace(body)
		if start == "" || end == "" || body == "" {
			continue
		}
		buf.WriteString(start)
		buf.WriteString(" --> ")
		buf.WriteString(end)
		buf.WriteString("\n")
		buf.WriteString(body)
		buf.WriteString("\n\n")
	}

	return []byte(buf.String())
}

func normalizeVTT(raw []byte) []byte {
	text := stripBOMAndNormalizeNewlines(string(raw))
	if strings.HasPrefix(strings.TrimSpace(text), "WEBVTT") {
		return []byte(text)
	}
	return []byte("WEBVTT\n\n" + strings.TrimLeft(text, "\n"))
}

func stripBOMAndNormalizeNewlines(s string) string {
	s = strings.TrimPrefix(s, "\xEF\xBB\xBF")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return s
}

func formatASSTime(t string) string {
	// ASS time format: H:MM:SS.cc -> VTT HH:MM:SS.cc0
	dotParts := strings.SplitN(t, ".", 2)
	if len(dotParts) != 2 {
		return ""
	}
	hms := strings.Split(dotParts[0], ":")
	if len(hms) != 3 {
		return ""
	}
	h, err := strconv.Atoi(hms[0])
	if err != nil {
		return ""
	}
	cs := dotParts[1]
	if len(cs) == 2 {
		cs += "0"
	} else if len(cs) > 3 {
		cs = cs[:3]
	}
	return fmt.Sprintf("%02d:%s:%s.%s", h, hms[1], hms[2], cs)
}

func mimeTypeForContainer(container, filePath string) string {
	c := strings.ToLower(container)
	if c == "" {
		c = strings.TrimPrefix(strings.ToLower(filepath.Ext(filePath)), ".")
	}
	switch c {
	case "mp4", "m4v":
		return "video/mp4"
	case "webm":
		return "video/webm"
	case "mov":
		return "video/quicktime"
	case "mkv":
		return "video/x-matroska"
	case "avi":
		return "video/x-msvideo"
	default:
		return "application/octet-stream"
	}
}
