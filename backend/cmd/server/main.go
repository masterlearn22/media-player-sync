package main

import (
	"context"
	"flag"
	"log"
	"os/signal"
	"syscall"
	"time"

	"cinevault/backend"
)

func main() {
	dataDir := flag.String("data", "./data", "directory for SQLite database and cached posters")
	host := flag.String("host", "0.0.0.0", "HTTP/WebSocket bind address")
	port := flag.Int("port", 8096, "HTTP/WebSocket listen port")
	flag.Parse()

	engine, err := backend.NewEngine(backend.Config{
		DataDir: *dataDir,
		Host:    *host,
		Port:    *port,
	})
	if err != nil {
		log.Fatalf("failed to initialize CineVault backend: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	health := engine.GetHealth()
	log.Printf("CineVault backend listening on http://%s:%d (LAN: %v, ffmpeg=%v)",
		*host, *port, health.URLs, health.FFmpegAvailable)

	if err := engine.Start(ctx); err != nil {
		log.Fatalf("server stopped with error: %v", err)
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = engine.Shutdown(shutdownCtx)
}
