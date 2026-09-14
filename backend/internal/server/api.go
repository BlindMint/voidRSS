package server

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"voidrss/internal/store"
)

func (s *Server) bootstrap(response http.ResponseWriter, request *http.Request) {
	folders, err := s.store.Folders(request.Context())
	if err != nil {
		handleStoreError(response, err)
		return
	}
	feeds, err := s.store.Feeds(request.Context())
	if err != nil {
		handleStoreError(response, err)
		return
	}
	labels, err := s.store.Labels(request.Context())
	if err != nil {
		handleStoreError(response, err)
		return
	}
	sourceTags, err := s.store.SourceTags(request.Context())
	if err != nil {
		handleStoreError(response, err)
		return
	}
	settings, err := s.store.Settings(request.Context())
	if err != nil {
		handleStoreError(response, err)
		return
	}
	stats, err := s.store.Stats(request.Context())
	if err != nil {
		handleStoreError(response, err)
		return
	}
	viewer, _ := request.Context().Value(viewerKey{}).(string)
	writeJSON(response, http.StatusOK, store.Bootstrap{
		Folders: folders, Feeds: feeds, Labels: labels, SourceTags: sourceTags,
		Settings: settings, Stats: stats, Version: s.version,
		Viewer: map[string]string{"name": viewer},
	})
}

func (s *Server) listArticles(response http.ResponseWriter, request *http.Request) {
	beforeAt, beforeID, err := decodeCursor(request.URL.Query().Get("cursor"))
	if err != nil {
		writeError(response, http.StatusBadRequest, err.Error())
		return
	}
	limit, _ := strconv.Atoi(request.URL.Query().Get("limit"))
	if limit < 1 || limit > 200 {
		limit = 50
	}
	query := store.ArticleQuery{
		Status:   request.URL.Query().Get("status"),
		FeedID:   parseQueryInt(request, "feedId"),
		FolderID: parseQueryInt(request, "folderId"),
		LabelID:  parseQueryInt(request, "labelId"),
		TagIDs:   parseQueryIntList(request, "tagId"),
		TagMode:  request.URL.Query().Get("tagMode"),
		Search:   strings.TrimSpace(request.URL.Query().Get("q")),
		Sort:     request.URL.Query().Get("sort"),
		BeforeAt: beforeAt,
		BeforeID: beforeID,
		Limit:    limit,
	}
	articles, err := s.store.ListArticles(request.Context(), query)
	if err != nil {
		handleStoreError(response, err)
		return
	}
	page := store.ArticlePage{Articles: articles}
	if len(articles) == query.Limit && len(articles) > 0 {
		last := articles[len(articles)-1]
		page.NextCursor = encodeCursor(last.SortAt, last.ID)
	}
	writeJSON(response, http.StatusOK, page)
}

func (s *Server) getArticle(response http.ResponseWriter, request *http.Request) {
	id, ok := s.parseID(response, request, "articleID")
	if !ok {
		return
	}
	article, err := s.store.Article(request.Context(), id)
	if err != nil {
		handleStoreError(response, err)
		return
	}
	writeJSON(response, http.StatusOK, article)
}

func (s *Server) patchArticle(response http.ResponseWriter, request *http.Request) {
	id, ok := s.parseID(response, request, "articleID")
	if !ok {
		return
	}
	var body struct {
		Read     *bool   `json:"read"`
		Starred  *bool   `json:"starred"`
		Archived *bool   `json:"archived"`
		LabelIDs []int64 `json:"labelIds"`
	}
	if !s.decodeJSON(response, request, &body) {
		return
	}
	for field, enabled := range map[string]*bool{
		"read": body.Read, "starred": body.Starred, "archived": body.Archived,
	} {
		if enabled != nil {
			if err := s.store.SetArticleState(request.Context(), id, field, *enabled); err != nil {
				handleStoreError(response, err)
				return
			}
		}
	}
	if body.LabelIDs != nil {
		if err := s.store.SetArticleLabels(request.Context(), id, body.LabelIDs); err != nil {
			handleStoreError(response, err)
			return
		}
	}
	article, err := s.store.Article(request.Context(), id)
	if err != nil {
		handleStoreError(response, err)
		return
	}
	writeJSON(response, http.StatusOK, article)
}

