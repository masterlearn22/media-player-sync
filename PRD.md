# PRODUCT REQUIREMENTS DOCUMENT (PRD)
**Project Name:** CineVault (Local Media Server & Cross-Platform Video Player)
**Target Deliverables:** 
1. Windows Desktop Application (`CineVault.exe` via Wails v2: Go + React)
2. Android Mobile Application (`CineVault.apk` via Capacitor + React)

---

## 1. SYSTEM ARCHITECTURE & MONOREPO STRUCTURE

Build a unified monorepo where a single React + TypeScript frontend powers both the Windows `.exe` desktop client and the Android `.apk` mobile client, backed by a high-performance Go media server embedded inside the desktop app.

```text
cinevault/
├── backend/                  # Go Core Media Server, Scanner, SQLite, Streamer, WS Hub
│   ├── cmd/server/           # Standalone CLI server entry point (optional headless mode)
│   ├── internal/
│   │   ├── database/         # SQLite connection (modernc.org/sqlite - pure Go, no CGO) & migrations
│   │   ├── scanner/          # Recursive folder watcher, filename regex parser, metadata extractor
│   │   ├── streamer/         # HTTP Range streaming & on-the-fly FFmpeg remuxing/subtitle converter
│   │   └── sync/             # WebSocket hub for Watch-Party & Mobile Remote Control
│   └── go.mod
├── desktop/                  # Wails v2 wrapper embedding `backend/` + `frontend/dist` -> .exe
│   ├── main.go
│   ├── app.go                # Wails JS-to-Go bindings (native folder picker, window controls)
│   └── wails.json
├── frontend/                 # Shared React 18 + Vite + TypeScript + Tailwind CSS UI
│   ├── src/
│   │   ├── components/       # Reusable UI (MediaCard, VideoPlayer, CollectionRow, CommandPalette)
│   │   ├── hooks/            # Platform detector (Wails vs Capacitor vs Web), keyboard shortcuts, WS sync
│   │   ├── pages/            # Home, Library, CollectionDetail, Player, Settings, ServerConnect
│   │   ├── services/         # Unified API client (switches between localhost and LAN IP)
│   │   └── types/
│   ├── android/              # Capacitor Android native project -> .apk
│   ├── capacitor.config.ts
│   └── package.json
└── scripts/
    ├── build-exe.ps1         # Automated Wails Windows .exe build script
    └── build-apk.ps1         # Automated Vite + Capacitor Gradle CLI .apk build script
```

### Dual-Device Ecosystem Flow

1. **Desktop Mode (`.exe`):** Runs Wails with the embedded Go backend. It scans local/external SSD directories, stores metadata in SQLite, plays videos locally, and simultaneously exposes an HTTP/WebSocket API on `0.0.0.0:8096` across the local network (LAN / Tailscale).
2. **Mobile Mode (`.apk`):** Runs the same React UI wrapped in Capacitor. On launch, the user can either:
   * **Connect to Desktop Server:** Enter/scan the laptop's LAN IP (`http://192.168.x.x:8096`) to stream movies directly from the laptop's SSD without copying files, or use the phone as a wireless remote control.
   * **Offline Local Mode:** Pick and play video files stored directly on the Android device's internal storage.

---

## 2. DATABASE SCHEMA (SQLITE)

Use `modernc.org/sqlite` (pure Go driver without CGO/GCC dependency so `.exe` compiles cleanly on Windows). Enable `PRAGMA journal_mode=WAL;` and `PRAGMA foreign_keys=ON;`.

```sql
CREATE TABLE IF NOT EXISTS libraries (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL,
    folder_path TEXT NOT NULL UNIQUE,
    media_type TEXT CHECK(media_type IN ('movies', 'series', 'mixed')) DEFAULT 'mixed',
    last_scanned_at DATETIME
);

CREATE TABLE IF NOT EXISTS collections (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL UNIQUE,          -- e.g., "Marvel Cinematic Universe", "Dune"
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
    container_format TEXT,              -- mp4, mkv, avi, webm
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
```

---

## 3. BACKEND SPECIFICATIONS (GO)

