package backend

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"cinevault/backend/internal/database"
	"cinevault/backend/internal/scanner"
	"cinevault/backend/internal/streamer"
	ws "cinevault/backend/internal/sync"
)

// Config configures the CineVault media server engine.
type Config struct {
	DataDir string
	Host    string
	Port    int
}

// HealthInfo summarizes server availability, LAN URLs, and FFmpeg support.
type HealthInfo struct {
	Status           string   `json:"status"`
	Host             string   `json:"host"`
	Port             int      `json:"port"`
	LANIPs           []string `json:"lan_ips"`
	URLs             []string `json:"urls"`
	FFmpegAvailable  bool     `json:"ffmpeg_available"`
	FFprobeAvailable bool     `json:"ffprobe_available"`
}

// Engine encapsulates the SQLite store, media scanner, WebSocket hub, and HTTP server.
type Engine struct {
	Store          *database.Store
	Scanner        *scanner.Scanner
	Hub            *ws.Hub
	DataDir        string
	PosterCacheDir string
	Host           string
	Port           int

	httpServer *http.Server
	cancelFunc context.CancelFunc
}

// NewEngine initializes SQLite, scanner, and WebSocket hub using cfg.
func NewEngine(cfg Config) (*Engine, error) {
	if strings.TrimSpace(cfg.DataDir) == "" {
		cfg.DataDir = filepath.Join(".", "data")
	}
	if strings.TrimSpace(cfg.Host) == "" {
		cfg.Host = "0.0.0.0"
	}
	if cfg.Port <= 0 {
		cfg.Port = 8096
	}

	dbPath := filepath.Join(cfg.DataDir, "cinevault.db")
	posterCacheDir := filepath.Join(cfg.DataDir, "cache", "posters")
	if err := os.MkdirAll(posterCacheDir, 0o755); err != nil {
		return nil, fmt.Errorf("create poster cache dir: %w", err)
	}

	store, err := database.Open(dbPath)
	if err != nil {
		return nil, err
	}

	sc := scanner.New(store, posterCacheDir)
	hub := ws.NewHub()

	return &Engine{
		Store:          store,
		Scanner:        sc,
		Hub:            hub,
		DataDir:        cfg.DataDir,
		PosterCacheDir: posterCacheDir,
		Host:           cfg.Host,
		Port:           cfg.Port,
	}, nil
}

// Start launches the filesystem watcher and listens on Host:Port until Shutdown or ctx cancellation.
func (e *Engine) Start(ctx context.Context) error {
	runCtx, cancel := context.WithCancel(ctx)
	e.cancelFunc = cancel

	if err := e.Scanner.StartWatcher(runCtx); err != nil {
		log.Printf("backend: watcher disabled: %v", err)
	}

	addr := fmt.Sprintf("%s:%d", e.Host, e.Port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		cancel()
		return fmt.Errorf("listen %s: %w", addr, err)
	}

	e.httpServer = &http.Server{
		Handler:           e.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		<-runCtx.Done()
		shutdownCtx, sCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer sCancel()
		_ = e.httpServer.Shutdown(shutdownCtx)
	}()

	err = e.httpServer.Serve(ln)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

// StartAsync launches the media server in a background goroutine and verifies port binding.
func (e *Engine) StartAsync(ctx context.Context) error {
	runCtx, cancel := context.WithCancel(ctx)
	e.cancelFunc = cancel

	if err := e.Scanner.StartWatcher(runCtx); err != nil {
		log.Printf("backend: watcher disabled: %v", err)
	}

	addr := fmt.Sprintf("%s:%d", e.Host, e.Port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		cancel()
		return fmt.Errorf("listen %s: %w", addr, err)
	}

	e.httpServer = &http.Server{
		Handler:           e.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		if err := e.httpServer.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("backend http server error: %v", err)
		}
	}()

	return nil
}

// Shutdown gracefully stops the HTTP server, file watcher, and SQLite database.
func (e *Engine) Shutdown(ctx context.Context) error {
	if e.cancelFunc != nil {
		e.cancelFunc()
	}
	var err error
	if e.httpServer != nil {
		err = e.httpServer.Shutdown(ctx)
	}
	if e.Store != nil {
		if cErr := e.Store.Close(); cErr != nil && err == nil {
			err = cErr
		}
	}
	return err
}