func (s *Server) extractArticle(response http.ResponseWriter, request *http.Request) {
	id, ok := s.parseID(response, request, "articleID")
	if !ok {
		return
	}
	if err := s.requireSameOrigin(request); err != nil {
		writeError(response, http.StatusForbidden, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(request.Context(), 45*time.Second)
	defer cancel()
	article, err := s.fetcher.Extract(ctx, id)
	if err != nil {
		handleStoreError(response, err)
		return
	}
	writeJSON(response, http.StatusOK, article)
}

func (s *Server) markRead(response http.ResponseWriter, request *http.Request) {
	var body struct {
		FeedID   int64 `json:"feedId"`
		FolderID int64 `json:"folderId"`
		Before   int64 `json:"before"`
	}
	if !s.decodeJSON(response, request, &body) {
		return
	}
	count, err := s.store.MarkAllRead(request.Context(), body.FeedID, body.FolderID, body.Before)
	if err != nil {
		handleStoreError(response, err)
		return
	}
	writeJSON(response, http.StatusOK, map[string]int64{"updated": count})
}

func (s *Server) listFeeds(response http.ResponseWriter, request *http.Request) {
	items, err := s.store.Feeds(request.Context())
	if err != nil {
		handleStoreError(response, err)
		return
	}
	writeJSON(response, http.StatusOK, map[string]any{"feeds": items})
}

func (s *Server) createFeed(response http.ResponseWriter, request *http.Request) {
	var body struct {
		URL       string                   `json:"url"`
		Title     string                   `json:"title"`
		FolderIDs []int64                  `json:"folderIds"`
		WebFeed   *store.WebFeedDefinition `json:"webFeed"`
	}
	if !s.decodeJSON(response, request, &body) {
		return
	}
	parsed, err := url.Parse(strings.TrimSpace(body.URL))
	if err != nil || parsed.Hostname() == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		writeError(response, http.StatusBadRequest, "feed URL must be an absolute HTTP or HTTPS URL")
		return
	}
	// Check both the entered address and the discovered canonical feed address.
	duplicate := func(rawURL string) bool {
		feeds, listErr := s.store.Feeds(request.Context())
		if listErr != nil {
			handleStoreError(response, listErr)
			return true
		}
		for _, existing := range feeds {
			if existing.URL == rawURL || existing.SelfURL == rawURL {
				writeJSON(response, http.StatusConflict, map[string]any{
					"error": map[string]any{"message": "You’re already subscribed to this feed.", "existingFeed": existing},
				})
				return true
			}
		}
		return false
	}
	if duplicate(parsed.String()) {
		return
	}
	ctx, cancel := context.WithTimeout(request.Context(), 30*time.Second)
	defer cancel()
	var item store.Feed
	var initialCount int
	if body.WebFeed != nil {
		preview, previewErr := s.fetcher.PreviewWebFeed(ctx, parsed.String(), *body.WebFeed)
		if previewErr != nil {
			writeError(response, http.StatusUnprocessableEntity, "Couldn’t validate this web feed: "+previewErr.Error())
			return
		}
		if preview.Count == 0 {
			writeError(response, http.StatusUnprocessableEntity, "No matching articles found. Check your selectors and preview again.")
			return
		}
		initialCount = preview.Count
		if strings.TrimSpace(body.Title) == "" {
			body.Title = preview.Title
		}
		item, err = s.store.CreateWebFeed(ctx, parsed.String(), body.Title, body.FolderIDs, *body.WebFeed)
	} else {
		validated, validationErr := s.fetcher.ValidateSubscription(ctx, parsed.String())
		if validationErr != nil {
			writeError(response, http.StatusUnprocessableEntity, validationErr.Error())
			return
		}
		if duplicate(validated.URL) {
			return
		}
		initialCount = validated.Count
		if strings.TrimSpace(body.Title) == "" {
			body.Title = validated.Title
		}
		item, err = s.store.CreateFeed(ctx, validated.URL, body.Title, body.FolderIDs)
	}
	if err != nil {
		handleStoreError(response, err)
		return
	}
	go func(id int64) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if fetchErr := s.fetcher.Fetch(ctx, id); fetchErr != nil {
			s.logger.Warn("initial feed fetch failed", "feed_id", id, "error", fetchErr)
		}
	}(item.ID)
	writeJSON(response, http.StatusCreated, struct {
		store.Feed
		InitialCount int `json:"initialCount"`
	}{item, initialCount})
}

