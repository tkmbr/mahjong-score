package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/tkmbr/mahjong-score/internal/repository/sqlite"
	"github.com/tkmbr/mahjong-score/internal/web"
)

func main() {
	databasePath := envOrDefault("DATABASE_PATH", "./data/mahjong-score-v2.db")
	if len(os.Args) > 1 {
		if len(os.Args) != 2 || os.Args[1] != "backup" {
			log.Fatal("usage: mahjong-score [backup]")
		}
		if err := backup(databasePath, os.Stdout); err != nil {
			log.Fatalf("backup database: %v", err)
		}
		return
	}

	location, err := time.LoadLocation(envOrDefault("TZ", "Asia/Tokyo"))
	if err != nil {
		log.Fatalf("load timezone: %v", err)
	}
	time.Local = location
	log.Printf("timezone=%s current_time=%s", location, time.Now().Format(time.RFC3339))
	addr := envOrDefault("ADDR", "127.0.0.1:8080")

	repository, err := sqlite.Open(databasePath)
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	defer repository.Close()

	server := &http.Server{
		Addr:              addr,
		Handler:           web.NewHandler(repository),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		log.Printf("mahjong-score listening on %s", addr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("serve: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		log.Printf("shutdown: %v", err)
	}
}

func backup(databasePath string, output io.Writer) error {
	if _, err := os.Stat(databasePath); err != nil {
		return err
	}
	repository, err := sqlite.Open(databasePath)
	if err != nil {
		return err
	}
	defer repository.Close()

	dir, err := os.MkdirTemp("", "mahjong-score-backup-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	destination := filepath.Join(dir, "snapshot.db")

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()
	if err := repository.Backup(ctx, destination); err != nil {
		return fmt.Errorf("create SQLite snapshot: %w", err)
	}
	snapshot, err := os.Open(destination)
	if err != nil {
		return err
	}
	defer snapshot.Close()
	_, err = io.Copy(output, snapshot)
	return err
}

func envOrDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
