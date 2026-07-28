<script lang="ts">
  import { onMount } from 'svelte';

  import { api } from './lib/api';
  import {
    UNFOLDERED_ID,
    buildSubscriptionNavRows,
    expandForScope,
    loadExpandedFolderIDs,
    saveExpandedFolderIDs
  } from './lib/subscriptionTree';
  import { buildVisibleTagFacets } from './lib/tagFacets';
  import type {
    Appearance,
    Article,
    Bootstrap,
    Cleanup,
    Feed,
    Folder,
    Reading,
    RefreshOperation,
    SourceTagFacet,
    TagMatchMode,
    WebFeedDefinition,
    WebFeedPreview
  } from './lib/types';

  type Scope = {
    kind: 'all' | 'starred' | 'feed' | 'folder' | 'label';
    id?: number;
    title: string;
  };

  const defaultArticleListRatio = 0.32;
  const minimumArticleListRatio = 0.14;
  const maximumArticleListRatio = 0.72;
  const minimumArticleListWidth = 280;
  const minimumReaderWidth = 360;

  const defaultAppearance: Appearance = {
    theme: 'system',
    density: 'comfortable',
    uiFont: 'system',
    readerFont: 'spectral',
    readerWidth: 720,
    fontSize: 18,
    lineHeight: 1.65,
    sidebarWidth: 224,
    sidebarCollapsed: false,
    articleListRatio: defaultArticleListRatio,
    showFeedIcons: true
  };
  const defaultReading: Reading = {
    markRead: 'open',
    defaultView: 'split',
    showThumbnails: true,
    extractionMode: 'smart'
  };
  const defaultCleanup: Cleanup = {
    enabled: false,
    maxAgeDays: 180,
    maxArticlesPerFeed: 2000,
    protectUnread: true,
    protectStarred: true,
    protectLabelled: true
  };
  const emptyWebFeed: WebFeedDefinition = {
    itemSelector: '',
    titleSelector: '',
    linkSelector: '',
    contentSelector: '',
    summarySelector: '',
    dateSelector: '',
    dateFormat: '',
    authorSelector: '',
    thumbnailSelector: ''
  };

  let data: Bootstrap | null = null;
  let articles: Article[] = [];
  let selected: Article | null = null;
  let scope: Scope = { kind: 'all', title: 'All articles' };
  let status = 'unread';
  let sort = 'newest';
  let search = '';
  let searchTimer: ReturnType<typeof setTimeout>;
  let nextCursor = '';
  let loading = true;
  let loadingMore = false;
  let error = '';
  let sidebarOpen = true;
  let sidebarResizing = false;
  let articleListResizing = false;
  let sidebarFilter = '';
  let expandedFolderIDs: number[] = [];
  let mobilePane: 'nav' | 'list' | 'reader' = 'list';
  let mobileLayout = false;
  let addFeedOpen = false;
  let moreOpen = false;
  type MoreTab = 'feeds' | 'folders' | 'labels' | 'data' | 'settings';
  let moreTab: MoreTab = 'feeds';
  let addMode: 'feed' | 'web' = 'feed';
  let addURL = '';
  let addTitle = '';
  let addFolderID = 0;
  let addBusy = false;
  let webFeedDraft: WebFeedDefinition = { ...emptyWebFeed };
  let webFeedPreview: WebFeedPreview | null = null;
  let webPreviewBusy = false;
  let managedWebPreviewFeedID = 0;
  let managerBusy = false;
  let newFolderName = '';
  let newFolderParent = 0;
  let newLabelName = '';
  let newLabelColor = '#5f9f87';
  let toast = '';
  let appearance: Appearance = defaultAppearance;
  let reading: Reading = defaultReading;
  let cleanup: Cleanup = defaultCleanup;
  let view: 'split' | 'list' | 'reader' = 'split';
  let cleanupPreview:
    | { candidateArticles: number; estimatedBytes: number; enabled: boolean }
    | null = null;
  let extracting = false;
  let labelMenuOpen = false;
  let viewOptionsOpen = false;
  let labelFilter = 0;
  let tagFilters: number[] = [];
  let tagMode: TagMatchMode = 'any';
  let filterPanelOpen = false;
  let tagFacets: SourceTagFacet[] = [];
  let tagFacetSearch = '';
  let tagFacetSort: 'alpha' | 'count' = 'alpha';
  let loadingTagFacets = false;
  let expandedFeedID = 0;
  let expandedFolderID = 0;
  let feedManagerSearch = '';
  let feedManagerFilter: 'all' | 'enabled' | 'disabled' | 'errors' | 'unfoldered' = 'all';
  let feedManagerSort: 'name' | 'unread' | 'errors' = 'name';
  let feedFolderAddQuery = '';
  let feedFolderPickerOpen = false;
  let folderMemberFilter = '';
  let folderAddQuery = '';
  let folderAddPickerOpen = false;
  let unfolderedSearch = '';
  let navMenu: null | { kind: 'feed' | 'folder'; id: number } = null;
  let refreshOperation: RefreshOperation | null = null;
  let refreshTimer: number | undefined;
  let opmlExportScope:
    | 'all'
    | 'enabled'
    | 'disabled'
    | 'errors'
    | 'unfoldered'
    | 'folder' = 'all';
  let opmlExportFolderID = 0;
  let archiveSubscriptions = true;
  let archiveSaved = true;
  let archiveLabelled = false;
  let archiveState = false;
  let archiveContent = true;

  onMount(() => {
    expandedFolderIDs = loadExpandedFolderIDs();
    const media = window.matchMedia('(max-width: 920px)');
    const updateMobileLayout = () => {
      mobileLayout = media.matches;
    };
    const updateArticleListWidth = () => applyArticleListWidth(appearance);
    updateMobileLayout();
    media.addEventListener('change', updateMobileLayout);
    window.addEventListener('resize', updateArticleListWidth);
    void (async () => {
      await loadBootstrap();
      ensureScopeVisibleInTree();
      await loadArticles();
      try {
        refreshOperation = await api.activeRefresh();
        if (refreshOperation) pollRefresh(refreshOperation.id);
      } catch {
        // Refresh progress is helpful but should never block the reader.
      }
    })();
    return () => {
      media.removeEventListener('change', updateMobileLayout);
      window.removeEventListener('resize', updateArticleListWidth);
      if (refreshTimer) window.clearTimeout(refreshTimer);
    };
  });

  $: applyAppearance(appearance);

  $: subscriptionNavRows = buildSubscriptionNavRows(
    data?.folders ?? [],
    data?.feeds ?? [],
    expandedFolderIDs,
    sidebarFilter
  );

  $: filteredLabels = (data?.labels ?? []).filter((label) => {
    const q = sidebarFilter.trim().toLowerCase();
    if (!q) return true;
    return label.name.toLowerCase().includes(q);
  });

  async function loadBootstrap() {
    try {
      data = await api.bootstrap();
      const storedAppearance = data.settings.appearance as Partial<Appearance> | undefined;
      const storedReaderFont = (
        data.settings.appearance as unknown as Record<string, unknown> | undefined
      )?.readerFont;
      const nextAppearance = {
        ...defaultAppearance,
        ...storedAppearance,
        readerFont:
          storedReaderFont === 'serif'
            ? 'spectral'
            : (storedReaderFont as Appearance['readerFont'] | undefined) ??
              defaultAppearance.readerFont
      };
      nextAppearance.articleListRatio = normalizeArticleListRatio(
        nextAppearance.articleListRatio
      );
      appearance = nextAppearance;
      reading = { ...defaultReading, ...data.settings.reading };
      cleanup = { ...defaultCleanup, ...data.settings.cleanup };
      view = reading.defaultView;
      sidebarOpen = !appearance.sidebarCollapsed;
    } catch (cause) {
      error = message(cause);
    }
  }

  function articleScopeParams() {
    const params = new URLSearchParams({
      status: scope.kind === 'starred' ? 'starred' : status
    });
    if (scope.kind === 'feed' && scope.id) params.set('feedId', String(scope.id));
    if (scope.kind === 'folder' && scope.id) params.set('folderId', String(scope.id));
    if (scope.kind === 'label' && scope.id) params.set('labelId', String(scope.id));
    if (scope.kind !== 'label' && labelFilter) params.set('labelId', String(labelFilter));
    if (search.trim()) params.set('q', search.trim());
    return params;
  }

  async function loadArticles(append = false) {
    if (append && !nextCursor) return;
    append ? (loadingMore = true) : (loading = true);
    error = '';
    const params = articleScopeParams();
    params.set('limit', '50');
    params.set('sort', sort);
    for (const id of tagFilters) params.append('tagId', String(id));
    if (tagFilters.length && tagMode !== 'any') params.set('tagMode', tagMode);
    if (append) params.set('cursor', nextCursor);
    try {
      const page = await api.articles(params);
      articles = append ? [...articles, ...page.articles] : page.articles;
      nextCursor = page.nextCursor ?? '';
      if (!append && selected && !articles.some((item) => item.id === selected?.id)) {
        selected = null;
      }
    } catch (cause) {
      error = message(cause);
    } finally {
      loading = false;
      loadingMore = false;
    }
  }

  async function loadTagFacets() {
    loadingTagFacets = true;
    try {
      const result = await api.tagFacets(articleScopeParams());
      tagFacets = result.tags ?? [];
    } catch (cause) {
      showToast(message(cause));
    } finally {
      loadingTagFacets = false;
    }
  }

  async function chooseScope(next: Scope) {
    scope = next;
    selected = null;
    tagFilters = [];
    mobilePane = 'list';
    ensureScopeVisibleInTree();
    await loadArticles();
    if (filterPanelOpen) await loadTagFacets();
  }

  function ensureScopeVisibleInTree() {
    if (!data) return;
    const next = expandForScope(data.folders, data.feeds, scope, expandedFolderIDs);
    if (
      next.length !== expandedFolderIDs.length ||
      next.some((id) => !expandedFolderIDs.includes(id))
    ) {
      expandedFolderIDs = next;
      saveExpandedFolderIDs(expandedFolderIDs);
    }
  }

  function toggleFolderExpand(folderId: number) {
    expandedFolderIDs = expandedFolderIDs.includes(folderId)
      ? expandedFolderIDs.filter((id) => id !== folderId)
      : [...expandedFolderIDs, folderId];
    saveExpandedFolderIDs(expandedFolderIDs);
  }

  function openMore(tab: MoreTab = 'feeds') {
    moreTab = tab;
    moreOpen = true;
  }

  function closeMore() {
    moreOpen = false;
  }

  function moreHeading(): string {
    switch (moreTab) {
      case 'feeds':
        return 'Feeds';
      case 'folders':
        return 'Folders';
      case 'labels':
        return 'Labels';
      case 'data':
        return 'Data';
      case 'settings':
        return 'Settings';
    }
  }

  /** Single control: first click selects (+ expands); click again toggles expand only. */
  function activateFolder(folderId: number, name: string) {
    const isSelected = scope.kind === 'folder' && scope.id === folderId;
    if (!isSelected) {
      void chooseScope({ kind: 'folder', id: folderId, title: name });
      return;
    }
    // While filtering, branches are auto-expanded — keep selection only.
    if (sidebarFilter.trim()) return;
    toggleFolderExpand(folderId);
  }

  function activateUnfoldered() {
    if (sidebarFilter.trim()) return;
    toggleFolderExpand(UNFOLDERED_ID);
  }

  function toggleFilterPanel() {
    filterPanelOpen = !filterPanelOpen;
    if (filterPanelOpen) void loadTagFacets();
  }

  function toggleTagFilter(tagID: number) {
    if (tagFilters.includes(tagID)) {
      tagFilters = tagFilters.filter((id) => id !== tagID);
    } else {
      tagFilters = [...tagFilters, tagID];
    }
    void loadArticles();
  }

  function setTagMode(mode: TagMatchMode) {
    if (tagMode === mode) return;
    tagMode = mode;
    if (tagFilters.length) void loadArticles();
  }

  function removeTagFilter(tagID: number) {
    tagFilters = tagFilters.filter((id) => id !== tagID);
    void loadArticles();
  }

  // Reactive so sort/search/facet updates always recompute the panel list.
  $: visibleTags = buildVisibleTagFacets(
    tagFacets,
    tagFilters,
    tagFacetSearch,
    tagFacetSort,
    data?.sourceTags ?? []
  );

  function tagDisplayName(tagID: number) {
    return (
      tagFacets.find((tag) => tag.id === tagID)?.name ||
      data?.sourceTags.find((tag) => tag.id === tagID)?.name ||
      `Tag ${tagID}`
    );
  }

  async function openArticle(article: Article) {
    try {
      labelMenuOpen = false;
      selected = await api.article(article.id);
      mobilePane = 'reader';
      if (!selected.readAt && reading.markRead === 'open') {
        selected = await api.patchArticle(selected.id, { read: true });
        articles = articles.map((item) =>
          item.id === selected?.id ? { ...item, readAt: selected.readAt } : item
        );
        if (data) {
          data = { ...data, stats: { ...data.stats, unread: Math.max(0, data.stats.unread - 1) } };
        }
      }
      maybeExtract(selected);
    } catch (cause) {
      showToast(message(cause));
    }
  }

  async function toggleState(field: 'read' | 'starred' | 'archived') {
    if (!selected) return;
    const current =
      field === 'read' ? selected.readAt : field === 'starred' ? selected.starredAt : selected.archivedAt;
    try {
      selected = await api.patchArticle(selected.id, { [field]: !current });
      articles = articles.map((item) => (item.id === selected?.id ? { ...item, ...selected } : item));
      showToast(
        field === 'starred'
          ? selected.starredAt
            ? 'Saved'
            : 'Removed from saved'
          : field === 'read'
            ? selected.readAt
              ? 'Marked read'
              : 'Marked unread'
            : 'Archived'
      );
    } catch (cause) {
      showToast(message(cause));
    }
  }

  async function extractArticle(article = selected, quiet = false) {
    if (!article || extracting || article.extractionStatus === 'ready') return;
    extracting = true;
    try {
      const extracted = await api.extractArticle(article.id);
      if (selected?.id === extracted.id) selected = extracted;
      articles = articles.map((item) => (item.id === extracted.id ? { ...item, ...extracted } : item));
      if (!quiet) showToast('Reader view extracted');
    } catch (cause) {
      if (!quiet) showToast(message(cause));
    } finally {
      extracting = false;
    }
  }

  function maybeExtract(article: Article) {
    if (article.extractionStatus === 'ready' || !article.url) return;
    if (
      article.extractionStatus === 'failed' &&
      Date.now() - article.updatedAt < 6 * 60 * 60 * 1000
    ) {
      return;
    }
    const feedPolicy =
      data?.feeds.find((feed) => feed.id === article.feedId)?.extractionMode ?? 'inherit';
    if (feedPolicy === 'never' || feedPolicy === 'manual') return;
    const shouldExtract =
      feedPolicy === 'always' ||
      ((feedPolicy === 'smart' || feedPolicy === 'inherit') &&
        reading.extractionMode === 'smart' &&
        feedContentLooksIncomplete(article));
    if (shouldExtract) void extractArticle(article, true);
  }

  function feedContentLooksIncomplete(article: Article) {
    const markup = article.contentHtml ?? '';
    const text = markup
      .replace(/<script[\s\S]*?<\/script>/gi, ' ')
      .replace(/<style[\s\S]*?<\/style>/gi, ' ')
      .replace(/<[^>]+>/g, ' ')
      .replace(/\s+/g, ' ')
      .trim();
    return (
      text.length < 900 ||
      /(?:continue|read more|view article|full story)\s*(?:…|\.\.\.|→|»)?$/i.test(text)
    );
  }

  async function toggleLabel(labelID: number) {
    if (!selected) return;
    const labelIDs = selected.labelIds.includes(labelID)
      ? selected.labelIds.filter((id) => id !== labelID)
      : [...selected.labelIds, labelID];
    try {
      selected = await api.patchArticle(selected.id, { labelIds: labelIDs });
      articles = articles.map((item) =>
        item.id === selected?.id ? { ...item, labelIds: selected.labelIds } : item
      );
    } catch (cause) {
      showToast(message(cause));
    }
  }

  async function markScopeRead() {
    try {
      const result = await api.markRead({
        feedId: scope.kind === 'feed' ? scope.id : undefined,
        folderId: scope.kind === 'folder' ? scope.id : undefined,
        before: Date.now()
      });
      showToast(`${result.updated} article${result.updated === 1 ? '' : 's'} marked read`);
      await Promise.all([loadBootstrap(), loadArticles()]);
    } catch (cause) {
      showToast(message(cause));
    }
  }

  async function addFeed() {
    if (!addURL.trim()) return;
    const creatingWebFeed = addMode === 'web';
    addBusy = true;
    try {
      await api.createFeed({
        url: addURL.trim(),
        title: addTitle.trim() || undefined,
        folderIds: addFolderID ? [addFolderID] : undefined,
        webFeed: creatingWebFeed ? webFeedDraft : undefined
      });
      addURL = '';
      addTitle = '';
      addFolderID = 0;
      webFeedDraft = { ...emptyWebFeed };
      webFeedPreview = null;
      addMode = 'feed';
      addFeedOpen = false;
      showToast(
        creatingWebFeed
          ? 'Web feed created and first refresh started'
          : 'Feed added and first refresh started'
      );
      await loadBootstrap();
    } catch (cause) {
      showToast(message(cause));
    } finally {
      addBusy = false;
    }
  }

  async function previewWebFeed() {
    if (!addURL.trim()) return;
    webPreviewBusy = true;
    webFeedPreview = null;
    try {
      webFeedPreview = await api.previewWebFeed(addURL.trim(), webFeedDraft);
      if (!addTitle.trim() && webFeedPreview.title) addTitle = webFeedPreview.title;
    } catch (cause) {
      showToast(message(cause));
    } finally {
      webPreviewBusy = false;
    }
  }

  async function previewManagedWebFeed(feed: Feed) {
    if (!feed.webFeed) return;
    managedWebPreviewFeedID = feed.id;
    try {
      const preview = await api.previewWebFeed(feed.url, feed.webFeed);
      showToast(
        `${preview.count} item${preview.count === 1 ? '' : 's'} matched; selectors are valid`
      );
    } catch (cause) {
      showToast(message(cause));
    } finally {
      managedWebPreviewFeedID = 0;
    }
  }

  async function refreshCurrentView() {
    const requestScope = {
      feedId: scope.kind === 'feed' ? scope.id : undefined,
      folderId: scope.kind === 'folder' ? scope.id : undefined
    };
    try {
      refreshOperation = await api.startRefresh(requestScope);
      if (refreshOperation.total === 0) {
        showToast('No enabled feeds in this view');
        refreshOperation = null;
        return;
      }
      showToast(
        `Refreshing ${refreshOperation.total} feed${refreshOperation.total === 1 ? '' : 's'}`
      );
      pollRefresh(refreshOperation.id);
    } catch (cause) {
      showToast(message(cause));
    }
  }

  async function pollRefresh(operationID: string) {
    if (refreshTimer) window.clearTimeout(refreshTimer);
    try {
      const progress = await api.refreshProgress(operationID);
      refreshOperation = progress;
      if (progress.status === 'complete') {
        await Promise.all([loadBootstrap(), loadArticles()]);
        showToast(
          progress.failed
            ? `Refresh finished: ${progress.succeeded} succeeded, ${progress.failed} failed`
            : `Refreshed ${progress.succeeded} feed${progress.succeeded === 1 ? '' : 's'}`
        );
        refreshTimer = window.setTimeout(() => {
          if (refreshOperation?.id === operationID) refreshOperation = null;
        }, 2400);
        return;
      }
      refreshTimer = window.setTimeout(() => pollRefresh(operationID), 900);
    } catch (cause) {
      refreshOperation = null;
      showToast(message(cause));
    }
  }

  async function updateFeed(
    feed: Feed,
    patch: Partial<Feed>,
    options: { quiet?: boolean } = {}
  ) {
    managerBusy = true;
    try {
      await api.patchFeed(feed.id, {
        title: patch.title ?? feed.title,
        enabled: patch.enabled ?? feed.enabled,
        refreshIntervalSeconds:
          patch.refreshIntervalSeconds ?? feed.refreshIntervalSeconds,
        extractionMode: patch.extractionMode ?? feed.extractionMode,
        folderIds: patch.folderIds ?? feed.folderIds,
        webFeed: patch.webFeed
      });
      await loadBootstrap();
      if (!options.quiet) showToast('Feed updated');
    } catch (cause) {
      showToast(message(cause));
    } finally {
      managerBusy = false;
    }
  }

  async function deleteFeed(feed: Feed) {
    if (!window.confirm(`Delete “${feed.title}” and all of its articles?`)) return;
    managerBusy = true;
    try {
      await api.deleteFeed(feed.id);
      if (scope.kind === 'feed' && scope.id === feed.id) {
        scope = { kind: 'all', title: 'All articles' };
        selected = null;
        await loadArticles();
      }
      await loadBootstrap();
      showToast('Feed deleted');
    } catch (cause) {
      showToast(message(cause));
    } finally {
      managerBusy = false;
    }
  }

  async function createFolder() {
    if (!newFolderName.trim()) return;
    managerBusy = true;
    try {
      await api.createFolder({
        name: newFolderName.trim(),
        parentId: newFolderParent || undefined
      });
      newFolderName = '';
      newFolderParent = 0;
      await loadBootstrap();
      showToast('Folder created');
    } catch (cause) {
      showToast(message(cause));
    } finally {
      managerBusy = false;
    }
  }

  async function deleteFolder(id: number, name: string) {
    if (!window.confirm(`Delete folder “${name}”? Its feeds will be kept.`)) return;
    try {
      await api.deleteFolder(id);
      await loadBootstrap();
      showToast('Folder deleted');
    } catch (cause) {
      showToast(message(cause));
    }
  }

  async function updateFolder(folder: Folder, name: string, parentID?: number) {
    if (!name.trim()) return;
    managerBusy = true;
    try {
      await api.patchFolder(folder.id, {
        name: name.trim(),
        parentId: parentID || undefined
      });
      await loadBootstrap();
      showToast('Folder updated');
    } catch (cause) {
      showToast(message(cause));
    } finally {
      managerBusy = false;
    }
  }

  function addFeedToFolder(feed: Feed, folderID: number) {
    if (!folderID || feed.folderIds.includes(folderID)) return;
    void updateFeed(feed, { folderIds: [...feed.folderIds, folderID] }, { quiet: true });
  }

  function removeFeedFromFolder(feed: Feed, folderID: number) {
    if (!feed.folderIds.includes(folderID)) return;
    void updateFeed(
      feed,
      { folderIds: feed.folderIds.filter((id) => id !== folderID) },
      { quiet: true }
    );
  }

  const feedPickerSoftCap = 50;

  function toggleExpandFeed(feedID: number) {
    expandedFeedID = expandedFeedID === feedID ? 0 : feedID;
    feedFolderAddQuery = '';
    feedFolderPickerOpen = expandedFeedID === feedID;
    navMenu = null;
  }

  function toggleExpandFolder(folderID: number) {
    expandedFolderID = expandedFolderID === folderID ? 0 : folderID;
    folderMemberFilter = '';
    folderAddQuery = '';
    folderAddPickerOpen = false;
    unfolderedSearch = '';
    navMenu = null;
  }

  function matchesFeedQuery(feed: Feed, query: string) {
    const q = query.trim().toLowerCase();
    if (!q) return true;
    return (
      feed.title.toLowerCase().includes(q) ||
      feed.url.toLowerCase().includes(q) ||
      feed.siteUrl.toLowerCase().includes(q) ||
      feed.lastError.toLowerCase().includes(q)
    );
  }

  function listManagedFeeds(
    feeds: Feed[],
    search: string,
    filter: typeof feedManagerFilter,
    sortMode: typeof feedManagerSort
  ): Feed[] {
    const filtered = feeds.filter((feed) => {
      if (!matchesFeedQuery(feed, search)) return false;
      if (filter === 'enabled') return feed.enabled;
      if (filter === 'disabled') return !feed.enabled;
      if (filter === 'errors') return feed.consecutiveFailures > 0;
      if (filter === 'unfoldered') return feed.folderIds.length === 0;
      return true;
    });
    return filtered.sort((a, b) => {
      if (sortMode === 'unread') return b.unread - a.unread || a.title.localeCompare(b.title);
      if (sortMode === 'errors') {
        return (
          b.consecutiveFailures - a.consecutiveFailures || a.title.localeCompare(b.title)
        );
      }
      return a.title.localeCompare(b.title);
    });
  }

  function listFolderMembers(feeds: Feed[], folderID: number, filter: string): Feed[] {
    return feeds
      .filter((feed) => feed.folderIds.includes(folderID))
      .filter((feed) => matchesFeedQuery(feed, filter))
      .sort((a, b) => a.title.localeCompare(b.title));
  }

  function listFolderAddCandidates(feeds: Feed[], folderID: number, query: string): Feed[] {
    return feeds
      .filter((feed) => !feed.folderIds.includes(folderID))
      .filter((feed) => matchesFeedQuery(feed, query))
      .sort((a, b) => a.title.localeCompare(b.title));
  }

  function listUnfolderedFeeds(feeds: Feed[], filter: string): Feed[] {
    return feeds
      .filter((feed) => feed.folderIds.length === 0)
      .filter((feed) => matchesFeedQuery(feed, filter))
      .sort((a, b) => a.title.localeCompare(b.title));
  }

  function listFeedFolderCandidates(
    folders: Folder[],
    feed: Feed,
    query: string
  ): Folder[] {
    const q = query.trim().toLowerCase();
    return folders
      .filter((folder) => !feed.folderIds.includes(folder.id))
      .filter((folder) => !q || folder.name.toLowerCase().includes(q))
      .sort((a, b) => a.name.localeCompare(b.name));
  }

  // Explicit reactive deps (pass data in) so lists refresh after bootstrap loads.
  $: allFeeds = data?.feeds ?? [];
  $: allFolders = data?.folders ?? [];
  $: managedFeeds = listManagedFeeds(
    allFeeds,
    feedManagerSearch,
    feedManagerFilter,
    feedManagerSort
  );
  $: openFolderMembers =
    expandedFolderID > 0
      ? listFolderMembers(allFeeds, expandedFolderID, folderMemberFilter)
      : [];
  $: openFolderAddAll =
    expandedFolderID > 0
      ? listFolderAddCandidates(allFeeds, expandedFolderID, folderAddQuery)
      : [];
  $: openFolderAddVisible = openFolderAddAll.slice(0, feedPickerSoftCap);
  $: openUnfolderedFeeds =
    expandedFolderID === -1 ? listUnfolderedFeeds(allFeeds, unfolderedSearch) : [];
  $: expandedFeed = allFeeds.find((feed) => feed.id === expandedFeedID) ?? null;
  $: openFeedFolderOptions = expandedFeed
    ? listFeedFolderCandidates(allFolders, expandedFeed, feedFolderAddQuery)
    : [];

  function manageFeedInLibrary(feedID: number, openFolderPicker = false) {
    navMenu = null;
    openMore('feeds');
    expandedFeedID = feedID;
    feedFolderAddQuery = '';
    feedFolderPickerOpen = openFolderPicker;
    expandedFolderID = 0;
  }

  function manageFolderInLibrary(folderID: number, openAddPicker = false) {
    navMenu = null;
    openMore('folders');
    expandedFolderID = folderID;
    folderMemberFilter = '';
    folderAddQuery = '';
    folderAddPickerOpen = openAddPicker;
    expandedFeedID = 0;
  }

  function toggleNavMenu(kind: 'feed' | 'folder', id: number, event: MouseEvent) {
    event.preventDefault();
    event.stopPropagation();
    if (navMenu?.kind === kind && navMenu.id === id) {
      navMenu = null;
      return;
    }
    navMenu = { kind, id };
  }

  function closeNavMenu() {
    navMenu = null;
  }

  function folderName(folderID: number) {
    return data?.folders.find((folder) => folder.id === folderID)?.name ?? 'Folder';
  }

  /** True if folderID is the same as, or a descendant of, ancestorID. */
  function folderIsUnder(folderID: number, ancestorID: number): boolean {
    let id: number | undefined = folderID;
    let depth = 0;
    while (id != null && depth < 32) {
      if (id === ancestorID) return true;
      id = data?.folders.find((folder) => folder.id === id)?.parentId;
      depth += 1;
    }
    return false;
  }

  function parentFolderOptions(folder: Folder): Folder[] {
    return (data?.folders ?? []).filter(
      (candidate) => candidate.id !== folder.id && !folderIsUnder(candidate.id, folder.id)
    );
  }

  function folderFeedCount(folderID: number) {
    return data?.feeds.filter((feed) => feed.folderIds.includes(folderID)).length ?? 0;
  }

  async function createLabel(options: { applyToSelected?: boolean } = {}) {
    const name = newLabelName.trim();
    if (!name) return;
    managerBusy = true;
    try {
      const label = await api.createLabel({ name, color: newLabelColor });
      newLabelName = '';
      await loadBootstrap();
      if (options.applyToSelected && selected) {
        const labelIDs = selected.labelIds.includes(label.id)
          ? selected.labelIds
          : [...selected.labelIds, label.id];
        selected = await api.patchArticle(selected.id, { labelIds: labelIDs });
        articles = articles.map((item) =>
          item.id === selected?.id ? { ...item, labelIds: selected.labelIds } : item
        );
        showToast(`Label “${label.name}” applied`);
      } else {
        showToast('Label created');
      }
    } catch (cause) {
      showToast(message(cause));
    } finally {
      managerBusy = false;
    }
  }

  async function deleteLabel(id: number, name: string) {
    if (!window.confirm(`Delete label “${name}”?`)) return;
    try {
      await api.deleteLabel(id);
      await loadBootstrap();
      showToast('Label deleted');
    } catch (cause) {
      showToast(message(cause));
    }
  }

  async function importOPML(event: Event) {
    const input = event.currentTarget as HTMLInputElement;
    const file = input.files?.[0];
    if (!file) return;
    managerBusy = true;
    try {
      const result = await api.importOPML(file);
      await loadBootstrap();
      showToast(
        `Imported ${result.imported} feeds and ${result.foldersCreated} folders` +
          (result.skipped ? `; ${result.skipped} existing` : '') +
          (result.membershipsMerged ? `; merged ${result.membershipsMerged} memberships` : '')
      );
    } catch (cause) {
      showToast(message(cause));
    } finally {
      managerBusy = false;
      input.value = '';
    }
  }

  async function importArchive(event: Event) {
    const input = event.currentTarget as HTMLInputElement;
    const file = input.files?.[0];
    if (!file) return;
    managerBusy = true;
    try {
      const result = await api.importArchive(file);
      await Promise.all([loadBootstrap(), loadArticles()]);
      showToast(
        `Restored ${result.articlesRestored} article records` +
          (result.subscriptions.imported
            ? ` and ${result.subscriptions.imported} subscriptions`
            : '') +
          (result.skipped ? `; ${result.skipped} skipped` : '')
      );
    } catch (cause) {
      showToast(message(cause));
    } finally {
      managerBusy = false;
      input.value = '';
    }
  }

  function opmlExportURL() {
    const params = new URLSearchParams({ scope: opmlExportScope });
    if (opmlExportScope === 'folder' && opmlExportFolderID) {
      params.set('folderId', String(opmlExportFolderID));
    }
    return `/api/v1/export/opml?${params.toString()}`;
  }

  function archiveExportURL() {
    const params = new URLSearchParams({
      subscriptions: String(archiveSubscriptions),
      saved: String(archiveSaved),
      labelled: String(archiveLabelled),
      state: String(archiveState),
      content: String(archiveContent)
    });
    return `/api/v1/export/archive?${params.toString()}`;
  }

  async function saveAppearance(next: Appearance = appearance) {
    appearance = { ...next };
    sidebarOpen = !appearance.sidebarCollapsed;
    try {
      await api.putSetting('appearance', appearance);
    } catch (cause) {
      showToast(message(cause));
    }
  }

  function toggleSidebar() {
    const nextOpen = !sidebarOpen;
    sidebarOpen = nextOpen;
    void saveAppearance({ ...appearance, sidebarCollapsed: !nextOpen });
  }

  function startSidebarResize(event: PointerEvent) {
    if (mobileLayout) return;
    event.preventDefault();
    sidebarResizing = true;
  }

  function resizeSidebar(event: PointerEvent) {
    if (!sidebarResizing) return;
    const width = Math.min(380, Math.max(176, event.clientX));
    appearance = { ...appearance, sidebarWidth: width, sidebarCollapsed: false };
    sidebarOpen = true;
  }

  function finishSidebarResize() {
    if (!sidebarResizing) return;
    sidebarResizing = false;
    void saveAppearance(appearance);
  }

  function resizeSidebarWithKeyboard(event: KeyboardEvent) {
    if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return;
    event.preventDefault();
    const delta = event.key === 'ArrowLeft' ? -12 : 12;
    const sidebarWidth = Math.min(380, Math.max(176, appearance.sidebarWidth + delta));
    void saveAppearance({
      ...appearance,
      sidebarWidth,
      sidebarCollapsed: false
    });
  }

  function normalizeArticleListRatio(value: number) {
    if (!Number.isFinite(value)) return defaultArticleListRatio;
    return Math.min(maximumArticleListRatio, Math.max(minimumArticleListRatio, value));
  }

  function articleListBounds(value: Appearance = appearance) {
    const viewportWidth = typeof window === 'undefined' ? 1440 : window.innerWidth;
    const sidebarWidth = value.sidebarCollapsed ? 0 : value.sidebarWidth;
    const availableWidth = Math.max(1, viewportWidth - sidebarWidth);
    const listMinimum = Math.min(minimumArticleListWidth, availableWidth * 0.45);
    const readerMinimum = Math.min(minimumReaderWidth, availableWidth * 0.55);
    const minimum = Math.max(minimumArticleListRatio, listMinimum / availableWidth);
    const maximum = Math.max(
      minimum,
      Math.min(maximumArticleListRatio, (availableWidth - readerMinimum) / availableWidth)
    );
    return { availableWidth, minimum, maximum, sidebarWidth };
  }

  function boundedArticleListRatio(value: number, config: Appearance = appearance) {
    const bounds = articleListBounds(config);
    return Math.min(bounds.maximum, Math.max(bounds.minimum, normalizeArticleListRatio(value)));
  }

  function applyArticleListWidth(value: Appearance = appearance) {
    if (typeof document === 'undefined') return;
    const bounds = articleListBounds(value);
    const ratio = boundedArticleListRatio(value.articleListRatio, value);
    document.documentElement.style.setProperty('--list', `${bounds.availableWidth * ratio}px`);
  }

  function startArticleListResize(event: PointerEvent) {
    if (mobileLayout || view !== 'split') return;
    event.preventDefault();
    articleListResizing = true;
  }

  function resizeArticleList(event: PointerEvent) {
    if (!articleListResizing) return;
    const bounds = articleListBounds();
    const ratio = (event.clientX - bounds.sidebarWidth) / bounds.availableWidth;
    appearance = {
      ...appearance,
      articleListRatio: Math.min(bounds.maximum, Math.max(bounds.minimum, ratio))
    };
  }

  function finishArticleListResize() {
    if (!articleListResizing) return;
    articleListResizing = false;
    void saveAppearance(appearance);
  }

  function resizeArticleListWithKeyboard(event: KeyboardEvent) {
    if (!['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(event.key)) return;
    event.preventDefault();
    const bounds = articleListBounds();
    let ratio = appearance.articleListRatio;
    if (event.key === 'ArrowLeft') ratio -= 0.025;
    if (event.key === 'ArrowRight') ratio += 0.025;
    if (event.key === 'Home') ratio = bounds.minimum;
    if (event.key === 'End') ratio = bounds.maximum;
    void saveAppearance({
      ...appearance,
      articleListRatio: Math.min(bounds.maximum, Math.max(bounds.minimum, ratio))
    });
  }

  function resetArticleListWidth() {
    void saveAppearance({ ...appearance, articleListRatio: defaultArticleListRatio });
  }

  function closePopoversOnOutsidePointer(event: PointerEvent) {
    if (!(event.target instanceof Element)) return;
    if (
      viewOptionsOpen &&
      !event.target.closest('.view-options-trigger, .view-options-popover')
    ) {
      viewOptionsOpen = false;
    }
    if (
      labelMenuOpen &&
      !event.target.closest('.label-menu-trigger, .label-popover')
    ) {
      labelMenuOpen = false;
    }
    if (navMenu && !event.target.closest('.nav-row-menu, .nav-menu-trigger')) {
      navMenu = null;
    }
    if (
      feedFolderPickerOpen &&
      !event.target.closest('.membership-picker.feed-folder-picker')
    ) {
      feedFolderPickerOpen = false;
    }
    if (
      folderAddPickerOpen &&
      !event.target.closest('.membership-picker.folder-add-picker')
    ) {
      folderAddPickerOpen = false;
    }
  }

  function resizeLayout(event: PointerEvent) {
    resizeSidebar(event);
    resizeArticleList(event);
  }

  function finishLayoutResize() {
    finishSidebarResize();
    finishArticleListResize();
  }

  function filterByLabel(labelID: number) {
    scope = { kind: 'all', title: 'All articles' };
    labelFilter = labelID;
    tagFilters = [];
    selected = null;
    mobilePane = 'list';
    void loadArticles();
    if (filterPanelOpen) void loadTagFacets();
  }

  function filterByTag(tagID: number) {
    scope = { kind: 'all', title: 'All articles' };
    tagFilters = [tagID];
    tagMode = 'any';
    labelFilter = 0;
    selected = null;
    mobilePane = 'list';
    void loadArticles();
    if (filterPanelOpen) void loadTagFacets();
  }

  function clearMetadataFilters() {
    labelFilter = 0;
    tagFilters = [];
    tagMode = 'any';
    void loadArticles();
    if (filterPanelOpen) void loadTagFacets();
  }

  function setLabelFilter(id: number) {
    labelFilter = labelFilter === id ? 0 : id;
    void loadArticles();
    if (filterPanelOpen) void loadTagFacets();
  }

  async function saveReading(next: Reading = reading) {
    reading = { ...next };
    try {
      await api.putSetting('reading', reading);
    } catch (cause) {
      showToast(message(cause));
    }
  }

  async function uploadBackground(event: Event) {
    const input = event.currentTarget as HTMLInputElement;
    const file = input.files?.[0];
    if (!file) return;
    try {
      const result = await api.uploadBackground(file);
      document.documentElement.style.setProperty('--custom-background', `url("${result.url}")`);
      await saveAppearance({ ...appearance, background: true });
      showToast('Background updated');
    } catch (cause) {
      showToast(message(cause));
    }
  }

  async function removeBackground() {
    try {
      await api.deleteBackground();
      document.documentElement.style.removeProperty('--custom-background');
      await saveAppearance({ ...appearance, background: false });
      showToast('Background removed');
    } catch (cause) {
      showToast(message(cause));
    }
  }

  async function previewCleanup() {
    try {
      cleanupPreview = await api.cleanupPreview();
    } catch (cause) {
      showToast(message(cause));
    }
  }

  async function saveCleanup() {
    try {
      await api.putSetting('cleanup', cleanup);
      await previewCleanup();
      showToast('Cleanup policy saved');
    } catch (cause) {
      showToast(message(cause));
    }
  }

  async function runCleanup() {
    if (!cleanup.enabled || !cleanupPreview?.candidateArticles) return;
    if (
      !window.confirm(
        `Permanently delete ${cleanupPreview.candidateArticles} cleanup candidates?`
      )
    ) return;
    try {
      const result = await api.runCleanup();
      await Promise.all([loadBootstrap(), loadArticles(), previewCleanup()]);
      showToast(`Deleted ${result.deleted} articles`);
    } catch (cause) {
      showToast(message(cause));
    }
  }

  function onSearch() {
    clearTimeout(searchTimer);
    searchTimer = setTimeout(() => {
      void loadArticles();
      if (filterPanelOpen) void loadTagFacets();
    }, 250);
  }

  function onKeydown(event: KeyboardEvent) {
    const target = event.target as HTMLElement;
    if (target.matches('input, textarea, select, button') || event.metaKey || event.ctrlKey) return;
    const index = selected ? articles.findIndex((article) => article.id === selected?.id) : -1;
    if (event.key === 'j' && articles.length) {
      openArticle(articles[Math.min(index + 1, articles.length - 1)]);
    } else if (event.key === 'k' && articles.length) {
      openArticle(articles[Math.max(index - 1, 0)]);
    } else if (event.key === 's') {
      toggleState('starred');
    } else if (event.key === 'm') {
      toggleState('read');
    } else if (event.key === 'o' && selected?.url) {
      window.open(selected.url, '_blank', 'noopener,noreferrer');
    } else if (event.key === 'b') {
      toggleSidebar();
    } else if (event.key === 'Escape') {
      if (mobileLayout && mobilePane === 'nav') {
        mobilePane = 'list';
        return;
      }
      moreOpen = false;
      addFeedOpen = false;
      viewOptionsOpen = false;
      labelMenuOpen = false;
      filterPanelOpen = false;
      navMenu = null;
      feedFolderPickerOpen = false;
      folderAddPickerOpen = false;
      mobilePane = 'list';
    }
  }

  function applyAppearance(value: Appearance) {
    if (typeof document === 'undefined') return;
    document.documentElement.dataset.theme = value.theme;
    document.documentElement.dataset.density = value.density;
    document.documentElement.dataset.uiFont = value.uiFont;
    document.documentElement.dataset.readerFont = value.readerFont;
    document.documentElement.style.setProperty('--reader-width', `${value.readerWidth}px`);
    document.documentElement.style.setProperty('--reader-size', `${value.fontSize}px`);
    document.documentElement.style.setProperty('--reader-leading', String(value.lineHeight));
    document.documentElement.style.setProperty('--sidebar', `${value.sidebarWidth}px`);
    applyArticleListWidth(value);
    document.documentElement.dataset.feedIcons = value.showFeedIcons ? 'show' : 'hide';
    if (value.background) {
      document.documentElement.style.setProperty(
        '--custom-background',
        `url("/background?v=${Date.now()}")`
      );
    }
  }

  function folderDepth(folderID: number, depth = 0): number {
    const folder = data?.folders.find((item) => item.id === folderID);
    if (!folder?.parentId || depth > 8) return depth;
    return folderDepth(folder.parentId, depth + 1);
  }

  function feedInitial(feed: Pick<Feed, 'title'> | Pick<Article, 'feedTitle'>) {
    const title = 'title' in feed ? feed.title : feed.feedTitle;
    return Array.from(title.trim())[0]?.toUpperCase() ?? '•';
  }

  function feedIconURL(feedID: number, rawURL: string) {
    return rawURL ? `/api/v1/feeds/${feedID}/icon` : '';
  }

  function labelName(labelID: number) {
    return data?.labels.find((label) => label.id === labelID)?.name ?? 'Label';
  }

  function hideBrokenImage(event: Event) {
    (event.currentTarget as HTMLImageElement).remove();
  }

  function formatDate(timestamp?: number) {
    if (!timestamp) return '';
    const delta = timestamp - Date.now();
    const day = 86_400_000;
    if (Math.abs(delta) < day) {
      const hours = Math.round(delta / 3_600_000);
      if (hours === 0) return 'now';
      return new Intl.RelativeTimeFormat(undefined, { numeric: 'auto' }).format(hours, 'hour');
    }
    if (Math.abs(delta) < day * 7) {
      return new Intl.RelativeTimeFormat(undefined, { numeric: 'auto' }).format(
        Math.round(delta / day),
        'day'
      );
    }
    return new Intl.DateTimeFormat(undefined, { month: 'short', day: 'numeric' }).format(timestamp);
  }

  function formatBytes(bytes: number) {
    if (bytes < 1024) return `${bytes} B`;
    if (bytes < 1024 * 1024) return `${Math.round(bytes / 1024)} KB`;
    return `${(bytes / 1024 / 1024).toFixed(1)} MB`;
  }

  function message(cause: unknown) {
    return cause instanceof Error ? cause.message : 'Something went wrong';
  }

  function showToast(value: string) {
    toast = value;
    window.setTimeout(() => {
      if (toast === value) toast = '';
    }, 2800);
  }
</script>

<svelte:window
  on:keydown={onKeydown}
  on:pointerdown={closePopoversOnOutsidePointer}
  on:pointermove={resizeLayout}
  on:pointerup={finishLayoutResize}
  on:pointercancel={finishLayoutResize}
/>

<div
  class:sidebar-hidden={!sidebarOpen}
  class:sidebar-resizing={sidebarResizing}
  class:article-list-resizing={articleListResizing}
  class:list-only={view === 'list'}
  class:reader-only={view === 'reader'}
  class="app-shell mobile-{mobilePane}"
>
  <header class="topbar">
    <div class="topbar-start">
      <button
        class="icon-button menu-button"
        title={mobileLayout
          ? 'Toggle navigation'
          : sidebarOpen
            ? 'Hide sidebar (b)'
            : 'Show sidebar (b)'}
        aria-label={mobileLayout
          ? 'Toggle navigation'
          : sidebarOpen
            ? 'Hide sidebar'
            : 'Show sidebar'}
        aria-expanded={mobileLayout ? mobilePane === 'nav' : sidebarOpen}
        on:click={() => {
          if (mobileLayout) {
            mobilePane = mobilePane === 'nav' ? 'list' : 'nav';
          } else {
            toggleSidebar();
          }
        }}>☰</button
      >
      <button
        class="wordmark"
        title="All articles"
        on:click={() => chooseScope({ kind: 'all', title: 'All articles' })}
      >
        <span class="void-mark"></span>
        <strong>VOID</strong><span>RSS</span>
      </button>
    </div>
    <div class="search-wrap">
      <span aria-hidden="true">⌕</span>
      <input
        aria-label="Search articles"
        placeholder="Search"
        bind:value={search}
        on:input={onSearch}
      />
      {#if search}
        <button aria-label="Clear search" on:click={() => { search = ''; loadArticles(); }}>×</button>
      {/if}
    </div>
    <div class="top-actions">
      <button
        class="icon-button more-button"
        class:active={moreOpen}
        title="Library & settings"
        aria-label="Library and settings"
        aria-expanded={moreOpen}
        aria-haspopup="dialog"
        on:click={() => {
          if (moreOpen) closeMore();
          else openMore('feeds');
        }}
        ><svg viewBox="0 0 24 24" aria-hidden="true" class="more-icon">
          <circle cx="5" cy="12" r="1.75"></circle>
          <circle cx="12" cy="12" r="1.75"></circle>
          <circle cx="19" cy="12" r="1.75"></circle>
        </svg></button
      >
    </div>
  </header>

  {#if refreshOperation?.status === 'running'}
    <div
      class="refresh-progress"
      role="progressbar"
      aria-label="Refreshing feeds"
      aria-valuemin="0"
      aria-valuemax={refreshOperation.total}
      aria-valuenow={refreshOperation.completed}
    >
      <span
        style:width={`${refreshOperation.total
          ? (refreshOperation.completed / refreshOperation.total) * 100
          : 0}%`}
      ></span>
      <small>{refreshOperation.completed}/{refreshOperation.total}</small>
    </div>
  {/if}

  {#if mobileLayout && mobilePane === 'nav'}
    <button
      type="button"
      class="mobile-nav-backdrop"
      aria-label="Close navigation"
      on:click={() => (mobilePane = 'list')}
    ></button>
  {/if}

  <aside class="sidebar" aria-label="Subscriptions">
    <nav class="sidebar-primary">
      <button
        class:active={scope.kind === 'all'}
        on:click={() => chooseScope({ kind: 'all', title: 'All articles' })}
      >
        <span class="nav-icon">◉</span><span>All articles</span>
        <span class="count">{data?.stats.unread ?? 0}</span>
      </button>
      <button
        class:active={scope.kind === 'starred'}
        on:click={() => chooseScope({ kind: 'starred', title: 'Saved' })}
      >
        <span class="nav-icon">☆</span><span>Saved</span>
        <span class="count">{data?.stats.starred ?? 0}</span>
      </button>
    </nav>

    <div class="sidebar-filter">
      <span aria-hidden="true">⌕</span>
      <input
        bind:value={sidebarFilter}
        placeholder="Filter subscriptions"
        aria-label="Filter folders and feeds"
      />
      {#if sidebarFilter}
        <button type="button" aria-label="Clear subscription filter" on:click={() => (sidebarFilter = '')}
          >×</button
        >
      {/if}
    </div>

    <div class="sidebar-scroll">
      <div class="section-heading">
        <span>Subscriptions</span>
        <button
          title="Library & settings"
          aria-label="Open library and settings"
          on:click={() => openMore('feeds')}>•••</button
        >
      </div>
      <nav class="subscription-tree" aria-label="Folders and feeds">
        {#each subscriptionNavRows as row, index (row.type === 'feed' ? `feed-${row.feed.id}-${index}` : row.type === 'folder' ? `folder-${row.id}` : 'unfoldered')}
          {#if row.type === 'folder'}
            <div
              class="tree-row has-menu"
              class:menu-open={navMenu?.kind === 'folder' && navMenu.id === row.id}
              style:--depth={row.depth}
            >
              <button
                type="button"
                class="tree-item tree-folder-item"
                class:active={scope.kind === 'folder' && scope.id === row.id}
                aria-expanded={row.expanded}
                on:click={() => {
                  closeNavMenu();
                  activateFolder(row.id, row.name);
                }}
              >
                <span class="tree-chevron-icon" aria-hidden="true">
                  <svg viewBox="0 0 16 16">
                    {#if row.expanded}
                      <path d="M4 6.5 L8 10.5 L12 6.5" />
                    {:else}
                      <path d="M6.5 4 L10.5 8 L6.5 12" />
                    {/if}
                  </svg>
                </span>
                <span class="truncate">{row.name}</span>
                {#if row.unread}<span class="count">{row.unread}</span>{/if}
              </button>
              <button
                type="button"
                class="nav-menu-trigger"
                title="Folder actions"
                aria-label={`Actions for ${row.name}`}
                aria-expanded={navMenu?.kind === 'folder' && navMenu.id === row.id}
                on:click={(event) => toggleNavMenu('folder', row.id, event)}
                >⋯</button
              >
              {#if navMenu?.kind === 'folder' && navMenu.id === row.id}
                <div class="nav-row-menu" role="menu">
                  <button
                    type="button"
                    role="menuitem"
                    on:click={() => {
                      closeNavMenu();
                      void chooseScope({ kind: 'folder', id: row.id, title: row.name });
                    }}>Open</button
                  >
                  <button
                    type="button"
                    role="menuitem"
                    on:click={() => manageFolderInLibrary(row.id, false)}>Manage…</button
                  >
                  <button
                    type="button"
                    role="menuitem"
                    on:click={() => manageFolderInLibrary(row.id, true)}>Add feeds…</button
                  >
                  <button
                    type="button"
                    role="menuitem"
                    class="danger"
                    on:click={() => {
                      closeNavMenu();
                      void deleteFolder(row.id, row.name);
                    }}>Delete folder…</button
                  >
                </div>
              {/if}
            </div>
          {:else if row.type === 'unfoldered'}
            <div class="tree-row" style:--depth={row.depth}>
              <button
                type="button"
                class="tree-item tree-folder-item"
                aria-expanded={row.expanded}
                aria-label={row.expanded ? 'Collapse Unfoldered' : 'Expand Unfoldered'}
                disabled={Boolean(sidebarFilter.trim())}
                on:click={activateUnfoldered}
              >
                <span class="tree-chevron-icon" aria-hidden="true">
                  <svg viewBox="0 0 16 16">
                    {#if row.expanded}
                      <path d="M4 6.5 L8 10.5 L12 6.5" />
                    {:else}
                      <path d="M6.5 4 L10.5 8 L6.5 12" />
                    {/if}
                  </svg>
                </span>
                <span class="truncate">Unfoldered</span>
                <span class="count">{row.count}</span>
              </button>
            </div>
          {:else}
            <div
              class="tree-row tree-feed-row has-menu"
              class:menu-open={navMenu?.kind === 'feed' && navMenu.id === row.feed.id}
              style:--depth={row.depth}
            >
              <button
                type="button"
                class="tree-item tree-feed-item"
                class:active={scope.kind === 'feed' && scope.id === row.feed.id}
                class:feed-error={row.feed.consecutiveFailures > 0}
                title={row.feed.lastError || row.feed.title}
                on:click={() => {
                  closeNavMenu();
                  void chooseScope({
                    kind: 'feed',
                    id: row.feed.id,
                    title: row.feed.title
                  });
                }}
              >
                <span class="feed-avatar" style:--feed-hue={(row.feed.id * 47) % 360}>
                  <span>{feedInitial(row.feed)}</span>
                  {#if appearance.showFeedIcons && row.feed.iconUrl}
                    <img
                      src={feedIconURL(row.feed.id, row.feed.iconUrl)}
                      alt=""
                      loading="lazy"
                      on:error={hideBrokenImage}
                    />
                  {/if}
                </span>
                <span class="truncate">{row.feed.title}</span>
                {#if row.feed.unread}<span class="count">{row.feed.unread}</span>{/if}
              </button>
              <button
                type="button"
                class="nav-menu-trigger"
                title="Feed actions"
                aria-label={`Actions for ${row.feed.title}`}
                aria-expanded={navMenu?.kind === 'feed' && navMenu.id === row.feed.id}
                on:click={(event) => toggleNavMenu('feed', row.feed.id, event)}
                >⋯</button
              >
              {#if navMenu?.kind === 'feed' && navMenu.id === row.feed.id}
                <div class="nav-row-menu" role="menu">
                  <button
                    type="button"
                    role="menuitem"
                    on:click={() => {
                      closeNavMenu();
                      void chooseScope({
                        kind: 'feed',
                        id: row.feed.id,
                        title: row.feed.title
                      });
                    }}>Open</button
                  >
                  <button
                    type="button"
                    role="menuitem"
                    on:click={() => manageFeedInLibrary(row.feed.id, false)}>Edit…</button
                  >
                  <button
                    type="button"
                    role="menuitem"
                    on:click={() => manageFeedInLibrary(row.feed.id, true)}
                    >Add to folder…</button
                  >
                  <button
                    type="button"
                    role="menuitem"
                    on:click={() => {
                      const feed = data?.feeds.find((item) => item.id === row.feed.id);
                      closeNavMenu();
                      if (feed) void updateFeed(feed, { enabled: !feed.enabled }, { quiet: true });
                    }}
                    >{(data?.feeds.find((item) => item.id === row.feed.id)?.enabled ?? true)
                      ? 'Disable'
                      : 'Enable'}</button
                  >
                  <button
                    type="button"
                    role="menuitem"
                    class="danger"
                    on:click={() => {
                      const feed = data?.feeds.find((item) => item.id === row.feed.id);
                      closeNavMenu();
                      if (feed) void deleteFeed(feed);
                    }}>Delete…</button
                  >
                </div>
              {/if}
            </div>
          {/if}
        {:else}
          <p class="sidebar-empty">
            {sidebarFilter.trim() ? 'No matching subscriptions.' : 'No folders or feeds yet.'}
          </p>
        {/each}
      </nav>

      {#if filteredLabels.length}
        <div class="section-heading">
          <span>Labels</span>
          <button
            title="Manage labels"
            aria-label="Manage labels"
            on:click={() => openMore('labels')}>•••</button
          >
        </div>
        <nav class="label-list">
          {#each filteredLabels as label (label.id)}
            <button
              class:active={scope.kind === 'label' && scope.id === label.id}
              on:click={() => chooseScope({ kind: 'label', id: label.id, title: label.name })}
            >
              <span class="label-dot" style:background={label.color || 'var(--accent)'}></span>
              <span class="truncate">{label.name}</span>
            </button>
          {/each}
        </nav>
      {/if}
    </div>

    <footer>
      <span>{data?.stats.feeds ?? 0} feeds</span>
      <button on:click={refreshCurrentView} disabled={refreshOperation?.status === 'running'}>
        {refreshOperation?.status === 'running'
          ? `${refreshOperation.completed}/${refreshOperation.total}`
          : 'Refresh all'}
      </button>
    </footer>
  </aside>

  {#if sidebarOpen && !mobileLayout}
    <button
      class="sidebar-resizer"
      class:active={sidebarResizing}
      aria-label="Resize sidebar"
      title="Drag to resize sidebar"
      on:pointerdown={startSidebarResize}
      on:keydown={resizeSidebarWithKeyboard}
    ></button>
  {/if}

  {#if !mobileLayout && view === 'split'}
    <button
      type="button"
      class="article-list-resizer"
      class:active={articleListResizing}
      aria-label="Resize article list"
      title="Drag to resize article list. Double-click to reset."
      on:pointerdown={startArticleListResize}
      on:keydown={resizeArticleListWithKeyboard}
      on:dblclick={resetArticleListWidth}
    ></button>
  {/if}

  <section class="article-column" aria-label="Article list">
    <div class="column-heading">
      <div>
        {#if mobileLayout}
          <button class="mobile-back" aria-label="Open navigation" on:click={() => (mobilePane = 'nav')}
            >‹</button
          >
        {/if}
        <h1>{scope.title}</h1>
        <span>{articles.length}{nextCursor ? '+' : ''}</span>
      </div>
      <div class="heading-actions">
        <button
          class="icon-button"
          title="Refresh this view"
          aria-label="Refresh this view"
          disabled={refreshOperation?.status === 'running'}
          on:click={refreshCurrentView}>↻</button
        >
        <button class="icon-button" title="Mark all read" aria-label="Mark all read" on:click={markScopeRead}
          >✓</button
        >
        <button
          class="icon-button view-options-trigger"
          class:active={viewOptionsOpen}
          title="View options"
          aria-label="View options"
          aria-expanded={viewOptionsOpen}
          on:click={() => (viewOptionsOpen = !viewOptionsOpen)}>⋯</button
        >
        {#if viewOptionsOpen}
          <div class="view-options-popover">
            <strong>View</strong>
            <div class="view-layout-options">
              {#each ['split', 'list', 'reader'] as option}
                <button
                  class:active={view === option}
                  on:click={() => {
                    view = option as typeof view;
                    saveReading({ ...reading, defaultView: view });
                  }}>{option}</button
                >
              {/each}
            </div>
            <label>
              <span>Density</span>
              <select
                value={appearance.density}
                on:change={(event) =>
                  saveAppearance({
                    ...appearance,
                    density: (event.currentTarget as HTMLSelectElement)
                      .value as Appearance['density']
                  })}
              >
                <option value="comfortable">Comfortable</option>
                <option value="compact">Compact</option>
              </select>
            </label>
            <label>
              <span>Articles</span>
              <select
                bind:value={status}
                on:change={() => loadArticles()}
              >
                <option value="unread">Unread</option>
                <option value="all">All</option>
                <option value="read">Read</option>
              </select>
            </label>
            <label>
              <span>Order</span>
              <select bind:value={sort} on:change={() => loadArticles()}>
                <option value="newest">Newest</option>
                <option value="oldest">Oldest</option>
              </select>
            </label>
            <label>
              <span>Thumbnails</span>
              <input
                type="checkbox"
                checked={reading.showThumbnails}
                on:change={(event) =>
                  saveReading({
                    ...reading,
                    showThumbnails: (event.currentTarget as HTMLInputElement).checked
                  })}
              />
            </label>
            <label>
              <span>Feed icons</span>
              <input
                type="checkbox"
                checked={appearance.showFeedIcons}
                on:change={(event) =>
                  saveAppearance({
                    ...appearance,
                    showFeedIcons: (event.currentTarget as HTMLInputElement).checked
                  })}
              />
            </label>
          </div>
        {/if}
      </div>
    </div>

    <div class="filters">
      <div class="segmented">
        {#each ['unread', 'all', 'read'] as filter}
          <button
            class:active={status === filter}
            on:click={() => {
              status = filter;
              void loadArticles();
              if (filterPanelOpen) void loadTagFacets();
            }}>{filter}</button
          >
        {/each}
      </div>
      <div class="filters-end">
        <button
          type="button"
          class="filter-icon-button"
          title={sort === 'newest' ? 'Newest first — click for oldest' : 'Oldest first — click for newest'}
          aria-label={sort === 'newest' ? 'Sort newest first' : 'Sort oldest first'}
          on:click={() => {
            sort = sort === 'newest' ? 'oldest' : 'newest';
            void loadArticles();
          }}
        >{sort === 'newest' ? '↓' : '↑'}</button>
        <button
          type="button"
          class="filter-icon-button"
          class:active={filterPanelOpen || tagFilters.length > 0 || labelFilter > 0}
          title="Filter by tags and labels"
          aria-label="Open filters"
          aria-expanded={filterPanelOpen}
          on:click={toggleFilterPanel}
        >
          <svg viewBox="0 0 24 24" aria-hidden="true">
            <path d="M4 6h16M7 12h10M10 18h4"></path>
          </svg>
          {#if tagFilters.length || labelFilter}
            <span class="filter-badge">{tagFilters.length + (labelFilter ? 1 : 0)}</span>
          {/if}
        </button>
      </div>
    </div>

    {#if labelFilter || tagFilters.length}
      <div class="active-filters">
        {#if labelFilter}
          <button
            class="user-label-chip"
            on:click={() => {
              labelFilter = 0;
              void loadArticles();
              if (filterPanelOpen) void loadTagFacets();
            }}>#{labelName(labelFilter)} ×</button
          >
        {/if}
        {#each tagFilters as tagID}
          <button on:click={() => removeTagFilter(tagID)}>{tagDisplayName(tagID)} ×</button>
        {/each}
        {#if tagFilters.length > 1}
          <span class="filter-mode-hint">{tagMode === 'any' ? 'any' : tagMode === 'all' ? 'all' : 'none'}</span>
        {/if}
        <button class="clear-filter" on:click={clearMetadataFilters}>Clear</button>
      </div>
    {/if}

    <div class="article-body" class:filter-open={filterPanelOpen}>
      <div class="article-list">
      {#if loading}
        {#each Array(7) as _}
          <div class="article-card skeleton"><i></i><b></b><span></span></div>
        {/each}
      {:else if error}
        <div class="empty-state">
          <span>!</span>
          <h2>Couldn’t load articles</h2>
          <p>{error}</p>
          <button class="primary" on:click={() => loadArticles()}>Try again</button>
        </div>
      {:else if articles.length === 0}
        <div class="empty-state">
          <span>○</span>
          <h2>{search ? 'No matches' : 'You’re all caught up'}</h2>
          <p>{search ? 'Try a broader search.' : 'A quiet feed is a good feed.'}</p>
        </div>
      {:else}
        {#each articles as article (article.id)}
          <button
            class:active={selected?.id === article.id}
            class:unread={!article.readAt}
            class="article-card"
            on:click={() => openArticle(article)}
          >
            <span class="unread-dot"></span>
            <div class="article-meta">
              {#if appearance.showFeedIcons}
                <span class="feed-avatar article-feed-avatar" style:--feed-hue={(article.feedId * 47) % 360}>
                  <span>{feedInitial(article)}</span>
                  {#if article.feedIconUrl}
                    <img src={feedIconURL(article.feedId, article.feedIconUrl)} alt="" loading="lazy" on:error={hideBrokenImage} />
                  {/if}
                </span>
              {/if}
              <strong>{article.feedTitle}</strong>
              <time>{formatDate(article.publishedAt ?? article.sortAt)}</time>
            </div>
            <h2>{article.title || 'Untitled'}</h2>
            {#if article.summary}<p>{article.summary}</p>{/if}
            {#if reading.showThumbnails && article.thumbnailUrl}
              <img
                class="article-thumbnail"
                src={article.thumbnailUrl}
                alt=""
                loading="lazy"
                referrerpolicy="no-referrer"
                on:error={hideBrokenImage}
              />
            {/if}
            {#if article.labelIds.length || article.sourceTags.length}
              <div class="article-tag-summary">
                {#each article.labelIds.slice(0, 2) as labelID}
                  <span class="user-label-chip">#{labelName(labelID)}</span>
                {/each}
                {#each article.sourceTags.slice(0, 2) as tag}
                  <span>{tag.name}</span>
                {/each}
              </div>
            {/if}
            <div class="article-foot">
              <span>{article.author}</span>
              {#if article.readingTimeMinutes}<span>{article.readingTimeMinutes} min</span>{/if}
              {#if article.starredAt}<span class="starred">★</span>{/if}
            </div>
          </button>
        {/each}
        {#if nextCursor}
          <button class="load-more" disabled={loadingMore} on:click={() => loadArticles(true)}>
            {loadingMore ? 'Loading…' : 'Load more'}
          </button>
        {/if}
      {/if}
      </div>

      {#if filterPanelOpen}
        <aside class="article-filter-panel" aria-label="Tag and label filters">
          <header class="article-filter-header">
            <strong>Filters</strong>
            <div>
              <button
                type="button"
                class="text-button"
                disabled={!tagFilters.length && !labelFilter}
                on:click={clearMetadataFilters}>Clear</button
              >
              <button
                type="button"
                class="icon-button"
                aria-label="Close filters"
                on:click={() => (filterPanelOpen = false)}>×</button
              >
            </div>
          </header>

          {#if data?.labels.length}
            <section class="filter-section">
              <h4>Labels</h4>
              <div class="filter-option-list">
                {#each data.labels as label}
                  <button
                    type="button"
                    class="filter-option-row"
                    class:selected={labelFilter === label.id}
                    on:click={() => setLabelFilter(label.id)}
                  >
                    <span class="label-dot" style:background={label.color || 'var(--accent)'}></span>
                    <span class="filter-option-name">#{label.name}</span>
                  </button>
                {/each}
              </div>
            </section>
          {/if}

          <section class="filter-section">
            <h4>Tags</h4>
            <div class="filter-control-row">
              <span class="filter-control-label">Match</span>
              <div class="segmented compact-segmented">
                {#each [
                  { id: 'any', label: 'Any' },
                  { id: 'all', label: 'All' },
                  { id: 'none', label: 'None' }
                ] as mode}
                  <button
                    type="button"
                    class:active={tagMode === mode.id}
                    on:click={() => setTagMode(mode.id as TagMatchMode)}>{mode.label}</button
                  >
                {/each}
              </div>
            </div>
            <div class="filter-control-row">
              <span class="filter-control-label">Sort</span>
              <div class="segmented compact-segmented">
                <button
                  type="button"
                  class:active={tagFacetSort === 'alpha'}
                  on:click={() => (tagFacetSort = 'alpha')}>A–Z</button
                >
                <button
                  type="button"
                  class:active={tagFacetSort === 'count'}
                  on:click={() => (tagFacetSort = 'count')}>Count</button
                >
              </div>
            </div>
            <input
              class="filter-tag-search"
              bind:value={tagFacetSearch}
              placeholder="Search tags"
              aria-label="Search tags in this view"
            />
            <div class="filter-option-list">
              {#if loadingTagFacets}
                <p class="filter-empty">Loading tags…</p>
              {:else if visibleTags.length === 0}
                <p class="filter-empty">
                  {tagFacetSearch.trim()
                    ? 'No matching tags in this view.'
                    : 'No tags in this view.'}
                </p>
              {:else}
                {#each visibleTags as tag (tag.id)}
                  <button
                    type="button"
                    class="filter-option-row"
                    class:selected={tagFilters.includes(tag.id)}
                    on:click={() => toggleTagFilter(tag.id)}
                  >
                    <span class="filter-check" aria-hidden="true"
                      >{tagFilters.includes(tag.id) ? '✓' : ''}</span
                    >
                    <span class="filter-option-name">{tag.name}</span>
                    <span class="filter-option-count">{tag.count}</span>
                  </button>
                {/each}
              {/if}
            </div>
          </section>
        </aside>
      {/if}
    </div>
  </section>

  <main class="reader-pane">
    {#if selected}
      <div class="reader-toolbar">
        {#if mobileLayout}
          <button class="mobile-back" aria-label="Back to articles" on:click={() => (mobilePane = 'list')}
            >‹</button
          >
        {:else}
          <span></span>
        {/if}
        <div>
          <button
            class:active={!!selected.starredAt}
            title="Save (s)"
            aria-label="Save article"
            on:click={() => toggleState('starred')}>{selected.starredAt ? '★' : '☆'}</button
          >
          <button
            title={selected.readAt ? 'Mark unread (m)' : 'Mark read (m)'}
            aria-label={selected.readAt ? 'Mark unread' : 'Mark read'}
            on:click={() => toggleState('read')}>{selected.readAt ? '●' : '○'}</button
          >
          <button
            class:active={selected.extractionStatus === 'ready'}
            disabled={extracting}
            title="Extract reader view"
            aria-label="Extract reader view"
            on:click={() => extractArticle()}>{extracting ? '…' : '◇'}</button
          >
          <button
            class="label-menu-trigger"
            class:active={selected.labelIds.length > 0 || labelMenuOpen}
            title="Labels"
            aria-label="Article labels"
            aria-expanded={labelMenuOpen}
            aria-haspopup="dialog"
            on:click={() => (labelMenuOpen = !labelMenuOpen)}>#</button
          >
          <a
            class="original-toolbar-link"
            href={selected.url}
            target="_blank"
            rel="noopener noreferrer"
            title="Open original (o)">Original ↗</a
          >
          <button title="Archive" aria-label="Archive" on:click={() => toggleState('archived')}>⌫</button>
        </div>
        {#if labelMenuOpen}
          <div class="label-popover">
            <strong>Labels</strong>
            {#if data?.labels.length}
              {#each data.labels as label}
                <label>
                  <input
                    type="checkbox"
                    checked={selected.labelIds.includes(label.id)}
                    on:change={() => toggleLabel(label.id)}
                  />
                  <span class="label-dot" style:background={label.color || 'var(--accent)'}></span>
                  {label.name}
                </label>
              {/each}
            {:else}
              <p>No labels yet. Create one below.</p>
            {/if}
            <form
              class="label-popover-create"
              on:submit|preventDefault={() => createLabel({ applyToSelected: true })}
            >
              <input
                type="color"
                bind:value={newLabelColor}
                aria-label="New label color"
                title="Label color"
              />
              <input
                bind:value={newLabelName}
                placeholder="New label name"
                aria-label="New label name"
                maxlength="80"
              />
              <button
                type="submit"
                class="primary"
                disabled={managerBusy || !newLabelName.trim()}
                title="Create label and apply to this article"
                >Add</button
              >
            </form>
          </div>
        {/if}
      </div>
      {#if selected.labelIds.length || selected.sourceTags.length}
        <div class="reader-tags" aria-label="Article tags and labels">
          {#each selected.labelIds as labelID}
            <button class="user-label-chip" on:click={() => filterByLabel(labelID)}>
              #{labelName(labelID)}
            </button>
          {/each}
          {#each selected.sourceTags as tag}
            <button on:click={() => filterByTag(tag.id)}>{tag.name}</button>
          {/each}
        </div>
      {/if}
      <article class="reader">
        <header>
          <p class="eyebrow">
            {#if appearance.showFeedIcons}
              <span class="feed-avatar reader-feed-avatar" style:--feed-hue={(selected.feedId * 47) % 360}>
                <span>{feedInitial(selected)}</span>
                {#if selected.feedIconUrl}
                  <img src={feedIconURL(selected.feedId, selected.feedIconUrl)} alt="" on:error={hideBrokenImage} />
                {/if}
              </span>
            {/if}
            {selected.feedTitle}
          </p>
          <h1>
            {#if selected.url}
              <a href={selected.url} target="_blank" rel="noopener noreferrer">
                {selected.title || 'Untitled'}
              </a>
            {:else}
              {selected.title || 'Untitled'}
            {/if}
          </h1>
          <div class="byline">
            {#if selected.author}<span>{selected.author}</span>{/if}
            <time>{new Intl.DateTimeFormat(undefined, { dateStyle: 'long' }).format(selected.publishedAt ?? selected.sortAt)}</time>
            {#if selected.readingTimeMinutes}<span>{selected.readingTimeMinutes} min read</span>{/if}
          </div>
        </header>
        <div class="reader-content">
          {#if selected.extractedHtml}
            {@html selected.extractedHtml}
          {:else if selected.contentHtml}
            {@html selected.contentHtml}
          {:else}
            <p>{selected.summary}</p>
          {/if}
        </div>
        <footer class="reader-end">
          <span></span>
          <p>End of article</p>
          <a href={selected.url} target="_blank" rel="noopener noreferrer">View on original site ↗</a>
        </footer>
      </article>
    {:else}
      <div class="reader-placeholder">
        <span class="void-ring"></span>
        <h2>Select an article</h2>
        <p>Choose something worth your attention.</p>
        <small><kbd>j</kbd>/<kbd>k</kbd> navigate · <kbd>s</kbd> save · <kbd>m</kbd> read</small>
      </div>
    {/if}
  </main>
</div>

{#if addFeedOpen}
  <dialog open class="modal-backdrop" on:click|self={() => (addFeedOpen = false)}>
    <form class:modal-wide={addMode === 'web'} class="modal" on:submit|preventDefault={addFeed}>
      <header><h2>Add a feed</h2><button type="button" on:click={() => (addFeedOpen = false)}>×</button></header>
      <div class="mode-switch" aria-label="Feed type">
        <button
          type="button"
          class:active={addMode === 'feed'}
          on:click={() => {
            addMode = 'feed';
            webFeedPreview = null;
          }}>RSS / Atom</button
        >
        <button type="button" class:active={addMode === 'web'} on:click={() => (addMode = 'web')}
          >Web Feed Builder</button
        >
      </div>
      <label>
        {addMode === 'web' ? 'Website URL' : 'Feed or website URL'}
        <input
          type="url"
          required
          bind:value={addURL}
          placeholder={addMode === 'web'
            ? 'https://example.com/news'
            : 'https://example.com/feed.xml'}
        />
      </label>
      <label>
        Title <span>optional</span>
        <input
          bind:value={addTitle}
          placeholder={addMode === 'web' ? 'Detected during preview' : 'Detected from the feed'}
        />
      </label>
      {#if addMode === 'web'}
        <p class="modal-note">
          Turn a static HTML page into a VoidRSS feed. Selectors run against the downloaded
          HTML; JavaScript-rendered pages are not supported in this first version.
        </p>
        <div class="selector-grid">
          <label>
            Repeating item selector
            <input required bind:value={webFeedDraft.itemSelector} placeholder="article.card" />
          </label>
          <label>
            Title selector
            <input required bind:value={webFeedDraft.titleSelector} placeholder="h2" />
          </label>
          <label>
            Link selector
            <input required bind:value={webFeedDraft.linkSelector} placeholder="a.headline" />
          </label>
          <label>
            Content selector <span>optional</span>
            <input bind:value={webFeedDraft.contentSelector} placeholder=".description" />
          </label>
          <label>
            Summary selector <span>optional</span>
            <input bind:value={webFeedDraft.summarySelector} placeholder=".dek" />
          </label>
          <label>
            Date selector <span>optional</span>
            <input bind:value={webFeedDraft.dateSelector} placeholder="time" />
          </label>
          <label>
            Author selector <span>optional</span>
            <input bind:value={webFeedDraft.authorSelector} placeholder=".byline" />
          </label>
          <label>
            Thumbnail selector <span>optional</span>
            <input bind:value={webFeedDraft.thumbnailSelector} placeholder="img" />
          </label>
          <label>
            Custom date layout <span>optional</span>
            <input bind:value={webFeedDraft.dateFormat} placeholder="2006-01-02" />
          </label>
        </div>
        <p class="selector-help">
          Use <code>:self</code> when the repeating item is itself the title or link element.
          Link, image, and time attributes are detected automatically.
        </p>
        <button
          type="button"
          class="preview-button"
          disabled={webPreviewBusy || !addURL.trim()}
          on:click={previewWebFeed}
          >{webPreviewBusy ? 'Testing selectors…' : 'Preview matches'}</button
        >
        {#if webFeedPreview}
          <div class="web-preview">
            <div>
              <strong>{webFeedPreview.count} matching items</strong>
              <small>Showing up to 10</small>
            </div>
            {#each webFeedPreview.items as item}
              <a href={item.url} target="_blank" rel="noopener noreferrer">
                <strong>{item.title}</strong>
                <small>{item.author || item.summary || item.url}</small>
              </a>
            {/each}
          </div>
        {/if}
      {/if}
      <label>
        Folder
        <select bind:value={addFolderID}>
          <option value={0}>No folder</option>
          {#each data?.folders ?? [] as folder}
            <option value={folder.id}>{'—'.repeat(folderDepth(folder.id))} {folder.name}</option>
          {/each}
        </select>
      </label>
      <footer>
        <button type="button" on:click={() => (addFeedOpen = false)}>Cancel</button>
        <button class="primary" disabled={addBusy}
          >{addBusy
            ? 'Adding…'
            : addMode === 'web'
              ? 'Create web feed'
              : 'Add feed'}</button
        >
      </footer>
    </form>
  </dialog>
{/if}

{#if moreOpen}
  <div class="drawer-backdrop" role="presentation" on:click={closeMore}></div>
  <aside class="settings-drawer manager-drawer more-drawer" aria-label="Library and settings">
    <header>
      <div><p>More</p><h2>{moreHeading()}</h2></div>
      <button on:click={closeMore} aria-label="Close">×</button>
    </header>
    <nav class="manager-tabs more-tabs" aria-label="More sections">
      {#each [
        { id: 'feeds', label: 'Feeds' },
        { id: 'folders', label: 'Folders' },
        { id: 'labels', label: 'Labels' },
        { id: 'data', label: 'Data' },
        { id: 'settings', label: 'Settings' }
      ] as tab}
        <button
          class:active={moreTab === tab.id}
          on:click={() => (moreTab = tab.id as MoreTab)}>{tab.label}</button
        >
      {/each}
    </nav>

    {#if moreTab === 'feeds'}
      <section class="manager-list">
        <div class="manager-heading">
          <div>
            <h3>Feeds</h3>
            <p>
              {managedFeeds.length}
              of {data?.feeds.length ?? 0} subscriptions
            </p>
          </div>
          <button class="primary" on:click={() => (addFeedOpen = true)}>Add feed</button>
        </div>
        <div class="manager-toolbar">
          <input
            class="manager-search"
            bind:value={feedManagerSearch}
            placeholder="Search feeds"
            aria-label="Search feeds"
          />
          <select bind:value={feedManagerFilter} aria-label="Filter feeds">
            <option value="all">All</option>
            <option value="enabled">Enabled</option>
            <option value="disabled">Disabled</option>
            <option value="errors">Errors</option>
            <option value="unfoldered">Unfoldered</option>
          </select>
          <select bind:value={feedManagerSort} aria-label="Sort feeds">
            <option value="name">Name</option>
            <option value="unread">Unread</option>
            <option value="errors">Errors</option>
          </select>
        </div>
        {#each managedFeeds as feed (feed.id)}
          <div
            class="manage-row feed-manage-row"
            class:manage-row-open={expandedFeedID === feed.id}
            class:feed-error={feed.consecutiveFailures > 0}
            role="button"
            tabindex="0"
            aria-expanded={expandedFeedID === feed.id}
            on:click={() => toggleExpandFeed(feed.id)}
            on:keydown={(event) => {
              if (event.key === 'Enter' || event.key === ' ') {
                event.preventDefault();
                toggleExpandFeed(feed.id);
              }
            }}
          >
            <span class="row-chevron" aria-hidden="true"
              >{expandedFeedID === feed.id ? '▾' : '›'}</span
            >
            <span class="feed-avatar" style:--feed-hue={(feed.id * 47) % 360}>
              <span>{feedInitial(feed)}</span>
              {#if appearance.showFeedIcons && feed.iconUrl}
                <img
                  src={feedIconURL(feed.id, feed.iconUrl)}
                  alt=""
                  loading="lazy"
                  on:error={hideBrokenImage}
                />
              {/if}
            </span>
            <div>
              <strong>{feed.title}</strong>
              <small
                >{feed.consecutiveFailures
                  ? feed.lastError || 'Fetch error'
                  : feed.url}{feed.webFeed ? ' · Web feed' : ''}</small
              >
            </div>
            <button
              class="status-toggle"
              class:is-off={!feed.enabled}
              disabled={managerBusy}
              title={feed.enabled ? 'Disable feed' : 'Enable feed'}
              aria-pressed={feed.enabled}
              on:click|stopPropagation={() =>
                updateFeed(feed, { enabled: !feed.enabled }, { quiet: true })}
              >{feed.enabled ? 'On' : 'Off'}</button
            >
            <button
              class="danger-button"
              title="Delete feed"
              aria-label={`Delete ${feed.title}`}
              on:click|stopPropagation={() => deleteFeed(feed)}>×</button
            >
          </div>
          {#if expandedFeedID === feed.id}
            <div class="manage-editor feed-editor">
              <label
                >Title
                <input
                  value={feed.title}
                  on:change={(event) =>
                    updateFeed(feed, {
                      title: (event.currentTarget as HTMLInputElement).value
                    })}
                />
              </label>
              <label
                >Reader extraction
                <select
                  value={feed.extractionMode}
                  on:change={(event) =>
                    updateFeed(feed, {
                      extractionMode: (event.currentTarget as HTMLSelectElement).value
                    })}
                >
                  <option value="inherit">Use global setting</option>
                  <option value="smart">Smart on open</option>
                  <option value="manual">Manual only</option>
                  <option value="always">Always when opened</option>
                  <option value="never">Never</option>
                </select>
              </label>
              {#if feed.webFeed}
                <div class="web-feed-editor">
                  <div>
                    <strong>Web Feed Builder</strong>
                    <small>CSS selectors used when this page refreshes</small>
                  </div>
                  <label>
                    Item
                    <input bind:value={feed.webFeed.itemSelector} />
                  </label>
                  <label>
                    Title
                    <input bind:value={feed.webFeed.titleSelector} />
                  </label>
                  <label>
                    Link
                    <input bind:value={feed.webFeed.linkSelector} />
                  </label>
                  <label>
                    Content
                    <input bind:value={feed.webFeed.contentSelector} />
                  </label>
                  <label>
                    Summary
                    <input bind:value={feed.webFeed.summarySelector} />
                  </label>
                  <label>
                    Date
                    <input bind:value={feed.webFeed.dateSelector} />
                  </label>
                  <label>
                    Date layout
                    <input bind:value={feed.webFeed.dateFormat} />
                  </label>
                  <label>
                    Author
                    <input bind:value={feed.webFeed.authorSelector} />
                  </label>
                  <label>
                    Thumbnail
                    <input bind:value={feed.webFeed.thumbnailSelector} />
                  </label>
                  <div class="web-feed-editor-actions">
                    <button
                      type="button"
                      disabled={managedWebPreviewFeedID === feed.id}
                      on:click={() => previewManagedWebFeed(feed)}
                      >{managedWebPreviewFeedID === feed.id ? 'Testing…' : 'Test selectors'}</button
                    >
                    <button
                      type="button"
                      class="primary"
                      disabled={managerBusy}
                      on:click={() => updateFeed(feed, { webFeed: feed.webFeed })}
                      >Save selectors</button
                    >
                  </div>
                </div>
              {/if}
              <div class="membership-panel">
                <div class="membership-panel-heading">
                  <span>Folders</span>
                  <button
                    type="button"
                    class="text-button"
                    on:click={() => {
                      moreTab = 'folders';
                    }}>Manage folders</button
                  >
                </div>
                {#if feed.folderIds.length}
                  <div class="membership-chips">
                    {#each feed.folderIds as folderID}
                      <span class="membership-chip">
                        <span style:padding-left={`${folderDepth(folderID) * 4}px`}
                          >{folderName(folderID)}</span
                        >
                        <button
                          type="button"
                          disabled={managerBusy}
                          aria-label={`Remove from ${folderName(folderID)}`}
                          on:click={() => removeFeedFromFolder(feed, folderID)}>×</button
                        >
                      </span>
                    {/each}
                  </div>
                {:else}
                  <p class="membership-empty">Not in any folder.</p>
                {/if}
                {#if data?.folders.length}
                  <div class="membership-picker feed-folder-picker">
                    <input
                      bind:value={feedFolderAddQuery}
                      placeholder="Add to folder…"
                      aria-label="Add this feed to a folder"
                      aria-expanded={feedFolderPickerOpen}
                      on:focus={() => (feedFolderPickerOpen = true)}
                    />
                    {#if feedFolderPickerOpen}
                      <ul class="picker-results" role="listbox">
                        {#each openFeedFolderOptions as folder}
                          <li>
                            <button
                              type="button"
                              disabled={managerBusy}
                              on:click={() => {
                                addFeedToFolder(feed, folder.id);
                                feedFolderAddQuery = '';
                              }}
                            >
                              <span style:padding-left={`${folderDepth(folder.id) * 10}px`}
                                >{folder.name}</span
                              >
                              <span class="typeahead-action">Add</span>
                            </button>
                          </li>
                        {:else}
                          <li class="typeahead-empty">
                            {feedFolderAddQuery.trim()
                              ? 'No matching folders'
                              : 'Already in every folder'}
                          </li>
                        {/each}
                      </ul>
                    {/if}
                  </div>
                {:else}
                  <p class="membership-empty">Create a folder to organize this feed.</p>
                {/if}
              </div>
            </div>
          {/if}
        {:else}
          <p class="manager-empty">No feeds match this search or filter.</p>
        {/each}
      </section>
    {:else if moreTab === 'folders'}
      <section class="manager-list">
        <div class="manager-heading">
          <div>
            <h3>Folders</h3>
            <p>Open a folder to manage members and add feeds</p>
          </div>
        </div>
        <form class="inline-create" on:submit|preventDefault={createFolder}>
          <input bind:value={newFolderName} placeholder="Folder name" aria-label="Folder name" />
          <select bind:value={newFolderParent} aria-label="Parent folder">
            <option value={0}>At top level</option>
            {#each data?.folders ?? [] as folder}
              <option value={folder.id}
                >{'—'.repeat(folderDepth(folder.id))} {folder.name}</option
              >
            {/each}
          </select>
          <button class="primary" disabled={managerBusy}>Add</button>
        </form>

        <div
          class="manage-row folder-manage-row"
          class:manage-row-open={expandedFolderID === -1}
          role="button"
          tabindex="0"
          aria-expanded={expandedFolderID === -1}
          on:click={() => toggleExpandFolder(-1)}
          on:keydown={(event) => {
            if (event.key === 'Enter' || event.key === ' ') {
              event.preventDefault();
              toggleExpandFolder(-1);
            }
          }}
        >
          <span class="row-chevron" aria-hidden="true"
            >{expandedFolderID === -1 ? '▾' : '›'}</span
          >
          <span class="folder-glyph">◇</span>
          <div>
            <strong>Unfoldered</strong>
            <small
              >{data?.feeds.filter((feed) => feed.folderIds.length === 0).length ?? 0} feeds</small
            >
          </div>
        </div>
        {#if expandedFolderID === -1}
          <div class="manage-editor folder-editor unfoldered-editor">
            <input
              class="manager-search"
              bind:value={unfolderedSearch}
              placeholder="Filter unfoldered feeds"
              aria-label="Filter unfoldered feeds"
            />
            {#each openUnfolderedFeeds as feed (feed.id)}
              <div class="member-row">
                <span class="feed-avatar" style:--feed-hue={(feed.id * 47) % 360}>
                  <span>{feedInitial(feed)}</span>
                  {#if appearance.showFeedIcons && feed.iconUrl}
                    <img
                      src={feedIconURL(feed.id, feed.iconUrl)}
                      alt=""
                      loading="lazy"
                      on:error={hideBrokenImage}
                    />
                  {/if}
                </span>
                <div class="member-row-meta">
                  <strong>{feed.title}</strong>
                  {#if feed.consecutiveFailures}
                    <small>{feed.lastError || 'Fetch error'}</small>
                  {/if}
                </div>
                {#if data?.folders.length}
                  <select
                    aria-label={`Add ${feed.title} to folder`}
                    disabled={managerBusy}
                    value=""
                    on:change={(event) => {
                      const value = +(event.currentTarget as HTMLSelectElement).value;
                      if (value) {
                        addFeedToFolder(feed, value);
                        (event.currentTarget as HTMLSelectElement).value = '';
                      }
                    }}
                  >
                    <option value="" disabled>Add to folder…</option>
                    {#each data.folders as folder}
                      <option value={folder.id}
                        >{'—'.repeat(folderDepth(folder.id))} {folder.name}</option
                      >
                    {/each}
                  </select>
                {:else}
                  <small class="muted">Create a folder first</small>
                {/if}
              </div>
            {:else}
              <p class="membership-empty">
                {unfolderedSearch.trim()
                  ? 'No unfoldered feeds match this filter.'
                  : 'Every feed is in at least one folder.'}
              </p>
            {/each}
          </div>
        {/if}

        {#each data?.folders ?? [] as folder (folder.id)}
          <div
            class="manage-row folder-manage-row"
            class:manage-row-open={expandedFolderID === folder.id}
            style:--depth={folderDepth(folder.id)}
            role="button"
            tabindex="0"
            aria-expanded={expandedFolderID === folder.id}
            on:click={() => toggleExpandFolder(folder.id)}
            on:keydown={(event) => {
              if (event.key === 'Enter' || event.key === ' ') {
                event.preventDefault();
                toggleExpandFolder(folder.id);
              }
            }}
          >
            <span class="row-chevron" aria-hidden="true"
              >{expandedFolderID === folder.id ? '▾' : '›'}</span
            >
            <span class="folder-glyph">▰</span>
            <div>
              <strong>{folder.name}</strong>
              <small
                >{folderFeedCount(folder.id)} feeds · {folder.unread} unread</small
              >
            </div>
            <button
              class="danger-button"
              title="Delete folder"
              aria-label={`Delete folder ${folder.name}`}
              on:click|stopPropagation={() => deleteFolder(folder.id, folder.name)}
              >×</button
            >
          </div>
          {#if expandedFolderID === folder.id}
            <div class="manage-editor folder-editor" style:--depth={folderDepth(folder.id)}>
              <div class="folder-settings">
                <label
                  >Name
                  <input
                    value={folder.name}
                    on:change={(event) =>
                      updateFolder(
                        folder,
                        (event.currentTarget as HTMLInputElement).value,
                        folder.parentId
                      )}
                  />
                </label>
                <label
                  >Parent
                  <select
                    value={folder.parentId ?? 0}
                    on:change={(event) =>
                      updateFolder(
                        folder,
                        folder.name,
                        +(event.currentTarget as HTMLSelectElement).value
                      )}
                  >
                    <option value={0}>Top level</option>
                    {#each parentFolderOptions(folder) as candidate}
                      <option value={candidate.id}
                        >{'—'.repeat(folderDepth(candidate.id))} {candidate.name}</option
                      >
                    {/each}
                  </select>
                </label>
              </div>

              <div class="membership-panel">
                <div class="membership-panel-heading">
                  <span>In this folder ({folderFeedCount(folder.id)})</span>
                </div>
                <input
                  class="manager-search"
                  bind:value={folderMemberFilter}
                  placeholder="Filter members"
                  aria-label="Filter feeds in this folder"
                />
                {#each openFolderMembers as feed (feed.id)}
                  <div class="member-row">
                    <span class="feed-avatar" style:--feed-hue={(feed.id * 47) % 360}>
                      <span>{feedInitial(feed)}</span>
                      {#if appearance.showFeedIcons && feed.iconUrl}
                        <img
                          src={feedIconURL(feed.id, feed.iconUrl)}
                          alt=""
                          loading="lazy"
                          on:error={hideBrokenImage}
                        />
                      {/if}
                    </span>
                    <div class="member-row-meta">
                      <strong>{feed.title}</strong>
                    </div>
                    <button
                      type="button"
                      class="danger-button"
                      disabled={managerBusy}
                      title="Remove from folder"
                      aria-label={`Remove ${feed.title} from ${folder.name}`}
                      on:click={() => removeFeedFromFolder(feed, folder.id)}>×</button
                    >
                  </div>
                {:else}
                  <p class="membership-empty">
                    {folderMemberFilter.trim()
                      ? 'No members match this filter.'
                      : 'No feeds in this folder yet.'}
                  </p>
                {/each}
              </div>

              <div class="membership-panel">
                <div class="membership-panel-heading">
                  <span>Add feeds</span>
                </div>
                <div class="membership-picker folder-add-picker">
                  <input
                    bind:value={folderAddQuery}
                    placeholder="Add feeds…"
                    aria-label="Add feeds to this folder"
                    aria-expanded={folderAddPickerOpen}
                    on:focus={() => (folderAddPickerOpen = true)}
                  />
                  {#if folderAddPickerOpen}
                    <ul class="picker-results" role="listbox">
                      {#each openFolderAddVisible as feed (feed.id)}
                        <li>
                          <button
                            type="button"
                            disabled={managerBusy}
                            on:click={() => {
                              addFeedToFolder(feed, folder.id);
                              folderAddQuery = '';
                            }}
                          >
                            <span class="feed-avatar" style:--feed-hue={(feed.id * 47) % 360}>
                              <span>{feedInitial(feed)}</span>
                              {#if appearance.showFeedIcons && feed.iconUrl}
                                <img
                                  src={feedIconURL(feed.id, feed.iconUrl)}
                                  alt=""
                                  loading="lazy"
                                  on:error={hideBrokenImage}
                                />
                              {/if}
                            </span>
                            <span class="typeahead-label">{feed.title}</span>
                            <span class="typeahead-action">Add</span>
                          </button>
                        </li>
                      {:else}
                        <li class="typeahead-empty">
                          {folderAddQuery.trim()
                            ? 'No matching feeds to add'
                            : 'Every feed is already in this folder'}
                        </li>
                      {/each}
                    </ul>
                    {#if openFolderAddAll.length > feedPickerSoftCap}
                      <p class="typeahead-hint">
                        Showing first {feedPickerSoftCap} of {openFolderAddAll.length} — refine
                        your search
                      </p>
                    {/if}
                  {/if}
                </div>
              </div>
            </div>
          {/if}
        {/each}
      </section>
    {:else if moreTab === 'labels'}
      <section class="manager-list">
        <div class="manager-heading">
          <div>
            <h3>Labels</h3>
            <p>Organize articles with colored labels</p>
          </div>
        </div>
        <form
          class="inline-create label-create"
          on:submit|preventDefault={() => createLabel()}
        >
          <input
            type="color"
            bind:value={newLabelColor}
            aria-label="Label color"
            title="Label color"
          />
          <input
            bind:value={newLabelName}
            placeholder="Label name"
            aria-label="Label name"
            maxlength="80"
          />
          <button class="primary" disabled={managerBusy || !newLabelName.trim()}>Add</button>
        </form>
        {#each data?.labels ?? [] as label (label.id)}
          <div class="manage-row label-manage-row">
            <span class="label-dot" style:background={label.color || 'var(--accent)'}></span>
            <div><strong>{label.name}</strong></div>
            <button
              class="danger-button"
              aria-label={`Delete label ${label.name}`}
              on:click={() => deleteLabel(label.id, label.name)}>×</button
            >
          </div>
        {:else}
          <p class="manager-empty">No labels yet.</p>
        {/each}
      </section>
    {:else if moreTab === 'data'}
      <section class="import-panel transfer-panel">
        <div class="transfer-heading">
          <h3>Data</h3>
          <p>Import and export subscriptions or a restorable VoidRSS archive.</p>
        </div>

        <div class="transfer-card">
          <div>
            <h4>Subscriptions (OPML)</h4>
            <p>
              Compatible with FreshRSS, Miniflux, and most RSS readers. Imported feeds keep
              existing articles and gain folder memberships.
            </p>
          </div>
          <label class="file-button import-button">
            <span>{managerBusy ? 'Importing…' : 'Import OPML file'}</span>
            <input
              type="file"
              accept=".opml,.xml,text/xml,application/xml"
              disabled={managerBusy}
              on:change={importOPML}
            />
          </label>
          <div class="export-options">
            <label>
              Export scope
              <select bind:value={opmlExportScope}>
                <option value="all">All feeds</option>
                <option value="enabled">Enabled feeds</option>
                <option value="disabled">Disabled feeds</option>
                <option value="errors">Feeds with errors</option>
                <option value="unfoldered">Unfoldered feeds</option>
                <option value="folder">A folder and child folders</option>
              </select>
            </label>
            {#if opmlExportScope === 'folder'}
              <label>
                Folder
                <select bind:value={opmlExportFolderID}>
                  <option value={0}>Choose a folder</option>
                  {#each data?.folders ?? [] as folder}
                    <option value={folder.id}
                      >{'—'.repeat(folderDepth(folder.id))} {folder.name}</option
                    >
                  {/each}
                </select>
              </label>
            {/if}
          </div>
          <a
            class="export-button"
            class:is-disabled={opmlExportScope === 'folder' && !opmlExportFolderID}
            aria-disabled={opmlExportScope === 'folder' && !opmlExportFolderID}
            href={opmlExportURL()}
            on:click={(event) => {
              if (opmlExportScope === 'folder' && !opmlExportFolderID) {
                event.preventDefault();
              }
            }}>Export OPML</a
          >
          <p class="muted">
            Folder exports include every child folder recursively. OPML carries subscriptions
            and folders, but not article state or Web Feed Builder selectors.
          </p>
        </div>

        <div class="transfer-card">
          <div>
            <h4>VoidRSS archive</h4>
            <p>
              A ZIP format for restoring VoidRSS-specific data. It includes a versioned
              manifest and validates contents before import.
            </p>
          </div>
          <div class="archive-options">
            <label><input type="checkbox" bind:checked={archiveSubscriptions} /> Subscriptions</label>
            <label><input type="checkbox" bind:checked={archiveSaved} /> Saved articles</label>
            <label><input type="checkbox" bind:checked={archiveLabelled} /> Labelled articles</label>
            <label><input type="checkbox" bind:checked={archiveState} /> Read and archived state</label>
            <label><input type="checkbox" bind:checked={archiveContent} /> Stored article content</label>
          </div>
          <a class="export-button" href={archiveExportURL()}>Export VoidRSS archive</a>
          <label class="file-button import-button">
            <span>{managerBusy ? 'Restoring…' : 'Import VoidRSS archive'}</span>
            <input
              type="file"
              accept=".zip,application/zip"
              disabled={managerBusy}
              on:change={importArchive}
            />
          </label>
          <p class="muted">
            Saved means articles you marked with the save control. When content is selected,
            missing saved or labelled articles can be recreated instead of waiting for a feed
            refresh.
          </p>
        </div>
      </section>
    {:else}
      <section class="more-settings">
        <section>
          <h3>Appearance</h3>
          <div class="settings-pair-grid">
            <label class="settings-field"
              ><span>Theme</span>
              <select
                value={appearance.theme}
                on:change={(event) =>
                  saveAppearance({
                    ...appearance,
                    theme: (event.currentTarget as HTMLSelectElement).value as Appearance['theme']
                  })}
              >
                <option value="system">System</option>
                <option value="light">Light</option>
                <option value="dark">Dark</option>
              </select>
            </label>
            <label class="settings-field"
              ><span>Density</span>
              <select
                value={appearance.density}
                on:change={(event) =>
                  saveAppearance({
                    ...appearance,
                    density: (event.currentTarget as HTMLSelectElement)
                      .value as Appearance['density']
                  })}
              >
                <option value="comfortable">Comfortable</option>
                <option value="compact">Compact</option>
              </select>
            </label>
            <label class="settings-field"
              ><span>Interface font</span>
              <select
                value={appearance.uiFont}
                on:change={(event) =>
                  saveAppearance({
                    ...appearance,
                    uiFont: (event.currentTarget as HTMLSelectElement)
                      .value as Appearance['uiFont']
                  })}
              >
                <option value="system">Inter</option>
                <option value="humanist">Source Sans</option>
                <option value="mono">Source Code</option>
              </select>
            </label>
            <label class="settings-field"
              ><span>Reading font</span>
              <select
                value={appearance.readerFont}
                on:change={(event) =>
                  saveAppearance({
                    ...appearance,
                    readerFont: (event.currentTarget as HTMLSelectElement)
                      .value as Appearance['readerFont']
                  })}
              >
                <option value="spectral">Spectral</option>
                <option value="source-serif">Source Serif</option>
                <option value="sans">Inter</option>
                <option value="mono">Source Code</option>
              </select>
            </label>
            <label class="settings-field"
              ><span>Feed icons</span>
              <select
                value={appearance.showFeedIcons ? 'show' : 'hide'}
                on:change={(event) =>
                  saveAppearance({
                    ...appearance,
                    showFeedIcons: (event.currentTarget as HTMLSelectElement).value === 'show'
                  })}
              >
                <option value="show">Show</option>
                <option value="hide">Hide</option>
              </select>
            </label>
          </div>

          <div class="settings-slider-field">
            <div class="settings-slider-head">
              <span>Sidebar width</span>
              <output>{appearance.sidebarWidth}px</output>
              <button
                type="button"
                class="settings-text-action"
                on:click={() =>
                  saveAppearance({
                    ...appearance,
                    sidebarWidth: 224,
                    sidebarCollapsed: false
                  })}>Reset</button
              >
            </div>
            <input
              type="range"
              min="176"
              max="380"
              value={appearance.sidebarWidth}
              on:change={(event) =>
                saveAppearance({
                  ...appearance,
                  sidebarWidth: +(event.currentTarget as HTMLInputElement).value
                })}
            />
          </div>
          <div class="settings-slider-field">
            <div class="settings-slider-head">
              <span>Text size</span>
              <output>{appearance.fontSize}px</output>
            </div>
            <input
              type="range"
              min="15"
              max="24"
              value={appearance.fontSize}
              on:change={(event) =>
                saveAppearance({
                  ...appearance,
                  fontSize: +(event.currentTarget as HTMLInputElement).value
                })}
            />
          </div>

          <div class="settings-field settings-field-actions">
            <span>Custom background</span>
            <div class="settings-actions">
              <label class="settings-file-action">
                <span>Choose image</span>
                <input
                  type="file"
                  accept="image/jpeg,image/png,image/gif,image/webp"
                  on:change={uploadBackground}
                />
              </label>
              {#if appearance.background}
                <button type="button" class="settings-text-action danger" on:click={removeBackground}
                  >Remove</button
                >
              {/if}
            </div>
          </div>
        </section>

        <section>
          <h3>Reading</h3>
          <div class="settings-pair-grid">
            <label class="settings-field"
              ><span>Mark articles read</span>
              <select
                value={reading.markRead}
                on:change={(event) =>
                  saveReading({
                    ...reading,
                    markRead: (event.currentTarget as HTMLSelectElement)
                      .value as Reading['markRead']
                  })}
              >
                <option value="open">When opened</option>
                <option value="manual">Manually</option>
              </select>
            </label>
            <label class="settings-field"
              ><span>Layout</span>
              <select
                bind:value={view}
                on:change={() => saveReading({ ...reading, defaultView: view })}
              >
                <option value="split">Split view</option>
                <option value="list">List only</option>
                <option value="reader">Reader only</option>
              </select>
            </label>
            <label class="settings-field settings-field-span"
              ><span>Reader extraction</span>
              <select
                value={reading.extractionMode}
                on:change={(event) =>
                  saveReading({
                    ...reading,
                    extractionMode: (event.currentTarget as HTMLSelectElement)
                      .value as Reading['extractionMode']
                  })}
              >
                <option value="smart">Smart when opened</option>
                <option value="manual">Only when requested</option>
              </select>
            </label>
          </div>
        </section>

        <section>
          <div class="settings-section-row">
            <h3>Storage</h3>
            <button type="button" class="settings-text-action" on:click={previewCleanup}
              >Preview</button
            >
          </div>
          <p class="muted settings-help">
            Cleanup is advisory until explicitly enabled. Unread, saved, and labelled articles are
            protected by default.
          </p>
          <div class="settings-stack">
            <label class="settings-field settings-check"
              ><span>Enable cleanup</span>
              <input type="checkbox" bind:checked={cleanup.enabled} />
            </label>
            <label class="settings-field"
              ><span>Maximum age</span>
              <span class="settings-inline-control">
                <input type="number" min="1" max="3650" bind:value={cleanup.maxAgeDays} />
                <em>days</em>
              </span>
            </label>
            <label class="settings-field"
              ><span>Maximum per feed</span>
              <input
                type="number"
                min="1"
                max="100000"
                bind:value={cleanup.maxArticlesPerFeed}
              />
            </label>
            <label class="settings-field settings-check"
              ><span>Protect unread</span>
              <input type="checkbox" bind:checked={cleanup.protectUnread} />
            </label>
            <label class="settings-field settings-check"
              ><span>Protect saved</span>
              <input type="checkbox" bind:checked={cleanup.protectStarred} />
            </label>
            <label class="settings-field settings-check"
              ><span>Protect labelled</span>
              <input type="checkbox" bind:checked={cleanup.protectLabelled} />
            </label>
          </div>
          <div class="settings-actions settings-actions-row">
            <button type="button" class="settings-button" on:click={saveCleanup}>Save policy</button>
          </div>
          {#if cleanupPreview}
            <div class="settings-summary">
              <strong>{cleanupPreview.candidateArticles} candidates</strong>
              <span>About {formatBytes(cleanupPreview.estimatedBytes)}</span>
              <span>{cleanupPreview.enabled ? 'Cleanup is enabled' : 'Cleanup is disabled'}</span>
            </div>
            {#if cleanup.enabled && cleanupPreview.candidateArticles}
              <div class="settings-actions settings-actions-row">
                <button type="button" class="settings-button danger" on:click={runCleanup}
                  >Delete previewed candidates</button
                >
              </div>
            {/if}
          {/if}
        </section>

        <footer class="more-settings-footer">
          <span>Version {data?.version ?? 'dev'}</span>
        </footer>
      </section>
    {/if}
  </aside>
{/if}

{#if toast}<div class="toast" role="status">{toast}</div>{/if}
