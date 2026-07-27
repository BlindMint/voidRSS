<script lang="ts">
  import { onMount } from 'svelte';

  import { api } from './lib/api';
  import type {
    Appearance,
    Article,
    Bootstrap,
    Cleanup,
    Feed,
    Folder,
    Reading,
    RefreshOperation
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
  let mobilePane: 'nav' | 'list' | 'reader' = 'list';
  let mobileLayout = false;
  let settingsOpen = false;
  let addFeedOpen = false;
  let managerOpen = false;
  let managerTab: 'feeds' | 'folders' | 'labels' | 'import' = 'feeds';
  let addURL = '';
  let addTitle = '';
  let addFolderID = 0;
  let addBusy = false;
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
  let tagFilter = 0;
  let expandedFeedID = 0;
  let expandedFolderID = 0;
  let feedManagerSearch = '';
  let feedManagerFilter: 'all' | 'enabled' | 'disabled' | 'errors' | 'unfoldered' = 'all';
  let feedManagerSort: 'name' | 'unread' | 'errors' = 'name';
  let feedFolderAddQuery = '';
  let folderMemberFilter = '';
  let folderAddQuery = '';
  let unfolderedSearch = '';
  let refreshOperation: RefreshOperation | null = null;
  let refreshTimer: number | undefined;

  onMount(() => {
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

  async function loadArticles(append = false) {
    if (append && !nextCursor) return;
    append ? (loadingMore = true) : (loading = true);
    error = '';
    const params = new URLSearchParams({
      limit: '50',
      sort,
      status: scope.kind === 'starred' ? 'starred' : status
    });
    if (scope.kind === 'feed' && scope.id) params.set('feedId', String(scope.id));
    if (scope.kind === 'folder' && scope.id) params.set('folderId', String(scope.id));
    if (scope.kind === 'label' && scope.id) params.set('labelId', String(scope.id));
    if (scope.kind !== 'label' && labelFilter) params.set('labelId', String(labelFilter));
    if (tagFilter) params.set('tagId', String(tagFilter));
    if (search.trim()) params.set('q', search.trim());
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

  async function chooseScope(next: Scope) {
    scope = next;
    selected = null;
    mobilePane = 'list';
    await loadArticles();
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
    addBusy = true;
    try {
      await api.createFeed({
        url: addURL.trim(),
        title: addTitle.trim() || undefined,
        folderIds: addFolderID ? [addFolderID] : undefined
      });
      addURL = '';
      addTitle = '';
      addFolderID = 0;
      addFeedOpen = false;
      showToast('Feed added and first refresh started');
      await loadBootstrap();
    } catch (cause) {
      showToast(message(cause));
    } finally {
      addBusy = false;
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
        folderIds: patch.folderIds ?? feed.folderIds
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

  function toggleExpandFeed(feedID: number) {
    expandedFeedID = expandedFeedID === feedID ? 0 : feedID;
    feedFolderAddQuery = '';
  }

  function toggleExpandFolder(folderID: number) {
    expandedFolderID = expandedFolderID === folderID ? 0 : folderID;
    folderMemberFilter = '';
    folderAddQuery = '';
    unfolderedSearch = '';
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

  function managedFeedsList(): Feed[] {
    const feeds = data?.feeds ?? [];
    const filtered = feeds.filter((feed) => {
      if (!matchesFeedQuery(feed, feedManagerSearch)) return false;
      if (feedManagerFilter === 'enabled') return feed.enabled;
      if (feedManagerFilter === 'disabled') return !feed.enabled;
      if (feedManagerFilter === 'errors') return feed.consecutiveFailures > 0;
      if (feedManagerFilter === 'unfoldered') return feed.folderIds.length === 0;
      return true;
    });
    return filtered.sort((a, b) => {
      if (feedManagerSort === 'unread') return b.unread - a.unread || a.title.localeCompare(b.title);
      if (feedManagerSort === 'errors') {
        return (
          b.consecutiveFailures - a.consecutiveFailures || a.title.localeCompare(b.title)
        );
      }
      return a.title.localeCompare(b.title);
    });
  }

  function folderMemberFeeds(folderID: number): Feed[] {
    return (data?.feeds ?? [])
      .filter((feed) => feed.folderIds.includes(folderID))
      .filter((feed) => matchesFeedQuery(feed, folderMemberFilter))
      .sort((a, b) => a.title.localeCompare(b.title));
  }

  function folderAddCandidates(folderID: number): Feed[] {
    const q = folderAddQuery.trim();
    if (!q) return [];
    return (data?.feeds ?? [])
      .filter((feed) => !feed.folderIds.includes(folderID))
      .filter((feed) => matchesFeedQuery(feed, q))
      .sort((a, b) => a.title.localeCompare(b.title))
      .slice(0, 20);
  }

  function unfolderedFeeds(): Feed[] {
    return (data?.feeds ?? [])
      .filter((feed) => feed.folderIds.length === 0)
      .filter((feed) => matchesFeedQuery(feed, unfolderedSearch))
      .sort((a, b) => a.title.localeCompare(b.title));
  }

  function feedFolderCandidates(feed: Feed): Folder[] {
    const q = feedFolderAddQuery.trim().toLowerCase();
    return (data?.folders ?? [])
      .filter((folder) => !feed.folderIds.includes(folder.id))
      .filter((folder) => !q || folder.name.toLowerCase().includes(q))
      .slice(0, 20);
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
    tagFilter = 0;
    selected = null;
    mobilePane = 'list';
    void loadArticles();
  }

  function filterByTag(tagID: number) {
    scope = { kind: 'all', title: 'All articles' };
    tagFilter = tagID;
    labelFilter = 0;
    selected = null;
    mobilePane = 'list';
    void loadArticles();
  }

  function clearMetadataFilters() {
    labelFilter = 0;
    tagFilter = 0;
    void loadArticles();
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
    searchTimer = setTimeout(() => loadArticles(), 250);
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
      settingsOpen = false;
      managerOpen = false;
      addFeedOpen = false;
      viewOptionsOpen = false;
      labelMenuOpen = false;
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
        aria-label="Toggle navigation"
        title="Toggle navigation"
        on:click={() => {
          mobilePane = mobilePane === 'nav' ? 'list' : 'nav';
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
      <button
        class="icon-button sidebar-toggle-button"
        title={sidebarOpen ? 'Hide sidebar (b)' : 'Show sidebar (b)'}
        aria-label={sidebarOpen ? 'Hide sidebar' : 'Show sidebar'}
        aria-expanded={sidebarOpen}
        aria-pressed={sidebarOpen}
        on:click={toggleSidebar}
      >
        <svg viewBox="0 0 24 24" aria-hidden="true">
          <rect x="3" y="4" width="18" height="16" rx="2"></rect>
          <path d="M9 4v16"></path>
        </svg>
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
      <button class="icon-button" title="Add feed" aria-label="Add feed" on:click={() => (addFeedOpen = true)}
        ><svg viewBox="0 0 24 24" aria-hidden="true">
          <path d="M12 5v14M5 12h14"></path>
        </svg></button
      >
      <button
        class="icon-button settings-button"
        title="Settings"
        aria-label="Settings"
        on:click={() => (settingsOpen = true)}
        ><svg viewBox="0 0 24 24" aria-hidden="true">
          <path d="M4 21v-7M4 10V3M12 21v-9M12 8V3M20 21v-5M20 12V3"></path>
          <path d="M1 14h6M9 8h6M17 16h6"></path>
        </svg></button
      >
      <button
        class="icon-button"
        title="Manage feeds and folders"
        aria-label="Manage feeds and folders"
        on:click={() => (managerOpen = true)}
        ><svg viewBox="0 0 24 24" aria-hidden="true">
          <path d="M8 6h12M8 12h12M8 18h12"></path>
          <path d="M4 6h.01M4 12h.01M4 18h.01"></path>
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

  <aside class="sidebar" aria-label="Subscriptions">
    <nav>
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

    <div class="section-heading">
      <span>Folders</span>
      <button title="Manage folders" aria-label="Manage folders" on:click={() => { managerTab = 'folders'; managerOpen = true; }}>•••</button>
    </div>
    <nav class="folder-list">
      {#each data?.folders ?? [] as folder (folder.id)}
        <button
          class:active={scope.kind === 'folder' && scope.id === folder.id}
          style:--depth={folderDepth(folder.id)}
          on:click={() => chooseScope({ kind: 'folder', id: folder.id, title: folder.name })}
        >
          <span class="folder-glyph">▰</span><span class="truncate">{folder.name}</span>
          {#if folder.unread}<span class="count">{folder.unread}</span>{/if}
        </button>
      {/each}
    </nav>

    <div class="section-heading">
      <span>Feeds</span>
      <button title="Manage feeds" aria-label="Manage feeds" on:click={() => { managerTab = 'feeds'; managerOpen = true; }}>•••</button>
    </div>
    <nav class="feed-list">
      {#each data?.feeds ?? [] as feed (feed.id)}
        <button
          class:active={scope.kind === 'feed' && scope.id === feed.id}
          class:feed-error={feed.consecutiveFailures > 0}
          title={feed.lastError || feed.title}
          on:click={() => chooseScope({ kind: 'feed', id: feed.id, title: feed.title })}
        >
          <span class="feed-avatar" style:--feed-hue={(feed.id * 47) % 360}>
            <span>{feedInitial(feed)}</span>
            {#if appearance.showFeedIcons && feed.iconUrl}
              <img src={feedIconURL(feed.id, feed.iconUrl)} alt="" loading="lazy" on:error={hideBrokenImage} />
            {/if}
          </span>
          <span class="truncate">{feed.title}</span>
          {#if feed.unread}<span class="count">{feed.unread}</span>{/if}
        </button>
      {/each}
    </nav>

    {#if data?.labels.length}
      <div class="section-heading">
        <span>Labels</span>
        <button title="Manage labels" aria-label="Manage labels" on:click={() => { managerTab = 'labels'; managerOpen = true; }}>•••</button>
      </div>
      <nav class="label-list">
        {#each data.labels as label (label.id)}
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
              loadArticles();
            }}>{filter}</button
          >
        {/each}
      </div>
      <select
        aria-label="Article order"
        bind:value={sort}
        on:change={() => loadArticles()}
      >
        <option value="newest">Newest</option>
        <option value="oldest">Oldest</option>
      </select>
      <div class="metadata-filter-selects">
        {#if data?.labels.length}
          <select
            aria-label="Filter by label"
            bind:value={labelFilter}
            on:change={() => loadArticles()}
          >
            <option value={0}>Any label</option>
            {#each data.labels as label}<option value={label.id}>#{label.name}</option>{/each}
          </select>
        {/if}
        {#if data?.sourceTags.length}
          <select
            aria-label="Filter by source tag"
            bind:value={tagFilter}
            on:change={() => loadArticles()}
          >
            <option value={0}>Any tag</option>
            {#each data.sourceTags as tag}<option value={tag.id}>{tag.name}</option>{/each}
          </select>
        {/if}
      </div>
    </div>

    {#if labelFilter || tagFilter}
      <div class="active-filters">
        {#if labelFilter}<button on:click={() => { labelFilter = 0; loadArticles(); }}>#{labelName(labelFilter)} ×</button>{/if}
        {#if tagFilter}<button on:click={() => { tagFilter = 0; loadArticles(); }}>{data?.sourceTags.find((tag) => tag.id === tagFilter)?.name} ×</button>{/if}
        {#if labelFilter && tagFilter}<button class="clear-filter" on:click={clearMetadataFilters}>Clear</button>{/if}
      </div>
    {/if}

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
    <form class="modal" on:submit|preventDefault={addFeed}>
      <header><h2>Add a feed</h2><button type="button" on:click={() => (addFeedOpen = false)}>×</button></header>
      <label>
        Feed or website URL
        <input type="url" required bind:value={addURL} placeholder="https://example.com/feed.xml" />
      </label>
      <label>
        Title <span>optional</span>
        <input bind:value={addTitle} placeholder="Detected from the feed" />
      </label>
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
        <button class="primary" disabled={addBusy}>{addBusy ? 'Adding…' : 'Add feed'}</button>
      </footer>
    </form>
  </dialog>
{/if}

{#if managerOpen}
  <div class="drawer-backdrop" role="presentation" on:click={() => (managerOpen = false)}></div>
  <aside class="settings-drawer manager-drawer" aria-label="Manage subscriptions">
    <header>
      <div><p>Library</p><h2>Manage</h2></div>
      <button on:click={() => (managerOpen = false)} aria-label="Close library manager">×</button>
    </header>
    <nav class="manager-tabs" aria-label="Management sections">
      {#each [
        { id: 'feeds', label: 'Feeds' },
        { id: 'folders', label: 'Folders' },
        { id: 'labels', label: 'Labels' },
        { id: 'import', label: 'Import' }
      ] as tab}
        <button
          class:active={managerTab === tab.id}
          on:click={() => (managerTab = tab.id as typeof managerTab)}>{tab.label}</button
        >
      {/each}
    </nav>

    {#if managerTab === 'feeds'}
      <section class="manager-list">
        <div class="manager-heading">
          <div>
            <h3>Feeds</h3>
            <p>
              {managedFeedsList().length}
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
        {#each managedFeedsList() as feed (feed.id)}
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
                  : feed.url}</small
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
            <div class="manage-editor">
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
              <div class="membership-panel">
                <div class="membership-panel-heading">
                  <span>Folders</span>
                  <button
                    type="button"
                    class="text-button"
                    on:click={() => {
                      managerTab = 'folders';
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
                  <div class="typeahead">
                    <input
                      bind:value={feedFolderAddQuery}
                      placeholder="Add to folder…"
                      aria-label="Search folders to add this feed"
                    />
                    {#if feedFolderAddQuery.trim()}
                      <ul class="typeahead-results" role="listbox">
                        {#each feedFolderCandidates(feed) as folder}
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
                          <li class="typeahead-empty">No matching folders</li>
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
    {:else if managerTab === 'folders'}
      <section class="manager-list">
        <div class="manager-heading">
          <div>
            <h3>Folders</h3>
            <p>Open a folder to view its feeds and add more by search</p>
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
            {#each unfolderedFeeds() as feed (feed.id)}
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
                {#each folderMemberFeeds(folder.id) as feed (feed.id)}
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
                <div class="typeahead">
                  <input
                    bind:value={folderAddQuery}
                    placeholder="Search library to add…"
                    aria-label="Search feeds to add to this folder"
                  />
                  {#if folderAddQuery.trim()}
                    <ul class="typeahead-results" role="listbox">
                      {#each folderAddCandidates(folder.id) as feed}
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
                        <li class="typeahead-empty">No matching feeds to add</li>
                      {/each}
                    </ul>
                    {#if folderAddCandidates(folder.id).length === 20}
                      <p class="typeahead-hint">Showing first 20 — refine your search</p>
                    {/if}
                  {:else}
                    <p class="membership-empty">Type a feed name or URL to add it here.</p>
                  {/if}
                </div>
              </div>
            </div>
          {/if}
        {/each}
      </section>
    {:else if managerTab === 'labels'}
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
    {:else}
      <section class="import-panel">
        <h3>Import and export</h3>
        <p>
          Bring subscriptions from FreshRSS or another reader using an OPML file. Existing
          feeds keep their articles and gain any imported folder memberships.
        </p>
        <label class="file-button import-button">
          <span>{managerBusy ? 'Importing…' : 'Choose OPML file'}</span>
          <input
            type="file"
            accept=".opml,.xml,text/xml,application/xml"
            disabled={managerBusy}
            on:change={importOPML}
          />
        </label>
        <a class="export-button" href="/api/v1/export/opml">Export subscriptions as OPML</a>
        <p class="muted">
          Saved and labelled article-state import is planned separately because OPML contains
          subscriptions only.
        </p>
      </section>
    {/if}
  </aside>
{/if}

{#if settingsOpen}
  <div class="drawer-backdrop" role="presentation" on:click={() => (settingsOpen = false)}></div>
  <aside class="settings-drawer" aria-label="Settings">
    <header><div><p>VoidRSS</p><h2>Settings</h2></div><button on:click={() => (settingsOpen = false)}>×</button></header>
    <section>
      <h3>Appearance</h3>
      <label>Theme
        <select
          value={appearance.theme}
          on:change={(event) => saveAppearance({ ...appearance, theme: (event.currentTarget as HTMLSelectElement).value as Appearance['theme'] })}
        >
          <option value="system">System</option><option value="light">Light</option><option value="dark">Dark</option>
        </select>
      </label>
      <label>Density
        <select
          value={appearance.density}
          on:change={(event) => saveAppearance({ ...appearance, density: (event.currentTarget as HTMLSelectElement).value as Appearance['density'] })}
        >
          <option value="comfortable">Comfortable</option><option value="compact">Compact</option>
        </select>
      </label>
      <label>Interface font
        <select
          value={appearance.uiFont}
          on:change={(event) => saveAppearance({ ...appearance, uiFont: (event.currentTarget as HTMLSelectElement).value as Appearance['uiFont'] })}
        >
          <option value="system">Inter</option><option value="humanist">Source Sans</option><option value="mono">Source Code</option>
        </select>
      </label>
      <label>Reading font
        <select
          value={appearance.readerFont}
          on:change={(event) => saveAppearance({ ...appearance, readerFont: (event.currentTarget as HTMLSelectElement).value as Appearance['readerFont'] })}
        >
          <option value="spectral">Spectral</option><option value="source-serif">Source Serif</option><option value="sans">Inter</option><option value="mono">Source Code</option>
        </select>
      </label>
      <label>Feed icons
        <select
          value={appearance.showFeedIcons ? 'show' : 'hide'}
          on:change={(event) => saveAppearance({ ...appearance, showFeedIcons: (event.currentTarget as HTMLSelectElement).value === 'show' })}
        >
          <option value="show">Show</option><option value="hide">Hide</option>
        </select>
      </label>
      <label>Sidebar width <output>{appearance.sidebarWidth}px</output>
        <input
          type="range"
          min="176"
          max="380"
          value={appearance.sidebarWidth}
          on:change={(event) => saveAppearance({ ...appearance, sidebarWidth: +(event.currentTarget as HTMLInputElement).value })}
        />
      </label>
      <button
        class="save-policy"
        on:click={() => saveAppearance({ ...appearance, sidebarWidth: 224, sidebarCollapsed: false })}
      >Reset sidebar</button>
      <label>Text size <output>{appearance.fontSize}px</output>
        <input type="range" min="15" max="24" value={appearance.fontSize} on:change={(event) => saveAppearance({ ...appearance, fontSize: +(event.currentTarget as HTMLInputElement).value })} />
      </label>
      <label class="file-button">Custom background
        <span>Choose image</span><input type="file" accept="image/jpeg,image/png,image/gif,image/webp" on:change={uploadBackground} />
      </label>
      {#if appearance.background}<button class="text-danger" on:click={removeBackground}>Remove background</button>{/if}
    </section>
    <section>
      <h3>Reading</h3>
      <label>Mark articles read
        <select
          value={reading.markRead}
          on:change={(event) => saveReading({ ...reading, markRead: (event.currentTarget as HTMLSelectElement).value as Reading['markRead'] })}
        >
          <option value="open">When opened</option><option value="manual">Manually</option>
        </select>
      </label>
      <label>Layout
        <select bind:value={view} on:change={() => saveReading({ ...reading, defaultView: view })}>
          <option value="split">Split view</option><option value="list">List only</option><option value="reader">Reader only</option>
        </select>
      </label>
      <label>Reader extraction
        <select
          value={reading.extractionMode}
          on:change={(event) => saveReading({ ...reading, extractionMode: (event.currentTarget as HTMLSelectElement).value as Reading['extractionMode'] })}
        >
          <option value="smart">Smart when opened</option>
          <option value="manual">Only when requested</option>
        </select>
      </label>
    </section>
    <section>
      <div class="settings-section-row"><h3>Storage</h3><button on:click={previewCleanup}>Preview</button></div>
      <p class="muted">Cleanup is advisory until explicitly enabled. Unread, saved, and labelled articles are protected by default.</p>
      <div class="cleanup-settings">
        <label>Enable cleanup <input type="checkbox" bind:checked={cleanup.enabled} /></label>
        <label>Maximum age
          <span><input type="number" min="1" max="3650" bind:value={cleanup.maxAgeDays} /> days</span>
        </label>
        <label>Maximum per feed
          <input type="number" min="1" max="100000" bind:value={cleanup.maxArticlesPerFeed} />
        </label>
        <label>Protect unread <input type="checkbox" bind:checked={cleanup.protectUnread} /></label>
        <label>Protect saved <input type="checkbox" bind:checked={cleanup.protectStarred} /></label>
        <label>Protect labelled <input type="checkbox" bind:checked={cleanup.protectLabelled} /></label>
      </div>
      <button class="save-policy" on:click={saveCleanup}>Save policy</button>
      {#if cleanupPreview}
        <div class="cleanup-card">
          <strong>{cleanupPreview.candidateArticles} candidates</strong>
          <span>About {formatBytes(cleanupPreview.estimatedBytes)}</span>
          <small>{cleanupPreview.enabled ? 'Cleanup is enabled' : 'Cleanup is disabled'}</small>
        </div>
        {#if cleanup.enabled && cleanupPreview.candidateArticles}
          <button class="run-cleanup" on:click={runCleanup}>Delete previewed candidates</button>
        {/if}
      {/if}
    </section>
    <footer>
      <a href="/api/v1/export/opml">Export OPML</a>
      <span>Version {data?.version ?? 'dev'}</span>
    </footer>
  </aside>
{/if}

{#if toast}<div class="toast" role="status">{toast}</div>{/if}
