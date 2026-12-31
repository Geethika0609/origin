package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Geethika0609/origin/internal/logging"
	"github.com/Geethika0609/origin/internal/server"
)

const (
	serviceName     = "origin"
	defaultPort     = "8000"
	defaultMediaDir = "./media"
)

func envOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	logger, level, err := logging.New(os.Stdout, os.Getenv("LOG_LEVEL"))
	if err != nil {
		fallback := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelError}))
		fallback.Error("startup failed", "service", serviceName, "error", err.Error())
		os.Exit(1)
	}
	slog.SetDefault(logger)

	port := envOrDefault("PORT", defaultPort)
	mediaDir := envOrDefault("MEDIA_DIR", defaultMediaDir)

	videoCount, err := server.CountVideos(mediaDir)
	if err != nil {
		logger.Error("startup failed", "service", serviceName, "media_dir", mediaDir, "error", err.Error())
		os.Exit(1)
	}

	originSrv, err := server.New(mediaDir, logger)
	if err != nil {
		logger.Error("startup failed", "service", serviceName, "media_dir", mediaDir, "error", err.Error())
		os.Exit(1)
	}

	httpServer := &http.Server{
		Addr:              ":" + port,
		Handler:           logging.RequestLogger(logger, originSrv),
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	logger.Info("starting origin server",
		"service", serviceName,
		"port", port,
		"media_dir", mediaDir,
		"log_level", level.String(),
		"videos_found", videoCount,
	)

	errCh := make(chan error, 1)
	go func() {
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		if err != nil {
			logger.Error("server exited with error", "service", serviceName, "error", err.Error())
			os.Exit(1)
		}
	case <-ctx.Done():
		logger.Info("shutting down gracefully", "service", serviceName)
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := httpServer.Shutdown(shutdownCtx); err != nil {
			logger.Error("graceful shutdown failed", "service", serviceName, "error", err.Error())
			os.Exit(1)
		}
		logger.Info("shutdown complete", "service", serviceName)
	}
}
