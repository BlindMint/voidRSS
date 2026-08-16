package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestStoreArticleLifecycle(t *testing.T) {
	t.Parallel()
	repository, err := Open(filepath.Join(t.TempDir(), "voidrss.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { repository.Close() })
	ctx := context.Background()

	folder, err := repository.CreateFolder(ctx, "Reading", nil)
	if err != nil {
		t.Fatal(err)
	}
	subscription, err := repository.CreateFeed(
		ctx, "https://example.com/feed.xml", "Example", []int64{folder.ID},
	)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UnixMilli()
	upsert, err := repository.UpsertArticle(ctx, ArticleInput{
		FeedID: subscription.ID, ExternalID: "one", URL: "https://example.com/one",
		Title: "The quiet web", ContentHTML: "<p>Hello</p>", PlainText: "Hello",
		Summary: "Hello", SortAt: now, FetchedAt: now, ContentHash: "abc",
		ReadingTimeMinutes: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !upsert.Created {
		t.Fatal("expected a new article")
	}
	items, err := repository.ListArticles(ctx, ArticleQuery{
		Status: "unread", FeedID: subscription.ID, Limit: 50,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Title != "The quiet web" {
		t.Fatalf("unexpected articles: %#v", items)
	}
	if err := repository.SetArticleState(ctx, upsert.ID, "read", true); err != nil {
		t.Fatal(err)
	}
	stats, err := repository.Stats(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Articles != 1 || stats.Unread != 0 {
		t.Fatalf("unexpected stats: %#v", stats)
	}
}

func TestSourceTagsAreNormalizedAndFilterable(t *testing.T) {
	t.Parallel()
	repository, err := Open(filepath.Join(t.TempDir(), "voidrss.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { repository.Close() })
	ctx := context.Background()
	subscription, err := repository.CreateFeed(
		ctx, "https://example.com/tagged.xml", "Tagged", nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	upsert, err := repository.UpsertArticle(ctx, ArticleInput{
		FeedID: subscription.ID, ExternalID: "tagged", Title: "Tagged article",
		SortAt: 10, FetchedAt: 10, ContentHash: "tagged",
		SourceTags: []string{"Technology", " technology ", "Long Read"},
	})
	if err != nil {
		t.Fatal(err)
	}
	label, err := repository.CreateLabel(ctx, "Keep", "#123456")
	if err != nil {
		t.Fatal(err)
	}
	if err := repository.SetArticleLabels(ctx, upsert.ID, []int64{label.ID}); err != nil {
		t.Fatal(err)
	}
	tags, err := repository.SourceTags(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(tags) != 2 {
		t.Fatalf("expected two normalized tags, got %#v", tags)
	}
	items, err := repository.ListArticles(ctx, ArticleQuery{TagIDs: []int64{tags[0].ID}, Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || len(items[0].SourceTags) != 2 ||
		len(items[0].LabelIDs) != 1 || items[0].FeedIconURL != "" {
		t.Fatalf("article metadata was not hydrated: %#v", items)
	}

	// Second article shares one tag for multi-mode checks.
	_, err = repository.UpsertArticle(ctx, ArticleInput{
		FeedID: subscription.ID, ExternalID: "tagged-2", Title: "Second",
		SortAt: 11, FetchedAt: 11, ContentHash: "tagged-2",
		SourceTags: []string{"Technology"},
	})
	if err != nil {
		t.Fatal(err)
	}
	var techID, longReadID int64
	for _, tag := range tags {
		switch tag.Name {
		case "Technology":
			techID = tag.ID
		case "Long Read":
			longReadID = tag.ID
		}
	}
	anyItems, err := repository.ListArticles(ctx, ArticleQuery{
		TagIDs: []int64{techID, longReadID}, TagMode: "any", Limit: 50,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(anyItems) != 2 {
		t.Fatalf("any mode expected 2 articles, got %d", len(anyItems))
	}
	allItems, err := repository.ListArticles(ctx, ArticleQuery{
		TagIDs: []int64{techID, longReadID}, TagMode: "all", Limit: 50,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(allItems) != 1 {
		t.Fatalf("all mode expected 1 article, got %d", len(allItems))
	}
	noneItems, err := repository.ListArticles(ctx, ArticleQuery{
		TagIDs: []int64{longReadID}, TagMode: "none", Limit: 50,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(noneItems) != 1 || noneItems[0].Title != "Second" {
		t.Fatalf("none mode unexpected result: %#v", noneItems)
	}
	facets, err := repository.SourceTagFacets(ctx, TagFacetQuery{FeedID: subscription.ID, Status: "all"})
	if err != nil {
		t.Fatal(err)
	}
	if len(facets) != 2 {
		t.Fatalf("expected 2 scoped facets, got %#v", facets)
	}
	for _, facet := range facets {
		if facet.Name == "Technology" && facet.Count != 2 {
			t.Fatalf("technology count want 2 got %d", facet.Count)
		}
		if facet.Name == "Long Read" && facet.Count != 1 {
			t.Fatalf("long read count want 1 got %d", facet.Count)
		}
	}
}

func TestFolderMembershipMergeAndCycleProtection(t *testing.T) {
	t.Parallel()
	repository, err := Open(filepath.Join(t.TempDir(), "voidrss.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { repository.Close() })
	ctx := context.Background()
	parent, err := repository.CreateFolder(ctx, "Parent", nil)
	if err != nil {
		t.Fatal(err)
	}
	child, err := repository.CreateFolder(ctx, "Child", &parent.ID)
	if err != nil {
		t.Fatal(err)
	}
	subscription, err := repository.CreateFeed(
		ctx, "https://example.com/folders.xml", "Folders", nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	exists, err := repository.MergeFeedFoldersByURL(
		ctx, subscription.URL, []int64{parent.ID, child.ID},
	)
	if err != nil || !exists {
		t.Fatalf("merge failed: exists=%v err=%v", exists, err)
	}
	updated, err := repository.Feed(ctx, subscription.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(updated.FolderIDs) != 2 {
		t.Fatalf("expected two folder memberships, got %#v", updated.FolderIDs)
	}
	if err := repository.UpdateFolder(ctx, parent.ID, parent.Name, &child.ID); err == nil {
		t.Fatal("expected moving a folder into its child to fail")
	}
	upsert, err := repository.UpsertArticle(ctx, ArticleInput{
		FeedID: subscription.ID, ExternalID: "nested-one",
		URL: "https://example.com/nested-one", Title: "Nested one",
		ContentHTML: "<p>Nested</p>", PlainText: "Nested", Summary: "Nested",
		SortAt: 10, FetchedAt: 10, ContentHash: "nested-one",
	})
	if err != nil {
		t.Fatal(err)
	}
	items, err := repository.ListArticles(ctx, ArticleQuery{
		FolderID: parent.ID, Status: "unread", Limit: 50,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].ID != upsert.ID {
		t.Fatalf("parent scope should include and deduplicate child articles: %#v", items)
	}
	folders, err := repository.Folders(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, folder := range folders {
		if folder.ID == parent.ID && folder.Unread != 1 {
			t.Fatalf("parent unread count = %d, want 1", folder.Unread)
		}
	}
	descendants, err := repository.FolderAndDescendantIDs(ctx, parent.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(descendants) != 2 {
		t.Fatalf("descendants = %#v, want parent and child", descendants)
	}
	if marked, err := repository.MarkAllRead(ctx, 0, parent.ID, 0); err != nil || marked != 1 {
		t.Fatalf("recursive mark read = %d, err=%v", marked, err)
	}
	if err := repository.DeleteFolder(ctx, parent.ID); err != nil {
		t.Fatal(err)
	}
	folders, err = repository.Folders(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(folders) != 1 || folders[0].ID != child.ID || folders[0].ParentID != nil {
		t.Fatalf("deleting parent should preserve and reparent child: %#v", folders)
	}
	updated, err = repository.Feed(ctx, subscription.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(updated.FolderIDs) != 1 || updated.FolderIDs[0] != child.ID {
		t.Fatalf("feed memberships after parent delete: %#v", updated.FolderIDs)
	}
}

func TestHideFromAllExcludesGlobalStream(t *testing.T) {
	t.Parallel()
	repository, err := Open(filepath.Join(t.TempDir(), "voidrss.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { repository.Close() })
	ctx := context.Background()
	folder, err := repository.CreateFolder(ctx, "Noisy", nil)
	if err != nil {
		t.Fatal(err)
	}
	visible, err := repository.CreateFeed(
		ctx, "https://example.com/visible.xml", "Visible", nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	hidden, err := repository.CreateFeed(
		ctx, "https://example.com/hidden.xml", "Hidden", []int64{folder.ID},
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := repository.UpdateFeed(ctx, hidden.ID, hidden.Title, true, true,
		hidden.RefreshIntervalSeconds, hidden.ExtractionMode, hidden.FolderIDs,
	); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UnixMilli()
	if _, err := repository.UpsertArticle(ctx, ArticleInput{
		FeedID: visible.ID, ExternalID: "vis-1", Title: "Visible article",
		SortAt: now, FetchedAt: now, ContentHash: "vis-1",
	}); err != nil {
		t.Fatal(err)
	}
	hiddenArticle, err := repository.UpsertArticle(ctx, ArticleInput{
		FeedID: hidden.ID, ExternalID: "hid-1", Title: "Hidden article",
		SortAt: now + 1, FetchedAt: now + 1, ContentHash: "hid-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	allItems, err := repository.ListArticles(ctx, ArticleQuery{Status: "unread", Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	if len(allItems) != 1 || allItems[0].FeedID != visible.ID {
		t.Fatalf("All stream should exclude hidden feeds: %#v", allItems)
	}
	feedItems, err := repository.ListArticles(ctx, ArticleQuery{
		FeedID: hidden.ID, Status: "unread", Limit: 50,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(feedItems) != 1 || feedItems[0].ID != hiddenArticle.ID {
		t.Fatalf("feed scope should still list hidden feed: %#v", feedItems)
	}
	folderItems, err := repository.ListArticles(ctx, ArticleQuery{
		FolderID: folder.ID, Status: "unread", Limit: 50,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(folderItems) != 1 || folderItems[0].ID != hiddenArticle.ID {
		t.Fatalf("folder scope should still list hidden feed: %#v", folderItems)
	}
	if err := repository.SetArticleState(ctx, hiddenArticle.ID, "starred", true); err != nil {
		t.Fatal(err)
	}
	starred, err := repository.ListArticles(ctx, ArticleQuery{Status: "starred", Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	if len(starred) != 1 || starred[0].ID != hiddenArticle.ID {
		t.Fatalf("starred should include hidden feed articles: %#v", starred)
	}
	stats, err := repository.Stats(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// visible unread only (hidden article is still unread but excluded from All badge)
	if stats.Unread != 1 {
		t.Fatalf("stats.Unread = %d, want 1 (exclude hide_from_all)", stats.Unread)
	}
	if marked, err := repository.MarkAllRead(ctx, 0, 0, 0); err != nil || marked != 1 {
		t.Fatalf("global mark read = %d, err=%v (should only mark visible)", marked, err)
	}
	// Hidden feed unread remains until marked in its own scope.
	feedUnread, err := repository.ListArticles(ctx, ArticleQuery{
		FeedID: hidden.ID, Status: "unread", Limit: 50,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(feedUnread) != 1 {
		t.Fatalf("hidden feed unread after global mark-read: %#v", feedUnread)
	}
	// Bulk show again restores All stream membership.
	if err := repository.BulkSetFeedsHideFromAll(ctx, []int64{hidden.ID}, false); err != nil {
		t.Fatal(err)
	}
	restored, err := repository.ListArticles(ctx, ArticleQuery{Status: "unread", Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	if len(restored) != 1 || restored[0].FeedID != hidden.ID {
		t.Fatalf("after unhide, All should show remaining unread: %#v", restored)
	}
}

func TestBulkFeedOrganizationAndFolderOrder(t *testing.T) {
	t.Parallel()
	repository, err := Open(filepath.Join(t.TempDir(), "voidrss.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { repository.Close() })
	ctx := context.Background()
	firstFolder, err := repository.CreateFolder(ctx, "First", nil)
	if err != nil {
		t.Fatal(err)
	}
	secondFolder, err := repository.CreateFolder(ctx, "Second", nil)
	if err != nil {
		t.Fatal(err)
	}
	subscription, err := repository.CreateFeed(
		ctx, "https://example.com/bulk.xml", "Bulk", nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := repository.BulkUpdateFeedFolders(
		ctx, []int64{subscription.ID}, "add", firstFolder.ID, 0,
	); err != nil {
		t.Fatal(err)
	}
	if err := repository.BulkUpdateFeedFolders(
		ctx, []int64{subscription.ID}, "move", secondFolder.ID, firstFolder.ID,
	); err != nil {
		t.Fatal(err)
	}
	updated, err := repository.Feed(ctx, subscription.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(updated.FolderIDs) != 1 || updated.FolderIDs[0] != secondFolder.ID {
		t.Fatalf("bulk move memberships = %#v", updated.FolderIDs)
	}
	if err := repository.BulkSetFeedsEnabled(ctx, []int64{subscription.ID}, false); err != nil {
		t.Fatal(err)
	}
	updated, err = repository.Feed(ctx, subscription.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Enabled {
		t.Fatal("bulk disable did not update the feed")
	}
	if err := repository.ReorderFolders(
		ctx, nil, []int64{secondFolder.ID, firstFolder.ID},
	); err != nil {
		t.Fatal(err)
	}
	folders, err := repository.Folders(ctx)
	if err != nil {
		t.Fatal(err)
	}
	positions := map[int64]int{}
	for _, folder := range folders {
		positions[folder.ID] = folder.Position
	}
	if positions[secondFolder.ID] != 0 || positions[firstFolder.ID] != 1 {
		t.Fatalf("folder positions = %#v", positions)
	}
	if _, err := repository.UpsertArticle(ctx, ArticleInput{
		FeedID: subscription.ID, ExternalID: "loose",
		URL: "https://example.com/loose", Title: "Loose",
		ContentHTML: "<p>Loose</p>", PlainText: "Loose", Summary: "Loose",
		SortAt: 20, FetchedAt: 20, ContentHash: "loose",
	}); err != nil {
		t.Fatal(err)
	}
	if err := repository.BulkUpdateFeedFolders(
		ctx, []int64{subscription.ID}, "remove", secondFolder.ID, 0,
	); err != nil {
		t.Fatal(err)
	}
	items, err := repository.ListArticles(ctx, ArticleQuery{
		FolderID: -1, Status: "unread", Limit: 50,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].FeedID != subscription.ID {
		t.Fatalf("unfoldered scope = %#v", items)
	}
	if marked, err := repository.MarkAllRead(ctx, 0, -1, 0); err != nil || marked != 1 {
		t.Fatalf("unfoldered mark read = %d, err=%v", marked, err)
	}
}

func TestRefreshOperationProgress(t *testing.T) {
	t.Parallel()
	repository, err := Open(filepath.Join(t.TempDir(), "voidrss.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { repository.Close() })
	ctx := context.Background()
	first, _ := repository.CreateFeed(ctx, "https://example.com/one.xml", "One", nil)
	second, _ := repository.CreateFeed(ctx, "https://example.com/two.xml", "Two", nil)
	operation, err := repository.CreateRefreshOperation(
		ctx, "operation", "all", []int64{first.ID, second.ID},
	)
	if err != nil {
		t.Fatal(err)
	}
	if operation.Total != 2 || operation.Status != "running" {
		t.Fatalf("unexpected new operation: %#v", operation)
	}
	if err := repository.CompleteRefreshFeed(ctx, operation.ID, first.ID, nil); err != nil {
		t.Fatal(err)
	}
	if err := repository.CompleteRefreshFeed(
		ctx, operation.ID, second.ID, errors.New("offline"),
	); err != nil {
		t.Fatal(err)
	}
	operation, err = repository.RefreshOperation(ctx, operation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if operation.Status != "complete" || operation.Completed != 2 ||
		operation.Succeeded != 1 || operation.Failed != 1 {
		t.Fatalf("unexpected final operation: %#v", operation)
	}
}

func TestUpsertPreservesArticleState(t *testing.T) {
	t.Parallel()
	repository, err := Open(filepath.Join(t.TempDir(), "voidrss.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { repository.Close() })
	ctx := context.Background()
	subscription, err := repository.CreateFeed(ctx, "https://example.com/rss", "Example", nil)
	if err != nil {
		t.Fatal(err)
	}
	input := ArticleInput{
		FeedID: subscription.ID, ExternalID: "stable-guid", URL: "https://example.com/post",
		Title: "Original", SortAt: 1, FetchedAt: 1, ContentHash: "one",
	}
	first, err := repository.UpsertArticle(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	if err := repository.SetArticleState(ctx, first.ID, "starred", true); err != nil {
		t.Fatal(err)
	}
	input.Title = "Updated"
	input.ContentHash = "two"
	second, err := repository.UpsertArticle(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	if !second.Updated || second.ID != first.ID {
		t.Fatalf("unexpected update result: %#v", second)
	}
	article, err := repository.Article(ctx, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if article.StarredAt == nil || article.Title != "Updated" {
		t.Fatalf("state or update lost: %#v", article)
	}
}

func TestWebFeedAndArchiveStateRoundTrip(t *testing.T) {
	t.Parallel()
	repository, err := Open(filepath.Join(t.TempDir(), "voidrss.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { repository.Close() })
	ctx := context.Background()
	definition := WebFeedDefinition{
		ItemSelector: "article", TitleSelector: "h2", LinkSelector: "a",
		ContentSelector: ".body",
	}
	subscription, err := repository.CreateWebFeed(
		ctx, "https://example.com/news", "News", nil, definition,
	)
	if err != nil {
		t.Fatal(err)
	}
	if subscription.WebFeed == nil ||
		subscription.WebFeed.ItemSelector != definition.ItemSelector {
		t.Fatalf("web feed definition was not hydrated: %#v", subscription)
	}
	upsert, err := repository.UpsertArticle(ctx, ArticleInput{
		FeedID: subscription.ID, ExternalID: "one", URL: "https://example.com/one",
		Title: "One", SortAt: 10, FetchedAt: 10, ContentHash: "one",
	})
	if err != nil {
		t.Fatal(err)
	}
	label, err := repository.EnsureLabel(ctx, "Keep", "#abcdef")
	if err != nil {
		t.Fatal(err)
	}
	readAt, starredAt := int64(20), int64(30)
	if err := repository.RestoreArticleState(
		ctx, upsert.ID, &readAt, &starredAt, nil, []int64{label.ID},
	); err != nil {
		t.Fatal(err)
	}
	exported, err := repository.ArticlesForArchive(ctx, true, true, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(exported) != 1 || exported[0].Article.StarredAt == nil ||
		len(exported[0].Article.LabelIDs) != 1 {
		t.Fatalf("archive state was not selected: %#v", exported)
	}
}
