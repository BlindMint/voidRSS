package server

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"voidrss/internal/config"
	"voidrss/internal/feed"
	"voidrss/internal/store"
)

func TestProxyAuthenticationBoundary(t *testing.T) {
	repository, err := store.Open(filepath.Join(t.TempDir(), "voidrss.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { repository.Close() })
	cfg := config.Config{
		BaseURL: "https://voidrss.example", AuthMode: "proxy",
		AuthProxyHeader: "X-Authelia-User", AuthAllowedUser: "reader",
		FetchWorkers: 2, PerHostLimit: 1,
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := New(cfg, repository, feed.NewFetcher(cfg, repository, logger), "test", logger)

	health := httptest.NewRecorder()
	handler.ServeHTTP(health, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if health.Code != http.StatusOK {
		t.Fatalf("health endpoint returned %d", health.Code)
	}

	unauthorized := httptest.NewRecorder()
	handler.ServeHTTP(unauthorized, httptest.NewRequest(http.MethodGet, "/api/v1/bootstrap", nil))
	if unauthorized.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated API returned %d", unauthorized.Code)
	}

	authorizedRequest := httptest.NewRequest(http.MethodGet, "/api/v1/bootstrap", nil)
	authorizedRequest.Header.Set("X-Authelia-User", "reader")
	authorized := httptest.NewRecorder()
	handler.ServeHTTP(authorized, authorizedRequest)
	if authorized.Code != http.StatusOK {
		t.Fatalf("authenticated API returned %d: %s", authorized.Code, authorized.Body.String())
	}
}

func TestFrontendCacheHeaders(t *testing.T) {
	tests := []struct {
		path         string
		cacheControl string
		workerScope  string
	}{
		{"", "no-cache, must-revalidate", ""},
		{"index.html", "no-cache, must-revalidate", ""},
		{"sw.js", "no-cache, no-store, must-revalidate", "/"},
		{"assets/index-deadbeef.js", "public, max-age=31536000, immutable", ""},
		{"icon.svg", "private, max-age=3600", ""},
	}
	for _, test := range tests {
		t.Run(test.path, func(t *testing.T) {
			response := httptest.NewRecorder()
			setFrontendCacheHeaders(response, test.path)
			if actual := response.Header().Get("Cache-Control"); actual != test.cacheControl {
				t.Fatalf("Cache-Control = %q, want %q", actual, test.cacheControl)
			}
			if actual := response.Header().Get("Service-Worker-Allowed"); actual != test.workerScope {
				t.Fatalf("Service-Worker-Allowed = %q, want %q", actual, test.workerScope)
			}
		})
	}
}
