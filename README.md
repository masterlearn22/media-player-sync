# CineVault

**Local Media Server & Cross-Platform Video Player** — stream your personal movie and series collection cleanly across **Windows Desktop** and **Android**, without cluttering your media folders.

[![Release](https://img.shields.io/github/v/release/masterlearn22/media-player-sync?label=Release&color=C5A46D)](https://github.com/masterlearn22/media-player-sync/releases)
![Platform](https://img.shields.io/badge/Platform-Windows%20%7C%20Android-242421)
![Stack](https://img.shields.io/badge/Stack-Go%20%E2%80%A2%20Wails%20v2%20%E2%80%A2%20React%20%E2%80%A2%20Capacitor-1A1A18)

---

## Why CineVault?

Most media servers write `.nfo`, `poster.jpg`, or metadata folders directly next to your video files. **CineVault treats your media directories as strictly read-only.**

All downloaded posters, FFmpeg-generated thumbnails, and SQLite metadata are stored centrally inside your user application data directory (`%AppData%\CineVault\data`), keeping your movie and series folders completely clean.

---

## Key Features

- **Zero-Clutter Media Scanning**
  - Fast recursive library scanning with FFprobe codec/duration inspection and file-snapshot caching to skip unchanged files.
  - Supports `.mp4`, `.mkv`, `.avi`, `.mov`, `.webm`, `.m4v`, `.ts`, `.m2ts` and external subtitles (`.srt`, `.vtt`, `.ass`).
- **Automatic Poster & Metadata Enrichment**
  - Zero-key online poster & synopsis lookup via **TVMaze** (series) and **IMDb** (movies).
  - Optional **TMDB API** (v3/v4) integration for high-resolution posters, backdrops, and collection metadata.
  - Automatic **FFmpeg** video frame thumbnail fallback when no online/local poster is found.
- **Chronological Ordering & Series Grouping**
  - **Natural Sorting** (`1, 2, 10` instead of `1, 10, 2`) and **Auto-Order** for numbered sagas (e.g., MCU Phases).
  - Automatic grouping of TV series episodes into a single card with a **Series Detail Modal** (season tabs, episode list, and quick resume).
- **Continue Watching & Watch Sync**
  - Resume playback where you left off, with quick one-click watch history removal.
  - Real-time **WebSocket Sync Rooms** for synchronized playback across devices.
- **Native Windows Integration**
  - Available as both **NSIS Installer** and **Portable `.exe`**.
  - Registers in **Start Menu**, **Desktop**, and Windows Explorer **"Open with"** menu—right-click any video file to play it directly in CineVault (single-instance aware).
- **Stream from Laptop to Android over Wi-Fi**
  - No need to copy large video files to your phone. CineVault Desktop runs an embedded media server on port `8096` so your Android device can stream directly over LAN.

---

## Download & Installation

Download the latest release from the [**Releases**](https://github.com/masterlearn22/media-player-sync/releases) page:

| Platform | Package | Description |
| :--- | :--- | :--- |
| **Windows (Installer)** | `CineVault-v*-windows-amd64-setup.exe` | Full Windows installer with Start Menu, Desktop shortcut, and "Open with" integration |
| **Windows (Portable)** | `CineVault-v*-windows-amd64-portable.exe` / `.zip` | Standalone executable—run anywhere without installation |
| **Android** | `CineVault-v*-android.apk` | Mobile client for streaming from your CineVault Desktop server over Wi-Fi |

---

## Streaming to Android (Quick Start)

1. Make sure your **Laptop** and **Android phone** are on the **same Wi-Fi network** (mobile hotspot also works).
2. Open **CineVault** on your Windows laptop and keep it running.
3. Open the **Connect** tab in CineVault Desktop to view your local server URL (e.g., `http://192.168.1.15:8096`).
4. Install and open **CineVault APK** on your Android phone.
5. Enter the laptop server URL on the **Connect** screen and tap **Connect**.

> **Note (Windows Firewall):** If your phone cannot reach the server, allow **CineVault** through Windows Defender Firewall on Private networks (port `8096`).

---

## Project Structure

```text
media-player/
├── backend/              # Go HTTP/WebSocket server, SQLite store, FFmpeg/FFprobe scanner & streamer
├── desktop/              # Wails v2 Windows desktop wrapper & NSIS installer config
├── frontend/             # Shared React + TypeScript + Tailwind UI & Capacitor Android project
├── scripts/              # PowerShell build, release, and Windows desktop install scripts
│   ├── build-exe.ps1     # Build Windows Portable + NSIS Setup
│   ├── build-apk.ps1     # Build versioned Android APK
│   ├── build-release.ps1 # Build all release artifacts + SHA256SUMS.txt
│   └── install-desktop.ps1 # Install locally with shortcuts & "Open with" registry entries
└── VERSION               # Single source of truth for release versioning
```

---

## Building from Source

### Prerequisites
- **Go** 1.23+
- **Node.js** 20+ & npm
- **Wails CLI** (`go install github.com/wailsapp/wails/v2/cmd/wails@latest`)
- **NSIS** (`makensis` on `PATH`, optional—for Windows Setup installer)
- **Android SDK / Gradle** (for building the Android APK)
- **FFmpeg & FFprobe** (optional on `PATH` for remuxing and thumbnail extraction)

### Run Backend Tests
```powershell
cd backend
go test -v ./...
```

### Build Windows Desktop (Portable & Setup)
```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\build-exe.ps1
```

### Install Locally (Shortcuts + "Open with" Integration)
```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\install-desktop.ps1
```

### Build Full Release (Windows + Android APK + Checksums)
```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\build-release.ps1
```
