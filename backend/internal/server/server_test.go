package server

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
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

func TestScopedOPMLIncludesChildFolders(t *testing.T) {
	parentID := int64(1)
	childID := int64(2)
	document, _, err := scopedOPML(
		[]store.Feed{
			{ID: 10, URL: "https://example.com/one.xml", Title: "One",
				FolderIDs: []int64{parentID}},
			{ID: 11, URL: "https://example.com/two.xml", Title: "Two",
				FolderIDs: []int64{childID}},
		},
		[]store.Folder{
			{ID: parentID, Name: "Parent"},
			{ID: childID, ParentID: &parentID, Name: "Child"},
		},
		"folder", parentID,
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(document.Body.Outlines) != 1 ||
		len(document.Body.Outlines[0].Outlines) != 2 {
		t.Fatalf("recursive folder export was incomplete: %#v", document.Body.Outlines)
	}
}

func TestVoidRSSArchiveRoundTrip(t *testing.T) {
	ctx := context.Background()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := config.Config{FetchWorkers: 1, PerHostLimit: 1}
	source, err := store.Open(filepath.Join(t.TempDir(), "source.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { source.Close() })
	subscription, err := source.CreateFeed(
		ctx, "https://example.com/feed.xml", "Example", nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	upsert, err := source.UpsertArticle(ctx, store.ArticleInput{
		FeedID: subscription.ID, ExternalID: "saved-one",
		URL: "https://example.com/one", Title: "Saved one",
		ContentHTML: "<p>Portable content</p>", PlainText: "Portable content",
		Summary: "Portable content", SortAt: 10, FetchedAt: 10, ContentHash: "one",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := source.SetArticleState(ctx, upsert.ID, "starred", true); err != nil {
		t.Fatal(err)
	}
	sourceServer := &Server{
		cfg: cfg, store: source, fetcher: feed.NewFetcher(cfg, source, logger),
		logger: logger,
	}
	exported := httptest.NewRecorder()
	sourceServer.exportArchive(
		exported,
		httptest.NewRequest(
			http.MethodGet,
			"/api/v1/export/archive?subscriptions=true&saved=true&content=true",
			nil,
		),
	)
	if exported.Code != http.StatusOK ||
		exported.Header().Get("Content-Type") != "application/zip" {
		t.Fatalf("archive export failed: %d %s", exported.Code, exported.Body.String())
	}

	destination, err := store.Open(filepath.Join(t.TempDir(), "destination.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { destination.Close() })
	destinationServer := &Server{
		cfg: cfg, store: destination,
		fetcher: feed.NewFetcher(cfg, destination, logger), logger: logger,
	}
	var form bytes.Buffer
	writer := multipart.NewWriter(&form)
	part, err := writer.CreateFormFile("archive", "voidrss.zip")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(exported.Body.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/api/v1/import/archive", &form)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	imported := httptest.NewRecorder()
	destinationServer.importArchive(imported, request)
	if imported.Code != http.StatusOK {
		t.Fatalf("archive import failed: %d %s", imported.Code, imported.Body.String())
	}
	restoredFeed, err := destination.FeedByURL(ctx, subscription.URL)
	if err != nil {
		t.Fatal(err)
	}
	articles, err := destination.ListArticles(ctx, store.ArticleQuery{
		FeedID: restoredFeed.ID, Status: "starred", Limit: 50,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(articles) != 1 || articles[0].Title != "Saved one" ||
		articles[0].StarredAt == nil || articles[0].ContentHTML == "" {
		t.Fatalf("archive did not restore the saved article: %#v", articles)
	}
}

func TestCreateFeedValidatesBeforeSaving(t *testing.T) {
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/website" {
			io.WriteString(w, `<link rel="alternate" type="application/rss+xml" href="/valid.xml">`)
			return
		}
		if r.URL.Path == "/valid.xml" {
			io.WriteString(w, `<?xml version="1.0"?><rss version="2.0"><channel><title>News</title><link>https://example.com</link><description>News</description></channel></rss>`)
			return
		}
		http.NotFound(w, r)
	}))
	defer source.Close()
	repository, err := store.Open(filepath.Join(t.TempDir(), "voidrss.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer repository.Close()
	cfg := config.Config{AuthMode: "disabled", AllowPrivateURLs: true, FetchWorkers: 1, PerHostLimit: 1}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := New(cfg, repository, feed.NewFetcher(cfg, repository, logger), "test", logger)
	for _, test := range []struct {
		path          string
		status, count int
	}{
		{"/invalid", http.StatusUnprocessableEntity, 0},
		{"/valid.xml", http.StatusCreated, 1},
		{"/valid.xml", http.StatusConflict, 1},
		{"/website", http.StatusConflict, 1},
	} {
		response := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "/api/v1/feeds", strings.NewReader(`{"url":"`+source.URL+test.path+`"}`))
		request.Header.Set("Content-Type", "application/json")
		handler.ServeHTTP(response, request)
		if response.Code != test.status {
			t.Fatalf("%s returned %d: %s", test.path, response.Code, response.Body.String())
		}
		feeds, err := repository.Feeds(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if len(feeds) != test.count {
			t.Fatalf("got %d saved feeds, want %d", len(feeds), test.count)
		}
		if test.status == http.StatusConflict && !strings.Contains(response.Body.String(), "existingFeed") {
			t.Fatal("missing existing subscription")
		}
	}
}