// GetHealth returns current server capabilities and reachable LAN URLs.
func (e *Engine) GetHealth() HealthInfo {
	ffmpegOK, ffprobeOK := streamer.HasFFmpeg()
	ips := detectLANIPs()
	urls := make([]string, 0, len(ips))
	for _, ip := range ips {
		urls = append(urls, fmt.Sprintf("http://%s:%d", ip, e.Port))
	}
	return HealthInfo{
		Status:           "ok",
		Host:             e.Host,
		Port:             e.Port,
		LANIPs:           ips,
		URLs:             urls,
		FFmpegAvailable:  ffmpegOK,
		FFprobeAvailable: ffprobeOK,
	}
}

// Handler builds the CORS-enabled HTTP router for CineVault APIs, streaming, and WebSockets.
func (e *Engine) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", e.handleHealth)
	mux.HandleFunc("GET /api/libraries", e.handleListLibraries)
	mux.HandleFunc("POST /api/libraries", e.handleCreateLibrary)
	mux.HandleFunc("DELETE /api/libraries/{id}", e.handleDeleteLibrary)
	mux.HandleFunc("POST /api/libraries/{id}/scan", e.handleScanLibrary)
	mux.HandleFunc("POST /api/scan", e.handleScanAll)

	mux.HandleFunc("GET /api/home", e.handleHome)
	mux.HandleFunc("GET /api/media", e.handleListMedia)
	mux.HandleFunc("GET /api/media/{id}", e.handleGetMedia)
	mux.HandleFunc("GET /api/media/{id}/poster", e.handleMediaPoster)
	mux.HandleFunc("GET /api/media/{id}/backdrop", e.handleMediaBackdrop)
	mux.HandleFunc("POST /api/media/{id}/enrich", e.handleEnrichMedia)

	mux.HandleFunc("GET /api/collections", e.handleListCollections)
	mux.HandleFunc("POST /api/collections", e.handleCreateCollection)
	mux.HandleFunc("GET /api/collections/{id}", e.handleGetCollection)
	mux.HandleFunc("PATCH /api/collections/{id}/order", e.handleOrderCollection)
	mux.HandleFunc("POST /api/collections/{id}/auto-order", e.handleAutoOrderCollection)
	mux.HandleFunc("PATCH /api/collections/{id}/media", e.handleAssignCollectionMedia)

	mux.HandleFunc("POST /api/progress", e.handleUpsertProgress)
	mux.HandleFunc("DELETE /api/progress/{mediaId}", e.handleDeleteProgress)
	mux.HandleFunc("POST /api/open-file", e.handleOpenFile)
	mux.HandleFunc("GET /api/search", e.handleSearch)
	mux.HandleFunc("GET /api/settings", e.handleGetSettings)
	mux.HandleFunc("PUT /api/settings", e.handlePutSettings)

	mux.HandleFunc("GET /api/posters/{name}", e.handleCachedPoster)
	mux.HandleFunc("GET /api/stream/{id}", e.handleStreamMedia)
	mux.HandleFunc("GET /api/subtitles/{file}", e.handleSubtitleVTT)

	mux.HandleFunc("GET /api/sync/rooms", e.handleSyncRooms)
	mux.HandleFunc("GET /ws/sync", e.Hub.ServeWS)

	return withCORS(mux)
}

func (e *Engine) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, e.GetHealth())
}

func (e *Engine) handleListLibraries(w http.ResponseWriter, r *http.Request) {
	libs, err := e.Store.ListLibraries()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, libs)
}

