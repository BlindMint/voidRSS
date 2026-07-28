package server

import (
	"context"
	"database/sql"
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"voidrss/internal/config"
	"voidrss/internal/feed"
	"voidrss/internal/store"
)

//go:embed static/*
var staticFiles embed.FS

type Server struct {
	cfg     config.Config
	store   *store.Store
	fetcher *feed.Fetcher
	version string
	logger  *slog.Logger
}

func New(
	cfg config.Config,
	repository *store.Store,
	fetcher *feed.Fetcher,
	version string,
	logger *slog.Logger,
) http.Handler {
	if err := repository.FinishInterruptedRefreshes(context.Background()); err != nil {
		logger.Error("finish interrupted refresh operations", "error", err)
	}
	server := &Server{
		cfg: cfg, store: repository, fetcher: fetcher, version: version, logger: logger,
	}
	router := chi.NewRouter()
	router.Use(middleware.RequestID)
	router.Use(middleware.RealIP)
	router.Use(middleware.Recoverer)
	router.Use(server.securityHeaders)
	router.Use(server.accessLog)
	router.Get("/healthz", server.health)

	router.Group(func(protected chi.Router) {
		protected.Use(server.authenticate)
		protected.Route("/api/v1", server.apiRoutes)
		protected.Get("/background", server.getBackground)
		protected.Handle("/*", server.frontend())
	})
	return router
}

func (s *Server) apiRoutes(router chi.Router) {
	router.Use(middleware.AllowContentType("application/json", "multipart/form-data",
		"application/xml", "text/xml"))
	router.Get("/bootstrap", s.bootstrap)
	router.Get("/articles", s.listArticles)
	router.Get("/articles/{articleID}", s.getArticle)
	router.Patch("/articles/{articleID}", s.patchArticle)
	router.Post("/articles/{articleID}/extract", s.extractArticle)
	router.Post("/articles/mark-read", s.markRead)

	router.Get("/feeds", s.listFeeds)
	router.Post("/feeds", s.createFeed)
	router.Post("/web-feeds/preview", s.previewWebFeed)
	router.Patch("/feeds/{feedID}", s.patchFeed)
	router.Delete("/feeds/{feedID}", s.deleteFeed)
	router.Post("/feeds/bulk", s.bulkFeeds)
	router.Post("/feeds/{feedID}/refresh", s.refreshFeed)
	router.Get("/feeds/{feedID}/icon", s.feedIcon)
	router.Post("/refresh", s.startRefresh)
	router.Get("/refresh/active", s.activeRefresh)
	router.Get("/refresh/{operationID}", s.getRefresh)

	router.Get("/folders", s.listFolders)
	router.Post("/folders", s.createFolder)
	router.Patch("/folders/{folderID}", s.patchFolder)
	router.Delete("/folders/{folderID}", s.deleteFolder)
	router.Post("/folders/reorder", s.reorderFolders)

	router.Get("/labels", s.listLabels)
	router.Post("/labels", s.createLabel)
	router.Delete("/labels/{labelID}", s.deleteLabel)
	router.Get("/tags", s.listTagFacets)

	router.Put("/settings/{group}", s.putSetting)
	router.Get("/cleanup/preview", s.cleanupPreview)
	router.Post("/cleanup/run", s.runCleanup)

	router.Post("/background", s.putBackground)
	router.Delete("/background", s.deleteBackground)
	router.Get("/export/opml", s.exportOPML)
	router.Post("/import/opml", s.importOPML)
	router.Get("/export/archive", s.exportArchive)
	router.Post("/import/archive", s.importArchive)
}

func (s *Server) frontend() http.Handler {
	content, err := fs.Sub(staticFiles, "static")
	if err != nil {
		panic(err)
	}
	fileServer := http.FileServer(http.FS(content))
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		path := strings.TrimPrefix(request.URL.Path, "/")
		if path != "" {
			if _, err := fs.Stat(content, path); err == nil {
				setFrontendCacheHeaders(response, path)
				fileServer.ServeHTTP(response, request)
				return
			}
		}
		setFrontendCacheHeaders(response, "")
		request.URL.Path = "/"
		fileServer.ServeHTTP(response, request)
	})
}

func setFrontendCacheHeaders(response http.ResponseWriter, path string) {
	switch {
	case path == "" || path == "index.html":
		response.Header().Set("Cache-Control", "no-cache, must-revalidate")
	case path == "sw.js":
		response.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
		response.Header().Set("Service-Worker-Allowed", "/")
	case strings.HasPrefix(path, "assets/"):
		response.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	default:
		response.Header().Set("Cache-Control", "private, max-age=3600")
	}
}

func (s *Server) health(response http.ResponseWriter, request *http.Request) {
	stats, err := s.store.Stats(request.Context())
	if err != nil {
		writeError(response, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	writeJSON(response, http.StatusOK, map[string]any{
		"status": "ok", "version": s.version, "articles": stats.Articles,
	})
}

func (s *Server) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if s.cfg.AuthMode == "disabled" {
			next.ServeHTTP(response, request.WithContext(
				context.WithValue(request.Context(), viewerKey{}, "local"),
			))
			return
		}
		viewer := strings.TrimSpace(request.Header.Get(s.cfg.AuthProxyHeader))
		if viewer == "" || viewer != s.cfg.AuthAllowedUser {
			writeError(response, http.StatusUnauthorized, "authentication required")
			return
		}
		next.ServeHTTP(response, request.WithContext(
			context.WithValue(request.Context(), viewerKey{}, viewer),
		))
	})
}

