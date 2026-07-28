package server

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"

	"voidrss/internal/store"
)

const (
	maxArchiveBytes             = 128 << 20
	maxArchiveUncompressedBytes = 256 << 20
)

type archiveOptions struct {
	Subscriptions bool `json:"subscriptions"`
	Saved         bool `json:"saved"`
	Labelled      bool `json:"labelled"`
	State         bool `json:"state"`
	Content       bool `json:"content"`
}

type archiveManifest struct {
	Format     string         `json:"format"`
	Version    int            `json:"version"`
	ExportedAt int64          `json:"exportedAt"`
	Options    archiveOptions `json:"options"`
	Feeds      int            `json:"feeds"`
	Articles   int            `json:"articles"`
}

type archiveLabel struct {
	Name  string `json:"name"`
	Color string `json:"color"`
}

type archiveArticle struct {
	FeedURL            string         `json:"feedUrl"`
	FeedTitle          string         `json:"feedTitle"`
	ExternalID         string         `json:"externalId"`
	URL                string         `json:"url"`
	Title              string         `json:"title"`
	Author             string         `json:"author"`
	ContentHTML        string         `json:"contentHtml,omitempty"`
	ExtractedHTML      string         `json:"extractedHtml,omitempty"`
	Summary            string         `json:"summary"`
	ThumbnailURL       string         `json:"thumbnailUrl"`
	PublishedAt        *int64         `json:"publishedAt,omitempty"`
	SortAt             int64          `json:"sortAt"`
	FetchedAt          int64          `json:"fetchedAt"`
	UpdatedAt          int64          `json:"updatedAt"`
	ReadAt             *int64         `json:"readAt,omitempty"`
	StarredAt          *int64         `json:"starredAt,omitempty"`
	ArchivedAt         *int64         `json:"archivedAt,omitempty"`
	ReadingTimeMinutes int            `json:"readingTimeMinutes"`
	Labels             []archiveLabel `json:"labels,omitempty"`
	SourceTags         []string       `json:"sourceTags,omitempty"`
}

type archiveWebFeed struct {
	URL        string                  `json:"url"`
	Definition store.WebFeedDefinition `json:"definition"`
}