func (e *Engine) handleCreateLibrary(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name       string `json:"name"`
		FolderPath string `json:"folder_path"`
		MediaType  string `json:"media_type"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json payload")
		return
	}

	folderPath := filepath.Clean(strings.TrimSpace(body.FolderPath))
	if folderPath == "" || folderPath == "." {
		writeError(w, http.StatusBadRequest, "folder_path is required")
		return
	}
	name := strings.TrimSpace(body.Name)
	if name == "" {
		name = filepath.Base(folderPath)
	}

	lib, err := e.Store.CreateLibrary(name, folderPath, body.MediaType)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	_ = e.Scanner.RefreshWatches()
	go func(id int64) {
		_, _ = e.Scanner.ScanLibrary(context.Background(), id)
	}(lib.ID)

	writeJSON(w, http.StatusCreated, lib)
}

func (e *Engine) handleDeleteLibrary(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r.PathValue("id"))
	if !ok {
		return
	}
	if err := e.Store.DeleteLibrary(id); err != nil {
		if errors.Is(err, database.ErrNotFound) {
			writeError(w, http.StatusNotFound, "library not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

func (e *Engine) handleScanLibrary(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r.PathValue("id"))
	if !ok {
		return
	}
	summary, err := e.Scanner.ScanLibrary(r.Context(), id)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			writeError(w, http.StatusNotFound, "library not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, summary)
}

func (e *Engine) handleScanAll(w http.ResponseWriter, r *http.Request) {
	summaries, err := e.Scanner.ScanAll(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, summaries)
}

func (e *Engine) handleHome(w http.ResponseWriter, r *http.Request) {
	payload, err := e.Store.GetHome()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, payload)
}

func (e *Engine) handleListMedia(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var libID int64
	if raw := q.Get("library_id"); raw != "" {
		parsed, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid library_id")
			return
		}
		libID = parsed
	}
	includeUnavailable := q.Get("include_unavailable") == "1" || q.Get("include_unavailable") == "true"
	items, err := e.Store.ListMedia(libID, q.Get("type"), q.Get("q"), includeUnavailable)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (e *Engine) handleGetMedia(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r.PathValue("id"))
	if !ok {
		return
	}
	item, err := e.Store.GetMediaByID(id)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			writeError(w, http.StatusNotFound, "media item not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	subs, err := e.Store.ListSubtitlesByMedia(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	ffmpegOK, _ := streamer.HasFFmpeg()
	needsRemux := ffmpegOK && streamer.NeedsRemux(item.ContainerFormat, item.AudioCodec)

	var nextItem *database.MediaItem
	var related []database.MediaItem
	if item.CollectionID != nil {
		if colDetail, err := e.Store.GetCollectionDetail(*item.CollectionID, ""); err == nil {
			related = colDetail.Items
			for i, candidate := range colDetail.Items {
				if candidate.ID == item.ID && i+1 < len(colDetail.Items) {
					next := colDetail.Items[i+1]
					nextItem = &next
					break
				}
			}
		}
	}

	writeJSON(w, http.StatusOK, database.MediaDetail{
		Media:      item,
		StreamURL:  fmt.Sprintf("/api/stream/%d", item.ID),
		NeedsRemux: needsRemux,
		Subtitles:  subs,
		NextItem:   nextItem,
		Related:    related,
	})
}

func (e *Engine) handleMediaPoster(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r.PathValue("id"))
	if !ok {
		return
	}
	item, err := e.Store.GetMediaByID(id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if poster := scanner.FindLocalPosterFile(item.FilePath); poster != "" {
		http.ServeFile(w, r, poster)
		return
	}
	if strings.HasPrefix(item.PosterURL, "/api/posters/") {
		name := filepath.Base(strings.TrimPrefix(item.PosterURL, "/api/posters/"))
		http.ServeFile(w, r, filepath.Join(e.PosterCacheDir, name))
		return
	}
	http.NotFound(w, r)
}

func (e *Engine) handleMediaBackdrop(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r.PathValue("id"))
	if !ok {
		return
	}
	item, err := e.Store.GetMediaByID(id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if backdrop := scanner.FindLocalBackdropFile(item.FilePath); backdrop != "" {
		http.ServeFile(w, r, backdrop)
		return
	}
	if strings.HasPrefix(item.BackdropURL, "/api/posters/") {
		name := filepath.Base(strings.TrimPrefix(item.BackdropURL, "/api/posters/"))
		http.ServeFile(w, r, filepath.Join(e.PosterCacheDir, name))
		return
	}
	http.NotFound(w, r)
}

func (e *Engine) handleEnrichMedia(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r.PathValue("id"))
	if !ok {
		return
	}
	item, err := e.Store.GetMediaByID(id)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			writeError(w, http.StatusNotFound, "media item not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	apiKey, _ := e.Store.GetSetting("tmdb_api_key")
	if strings.TrimSpace(apiKey) == "" {
		writeError(w, http.StatusBadRequest, "tmdb_api_key is not configured in settings")
		return
	}
	meta, err := scanner.FetchTMDBMetadata(r.Context(), apiKey, e.PosterCacheDir, item.Title, item.ReleaseYear, item.SeasonNumber != nil)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	var colID *int64
	if meta.CollectionName != "" {
		if col, cErr := e.Store.GetOrCreateCollection(meta.CollectionName, meta.PosterURL); cErr == nil {
			colID = &col.ID
		}
	}
	if err := e.Store.UpdateMediaEnrichment(id, meta.PosterURL, meta.BackdropURL, meta.Overview, colID); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	updated, err := e.Store.GetMediaByID(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (e *Engine) handleListCollections(w http.ResponseWriter, r *http.Request) {
	cols, err := e.Store.ListCollections()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, cols)
}

func (e *Engine) handleCreateCollection(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name       string `json:"name"`
		PosterPath string `json:"poster_path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json payload")
		return
	}
	col, err := e.Store.GetOrCreateCollection(body.Name, body.PosterPath)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, col)
}