### 3.1 Smart Media Scanner & Metadata Parser

* Recursively scan registered directories for `.mp4`, `.mkv`, `.avi`, `.mov`, and `.webm`.
* Parse filenames using regex patterns:
  * Movies: `^(?P<title>.+?)[\.\s\(]+(?P<year>(?:19|20)\d{2})[\.\s\)]*`
  * Series: `^(?P<title>.+?)[\.\s]+S(?P<season>\d{1,2})E(?P<episode>\d{1,2})`
* Automatically detect external subtitle files (`.srt`, `.vtt`) in the same folder matching the video filename prefix and register them in `subtitles`.
* Support optional offline-first metadata enrichment: if a local `poster.jpg` or `<filename>.jpg` exists in the folder, serve it locally; optionally allow fetching poster/synopsis from TMDB API (if API key is configured in Settings) and cache images locally in `./data/cache/posters/` so the UI remains 100% offline-capable afterward.
* Gracefully handle disconnected external drives: mark missing paths temporarily without wiping `watch_progress`.

### 3.2 Streaming & Transcoding Engine (`/api/stream/:id`)

* **Direct Play (HTTP Range Streaming):** For `.mp4` and `.webm` files, use Go's `http.ServeContent` to support `206 Partial Content` byte-range requests for instant seeking/scrubbing on multi-gigabyte files.
* **On-the-Fly Remuxing for `.mkv`:** Check `exec.LookPath("ffmpeg")`. When streaming `.mkv` or files with AC3/DTS audio that WebView cannot decode natively, pipe FFmpeg output directly to the HTTP response without re-encoding video:
  `ffmpeg -ss <start_sec> -i <file_path> -c:v copy -c:a aac -b:a 192k -movflags frag_keyframe+empty_moov -f mp4 pipe:1`
* **Subtitle Endpoint (`/api/subtitles/:subId.vtt`):** If the subtitle file is `.srt`, convert timestamps (`00:00:00,000` -> `00:00:00.000`) and prepend `WEBVTT\n\n` dynamically on the fly so HTML5 `<track>` renders it natively.

### 3.3 Real-Time Sync & Remote Control (`/ws/sync`)

Implement a lightweight Gorilla/nhooyr WebSocket hub supporting room codes (e.g., `ROOM-101`):

* **Watch-Party Mode:** Broadcasts `PLAY`, `PAUSE`, `SEEK (timestamp)`, and `CHANGE_MEDIA` events across connected desktop and mobile clients so two devices stay synchronized within <200ms.
* **Wireless Remote Mode:** Allows the `.apk` mobile client to act as a remote control (Play/Pause, Seek +/-10s, Volume, Toggle Subtitle) for the active desktop `.exe` player.

### 3.4 REST API Endpoints

* `GET /api/health` — Returns server status, LAN IP addresses, port, and FFmpeg availability.
* `GET /api/libraries` | `POST /api/libraries` | `POST /api/libraries/:id/scan`
* `GET /api/home` — Returns `continue_watching`, `collections`, and `recently_added`.
* `GET /api/collections/:id` — Returns items ordered by `chronological_order` or `release_year`.
* `PATCH /api/collections/:id/order` — Allows custom chronological reordering of franchise movies.
* `GET /api/media/:id` — Full media details, stream URL, and subtitle tracks.
* `POST /api/progress` — Upserts `position_sec` and auto-marks `is_completed = true` at >=92% progress.

---

## 4. FRONTEND & UI/UX SPECIFICATIONS (REACT + TAILWIND)

### 4.1 Strict Visual Design System

* **Theme:** Minimalist, high-contrast dark cinema aesthetic.
* **Color Palette:**
  * Primary Background: `#111110` (Matte Carbon)
  * Elevated Card / Surface: `#1A1A18`
  * Hover / Active Surface: `#242421`
  * Subtle Borders: `#2A2A27`
  * Primary Text: `#F5F5F3`
  * Secondary / Muted Text: `#9E9E98`
  * Primary Accent: `#C5A46D` (Warm Gold — strictly for active progress bars, primary Play buttons, and active focus rings)