func (s *Server) exportArchive(response http.ResponseWriter, request *http.Request) {
	options := archiveOptions{
		Subscriptions: queryBool(request, "subscriptions", true),
		Saved:         queryBool(request, "saved", true),
		Labelled:      queryBool(request, "labelled", false),
		State:         queryBool(request, "state", false),
		Content:       queryBool(request, "content", true),
	}
	feeds, err := s.store.Feeds(request.Context())
	if err != nil {
		handleStoreError(response, err)
		return
	}
	folders, err := s.store.Folders(request.Context())
	if err != nil {
		handleStoreError(response, err)
		return
	}
	labels, err := s.store.Labels(request.Context())
	if err != nil {
		handleStoreError(response, err)
		return
	}
	articles, err := s.store.ArticlesForArchive(
		request.Context(), options.Saved, options.Labelled, options.State,
	)
	if err != nil {
		handleStoreError(response, err)
		return
	}
	labelsByID := make(map[int64]store.Label, len(labels))
	for _, label := range labels {
		labelsByID[label.ID] = label
	}
	exportedArticles := make([]archiveArticle, 0, len(articles))
	for _, item := range articles {
		article := item.Article
		record := archiveArticle{
			FeedURL: item.FeedURL, FeedTitle: article.FeedTitle,
			ExternalID: article.ExternalID, URL: article.URL, Title: article.Title,
			Author: article.Author, Summary: article.Summary,
			ThumbnailURL: article.ThumbnailURL, PublishedAt: article.PublishedAt,
			SortAt: article.SortAt, FetchedAt: article.FetchedAt, UpdatedAt: article.UpdatedAt,
			ReadAt: article.ReadAt, StarredAt: article.StarredAt,
			ArchivedAt:         article.ArchivedAt,
			ReadingTimeMinutes: article.ReadingTimeMinutes,
		}
		if options.Content {
			record.ContentHTML = article.ContentHTML
			record.ExtractedHTML = article.ExtractedHTML
		}
		for _, labelID := range article.LabelIDs {
			if label, exists := labelsByID[labelID]; exists {
				record.Labels = append(record.Labels, archiveLabel{
					Name: label.Name, Color: label.Color,
				})
			}
		}
		for _, tag := range article.SourceTags {
			record.SourceTags = append(record.SourceTags, tag.Name)
		}
		exportedArticles = append(exportedArticles, record)
	}
	webFeeds := make([]archiveWebFeed, 0)
	for _, feed := range feeds {
		if feed.WebFeed != nil {
			webFeeds = append(webFeeds, archiveWebFeed{
				URL: feed.URL, Definition: *feed.WebFeed,
			})
		}
	}
	manifest := archiveManifest{
		Format: "voidrss-archive", Version: 1, ExportedAt: time.Now().UnixMilli(),
		Options: options, Feeds: len(feeds), Articles: len(exportedArticles),
	}

	var output bytes.Buffer
	archive := zip.NewWriter(&output)
	if err := writeArchiveJSON(archive, "manifest.json", manifest); err != nil {
		handleStoreError(response, err)
		return
	}
	if options.Subscriptions {
		document, _, buildErr := scopedOPML(feeds, folders, "all", 0)
		if buildErr != nil {
			handleStoreError(response, buildErr)
			return
		}
		opml, encodeErr := encodeOPML(document)
		if encodeErr != nil {
			handleStoreError(response, encodeErr)
			return
		}
		writer, createErr := archive.Create("subscriptions.opml")
		if createErr != nil {
			handleStoreError(response, createErr)
			return
		}
		if _, createErr = writer.Write(opml); createErr != nil {
			handleStoreError(response, createErr)
			return
		}
		if err := writeArchiveJSON(archive, "web-feeds.json", webFeeds); err != nil {
			handleStoreError(response, err)
			return
		}
	}
	if err := writeArchiveJSON(archive, "articles.json", exportedArticles); err != nil {
		handleStoreError(response, err)
		return
	}
	if err := archive.Close(); err != nil {
		handleStoreError(response, err)
		return
	}
	filename := "voidrss-archive-" + time.Now().Format("2006-01-02") + ".zip"
	response.Header().Set("Content-Type", "application/zip")
	response.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	response.Header().Set("Content-Length", strconv.Itoa(output.Len()))
	_, _ = response.Write(output.Bytes())
}

func writeArchiveJSON(archive *zip.Writer, name string, value any) error {
	writer, err := archive.Create(name)
	if err != nil {
		return err
	}
	encoder := json.NewEncoder(writer)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}

