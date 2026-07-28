package feed

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/andybalholm/cascadia"
	"golang.org/x/net/html"

	"voidrss/internal/store"
)

const maxWebFeedItems = 2000

type WebFeedPreviewItem struct {
	Title        string `json:"title"`
	URL          string `json:"url"`
	Summary      string `json:"summary"`
	Author       string `json:"author"`
	ThumbnailURL string `json:"thumbnailUrl"`
	PublishedAt  *int64 `json:"publishedAt,omitempty"`
}

type WebFeedPreview struct {
	Title string               `json:"title"`
	Items []WebFeedPreviewItem `json:"items"`
	Count int                  `json:"count"`
}

func (f *Fetcher) PreviewWebFeed(
	ctx context.Context,
	rawURL string,
	definition store.WebFeedDefinition,
) (WebFeedPreview, error) {
	sourceURL, err := parseWebFeedURL(rawURL)
	if err != nil {
		return WebFeedPreview{}, err
	}
	if err := f.validateWebFeedSelectors(definition); err != nil {
		return WebFeedPreview{}, err
	}
	document, finalURL, _, _, _, err := f.fetchWebPage(ctx, sourceURL, "", "")
	if err != nil {
		return WebFeedPreview{}, err
	}
	title, inputs, err := f.parseWebFeed(document, finalURL, 0, definition, time.Now())
	if err != nil {
		return WebFeedPreview{}, err
	}
	preview := WebFeedPreview{Title: title, Count: len(inputs)}
	for _, input := range inputs {
		if len(preview.Items) == 10 {
			break
		}
		preview.Items = append(preview.Items, WebFeedPreviewItem{
			Title: input.Title, URL: input.URL, Summary: input.Summary,
			Author: input.Author, ThumbnailURL: input.ThumbnailURL,
			PublishedAt: input.PublishedAt,
		})
	}
	return preview, nil
}

func (f *Fetcher) ValidateWebFeedDefinition(definition store.WebFeedDefinition) error {
	return f.validateWebFeedSelectors(definition)
}

func (f *Fetcher) SanitizeHTML(markup string) string {
	return f.sanitizer.Sanitize(markup)
}

func (f *Fetcher) fetchWebFeed(ctx context.Context, subscription store.Feed) error {
	started := time.Now()
	result := store.FeedFetchResult{CheckedAt: started.UnixMilli()}
	defer func() {
		result.DurationMS = time.Since(started).Milliseconds()
		if err := f.store.CompleteFetch(
			context.WithoutCancel(ctx), subscription.ID, result,
		); err != nil {
			f.logger.Error("record web feed fetch", "feed_id", subscription.ID, "error", err)
		}
	}()
	if subscription.WebFeed == nil {
		result.Error = "web feed definition is missing"
		return errors.New(result.Error)
	}
	if err := f.validateWebFeedSelectors(*subscription.WebFeed); err != nil {
		result.Error = err.Error()
		return err
	}
	sourceURL, err := parseWebFeedURL(subscription.URL)
	if err != nil {
		result.Error = err.Error()
		return err
	}
	document, finalURL, etag, modified, status, err := f.fetchWebPage(
		ctx, sourceURL, subscription.ETag, subscription.LastModified,
	)
	result.StatusCode = status
	result.ETag = etag
	result.LastModified = modified
	if err != nil {
		result.Error = err.Error()
		return err
	}
	if status == http.StatusNotModified {
		result.NotModified = true
		result.NextFetchAt = nextFetch(subscription, false)
		return nil
	}
	result.Bytes = int64(len(document))
	title, inputs, err := f.parseWebFeed(
		document, finalURL, subscription.ID, *subscription.WebFeed, started,
	)
	if err != nil {
		result.Error = err.Error()
		return err
	}
	result.Title = title
	result.SiteURL = finalURL.String()
	result.SelfURL = subscription.URL
	result.IconURL = (&url.URL{
		Scheme: finalURL.Scheme, Host: finalURL.Host, Path: "/favicon.ico",
	}).String()
	for _, input := range inputs {
		upsert, upsertErr := f.store.UpsertArticle(ctx, input)
		if upsertErr != nil {
			result.Error = "store web article: " + upsertErr.Error()
			return upsertErr
		}
		if upsert.Created {
			result.NewArticles++
		}
		if upsert.Updated {
			result.Updated++
		}
	}
	result.NextFetchAt = nextFetch(subscription, result.NewArticles > 0)
	return nil
}

