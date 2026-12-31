package server

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/Geethika0609/origin/internal/stats"
)

// Server serves the origin HTTP API and media catalog from disk.
type Server struct {
	mediaDir    string
	absMediaDir string
	logger      *slog.Logger
	stats       *stats.Tracker
}

type countingResponseWriter struct {
	http.ResponseWriter
	status      int
	bytes       int64
	wroteHeader bool
}

func (cw *countingResponseWriter) WriteHeader(code int) {
	if cw.wroteHeader {
		return
	}
	cw.status = code
	cw.wroteHeader = true
	cw.ResponseWriter.WriteHeader(code)
}

func (cw *countingResponseWriter) Write(p []byte) (int, error) {
	if !cw.wroteHeader {
		cw.WriteHeader(http.StatusOK)
	}
	n, err := cw.ResponseWriter.Write(p)
	cw.bytes += int64(n)
	return n, err
}

func (cw *countingResponseWriter) Unwrap() http.ResponseWriter {
	return cw.ResponseWriter
}

// New creates a Server rooted at mediaDir. mediaDir must exist and be a directory.
func New(mediaDir string, logger *slog.Logger) (*Server, error) {
	if logger == nil {
		logger = slog.Default()
	}

	absDir, err := filepath.Abs(mediaDir)
	if err != nil {
		return nil, err
	}
	if _, err := CountVideos(absDir); err != nil {
		return nil, err
	}

	return &Server{
		mediaDir:    mediaDir,
		absMediaDir: absDir,
		logger:      logger,
		stats:       stats.New(AllowedBitrates),
	}, nil
}

// ServeHTTP dispatches requests after rejecting raw path traversal attempts.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Check both EscapedPath and raw RequestURI before any path normalization.
	if HasTraversal(r.URL.EscapedPath()) || HasTraversal(r.RequestURI) || HasTraversal(r.URL.Path) {
		s.writeError(w, r, http.StatusBadRequest, "path traversal attempt")
		return
	}

	if r.URL.Path == "/health" {
		s.handleHealth(w, r)
		return
	}

	if r.URL.Path == "/stats" {
		s.handleStats(w, r)
		return
	}

	if strings.HasPrefix(r.URL.Path, "/videos/") {
		s.handleMedia(w, r)
		return
	}

	s.writeError(w, r, http.StatusNotFound, "not found")
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		s.writeError(w, r, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"status":  "ok",
		"service": "origin",
	})
}

func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		s.writeError(w, r, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	writeJSON(w, http.StatusOK, s.stats.Snapshot())
}

func (s *Server) handleMedia(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		s.writeError(w, r, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	trimmed := strings.TrimPrefix(r.URL.Path, "/videos/")
	parts := strings.Split(trimmed, "/")
	if len(parts) != 3 {
		s.writeError(w, r, http.StatusBadRequest, "invalid video path format")
		return
	}

	videoID, bitrate, filename := parts[0], parts[1], parts[2]
	if !ValidateVideoID(videoID) {
		s.writeError(w, r, http.StatusBadRequest, "invalid video id")
		return
	}
	if !ValidateBitrate(bitrate) {
		s.writeError(w, r, http.StatusBadRequest, "invalid bitrate")
		return
	}

	contentType, err := ParseMediaFilename(filename)
	if err != nil {
		s.writeError(w, r, http.StatusBadRequest, err.Error())
		return
	}

	targetPath, err := SafeMediaPath(s.absMediaDir, videoID, bitrate, filename)
	if err != nil {
		s.writeError(w, r, http.StatusBadRequest, "path traversal attempt")
		return
	}

	file, err := os.Open(targetPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			s.writeError(w, r, http.StatusNotFound, "media file not found")
			return
		}
		s.logger.Error("failed to open media file", "path", r.URL.Path, "error", err.Error())
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal server error"})
		return
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		s.logger.Error("failed to stat media file", "path", r.URL.Path, "error", err.Error())
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal server error"})
		return
	}
	if info.IsDir() {
		s.writeError(w, r, http.StatusNotFound, "media file not found")
		return
	}

	w.Header().Set("Content-Type", contentType)
	cw := &countingResponseWriter{
		ResponseWriter: w,
		status:         http.StatusOK,
	}
	http.ServeContent(cw, r, info.Name(), info.ModTime(), file)
	if cw.status == http.StatusOK || cw.status == http.StatusPartialContent {
		s.stats.Record(bitrate, cw.bytes)
	}
}

func (s *Server) writeError(w http.ResponseWriter, r *http.Request, status int, reason string) {
	if status == http.StatusBadRequest || status == http.StatusNotFound {
		s.logger.Warn("request rejected",
			"method", r.Method,
			"path", r.URL.Path,
			"status", status,
			"reason", reason,
		)
	}
	writeJSON(w, status, map[string]string{"error": reason})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