func (s *Server) importArchive(response http.ResponseWriter, request *http.Request) {
	if err := s.requireSameOrigin(request); err != nil {
		writeError(response, http.StatusForbidden, err.Error())
		return
	}
	request.Body = http.MaxBytesReader(response, request.Body, maxArchiveBytes)
	file, _, err := request.FormFile("archive")
	if err != nil {
		writeError(response, http.StatusBadRequest, "a VoidRSS archive is required")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxArchiveBytes+1))
	if err != nil || len(data) > maxArchiveBytes {
		writeError(response, http.StatusBadRequest, "archive exceeds 128 MiB limit")
		return
	}
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		writeError(response, http.StatusBadRequest, "invalid ZIP archive")
		return
	}
	files, err := readArchiveFiles(reader)
	if err != nil {
		writeError(response, http.StatusBadRequest, err.Error())
		return
	}
	var manifest archiveManifest
	if err := json.Unmarshal(files["manifest.json"], &manifest); err != nil ||
		manifest.Format != "voidrss-archive" || manifest.Version != 1 {
		writeError(response, http.StatusBadRequest, "unsupported VoidRSS archive")
		return
	}
	var opmlReport opmlImportReport
	if raw := files["subscriptions.opml"]; len(raw) > 0 {
		var document opmlDocument
		if err := xml.Unmarshal(raw, &document); err != nil {
			writeError(response, http.StatusBadRequest, "archive contains invalid OPML")
			return
		}
		opmlReport = s.importOPMLDocument(request.Context(), document)
	}
	webFeedsRestored := 0
	if raw := files["web-feeds.json"]; len(raw) > 0 {
		var webFeeds []archiveWebFeed
		if err := json.Unmarshal(raw, &webFeeds); err != nil {
			writeError(response, http.StatusBadRequest, "archive contains invalid web feeds")
			return
		}
		for _, archived := range webFeeds {
			feed, findErr := s.store.FeedByURL(request.Context(), archived.URL)
			if findErr != nil {
				continue
			}
			if err := s.fetcher.ValidateWebFeedDefinition(archived.Definition); err != nil {
				continue
			}
			if err := s.store.SetWebFeedDefinition(
				request.Context(), feed.ID, archived.Definition,
			); err == nil {
				webFeedsRestored++
			}
		}
	}
	var articles []archiveArticle
	if raw := files["articles.json"]; len(raw) > 0 {
		if err := json.Unmarshal(raw, &articles); err != nil {
			writeError(response, http.StatusBadRequest, "archive contains invalid articles")
			return
		}
	}
	restored, created, skipped := 0, 0, 0
	for _, archived := range articles {
		wasCreated, err := s.restoreArchiveArticle(request.Context(), archived)
		if err != nil {
			skipped++
			continue
		}
		restored++
		if wasCreated {
			created++
		}
	}
	writeJSON(response, http.StatusOK, map[string]any{
		"subscriptions": opmlReport, "webFeedsRestored": webFeedsRestored,
		"articlesRestored": restored, "articlesCreated": created, "skipped": skipped,
	})
}

func readArchiveFiles(reader *zip.Reader) (map[string][]byte, error) {
	allowed := map[string]bool{
		"manifest.json": true, "subscriptions.opml": true,
		"web-feeds.json": true, "articles.json": true,
	}
	result := make(map[string][]byte)
	var total uint64
	for _, file := range reader.File {
		if !allowed[file.Name] || file.FileInfo().IsDir() {
			return nil, fmt.Errorf("archive contains unexpected file %q", file.Name)
		}
		if _, exists := result[file.Name]; exists {
			return nil, fmt.Errorf("archive contains duplicate file %q", file.Name)
		}
		total += file.UncompressedSize64
		if total > maxArchiveUncompressedBytes {
			return nil, errors.New("archive expands beyond 256 MiB limit")
		}
		opened, err := file.Open()
		if err != nil {
			return nil, err
		}
		content, readErr := io.ReadAll(io.LimitReader(
			opened, maxArchiveUncompressedBytes+1,
		))
		closeErr := opened.Close()
		if readErr != nil {
			return nil, readErr
		}
		if closeErr != nil {
			return nil, closeErr
		}
		result[file.Name] = content
	}
	if len(result["manifest.json"]) == 0 {
		return nil, errors.New("archive manifest is missing")
	}
	return result, nil
}