func parseWebFeedURL(rawURL string) (*url.URL, error) {
	sourceURL, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || sourceURL.Hostname() == "" ||
		(sourceURL.Scheme != "http" && sourceURL.Scheme != "https") {
		return nil, errors.New("source URL must be an absolute HTTP or HTTPS URL")
	}
	return sourceURL, nil
}

func (f *Fetcher) fetchWebPage(
	ctx context.Context,
	sourceURL *url.URL,
	etag string,
	lastModified string,
) ([]byte, *url.URL, string, string, int, error) {
	if err := f.validateURL(sourceURL); err != nil {
		return nil, nil, "", "", 0, err
	}
	release := f.acquireHost(sourceURL.Hostname())
	defer release()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, sourceURL.String(), nil)
	if err != nil {
		return nil, nil, "", "", 0, err
	}
	request.Header.Set("User-Agent", "VoidRSS/0.1 (+https://github.com/voidrss/voidrss)")
	request.Header.Set("Accept", "text/html, application/xhtml+xml;q=0.9, */*;q=0.2")
	if etag != "" {
		request.Header.Set("If-None-Match", etag)
	}
	if lastModified != "" {
		request.Header.Set("If-Modified-Since", lastModified)
	}
	response, err := f.client.Do(request)
	if err != nil {
		return nil, nil, "", "", 0, errors.New(friendlyFetchError(err))
	}
	defer response.Body.Close()
	responseETag := response.Header.Get("ETag")
	responseModified := response.Header.Get("Last-Modified")
	if response.StatusCode == http.StatusNotModified {
		return nil, response.Request.URL, responseETag, responseModified,
			response.StatusCode, nil
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, response.Request.URL, responseETag, responseModified,
			response.StatusCode, fmt.Errorf("website returned %s", response.Status)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxFeedBytes+1))
	if err != nil {
		return nil, response.Request.URL, responseETag, responseModified,
			response.StatusCode, fmt.Errorf("read website response: %w", err)
	}
	if len(body) > maxFeedBytes {
		return nil, response.Request.URL, responseETag, responseModified,
			response.StatusCode, errors.New("website exceeds 16 MiB limit")
	}
	return body, response.Request.URL, responseETag, responseModified,
		response.StatusCode, nil
}

func (f *Fetcher) validateWebFeedSelectors(definition store.WebFeedDefinition) error {
	required := map[string]string{
		"item":  definition.ItemSelector,
		"title": definition.TitleSelector,
		"link":  definition.LinkSelector,
	}
	for name, selector := range required {
		if strings.TrimSpace(selector) == "" {
			return fmt.Errorf("%s selector is required", name)
		}
	}
	for name, selector := range map[string]string{
		"item": definition.ItemSelector, "title": definition.TitleSelector,
		"link": definition.LinkSelector, "content": definition.ContentSelector,
		"summary": definition.SummarySelector, "date": definition.DateSelector,
		"author": definition.AuthorSelector, "thumbnail": definition.ThumbnailSelector,
	} {
		selector = strings.TrimSpace(selector)
		if selector == "" || selector == ":self" {
			continue
		}
		if _, err := cascadia.Parse(selector); err != nil {
			return fmt.Errorf("invalid %s selector: %w", name, err)
		}
	}
	return nil
}