func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		response.Header().Set("X-Content-Type-Options", "nosniff")
		response.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		response.Header().Set("X-Frame-Options", "DENY")
		response.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		response.Header().Set("Content-Security-Policy",
			"default-src 'self'; img-src 'self' data: https: http:; style-src 'self' 'unsafe-inline'; "+
				"script-src 'self'; connect-src 'self'; font-src 'self' data:; frame-ancestors 'none'")
		next.ServeHTTP(response, request)
	})
}

func (s *Server) accessLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		start := time.Now()
		next.ServeHTTP(response, request)
		if request.URL.Path != "/healthz" {
			s.logger.Info("request", "method", request.Method, "path", request.URL.Path,
				"duration_ms", time.Since(start).Milliseconds(),
				"request_id", middleware.GetReqID(request.Context()))
		}
	})
}

func (s *Server) requireSameOrigin(request *http.Request) error {
	if request.Method == http.MethodGet || request.Method == http.MethodHead ||
		request.Method == http.MethodOptions {
		return nil
	}
	origin := request.Header.Get("Origin")
	if origin == "" {
		return nil
	}
	parsed, err := url.Parse(origin)
	if err != nil {
		return errors.New("invalid request origin")
	}
	base, _ := url.Parse(s.cfg.BaseURL)
	if !strings.EqualFold(parsed.Host, base.Host) {
		return errors.New("cross-origin mutation rejected")
	}
	return nil
}

func (s *Server) decodeJSON(response http.ResponseWriter, request *http.Request, target any) bool {
	if err := s.requireSameOrigin(request); err != nil {
		writeError(response, http.StatusForbidden, err.Error())
		return false
	}
	request.Body = http.MaxBytesReader(response, request.Body, 1<<20)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeError(response, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return false
	}
	return true
}

func (s *Server) parseID(response http.ResponseWriter, request *http.Request, name string) (int64, bool) {
	value, err := strconv.ParseInt(chi.URLParam(request, name), 10, 64)
	if err != nil || value < 1 {
		writeError(response, http.StatusBadRequest, "invalid identifier")
		return 0, false
	}
	return value, true
}

func writeJSON(response http.ResponseWriter, status int, value any) {
	response.Header().Set("Content-Type", "application/json")
	response.WriteHeader(status)
	_ = json.NewEncoder(response).Encode(value)
}

func writeError(response http.ResponseWriter, status int, message string) {
	writeJSON(response, status, map[string]any{
		"error": map[string]any{"status": status, "message": message},
	})
}

func handleStoreError(response http.ResponseWriter, err error) {
	if errors.Is(err, sql.ErrNoRows) {
		writeError(response, http.StatusNotFound, "resource not found")
		return
	}
	message := err.Error()
	if strings.Contains(message, "UNIQUE constraint failed") {
		writeError(response, http.StatusConflict, "that item already exists")
		return
	}
	writeError(response, http.StatusBadRequest, message)
}

func encodeCursor(sortAt, id int64) string {
	raw := fmt.Sprintf("%d:%d", sortAt, id)
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

func decodeCursor(raw string) (int64, int64, error) {
	if raw == "" {
		return 0, 0, nil
	}
	decoded, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return 0, 0, errors.New("invalid cursor")
	}
	parts := strings.SplitN(string(decoded), ":", 2)
	if len(parts) != 2 {
		return 0, 0, errors.New("invalid cursor")
	}
	sortAt, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return 0, 0, errors.New("invalid cursor")
	}
	id, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return 0, 0, errors.New("invalid cursor")
	}
	return sortAt, id, nil
}

func parseQueryInt(request *http.Request, key string) int64 {
	value, _ := strconv.ParseInt(request.URL.Query().Get(key), 10, 64)
	return value
}

// parseQueryIntList accepts repeated keys (tagId=1&tagId=2) and comma-separated values.
func parseQueryIntList(request *http.Request, key string) []int64 {
	raw := request.URL.Query()[key]
	if len(raw) == 0 {
		return nil
	}
	result := make([]int64, 0, len(raw))
	for _, value := range raw {
		for _, part := range strings.Split(value, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			id, err := strconv.ParseInt(part, 10, 64)
			if err != nil || id <= 0 {
				continue
			}
			result = append(result, id)
		}
	}
	return result
}

func (s *Server) backgroundPaths() (string, string) {
	directory := filepath.Join(s.cfg.DataDir, "appearance")
	return filepath.Join(directory, "background"), filepath.Join(directory, "background.type")
}

func readContentType(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	value := strings.TrimSpace(string(data))
	if _, _, err := mime.ParseMediaType(value); err != nil {
		return ""
	}
	return value
}

type viewerKey struct{}