func (s *Server) restoreArchiveArticle(
	ctx context.Context,
	archived archiveArticle,
) (bool, error) {
	feedURL, err := url.Parse(strings.TrimSpace(archived.FeedURL))
	if err != nil || feedURL.Hostname() == "" ||
		(feedURL.Scheme != "http" && feedURL.Scheme != "https") {
		return false, errors.New("article feed URL is invalid")
	}
	feed, err := s.store.FeedByURL(ctx, feedURL.String())
	if errors.Is(err, sql.ErrNoRows) {
		feed, err = s.store.CreateFeed(ctx, feedURL.String(), archived.FeedTitle, nil)
	}
	if err != nil {
		return false, err
	}
	externalID := strings.TrimSpace(archived.ExternalID)
	articleURL := safeArchivedURL(archived.URL)
	thumbnailURL := safeArchivedURL(archived.ThumbnailURL)
	if externalID == "" {
		externalID = articleURL
	}
	if externalID == "" {
		sum := sha256.Sum256([]byte(archived.Title + "\x00" + archived.Summary))
		externalID = "archive:" + hex.EncodeToString(sum[:])
	}
	articleID, findErr := s.store.FindArticleForImport(
		ctx, feed.ID, externalID, articleURL,
	)
	created := false
	if errors.Is(findErr, sql.ErrNoRows) {
		content := s.fetcher.SanitizeHTML(archived.ContentHTML)
		fetchedAt := archived.FetchedAt
		if fetchedAt <= 0 {
			fetchedAt = time.Now().UnixMilli()
		}
		sortAt := archived.SortAt
		if sortAt <= 0 {
			sortAt = fetchedAt
		}
		canonical := strings.Join([]string{
			externalID, articleURL, archived.Title, archived.Author, content,
			archived.Summary, strconv.FormatInt(sortAt, 10),
		}, "\x00")
		hash := sha256.Sum256([]byte(canonical))
		upsert, upsertErr := s.store.UpsertArticle(ctx, store.ArticleInput{
			FeedID: feed.ID, ExternalID: externalID, URL: articleURL,
			Title: strings.TrimSpace(archived.Title), Author: strings.TrimSpace(archived.Author),
			ContentHTML: content, PlainText: archivePlainText(content),
			Summary:      strings.TrimSpace(archived.Summary),
			ThumbnailURL: thumbnailURL, PublishedAt: archived.PublishedAt,
			SortAt: sortAt, FetchedAt: fetchedAt,
			ContentHash:        hex.EncodeToString(hash[:]),
			ReadingTimeMinutes: archived.ReadingTimeMinutes,
			SourceTags:         archived.SourceTags,
		})
		if upsertErr != nil {
			return false, upsertErr
		}
		articleID = upsert.ID
		created = upsert.Created
		if archived.ExtractedHTML != "" {
			extracted := s.fetcher.SanitizeHTML(archived.ExtractedHTML)
			_ = s.store.SetExtractedContent(
				ctx, articleID, extracted, archived.ReadingTimeMinutes, "ready",
			)
		}
	} else if findErr != nil {
		return false, findErr
	}
	labelIDs := make([]int64, 0, len(archived.Labels))
	for _, archivedLabel := range archived.Labels {
		label, err := s.store.EnsureLabel(ctx, archivedLabel.Name, archivedLabel.Color)
		if err == nil {
			labelIDs = append(labelIDs, label.ID)
		}
	}
	if err := s.store.RestoreArticleState(
		ctx, articleID, archived.ReadAt, archived.StarredAt, archived.ArchivedAt, labelIDs,
	); err != nil {
		return false, err
	}
	return created, nil
}

func safeArchivedURL(raw string) string {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Hostname() == "" ||
		(parsed.Scheme != "http" && parsed.Scheme != "https") ||
		parsed.User != nil {
		return ""
	}
	return parsed.String()
}

func queryBool(request *http.Request, name string, fallback bool) bool {
	raw := strings.TrimSpace(request.URL.Query().Get(name))
	if raw == "" {
		return fallback
	}
	value, err := strconv.ParseBool(raw)
	if err != nil {
		return fallback
	}
	return value
}

func archivePlainText(markup string) string {
	root, err := html.Parse(strings.NewReader(markup))
	if err != nil {
		return strings.TrimSpace(markup)
	}
	var output strings.Builder
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.TextNode {
			output.WriteString(node.Data)
			output.WriteByte(' ')
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(root)
	return strings.Join(strings.Fields(output.String()), " ")
}