func (s *Server) previewWebFeed(response http.ResponseWriter, request *http.Request) {
	var body struct {
		URL     string                  `json:"url"`
		WebFeed store.WebFeedDefinition `json:"webFeed"`
	}
	if !s.decodeJSON(response, request, &body) {
		return
	}
	ctx, cancel := context.WithTimeout(request.Context(), 45*time.Second)
	defer cancel()
	preview, err := s.fetcher.PreviewWebFeed(ctx, body.URL, body.WebFeed)
	if err != nil {
		writeError(response, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(response, http.StatusOK, preview)
}

func (s *Server) patchFeed(response http.ResponseWriter, request *http.Request) {
	id, ok := s.parseID(response, request, "feedID")
	if !ok {
		return
	}
	var body struct {
		Title                  string                   `json:"title"`
		Enabled                bool                     `json:"enabled"`
		HideFromAll            bool                     `json:"hideFromAll"`
		RefreshIntervalSeconds int                      `json:"refreshIntervalSeconds"`
		ExtractionMode         string                   `json:"extractionMode"`
		FolderIDs              []int64                  `json:"folderIds"`
		WebFeed                *store.WebFeedDefinition `json:"webFeed"`
	}
	if !s.decodeJSON(response, request, &body) {
		return
	}
	if body.WebFeed != nil {
		if err := s.fetcher.ValidateWebFeedDefinition(*body.WebFeed); err != nil {
			writeError(response, http.StatusBadRequest, err.Error())
			return
		}
	}
	if err := s.store.UpdateFeed(request.Context(), id, body.Title, body.Enabled, body.HideFromAll,
		body.RefreshIntervalSeconds, body.ExtractionMode, body.FolderIDs); err != nil {
		handleStoreError(response, err)
		return
	}
	if body.WebFeed != nil {
		if err := s.store.UpdateWebFeedDefinition(request.Context(), id, *body.WebFeed); err != nil {
			handleStoreError(response, err)
			return
		}
	}
	item, err := s.store.Feed(request.Context(), id)
	if err != nil {
		handleStoreError(response, err)
		return
	}
	writeJSON(response, http.StatusOK, item)
}

func (s *Server) deleteFeed(response http.ResponseWriter, request *http.Request) {
	id, ok := s.parseID(response, request, "feedID")
	if !ok {
		return
	}
	if err := s.requireSameOrigin(request); err != nil {
		writeError(response, http.StatusForbidden, err.Error())
		return
	}
	if err := s.store.DeleteFeed(request.Context(), id); err != nil {
		handleStoreError(response, err)
		return
	}
	response.WriteHeader(http.StatusNoContent)
}

func (s *Server) bulkFeeds(response http.ResponseWriter, request *http.Request) {
	var body struct {
		FeedIDs      []int64 `json:"feedIds"`
		Action       string  `json:"action"`
		FolderID     int64   `json:"folderId"`
		FromFolderID int64   `json:"fromFolderId"`
	}
	if !s.decodeJSON(response, request, &body) {
		return
	}
	if len(body.FeedIDs) == 0 {
		writeError(response, http.StatusBadRequest, "at least one feed is required")
		return
	}
	validAction := body.Action == "enable" || body.Action == "disable" ||
		body.Action == "hide-from-all" || body.Action == "show-in-all" ||
		body.Action == "add-folder" || body.Action == "remove-folder" ||
		body.Action == "move-folder"
	if !validAction {
		writeError(response, http.StatusBadRequest, "invalid bulk feed action")
		return
	}
	if strings.HasSuffix(body.Action, "-folder") && body.FolderID <= 0 {
		writeError(response, http.StatusBadRequest, "a folder is required")
		return
	}
	var err error
	switch body.Action {
	case "enable":
		err = s.store.BulkSetFeedsEnabled(request.Context(), body.FeedIDs, true)
	case "disable":
		err = s.store.BulkSetFeedsEnabled(request.Context(), body.FeedIDs, false)
	case "hide-from-all":
		err = s.store.BulkSetFeedsHideFromAll(request.Context(), body.FeedIDs, true)
	case "show-in-all":
		err = s.store.BulkSetFeedsHideFromAll(request.Context(), body.FeedIDs, false)
	case "add-folder":
		err = s.store.BulkUpdateFeedFolders(
			request.Context(), body.FeedIDs, "add", body.FolderID, 0,
		)
	case "remove-folder":
		err = s.store.BulkUpdateFeedFolders(
			request.Context(), body.FeedIDs, "remove", body.FolderID, 0,
		)
	case "move-folder":
		err = s.store.BulkUpdateFeedFolders(
			request.Context(), body.FeedIDs, "move", body.FolderID, body.FromFolderID,
		)
	}
	if err != nil {
		handleStoreError(response, err)
		return
	}
	response.WriteHeader(http.StatusNoContent)
}

func (s *Server) refreshFeed(response http.ResponseWriter, request *http.Request) {
	id, ok := s.parseID(response, request, "feedID")
	if !ok {
		return
	}
	if err := s.requireSameOrigin(request); err != nil {
		writeError(response, http.StatusForbidden, err.Error())
		return
	}
	operation, _, err := s.beginRefresh(request.Context(), id, 0)
	if err != nil {
		handleStoreError(response, err)
		return
	}
	writeJSON(response, http.StatusAccepted, operation)
}

func (s *Server) listFolders(response http.ResponseWriter, request *http.Request) {
	items, err := s.store.Folders(request.Context())
	if err != nil {
		handleStoreError(response, err)
		return
	}
	writeJSON(response, http.StatusOK, map[string]any{"folders": items})
}

func (s *Server) createFolder(response http.ResponseWriter, request *http.Request) {
	var body struct {
		Name     string `json:"name"`
		ParentID *int64 `json:"parentId"`
	}
	if !s.decodeJSON(response, request, &body) {
		return
	}
	item, err := s.store.CreateFolder(request.Context(), body.Name, body.ParentID)
	if err != nil {
		handleStoreError(response, err)
		return
	}
	writeJSON(response, http.StatusCreated, item)
}

func (s *Server) patchFolder(response http.ResponseWriter, request *http.Request) {
	id, ok := s.parseID(response, request, "folderID")
	if !ok {
		return
	}
	var body struct {
		Name     string `json:"name"`
		ParentID *int64 `json:"parentId"`
	}
	if !s.decodeJSON(response, request, &body) {
		return
	}
	if err := s.store.UpdateFolder(request.Context(), id, body.Name, body.ParentID); err != nil {
		handleStoreError(response, err)
		return
	}
	response.WriteHeader(http.StatusNoContent)
}

func (s *Server) deleteFolder(response http.ResponseWriter, request *http.Request) {
	id, ok := s.parseID(response, request, "folderID")
	if !ok {
		return
	}
	if err := s.requireSameOrigin(request); err != nil {
		writeError(response, http.StatusForbidden, err.Error())
		return
	}
	if err := s.store.DeleteFolder(request.Context(), id); err != nil {
		handleStoreError(response, err)
		return
	}
	response.WriteHeader(http.StatusNoContent)
}

func (s *Server) reorderFolders(response http.ResponseWriter, request *http.Request) {
	var body struct {
		ParentID  *int64  `json:"parentId"`
		FolderIDs []int64 `json:"folderIds"`
	}
	if !s.decodeJSON(response, request, &body) {
		return
	}
	if len(body.FolderIDs) == 0 {
		writeError(response, http.StatusBadRequest, "at least one folder is required")
		return
	}
	if err := s.store.ReorderFolders(request.Context(), body.ParentID, body.FolderIDs); err != nil {
		handleStoreError(response, err)
		return
	}
	response.WriteHeader(http.StatusNoContent)
}

func (s *Server) listLabels(response http.ResponseWriter, request *http.Request) {
	items, err := s.store.Labels(request.Context())
	if err != nil {
		handleStoreError(response, err)
		return
	}
	writeJSON(response, http.StatusOK, map[string]any{"labels": items})
}

func (s *Server) listTagFacets(response http.ResponseWriter, request *http.Request) {
	query := store.TagFacetQuery{
		Status:   request.URL.Query().Get("status"),
		FeedID:   parseQueryInt(request, "feedId"),
		FolderID: parseQueryInt(request, "folderId"),
		LabelID:  parseQueryInt(request, "labelId"),
		Search:   strings.TrimSpace(request.URL.Query().Get("q")),
	}
	// Starred scope uses status=starred on articles; facets follow the same rule.
	items, err := s.store.SourceTagFacets(request.Context(), query)
	if err != nil {
		handleStoreError(response, err)
		return
	}
	writeJSON(response, http.StatusOK, map[string]any{"tags": items})
}

func (s *Server) createLabel(response http.ResponseWriter, request *http.Request) {
	var body struct {
		Name  string `json:"name"`
		Color string `json:"color"`
	}
	if !s.decodeJSON(response, request, &body) {
		return
	}
	item, err := s.store.CreateLabel(request.Context(), body.Name, body.Color)
	if err != nil {
		handleStoreError(response, err)
		return
	}
	writeJSON(response, http.StatusCreated, item)
}

func (s *Server) deleteLabel(response http.ResponseWriter, request *http.Request) {
	id, ok := s.parseID(response, request, "labelID")
	if !ok {
		return
	}
	if err := s.requireSameOrigin(request); err != nil {
		writeError(response, http.StatusForbidden, err.Error())
		return
	}
	if err := s.store.DeleteLabel(request.Context(), id); err != nil {
		handleStoreError(response, err)
		return
	}
	response.WriteHeader(http.StatusNoContent)
}

func (s *Server) putSetting(response http.ResponseWriter, request *http.Request) {
	group := chi.URLParam(request, "group")
	var value map[string]any
	if !s.decodeJSON(response, request, &value) {
		return
	}
	if err := s.store.PutSetting(request.Context(), group, value); err != nil {
		handleStoreError(response, err)
		return
	}
	writeJSON(response, http.StatusOK, value)
}

func (s *Server) cleanupPreview(response http.ResponseWriter, request *http.Request) {
	report, err := s.store.CleanupPreview(request.Context())
	if err != nil {
		handleStoreError(response, err)
		return
	}
	writeJSON(response, http.StatusOK, report)
}

func (s *Server) runCleanup(response http.ResponseWriter, request *http.Request) {
	if err := s.requireSameOrigin(request); err != nil {
		writeError(response, http.StatusForbidden, err.Error())
		return
	}
	deleted, err := s.store.RunCleanup(request.Context())
	if err != nil {
		handleStoreError(response, err)
		return
	}
	writeJSON(response, http.StatusOK, map[string]int64{"deleted": deleted})
}