func (f *Fetcher) parseWebFeed(
	document []byte,
	baseURL *url.URL,
	feedID int64,
	definition store.WebFeedDefinition,
	fetchedAt time.Time,
) (string, []store.ArticleInput, error) {
	page, err := goquery.NewDocumentFromReader(strings.NewReader(string(document)))
	if err != nil {
		return "", nil, fmt.Errorf("parse website HTML: %w", err)
	}
	pageTitle := strings.TrimSpace(page.Find("title").First().Text())
	items := make([]store.ArticleInput, 0)
	page.Find(definition.ItemSelector).EachWithBreak(func(_ int, item *goquery.Selection) bool {
		if len(items) >= maxWebFeedItems {
			return false
		}
		title := selectionText(item, definition.TitleSelector)
		linkSelection := selectionWithin(item, definition.LinkSelector)
		rawLink, _ := linkSelection.Attr("href")
		if rawLink == "" {
			rawLink = strings.TrimSpace(linkSelection.Text())
		}
		itemURL := resolveURL(baseURL, rawLink)
		if title == "" || itemURL == "" {
			return true
		}
		content := selectionHTML(item, definition.ContentSelector)
		if content == "" {
			content = selectionHTML(item, definition.SummarySelector)
		}
		content = f.sanitizer.Sanitize(resolveMarkupURLs(content, baseURL))
		text := plainText(content)
		summary := truncate(selectionText(item, definition.SummarySelector), 420)
		if summary == "" {
			summary = truncate(text, 420)
		}
		author := selectionText(item, definition.AuthorSelector)
		thumbnailSelection := selectionWithin(item, definition.ThumbnailSelector)
		thumbnail, _ := thumbnailSelection.Attr("src")
		if thumbnail == "" {
			thumbnail, _ = thumbnailSelection.Attr("data-src")
		}
		thumbnail = resolveURL(baseURL, thumbnail)
		published := parseWebDate(
			selectionValue(item, definition.DateSelector, "datetime"),
			definition.DateFormat,
		)
		sortAt := fetchedAt.UnixMilli()
		publishedKey := ""
		if published != nil {
			sortAt = *published
			publishedKey = strconv.FormatInt(*published, 10)
		}
		externalID := itemURL
		if externalID == "" {
			sum := sha256.Sum256([]byte(title + "\x00" + text))
			externalID = "web:" + hex.EncodeToString(sum[:])
		}
		canonical := strings.Join([]string{
			externalID, title, author, content, summary, thumbnail,
			publishedKey,
		}, "\x00")
		contentHash := sha256.Sum256([]byte(canonical))
		words := len(strings.Fields(text))
		minutes := 0
		if words > 0 {
			minutes = (words + 224) / 225
		}
		items = append(items, store.ArticleInput{
			FeedID: feedID, ExternalID: externalID, URL: itemURL, Title: title,
			Author: author, ContentHTML: content, PlainText: text, Summary: summary,
			ThumbnailURL: thumbnail, PublishedAt: published, SortAt: sortAt,
			FetchedAt:          fetchedAt.UnixMilli(),
			ContentHash:        hex.EncodeToString(contentHash[:]),
			ReadingTimeMinutes: minutes,
		})
		return true
	})
	if len(items) == 0 {
		return pageTitle, nil, errors.New(
			"selectors did not produce any items with both a title and a link",
		)
	}
	return pageTitle, items, nil
}

func selectionWithin(item *goquery.Selection, selector string) *goquery.Selection {
	selector = strings.TrimSpace(selector)
	if selector == "" {
		return &goquery.Selection{}
	}
	if selector == ":self" {
		return item.First()
	}
	return item.Find(selector).First()
}

func selectionText(item *goquery.Selection, selector string) string {
	return strings.Join(strings.Fields(selectionWithin(item, selector).Text()), " ")
}

func selectionHTML(item *goquery.Selection, selector string) string {
	selection := selectionWithin(item, selector)
	if selection.Length() == 0 {
		return ""
	}
	value, err := selection.Html()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(value)
}

func selectionValue(item *goquery.Selection, selector, attribute string) string {
	selection := selectionWithin(item, selector)
	if selection.Length() == 0 {
		return ""
	}
	if value, exists := selection.Attr(attribute); exists {
		return strings.TrimSpace(value)
	}
	return strings.TrimSpace(selection.Text())
}

func parseWebDate(raw, layout string) *int64 {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	layouts := []string{strings.TrimSpace(layout), time.RFC3339, time.RFC3339Nano,
		time.RFC1123Z, time.RFC1123, time.RFC822Z, time.RFC822,
		"2006-01-02 15:04:05", "2006-01-02"}
	for _, candidate := range layouts {
		if candidate == "" {
			continue
		}
		if parsed, err := time.Parse(candidate, raw); err == nil {
			value := parsed.UnixMilli()
			return &value
		}
	}
	return nil
}

func resolveMarkupURLs(markup string, baseURL *url.URL) string {
	if strings.TrimSpace(markup) == "" || baseURL == nil {
		return markup
	}
	root, err := html.ParseFragment(strings.NewReader(markup), &html.Node{
		Type: html.ElementNode, Data: "div", DataAtom: 0,
	})
	if err != nil {
		return markup
	}
	for _, node := range root {
		resolveNodeURLs(node, baseURL)
	}
	var builder strings.Builder
	for _, node := range root {
		if err := html.Render(&builder, node); err != nil {
			return markup
		}
	}
	return builder.String()
}

func resolveNodeURLs(node *html.Node, baseURL *url.URL) {
	for index := range node.Attr {
		switch strings.ToLower(node.Attr[index].Key) {
		case "href", "src", "poster":
			node.Attr[index].Val = resolveURL(baseURL, node.Attr[index].Val)
		}
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		resolveNodeURLs(child, baseURL)
	}
}