func (e *Engine) handleGetCollection(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r.PathValue("id"))
	if !ok {
		return
	}
	detail, err := e.Store.GetCollectionDetail(id, r.URL.Query().Get("sort"))
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			writeError(w, http.StatusNotFound, "collection not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (e *Engine) handleOrderCollection(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r.PathValue("id"))
	if !ok {
		return
	}
	var body struct {
		SortMode string                `json:"sort_mode"`
		Order    []database.OrderEntry `json:"order"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json payload")
		return
	}
	if err := e.Store.UpdateCollectionOrder(id, body.SortMode, body.Order); err != nil {
		if errors.Is(err, database.ErrNotFound) {
			writeError(w, http.StatusNotFound, "collection not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	detail, err := e.Store.GetCollectionDetail(id, body.SortMode)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (e *Engine) handleAutoOrderCollection(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r.PathValue("id"))
	if !ok {
		return
	}
	detail, err := e.Scanner.AutoOrderCollection(id)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			writeError(w, http.StatusNotFound, "collection not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (e *Engine) handleAssignCollectionMedia(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r.PathValue("id"))
	if !ok {
		return
	}
	var body struct {
		MediaID int64 `json:"media_id"`
		Remove  bool  `json:"remove"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json payload")
		return
	}
	var colID *int64
	if !body.Remove {
		colID = &id
	}
	if err := e.Store.AssignMediaToCollection(body.MediaID, colID); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (e *Engine) handleUpsertProgress(w http.ResponseWriter, r *http.Request) {
	var body struct {
		MediaID     int64   `json:"media_id"`
		PositionSec float64 `json:"position_sec"`
		DurationSec float64 `json:"duration_sec"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json payload")
		return
	}
	if body.MediaID <= 0 {
		writeError(w, http.StatusBadRequest, "media_id is required")
		return
	}
	progress, err := e.Store.UpsertWatchProgress(body.MediaID, body.PositionSec, body.DurationSec)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			writeError(w, http.StatusNotFound, "media item not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, progress)
}

func (e *Engine) handleDeleteProgress(w http.ResponseWriter, r *http.Request) {
	mediaID, ok := parseID(w, r.PathValue("mediaId"))
	if !ok {
		return
	}
	if err := e.Store.DeleteWatchProgress(mediaID); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

// handleOpenFile resolves a local file path to a media item ID.
// If the file is not yet in the library, it is scanned on-the-fly (probe only, no library).
// Response: {"media_id": N, "file_path": "..."} or {"error": "..."}.
func (e *Engine) handleOpenFile(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Path) == "" {
		writeError(w, http.StatusBadRequest, "path is required")
		return
	}
	filePath := filepath.Clean(req.Path)

	// 1. Check if already in library.
	item, err := e.Store.GetMediaByPath(filePath)
	if err == nil {
		writeJSON(w, http.StatusOK, map[string]interface{}{"media_id": item.ID, "file_path": filePath})
		return
	}

	// 2. File not in DB — prefer an existing library containing the file, else use "__openwith__".
	var targetLibID int64
	if libs, lErr := e.Store.ListLibraries(); lErr == nil {
		lowerPath := strings.ToLower(filePath)
		for _, lib := range libs {
			root := strings.ToLower(filepath.Clean(lib.FolderPath))
			if root != "" && strings.HasPrefix(lowerPath, root+string(filepath.Separator)) {
				targetLibID = lib.ID
				break
			}
		}
	}
	if targetLibID == 0 {
		lib, libErr := e.Store.GetLibraryByPath("__openwith__")
		if libErr != nil {
			lib, libErr = e.Store.CreateLibrary("Open With", "__openwith__", "movies")
			if libErr != nil {
				writeError(w, http.StatusInternalServerError, "cannot create open-with library: "+libErr.Error())
				return
			}
		}
		targetLibID = lib.ID
	}

	mediaID, scanErr := e.Scanner.ScanSingleFile(r.Context(), targetLibID, filePath, e.PosterCacheDir)
	if scanErr != nil {
		writeError(w, http.StatusInternalServerError, "scan error: "+scanErr.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"media_id": mediaID, "file_path": filePath})
}

func (e *Engine) handleSearch(w http.ResponseWriter, r *http.Request) {
	res, err := e.Store.Search(r.URL.Query().Get("q"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (e *Engine) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := e.Store.GetAllSettings()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

func (e *Engine) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	var body map[string]string
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json payload")
		return
	}
	for k, v := range body {
		if strings.TrimSpace(k) == "" {
			continue
		}
		if err := e.Store.SetSetting(k, v); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	settings, err := e.Store.GetAllSettings()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

func (e *Engine) handleCachedPoster(w http.ResponseWriter, r *http.Request) {
	name := filepath.Base(r.PathValue("name"))
	if name == "" || name == "." || name == ".." {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, filepath.Join(e.PosterCacheDir, name))
}

func (e *Engine) handleStreamMedia(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r.PathValue("id"))
	if !ok {
		return
	}
	item, err := e.Store.GetMediaByID(id)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			http.Error(w, "media item not found", http.StatusNotFound)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	q := r.URL.Query()
	forceRemux := q.Get("remux") == "1" || q.Get("remux") == "true"
	forceDirect := q.Get("direct") == "1" || q.Get("direct") == "true"
	ffmpegOK, _ := streamer.HasFFmpeg()

	if !forceDirect && ffmpegOK && (forceRemux || streamer.NeedsRemux(item.ContainerFormat, item.AudioCodec)) {
		var startSec float64
		if raw := q.Get("start"); raw != "" {
			startSec, _ = strconv.ParseFloat(raw, 64)
		}
		streamer.ServeRemux(w, r, item.FilePath, startSec)
		return
	}

	streamer.ServeDirectRange(w, r, item.FilePath, item.ContainerFormat)
}

func (e *Engine) handleSubtitleVTT(w http.ResponseWriter, r *http.Request) {
	rawFile := r.PathValue("file")
	idStr := strings.TrimSuffix(rawFile, ".vtt")
	subID, ok := parseID(w, idStr)
	if !ok {
		return
	}
	sub, err := e.Store.GetSubtitleByID(subID)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			http.Error(w, "subtitle not found", http.StatusNotFound)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	streamer.ServeSubtitleVTT(w, r, sub.FilePath, sub.Format)
}

func (e *Engine) handleSyncRooms(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, e.Hub.ListRooms())
}

func parseID(w http.ResponseWriter, raw string) (int64, bool) {
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "invalid numeric id")
		return 0, false
	}
	return id, true
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, Range")
		w.Header().Set("Access-Control-Expose-Headers", "Content-Range, Accept-Ranges, Content-Length")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func detectLANIPs() []string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}

	ips := make([]string, 0)
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			var ip net.IP
			switch v := addr.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			if ip == nil || ip.IsLoopback() {
				continue
			}
			v4 := ip.To4()
			if v4 == nil || v4.IsLinkLocalUnicast() {
				continue
			}
			ips = append(ips, v4.String())
		}
	}

	sort.Slice(ips, func(i, j int) bool {
		return ipPriority(ips[i]) < ipPriority(ips[j])
	})
	return ips
}

func ipPriority(ip string) int {
	switch {
	case strings.HasPrefix(ip, "192.168."):
		return 0
	case strings.HasPrefix(ip, "10."):
		return 1
	case strings.HasPrefix(ip, "100."):
		return 2
	case strings.HasPrefix(ip, "172."):
		return 3
	default:
		return 4
	}
}
