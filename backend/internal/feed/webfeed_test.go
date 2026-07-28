package feed

import (
	"net/url"
	"testing"
	"time"

	"github.com/microcosm-cc/bluemonday"

	"voidrss/internal/store"
)

func TestParseWebFeed(t *testing.T) {
	t.Parallel()
	fetcher := &Fetcher{sanitizer: bluemonday.UGCPolicy()}
	base, _ := url.Parse("https://example.com/news/")
	_, items, err := fetcher.parseWebFeed([]byte(`
		<html><head><title>Example News</title></head><body>
			<article class="story">
				<h2><a href="/one">First story</a></h2>
				<p class="summary">A concise summary.</p>
				<time datetime="2026-07-20T12:00:00Z"></time>
				<img src="../images/one.jpg">
			</article>
		</body></html>
	`), base, 12, store.WebFeedDefinition{
		ItemSelector: ".story", TitleSelector: "h2", LinkSelector: "h2 a",
		ContentSelector: ".summary", SummarySelector: ".summary",
		DateSelector: "time", ThumbnailSelector: "img",
	}, time.Unix(0, 0))
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("expected one item, got %d", len(items))
	}
	item := items[0]
	if item.Title != "First story" || item.URL != "https://example.com/one" ||
		item.ThumbnailURL != "https://example.com/images/one.jpg" ||
		item.PublishedAt == nil {
		t.Fatalf("unexpected web article: %#v", item)
	}
}

func TestValidateWebFeedSelectors(t *testing.T) {
	t.Parallel()
	fetcher := &Fetcher{}
	if err := fetcher.validateWebFeedSelectors(store.WebFeedDefinition{
		ItemSelector: "[", TitleSelector: "h2", LinkSelector: "a",
	}); err == nil {
		t.Fatal("expected invalid selector to fail")
	}
	if err := fetcher.validateWebFeedSelectors(store.WebFeedDefinition{
		ItemSelector: "article", TitleSelector: "h2", LinkSelector: ":self",
	}); err != nil {
		t.Fatalf("expected valid selectors: %v", err)
	}
}

func TestUndatedWebFeedItemHashIsStableAcrossRefreshes(t *testing.T) {
	t.Parallel()
	fetcher := &Fetcher{sanitizer: bluemonday.UGCPolicy()}
	base, _ := url.Parse("https://example.com/")
	document := []byte(`<article><a href="/one">One</a><p>Body</p></article>`)
	definition := store.WebFeedDefinition{
		ItemSelector: "article", TitleSelector: "a", LinkSelector: "a",
		ContentSelector: "p",
	}
	_, first, err := fetcher.parseWebFeed(
		document, base, 1, definition, time.Unix(10, 0),
	)
	if err != nil {
		t.Fatal(err)
	}
	_, second, err := fetcher.parseWebFeed(
		document, base, 1, definition, time.Unix(20, 0),
	)
	if err != nil {
		t.Fatal(err)
	}
	if first[0].ContentHash != second[0].ContentHash {
		t.Fatal("an undated item changed hash only because it was fetched later")
	}
}