* **Visual Constraints:** NO neon colors, NO glowing shadows, NO heavy backdrop-blur glassmorphism, NO distracting animations. Use crisp `1px solid #2A2A27` borders and clean elevation shadows.

### 4.2 Keyboard-First Desktop UX (No-Mouse Friendly)

* Full keyboard navigation across all screens:
  * `Ctrl + K` or `/`: Open instant Command Palette search modal (search movies, collections, or jump to episode).
  * `Arrow Keys`: Navigate poster cards and focus states with a crisp `#C5A46D` outline.
  * `Enter`: Open details or resume playback.
  * **In-Player Shortcuts:** `Space` (Play/Pause), `ArrowLeft` / `ArrowRight` (-10s / +10s), `ArrowUp` / `ArrowDown` (Volume +/-5%), `F` (Fullscreen), `M` (Mute), `C` (Cycle Subtitles), `Esc` (Exit player & save progress).

### 4.3 Core Screens & Components

1. **Home Dashboard:**
   * **Continue Watching Row:** Horizontal scroll cards with `#C5A46D` bottom progress bar and remaining minutes badge.
   * **Franchise Collections Row:** Grouped sagas (e.g., MCU) with item count badge.
   * **Recently Added Grid:** Clean 2:3 aspect-ratio poster cards.
2. **Collection Detail View:**
   * Toggle button between **Release Order** and **Chronological Order** (with drag-and-drop or up/down index ordering).
3. **Custom HTML5 Video Player:**
   * Auto-hiding overlay controls, subtitle track switcher, playback speed selector (`0.75x` to `2.0x`), auto-save progress every 5 seconds, and a **Watch-Party / Sync Room** button displaying the room code.
4. **Mobile Server Connect & Remote View (`.apk`):**
   * Clean connection screen to enter/save Desktop LAN IP (`192.168.x.x:8096`) with connection test indicator, plus a tab to switch between **Stream on Phone** and **Desktop Remote Control**.

---

## 5. BUILD & PACKAGING PIPELINE (`.exe` & `.apk`)

Generate working build scripts and configurations without requiring heavy IDEs like Android Studio GUI:

1. **Windows `.exe` (`scripts/build-exe.ps1`):**
   * Builds `frontend` (`npm run build`), embeds `dist/` into `desktop/`, and executes `wails build -clean -platform windows/amd64` to output `desktop/build/bin/CineVault.exe`.
2. **Android `.apk` (`scripts/build-apk.ps1`):**
   * Configures Capacitor (`appId: "com.cinevault.player"`, `appName: "CineVault"`), sets `android:usesCleartextTraffic="true"` in `AndroidManifest.xml` (required for local LAN HTTP streaming `http://192.168.x.x:8096`), builds `frontend`, runs `npx cap sync android`, and compiles the APK via CLI (`./gradlew assembleDebug`) outputting `CineVault-debug.apk`.

---

## 6. EXECUTION PHASES FOR ANTIGRAVITY

Execute the build systematically in the following order and verify compilation at each step:

* **Phase 1 (Backend & DB):** Initialize `backend/` Go module, SQLite schema with `modernc.org/sqlite`, recursive media scanner, `.srt`->`.vtt` converter, HTTP Range streamer, and `/ws/sync` WebSocket hub. Write unit tests for the filename parser and range streaming.
* **Phase 2 (Shared React UI):** Initialize `frontend/` with Vite + React + TypeScript + Tailwind CSS implementing the `#111110` / `#C5A46D` design system, keyboard navigation, Home/Collection views, Custom Video Player, and Server Connect screen.
* **Phase 3 (Desktop `.exe` Integration):** Wire `desktop/` Wails v2 application to start the Go server on launch, expose native folder selection dialog, and verify `wails build` produces `CineVault.exe`.
* **Phase 4 (Mobile `.apk` Integration):** Initialize Capacitor Android in `frontend/`, configure cleartext LAN traffic and local storage permissions, create `build-apk.ps1`, and verify Gradle CLI builds `CineVault-debug.apk`.
