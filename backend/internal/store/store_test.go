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
	items, err := repository.ListArticles(ctx, ArticleQuery{TagID: tags[0].ID, Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || len(items[0].SourceTags) != 2 ||
		len(items[0].LabelIDs) != 1 || items[0].FeedIconURL != "" {
		t.Fatalf("article metadata was not hydrated: %#v", items)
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
