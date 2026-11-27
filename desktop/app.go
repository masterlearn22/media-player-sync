package main

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"time"

	"cinevault/backend"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// App exposes Wails desktop bindings and manages the embedded CineVault media server lifecycle.
type App struct {
	ctx    context.Context
	engine *backend.Engine
}

// NewApp initializes a new desktop App controller.
func NewApp() *App {
	return &App{}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx

	dataDir := resolveAppDataDir()
	engine, err := backend.NewEngine(backend.Config{
		DataDir: dataDir,
		Host:    "0.0.0.0",
		Port:    8096,
	})
	if err != nil {
		log.Printf("desktop: failed to initialize backend engine: %v", err)
		return
	}

	if err := engine.StartAsync(ctx); err != nil {
		log.Printf("desktop: failed to start media server: %v", err)
		return
	}

	a.engine = engine
	health := engine.GetHealth()
	log.Printf("CineVault desktop server active on port %d (LAN: %v)", health.Port, health.URLs)
}

func (a *App) shutdown(ctx context.Context) {
	if a.engine == nil {
		return
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := a.engine.Shutdown(shutdownCtx); err != nil {
		log.Printf("desktop: backend shutdown warning: %v", err)
	}
}

// SelectMediaFolder opens a native OS directory picker dialog for adding a media library.
func (a *App) SelectMediaFolder() (string, error) {
	if a.ctx == nil {
		return "", nil
	}
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title:                "Select Media Folder",
		CanCreateDirectories: false,
	})
}

// GetServerInfo returns live LAN URLs, port, and FFmpeg availability from the embedded backend.
func (a *App) GetServerInfo() backend.HealthInfo {
	if a.engine == nil {
		return backend.HealthInfo{Status: "starting", Port: 8096}
	}
	return a.engine.GetHealth()
}

// WindowMinimize minimizes the desktop window.
func (a *App) WindowMinimize() {
	if a.ctx != nil {
		runtime.WindowMinimise(a.ctx)
	}
}

// WindowMaximize toggles maximize/restore on the desktop window.
func (a *App) WindowMaximize() {
	if a.ctx != nil {
		runtime.WindowToggleMaximise(a.ctx)
	}
}

// WindowClose closes the desktop application.
func (a *App) WindowClose() {
	if a.ctx != nil {
		runtime.Quit(a.ctx)
	}
}

// ToggleFullscreen toggles native Wails window fullscreen mode.
func (a *App) ToggleFullscreen() {
	if a.ctx == nil {
		return
	}
	if runtime.WindowIsFullscreen(a.ctx) {
		runtime.WindowUnfullscreen(a.ctx)
	} else {
		runtime.WindowFullscreen(a.ctx)
	}
}

func resolveAppDataDir() string {
	if cfgDir, err := os.UserConfigDir(); err == nil && cfgDir != "" {
		return filepath.Join(cfgDir, "CineVault", "data")
	}
	return filepath.Join(".", "data")
}
