<script lang="ts">
  import { onMount, tick } from 'svelte';

  import { modalFocus, rememberModalTrigger } from './lib/modalFocus';
  import { api, APIError } from './lib/api';
  import {
    UNFOLDERED_ID,
    buildCollectionRows,
    buildSubscriptionNavRows,
    expandForScope,
    loadExpandedFolderIDs,
    saveExpandedFolderIDs
  } from './lib/subscriptionTree';
  import {
    loadPersistedScope,
    loadPersistedStatus,
    resolvePersistedScope,
    savePersistedScope,
    savePersistedStatus
  } from './lib/sessionState';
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
    kind: 'all' | 'starred' | 'feed' | 'folder' | 'unfoldered' | 'label';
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
  type MoreTab = 'feeds' | 'labels' | 'data' | 'settings';
  let moreTab: MoreTab = 'feeds';
  let addMode: 'feed' | 'web' = 'feed';
  let addURL = '';
  let addTitle = '';
  let addFolderIDs: number[] = [];
  let addBusy = false;
  let addError = '';
  let existingAddFeed: Feed | null = null;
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
  let cleanupPreview: {
    candidateArticles: number;
    estimatedBytes: number;
    enabled: boolean;
  } | null = null;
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
  let feedSaveStatus = '';
  let feedSaveError: { field: string; message: string } | null = null;
  let unsubscribeFeed: Feed | null = null;
  let unsubscribeAcknowledged = false;
  let unsubscribeError = '';
  let feedManagerSearch = '';
  let feedManagerFilter: 'all'
    | 'enabled'
    | 'disabled'
    | 'hidden'
    | 'errors'
    | 'unfoldered' = 'all';
  let feedManagerSort: 'name' | 'unread' | 'errors' = 'name';
  let feedManagerFolderID = 0;
  let feedSelectionMode = false;
  let selectedFeedIDs: number[] = [];
  let bulkFolderID = 0;
  let feedFolderAddQuery = '';
  let feedFolderPickerOpen = false;
  let collectionExpandedIDs: number[] = [];
  let collectionCreateOpen = false;
  let collectionRenameID = 0;
  let collectionRenameDraft = '';
  let organizerMenu: null | { kind: 'feed' | 'folder'; id: number } = null;
  let moveDialog:
    | { kind: 'folder'; id: number }
    | { kind: 'feed'; id: number; fromFolderId?: number; mode: 'move' | 'add' }
    | null = null;
  let moveTargetID = 0;
  let navMenu: null | {
    kind: 'feed' | 'folder';
    id: number;
    contextId?: number;
  } = null;
  let draggingFeed: null | { id: number; fromFolderId?: number } = null;
  let feedDropTargetFolderID = 0;
  let draggingFolderID = 0;
  /** Where a dragged collection will land if released now. */
  let folderDropHint: null | {
    kind: 'before' | 'after' | 'into' | 'root';
    targetID?: number;
  } = null;
  let refreshOperation: RefreshOperation | null = null;
  let refreshTimer: number | undefined;
  let opmlExportScope: 'all' | 'enabled' | 'disabled' | 'errors' | 'unfoldered' | 'folder' = 'all';
  let opmlExportFolderID = 0;
  let archiveSubscriptions = true;
  let archiveSaved = true;
  let archiveLabelled = false;
  let archiveState = false;
  let archiveContent = true;
  let toastActionLabel = '';
  let toastAction: (() => void) | null = null;

  onMount(() => {
    expandedFolderIDs = loadExpandedFolderIDs();
    const savedStatus = loadPersistedStatus();
    if (savedStatus) status = savedStatus;
    const savedScope = loadPersistedScope();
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
      scope = resolvePersistedScope(savedScope, data);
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
  /** Index in the primary nav tree after which the "after" drop line is drawn. */
  $: navFolderDropAfterIndex = (() => {
    if (folderDropHint?.kind !== 'after' || !folderDropHint.targetID) return -1;
    const start = subscriptionNavRows.findIndex(
      (row) => row.type === 'folder' && row.id === folderDropHint?.targetID
    );
    if (start < 0) return -1;
    const baseDepth = subscriptionNavRows[start].depth;
    let end = start;
    for (let i = start + 1; i < subscriptionNavRows.length; i += 1) {
      if (subscriptionNavRows[i].depth <= baseDepth) break;
      end = i;
    }
    return end;
  })();
  $: navFolderDropLineDepth =
    folderDropHint?.kind === 'after' && folderDropHint.targetID
      ? (subscriptionNavRows.find(
          (row) => row.type === 'folder' && row.id === folderDropHint?.targetID
        )?.depth ?? 0)
      : 0;

  $: moreTitle = {
    feeds: 'Feeds',
    labels: 'Labels',
    data: 'Data',
    settings: 'Settings'
  }[moreTab];
  $: moreKicker = moreTab === 'settings' ? 'Preferences' : 'Library';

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
            : ((storedReaderFont as Appearance['readerFont'] | undefined) ??
              defaultAppearance.readerFont)
      };
      nextAppearance.articleListRatio = normalizeArticleListRatio(nextAppearance.articleListRatio);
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
    if (scope.kind === 'unfoldered') params.set('folderId', String(UNFOLDERED_ID));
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
    savePersistedScope(next);
    selected = null;
    tagFilters = [];
    mobilePane = 'list';
    ensureScopeVisibleInTree();
    await loadArticles();
    if (filterPanelOpen) await loadTagFacets();
  }

  function setStatus(next: string) {
    if (status === next) return;
    status = next;
    savePersistedStatus(next);
    void loadArticles();
    if (filterPanelOpen) void loadTagFacets();
  }

  function openMobileNav() {
    mobilePane = 'nav';
  }

  function openMobileList() {
    mobilePane = 'list';
  }

  function closeTransientUI(): boolean {
    if (unsubscribeFeed) {
      if (!managerBusy) unsubscribeFeed = null;
      return true;
    }
    if (moveDialog) {
      if (!managerBusy) moveDialog = null;
      return true;
    }
    if (addFeedOpen) {
      if (!addBusy && !webPreviewBusy) addFeedOpen = false;
      return true;
    }
    if (navMenu) {
      navMenu = null;
      return true;
    }
    if (organizerMenu) {
      organizerMenu = null;
      return true;
    }
    if (viewOptionsOpen) {
      viewOptionsOpen = false;
      return true;
    }
    if (labelMenuOpen) {
      labelMenuOpen = false;
      return true;
    }
    if (feedFolderPickerOpen) {
      feedFolderPickerOpen = false;
      return true;
    }
    if (expandedFeedID) {
      closeFeedEditor();
      return true;
    }
    if (filterPanelOpen) {
      filterPanelOpen = false;
      return true;
    }
    if (moreOpen) {
      moreOpen = false;
      return true;
    }
    return false;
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

  function activateFolder(folderId: number, name: string) {
    void chooseScope({ kind: 'folder', id: folderId, title: name });
  }

  function activateUnfoldered() {
    void chooseScope({ kind: 'unfoldered', title: 'Unfoldered' });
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
          data = {
            ...data,
            stats: {
              ...data.stats,
              unread: Math.max(0, data.stats.unread - 1)
            }
          };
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
      field === 'read'
        ? selected.readAt
        : field === 'starred'
          ? selected.starredAt
          : selected.archivedAt;
    try {
      selected = await api.patchArticle(selected.id, { [field]: !current });
      articles = articles.map((item) =>
        item.id === selected?.id ? { ...item, ...selected } : item
      );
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
      articles = articles.map((item) =>
        item.id === extracted.id ? { ...item, ...extracted } : item
      );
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

  async function markArticlesRead(target: { feedId?: number; folderId?: number } = {}) {
    try {
      const result = await api.markRead({
        ...target,
        before: Date.now()
      });
      showToast(`${result.updated} article${result.updated === 1 ? '' : 's'} marked read`);
      await Promise.all([loadBootstrap(), loadArticles()]);
    } catch (cause) {
      showToast(message(cause));
    }
  }

  function markScopeRead() {
    return markArticlesRead({
      feedId: scope.kind === 'feed' ? scope.id : undefined,
      folderId:
        scope.kind === 'folder' ? scope.id : scope.kind === 'unfoldered' ? UNFOLDERED_ID : undefined
    });
  }

  function viewAddedFeed(feed: Feed) {
    addFeedOpen = false;
    closeMore();
    void chooseScope({ kind: 'feed', id: feed.id, title: feed.title });
  }

  async function addExistingFeedToCollections() {
    if (!existingAddFeed || addBusy) return;
    addBusy = true;
    addError = '';
    try {
      const feed = existingAddFeed;
      await api.patchFeed(feed.id, {
        title: feed.title,
        enabled: feed.enabled,
        hideFromAll: feed.hideFromAll,
        refreshIntervalSeconds: feed.refreshIntervalSeconds,
        extractionMode: feed.extractionMode,
        folderIds: [...new Set([...feed.folderIds, ...addFolderIDs])]
      });
      addFeedOpen = false;
      await loadBootstrap();
      showToast(
        `✓ Added “${feed.title}” to selected collections`,
        'View',
        () => viewAddedFeed(feed),
        4500
      );
    } catch (cause) {
      addError = message(cause);
    } finally {
      addBusy = false;
    }
  }

  async function addFeed() {
    if (!addURL.trim() || addBusy || webPreviewBusy) return;
    const creatingWebFeed = addMode === 'web';
    addBusy = true;
    addError = '';
    existingAddFeed = null;
    try {
      const feed = await api.createFeed({
        url: addURL.trim(),
        title: addTitle.trim() || undefined,
        folderIds: addFolderIDs.length ? addFolderIDs : undefined,
        webFeed: creatingWebFeed ? webFeedDraft : undefined
      });
      const folders = data?.folders.filter((folder) => addFolderIDs.includes(folder.id)) ?? [];
      const destination =
        folders.length === 1
          ? ` to “${folders[0].name}”`
          : folders.length > 1
            ? ` to ${folders.length} collections`
            : '';
      addURL = '';
      addTitle = '';
      addFolderIDs = [];
      webFeedDraft = { ...emptyWebFeed };
      webFeedPreview = null;
      addMode = 'feed';
      addFeedOpen = false;
      showToast(
        `✓ Added “${feed.title}”${destination}${feed.initialCount === 0 ? ' · No articles yet' : ''}`,
        'View',
        () => viewAddedFeed(feed),
        4500
      );
      await loadBootstrap();
    } catch (cause) {
      addError = message(cause);
      existingAddFeed = cause instanceof APIError ? (cause.existingFeed ?? null) : null;
    } finally {
      addBusy = false;
    }
  }

  function openAddFeed(folderID = 0) {
    addFolderIDs = folderID > 0 ? [folderID] : [];
    addError = '';
    existingAddFeed = null;
    addFeedOpen = true;
  }

  function toggleAddFolder(folderID: number) {
    addFolderIDs = addFolderIDs.includes(folderID)
      ? addFolderIDs.filter((id) => id !== folderID)
      : [...addFolderIDs, folderID];
  }

  async function previewWebFeed() {
    if (!addURL.trim() || addBusy || webPreviewBusy) return;
    addError = '';
    webPreviewBusy = true;
    webFeedPreview = null;
    try {
      webFeedPreview = await api.previewWebFeed(addURL.trim(), webFeedDraft);
      if (!addTitle.trim() && webFeedPreview.title) addTitle = webFeedPreview.title;
    } catch (cause) {
      addError = message(cause);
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

  async function refreshScope(requestScope: { feedId?: number; folderId?: number }) {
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

  async function refreshCurrentView() {
    await refreshScope({
      feedId: scope.kind === 'feed' ? scope.id : undefined,
      folderId:
        scope.kind === 'folder' ? scope.id : scope.kind === 'unfoldered' ? UNFOLDERED_ID : undefined
    });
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

  async function updateFeed(feed: Feed, patch: Partial<Feed>, options: { quiet?: boolean } = {}) {
    managerBusy = true;
    const inEditor = expandedFeedID === feed.id;
    if (inEditor) { feedSaveStatus = 'Saving…'; feedSaveError = null; }
    try {
      const hideChanged =
        patch.hideFromAll !== undefined && patch.hideFromAll !== feed.hideFromAll;
      await api.patchFeed(feed.id, {
        title: patch.title ?? feed.title,
        enabled: patch.enabled ?? feed.enabled,
        hideFromAll: patch.hideFromAll ?? feed.hideFromAll,
        refreshIntervalSeconds: patch.refreshIntervalSeconds ?? feed.refreshIntervalSeconds,
        extractionMode: patch.extractionMode ?? feed.extractionMode,
        folderIds: patch.folderIds ?? feed.folderIds,
        webFeed: patch.webFeed
      });
      await loadBootstrap();
      // Hide-from-All changes the global stream membership; refresh if viewing All.
      if (hideChanged && scope.kind === 'all') {
        await loadArticles();
      }
      if (inEditor) feedSaveStatus = 'Saved';
      else if (!options.quiet) showToast('Feed updated');
      return true;
    } catch (cause) {
      if (inEditor) {
        feedSaveStatus = '';
        feedSaveError = { field: Object.keys(patch)[0], message: message(cause) };
      } else showToast(message(cause));
      return false;
    } finally {
      managerBusy = false;
    }
  }

  function deleteFeed(feed: Feed) {
    navMenu = null;
    organizerMenu = null;
    unsubscribeAcknowledged = false;
    unsubscribeError = '';
    unsubscribeFeed = feed;
  }

  async function pauseInstead() {
    if (!unsubscribeFeed || managerBusy) return;
    if (await updateFeed(unsubscribeFeed, { enabled: false }, { quiet: true })) {
      unsubscribeFeed = null;
      showToast('Feed paused. Your articles are kept.');
    } else unsubscribeError = 'Couldn’t pause this feed. Try again.';
  }

  async function confirmUnsubscribe() {
    if (!unsubscribeFeed || !unsubscribeAcknowledged || managerBusy) return;
    const feed = unsubscribeFeed;
    managerBusy = true;
    try {
      await api.deleteFeed(feed.id);
      if (expandedFeedID === feed.id) closeFeedEditor();
      if (scope.kind === 'feed' && scope.id === feed.id) {
        scope = { kind: 'all', title: 'All articles' };
        savePersistedScope(scope);
        selected = null;
        await loadArticles();
      }
      await loadBootstrap();
      unsubscribeFeed = null;
      showToast('Feed unsubscribed and articles deleted');
    } catch (cause) {
      unsubscribeError = message(cause);
    } finally {
      managerBusy = false;
    }
  }

  async function createFolder() {
    if (!newFolderName.trim()) return;
    managerBusy = true;
    try {
      const folder = await api.createFolder({
        name: newFolderName.trim(),
        parentId: newFolderParent || undefined
      });
      newFolderName = '';
      collectionCreateOpen = false;
      if (newFolderParent && !collectionExpandedIDs.includes(newFolderParent)) {
        collectionExpandedIDs = [...collectionExpandedIDs, newFolderParent];
      }
      newFolderParent = 0;
      await loadBootstrap();
      feedManagerFolderID = folder.id;
      showToast('Collection created');
    } catch (cause) {
      showToast(message(cause));
    } finally {
      managerBusy = false;
    }
  }

  async function deleteFolder(id: number, name: string) {
    const childCount = data?.folders.filter((folder) => folder.parentId === id).length ?? 0;
    const detail = childCount
      ? ` ${childCount} direct child collection${childCount === 1 ? '' : 's'} will move up one level.`
      : '';
    if (
      !window.confirm(`Delete collection “${name}”?${detail} Its feeds and articles will be kept.`)
    ) {
      return;
    }
    try {
      await api.deleteFolder(id);
      if (feedManagerFolderID === id) feedManagerFolderID = 0;
      collectionExpandedIDs = collectionExpandedIDs.filter((folderID) => folderID !== id);
      if (scope.kind === 'folder' && scope.id === id) {
        scope = { kind: 'all', title: 'All articles' };
        savePersistedScope(scope);
        selected = null;
        await loadArticles();
      }
      await loadBootstrap();
      showToast('Collection deleted');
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
      showToast('Collection updated');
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

  function openFeedEditor(feedID: number, openFolderPicker = false) {
    feedSaveStatus = '';
    feedSaveError = null;
    expandedFeedID = feedID;
    void tick().then(() => {
      document.querySelector<HTMLButtonElement>('.feed-editor-header button')?.focus();
    });
    feedFolderAddQuery = '';
    feedFolderPickerOpen = openFolderPicker;
    navMenu = null;
    organizerMenu = null;
  }

  function closeFeedEditor() {
    expandedFeedID = 0;
    feedFolderAddQuery = '';
    feedFolderPickerOpen = false;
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
    sortMode: typeof feedManagerSort,
    folderID: number
  ): Feed[] {
    const searching = search.trim().length > 0;
    const filtered = feeds.filter((feed) => {
      if (!matchesFeedQuery(feed, search)) return false;
      // Non-empty search matches all feeds (Brave-style), ignoring selected collection.
      if (!searching) {
        if (folderID > 0 && !feed.folderIds.includes(folderID)) return false;
        if (folderID < 0 && feed.folderIds.length > 0) return false;
      }
      if (filter === 'enabled') return feed.enabled;
      if (filter === 'disabled') return !feed.enabled;
      if (filter === 'hidden') return feed.hideFromAll;
      if (filter === 'errors') return feed.consecutiveFailures > 0;
      if (filter === 'unfoldered') return feed.folderIds.length === 0;
      return true;
    });
    return filtered.sort((a, b) => {
      if (sortMode === 'unread') {
        return b.unread - a.unread || compareFeedTitles(a, b);
      }
      if (sortMode === 'errors') {
        return b.consecutiveFailures - a.consecutiveFailures || compareFeedTitles(a, b);
      }
      // A–Z (default)
      return compareFeedTitles(a, b);
    });
  }

  /** Collection names for a feed row (path context, especially during search-all). */
  function feedCollectionLabels(feed: Feed): string {
    if (!feed.folderIds.length) return 'Unfoldered';
    return feed.folderIds.map((id) => folderName(id)).join(' · ');
  }

  function compareFeedTitles(a: Feed, b: Feed) {
    return (
      a.title.localeCompare(b.title, undefined, {
        sensitivity: 'base',
        numeric: true
      }) || a.id - b.id
    );
  }

  function listFeedFolderCandidates(folders: Folder[], feed: Feed, query: string): Folder[] {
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
    feedManagerSort,
    feedManagerFolderID
  );
  $: scopeFeed = scope.kind === 'feed' ? allFeeds.find((feed) => feed.id === scope.id) : null;
  $: hasArticleFilters = !!search.trim() || !!labelFilter || tagFilters.length > 0 || status === 'read';
  $: expandedFeed = allFeeds.find((feed) => feed.id === expandedFeedID) ?? null;
  $: openFeedFolderOptions = expandedFeed
    ? listFeedFolderCandidates(allFolders, expandedFeed, feedFolderAddQuery)
    : [];

  function editFeedFromSidebar(feedID: number, openFolderPicker = false) {
    navMenu = null;
    openFeedEditor(feedID, openFolderPicker);
    if (openFolderPicker) {
      void tick().then(() => {
        document.querySelector<HTMLInputElement>(`#feed-folder-picker-${feedID}`)?.focus();
      });
    }
  }

  function manageFolderInLibrary(folderID: number) {
    navMenu = null;
    openMore('feeds');
    feedManagerFolderID = folderID;
    expandCollectionAncestors(folderID);
  }

  function toggleNavMenu(
    kind: 'feed' | 'folder',
    id: number,
    event: MouseEvent,
    contextId?: number
  ) {
    event.preventDefault();
    event.stopPropagation();
    if (navMenu?.kind === kind && navMenu.id === id && navMenu.contextId === contextId) {
      navMenu = null;
      return;
    }
    navMenu = { kind, id, contextId };
  }

  function closeNavMenu() {
    navMenu = null;
  }

  function navigateNavMenu(event: KeyboardEvent) {
    if (!['ArrowDown', 'ArrowUp', 'Home', 'End', 'Escape'].includes(event.key)) return;
    event.preventDefault();
    if (event.key === 'Escape') {
      closeNavMenu();
      return;
    }
    const menu = (event.currentTarget as HTMLElement).closest('.nav-row-menu');
    const items = Array.from(menu?.querySelectorAll<HTMLButtonElement>('button') ?? []);
    if (!items.length) return;
    const index = items.indexOf(document.activeElement as HTMLButtonElement);
    if (event.key === 'Home') items[0].focus();
    if (event.key === 'End') items[items.length - 1].focus();
    if (event.key === 'ArrowDown') items[(index + 1 + items.length) % items.length].focus();
    if (event.key === 'ArrowUp') items[(index - 1 + items.length) % items.length].focus();
  }

  function folderName(folderID: number) {
    return data?.folders.find((folder) => folder.id === folderID)?.name ?? 'Collection';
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

  function expandCollectionAncestors(folderID: number) {
    const next = new Set(collectionExpandedIDs);
    let current = data?.folders.find((folder) => folder.id === folderID);
    let guard = 0;
    while (current && guard < 32) {
      if (current.parentId) next.add(current.parentId);
      current = data?.folders.find((folder) => folder.id === current?.parentId);
      guard += 1;
    }
    collectionExpandedIDs = [...next];
  }

  function toggleCollection(folderID: number) {
    collectionExpandedIDs = collectionExpandedIDs.includes(folderID)
      ? collectionExpandedIDs.filter((id) => id !== folderID)
      : [...collectionExpandedIDs, folderID];
  }

  function navigateCollectionTree(event: KeyboardEvent, row: (typeof collectionRows)[number]) {
    if (
      ![
        'ArrowDown',
        'ArrowUp',
        'ArrowRight',
        'ArrowLeft',
        'Home',
        'End',
        'Enter',
        ' ',
        'F2'
      ].includes(event.key)
    ) {
      return;
    }
    event.preventDefault();
    if (event.key === 'Enter' || event.key === ' ') {
      selectCollection(row.folder.id);
      return;
    }
    if (event.key === 'ArrowRight' && row.hasChildren && !row.expanded) {
      toggleCollection(row.folder.id);
      return;
    }
    if (event.key === 'ArrowLeft' && row.expanded) {
      toggleCollection(row.folder.id);
      return;
    }
    if (event.key === 'F2') {
      startCollectionRename(row.folder);
      return;
    }
    const tree = (event.currentTarget as HTMLElement).closest('[role="tree"]');
    const items = Array.from(tree?.querySelectorAll<HTMLElement>('[role="treeitem"]') ?? []);
    const index = items.indexOf(event.currentTarget as HTMLElement);
    if (event.key === 'Home') items[0]?.focus();
    if (event.key === 'End') items[items.length - 1]?.focus();
    if (event.key === 'ArrowDown') items[Math.min(items.length - 1, index + 1)]?.focus();
    if (event.key === 'ArrowUp') items[Math.max(0, index - 1)]?.focus();
  }

  function selectCollection(folderID: number) {
    feedManagerFolderID = folderID;
    selectedFeedIDs = [];
    organizerMenu = null;
  }

  function startCollectionCreate(parentID = 0) {
    newFolderName = '';
    newFolderParent = parentID;
    collectionCreateOpen = true;
    organizerMenu = null;
    if (parentID && !collectionExpandedIDs.includes(parentID)) {
      collectionExpandedIDs = [...collectionExpandedIDs, parentID];
    }
    void tick().then(() => {
      const id = parentID ? `new-collection-name-${parentID}` : 'new-collection-name';
      document.querySelector<HTMLInputElement>(`#${id}`)?.focus();
    });
  }

  function cancelCollectionCreate() {
    collectionCreateOpen = false;
    newFolderName = '';
    newFolderParent = 0;
  }

  function startCollectionRename(folder: Folder) {
    collectionRenameID = folder.id;
    collectionRenameDraft = folder.name;
    organizerMenu = null;
    void tick().then(() => {
      document.querySelector<HTMLInputElement>(`#collection-name-${folder.id}`)?.select();
    });
  }

  async function finishCollectionRename(folder: Folder) {
    if (collectionRenameID !== folder.id) return;
    const name = collectionRenameDraft.trim();
    collectionRenameID = 0;
    if (!name || name === folder.name) return;
    await updateFolder(folder, name, folder.parentId);
  }

  function toggleOrganizerMenu(kind: 'feed' | 'folder', id: number, event: MouseEvent) {
    event.preventDefault();
    event.stopPropagation();
    organizerMenu = organizerMenu?.kind === kind && organizerMenu.id === id ? null : { kind, id };
  }

  function openMoveFolder(folderID: number) {
    moveDialog = { kind: 'folder', id: folderID };
    moveTargetID = data?.folders.find((folder) => folder.id === folderID)?.parentId ?? 0;
    organizerMenu = null;
  }

  function openMoveFeed(feedID: number, mode: 'move' | 'add') {
    moveDialog = {
      kind: 'feed',
      id: feedID,
      fromFolderId: feedManagerFolderID > 0 ? feedManagerFolderID : undefined,
      mode
    };
    moveTargetID = 0;
    organizerMenu = null;
  }

  async function applyMove() {
    if (!moveDialog) return;
    if (moveDialog.kind === 'folder') {
      const folder = data?.folders.find((item) => item.id === moveDialog?.id);
      if (!folder || folder.parentId === (moveTargetID || undefined)) {
        moveDialog = null;
        return;
      }
      await moveFolderToParent(folder, moveTargetID || undefined);
      moveDialog = null;
      return;
    }
    if (!moveTargetID) {
      showToast('Choose a collection first');
      return;
    }
    const request = moveDialog;
    await runBulkFeedAction(
      request.mode === 'add' || !request.fromFolderId ? 'add-folder' : 'move-folder',
      [request.id],
      moveTargetID,
      request.fromFolderId
    );
    moveDialog = null;
  }

  function toggleFeedSelection(feedID: number) {
    selectedFeedIDs = selectedFeedIDs.includes(feedID)
      ? selectedFeedIDs.filter((id) => id !== feedID)
      : [...selectedFeedIDs, feedID];
  }

  function setFeedSelectionMode(enabled: boolean) {
    feedSelectionMode = enabled;
    if (!enabled) selectedFeedIDs = [];
  }

  function feedIDsInFolderTree(folderID: number): number[] {
    const folderIDs = new Set<number>();
    const collect = (id: number) => {
      folderIDs.add(id);
      for (const folder of allFolders) {
        if (folder.parentId === id) collect(folder.id);
      }
    };
    collect(folderID);
    return (data?.feeds ?? [])
      .filter((feed) => feed.folderIds.some((id) => folderIDs.has(id)))
      .map((feed) => feed.id);
  }

  async function setCollectionHideFromAll(folderID: number, hide: boolean) {
    const feedIDs = feedIDsInFolderTree(folderID);
    if (!feedIDs.length) {
      showToast('No feeds in this collection');
      return;
    }
    await runBulkFeedAction(hide ? 'hide-from-all' : 'show-in-all', feedIDs);
  }

  async function runBulkFeedAction(
    action:
      | 'enable'
      | 'disable'
      | 'hide-from-all'
      | 'show-in-all'
      | 'add-folder'
      | 'remove-folder'
      | 'move-folder',
    feedIDs = selectedFeedIDs,
    folderID = bulkFolderID,
    fromFolderID = feedManagerFolderID
  ) {
    if (!feedIDs.length) return;
    if (
      (action === 'add-folder' || action === 'remove-folder' || action === 'move-folder') &&
      !folderID
    ) {
      showToast('Choose a collection first');
      return;
    }
    managerBusy = true;
    try {
      await api.bulkFeeds({
        feedIds: feedIDs,
        action,
        folderId: folderID || undefined,
        fromFolderId: fromFolderID || undefined
      });
      await loadBootstrap();
      if (
        (action === 'hide-from-all' || action === 'show-in-all') &&
        scope.kind === 'all'
      ) {
        await loadArticles();
      }
      if (feedIDs === selectedFeedIDs) {
        selectedFeedIDs = [];
        feedSelectionMode = false;
      }
      showToast(`${feedIDs.length} feed${feedIDs.length === 1 ? '' : 's'} updated`);
    } catch (cause) {
      showToast(message(cause));
    } finally {
      managerBusy = false;
    }
  }

  function startFeedDrag(feedID: number, fromFolderId: number | undefined, event: DragEvent) {
    draggingFolderID = 0;
    feedDropTargetFolderID = 0;
    draggingFeed = { id: feedID, fromFolderId };
    event.dataTransfer?.setData('text/plain', `feed:${feedID}`);
    if (event.dataTransfer) event.dataTransfer.effectAllowed = 'move';
  }

  function canDropFeedOnFolder(folderID: number) {
    if (!draggingFeed || draggingFeed.fromFolderId === folderID) return false;
    if ((draggingFeed.fromFolderId ?? 0) > 0) return true;
    const feed = data?.feeds.find((candidate) => candidate.id === draggingFeed?.id);
    return Boolean(feed && !feed.folderIds.includes(folderID));
  }

  function indicateFeedDropTarget(folderID: number, event: DragEvent) {
    if (!canDropFeedOnFolder(folderID)) {
      if (feedDropTargetFolderID === folderID) feedDropTargetFolderID = 0;
      return false;
    }
    event.preventDefault();
    if (event.dataTransfer) event.dataTransfer.dropEffect = 'move';
    feedDropTargetFolderID = folderID;
    return true;
  }

  function leaveFeedDropTarget(folderID: number, event: DragEvent) {
    const relatedTarget = event.relatedTarget;
    const currentTarget = event.currentTarget;
    if (
      relatedTarget instanceof Node &&
      currentTarget instanceof Node &&
      currentTarget.contains(relatedTarget)
    ) {
      return;
    }
    if (feedDropTargetFolderID === folderID) feedDropTargetFolderID = 0;
  }

  function endFeedDrag() {
    draggingFeed = null;
    feedDropTargetFolderID = 0;
  }

  async function dropFeedOnFolder(folderID: number, event: DragEvent) {
    event.preventDefault();
    event.stopPropagation();
    const dragged = draggingFeed;
    endFeedDrag();
    if (!dragged || dragged.fromFolderId === folderID) return;
    const hasSourceCollection = (dragged.fromFolderId ?? 0) > 0;
    const isMove = dragged.fromFolderId !== undefined;
    const action = hasSourceCollection ? 'move-folder' : 'add-folder';
    managerBusy = true;
    try {
      await api.bulkFeeds({
        feedIds: [dragged.id],
        action,
        folderId: folderID,
        fromFolderId: dragged.fromFolderId
      });
      await loadBootstrap();
      const targetName = folderName(folderID);
      showToast(`${isMove ? 'Moved' : 'Added'} feed to ${targetName}`, 'Undo', () => {
        void runBulkFeedAction(
          hasSourceCollection ? 'move-folder' : 'remove-folder',
          [dragged.id],
          hasSourceCollection ? dragged.fromFolderId : folderID,
          folderID
        );
      });
    } catch (cause) {
      showToast(message(cause));
    } finally {
      managerBusy = false;
    }
  }

  function siblingFolders(parentID?: number) {
    return (data?.folders ?? [])
      .filter((folder) => folder.parentId === parentID)
      .sort(
        (a, b) =>
          a.position - b.position ||
          a.name.localeCompare(b.name, undefined, { sensitivity: 'base' })
      );
  }

  function orderFolders(folders: Folder[]) {
    const ordered: Folder[] = [];
    const visit = (parentID?: number) => {
      const children = folders
        .filter((folder) => folder.parentId === parentID)
        .sort(
          (a, b) =>
            a.position - b.position ||
            a.name.localeCompare(b.name, undefined, { sensitivity: 'base' })
        );
      for (const child of children) {
        ordered.push(child);
        visit(child.id);
      }
    };
    visit();
    return ordered;
  }

  $: orderedFolders = orderFolders(allFolders);
  $: collectionRows = buildCollectionRows(allFolders, collectionExpandedIDs, '');
  /** For "after" drops, draw the line under the last visible descendant of the target. */
  $: folderDropLineAfterID = (() => {
    if (folderDropHint?.kind !== 'after' || !folderDropHint.targetID) return 0;
    const start = collectionRows.findIndex((row) => row.folder.id === folderDropHint?.targetID);
    if (start < 0) return 0;
    const baseDepth = collectionRows[start].depth;
    let end = start;
    for (let i = start + 1; i < collectionRows.length; i += 1) {
      if (collectionRows[i].depth <= baseDepth) break;
      end = i;
    }
    return collectionRows[end].folder.id;
  })();
  $: librarySearching = feedManagerSearch.trim().length > 0;
  $: selectedCollectionName =
    feedManagerFolderID === 0
      ? 'All feeds'
      : feedManagerFolderID === UNFOLDERED_ID
        ? 'Unfoldered'
        : folderName(feedManagerFolderID);
  $: movingFolder =
    moveDialog?.kind === 'folder'
      ? (allFolders.find((folder) => folder.id === moveDialog?.id) ?? null)
      : null;
  $: movingFeed =
    moveDialog?.kind === 'feed'
      ? (allFeeds.find((feed) => feed.id === moveDialog?.id) ?? null)
      : null;
  function feedMoveTargets(feed: Feed, mode: 'move' | 'add', fromFolderId?: number): Folder[] {
    return orderedFolders.filter((folder) =>
      mode === 'add' ? !feed.folderIds.includes(folder.id) : folder.id !== fromFolderId
    );
  }
  $: moveTargetFolders =
    moveDialog?.kind === 'folder' && movingFolder
      ? parentFolderOptions(movingFolder)
      : moveDialog?.kind === 'feed' && movingFeed
        ? feedMoveTargets(movingFeed, moveDialog.mode, moveDialog.fromFolderId)
        : [];

  async function moveFolderInOrder(folder: Folder, direction: -1 | 1) {
    const siblings = siblingFolders(folder.parentId);
    const index = siblings.findIndex((item) => item.id === folder.id);
    const target = index + direction;
    if (index < 0 || target < 0 || target >= siblings.length) return;
    [siblings[index], siblings[target]] = [siblings[target], siblings[index]];
    await reorderSiblings(
      folder.parentId,
      siblings.map((item) => item.id)
    );
  }

  function canMoveFolderInOrder(folder: Folder, direction: -1 | 1) {
    const siblings = siblingFolders(folder.parentId);
    const index = siblings.findIndex((item) => item.id === folder.id);
    const target = index + direction;
    return index >= 0 && target >= 0 && target < siblings.length;
  }

  async function moveFolderToParent(folder: Folder, targetID?: number) {
    if (
      folder.parentId === targetID ||
      folder.id === targetID ||
      (targetID && folderIsUnder(targetID, folder.id))
    ) {
      return;
    }
    const previousParentID = folder.parentId;
    managerBusy = true;
    try {
      await api.patchFolder(folder.id, {
        name: folder.name,
        parentId: targetID
      });
      await loadBootstrap();
      if (targetID) {
        collectionExpandedIDs = collectionExpandedIDs.includes(targetID)
          ? collectionExpandedIDs
          : [...collectionExpandedIDs, targetID];
      }
      showToast(
        targetID
          ? `Moved ${folder.name} into ${folderName(targetID)}`
          : `Moved ${folder.name} to top level`,
        'Undo',
        () => {
          void api
            .patchFolder(folder.id, {
              name: folder.name,
              parentId: previousParentID
            })
            .then(loadBootstrap)
            .catch((cause) => showToast(message(cause)));
        }
      );
    } catch (cause) {
      showToast(message(cause));
    } finally {
      managerBusy = false;
    }
  }

  async function reorderSiblings(parentId: number | undefined, orderedIDs: number[]) {
    managerBusy = true;
    try {
      await api.reorderFolders({
        parentId,
        folderIds: orderedIDs
      });
      await loadBootstrap();
      showToast('Collection order updated');
    } catch (cause) {
      showToast(message(cause));
    } finally {
      managerBusy = false;
    }
  }

  function clearFolderDrag() {
    draggingFolderID = 0;
    folderDropHint = null;
  }

  function canAcceptFolderDrop(targetID: number) {
    return (
      draggingFolderID > 0 &&
      draggingFolderID !== targetID &&
      !folderIsUnder(targetID, draggingFolderID)
    );
  }

  function updateFolderDropFromRow(targetID: number, event: DragEvent) {
    if (!draggingFolderID) return false;
    // Keep tree-level root hint from stealing while over a row (even invalid targets).
    event.stopPropagation();
    if (!canAcceptFolderDrop(targetID)) {
      if (
        folderDropHint &&
        folderDropHint.kind !== 'root' &&
        folderDropHint.targetID === targetID
      ) {
        folderDropHint = null;
      }
      if (event.dataTransfer) event.dataTransfer.dropEffect = 'none';
      return false;
    }
    event.preventDefault();
    if (event.dataTransfer) event.dataTransfer.dropEffect = 'move';
    const el = event.currentTarget as HTMLElement;
    const rect = el.getBoundingClientRect();
    const ratio = (event.clientY - rect.top) / Math.max(rect.height, 1);
    // Top/bottom edges = insert as sibling before/after; middle = nest into.
    const edge = 0.28;
    if (ratio < edge) {
      folderDropHint = { kind: 'before', targetID };
    } else if (ratio > 1 - edge) {
      folderDropHint = { kind: 'after', targetID };
    } else {
      folderDropHint = { kind: 'into', targetID };
    }
    return true;
  }

  function updateFolderDropRoot(event: DragEvent) {
    if (!draggingFolderID) return;
    event.preventDefault();
    if (event.dataTransfer) event.dataTransfer.dropEffect = 'move';
    folderDropHint = { kind: 'root' };
  }

  function leaveFolderDropTarget(targetID: number, event: DragEvent) {
    const relatedTarget = event.relatedTarget;
    const currentTarget = event.currentTarget;
    if (
      relatedTarget instanceof Node &&
      currentTarget instanceof Node &&
      currentTarget.contains(relatedTarget)
    ) {
      return;
    }
    if (
      folderDropHint &&
      folderDropHint.kind !== 'root' &&
      folderDropHint.targetID === targetID
    ) {
      folderDropHint = null;
    }
  }

  /** Place folder before/after target among target's siblings (reparents if needed). */
  async function placeFolderBeside(folder: Folder, target: Folder, placement: 'before' | 'after') {
    const desiredParent = target.parentId;
    const needsReparent = (folder.parentId ?? undefined) !== (desiredParent ?? undefined);
    managerBusy = true;
    try {
      if (needsReparent) {
        await api.patchFolder(folder.id, {
          name: folder.name,
          parentId: desiredParent
        });
      }
      const siblings = (data?.folders ?? [])
        .filter(
          (item) =>
            item.id !== folder.id &&
            (desiredParent ? item.parentId === desiredParent : !item.parentId)
        )
        .sort(
          (a, b) =>
            a.position - b.position ||
            a.name.localeCompare(b.name, undefined, { sensitivity: 'base' })
        );
      const targetIndex = siblings.findIndex((item) => item.id === target.id);
      if (targetIndex < 0) {
        await loadBootstrap();
        return;
      }
      const insertAt = placement === 'before' ? targetIndex : targetIndex + 1;
      const orderedIDs = [
        ...siblings.slice(0, insertAt).map((item) => item.id),
        folder.id,
        ...siblings.slice(insertAt).map((item) => item.id)
      ];
      await api.reorderFolders({
        parentId: desiredParent,
        folderIds: orderedIDs
      });
      await loadBootstrap();
      showToast(
        needsReparent
          ? desiredParent
            ? `Moved ${folder.name} next to ${target.name}`
            : `Moved ${folder.name} to top level`
          : 'Collection order updated'
      );
    } catch (cause) {
      showToast(message(cause));
    } finally {
      managerBusy = false;
    }
  }

  async function commitFolderDrop(event: DragEvent) {
    event.preventDefault();
    event.stopPropagation();
    const hint = folderDropHint;
    const folder = data?.folders.find((item) => item.id === draggingFolderID);
    clearFolderDrag();
    if (!hint || !folder) return;

    if (hint.kind === 'root') {
      if (!folder.parentId) {
        const siblings = siblingFolders(undefined).filter((item) => item.id !== folder.id);
        siblings.push(folder);
        await reorderSiblings(
          undefined,
          siblings.map((item) => item.id)
        );
        return;
      }
      await moveFolderToParent(folder);
      return;
    }

    const target = data?.folders.find((item) => item.id === hint.targetID);
    if (!target || target.id === folder.id) return;

    if (hint.kind === 'into') {
      if (folder.parentId === target.id) {
        // Already a child: move to end of that collection's children.
        const siblings = siblingFolders(target.id).filter((item) => item.id !== folder.id);
        siblings.push(folder);
        await reorderSiblings(
          target.id,
          siblings.map((item) => item.id)
        );
        return;
      }
      await moveFolderToParent(folder, target.id);
      return;
    }

    await placeFolderBeside(folder, target, hint.kind);
  }

  async function dropFolderIntoFolder(targetID: number, event: DragEvent) {
    // Prefer the live hint from dragover; fall back if dragover never set one.
    if (!folderDropHint || folderDropHint.kind === 'root' || folderDropHint.targetID !== targetID) {
      if (canAcceptFolderDrop(targetID)) {
        folderDropHint = { kind: 'into', targetID };
      }
    }
    await commitFolderDrop(event);
  }

  async function dropFolderAtRoot(event: DragEvent) {
    if (!folderDropHint || folderDropHint.kind !== 'root') {
      folderDropHint = { kind: 'root' };
    }
    await commitFolderDrop(event);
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
      if (scope.kind === 'label' && scope.id === id) {
        scope = { kind: 'all', title: 'All articles' };
        savePersistedScope(scope);
        selected = null;
        await loadArticles();
      }
      if (labelFilter === id) labelFilter = 0;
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
    appearance = {
      ...appearance,
      sidebarWidth: width,
      sidebarCollapsed: false
    };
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
    void saveAppearance({
      ...appearance,
      articleListRatio: defaultArticleListRatio
    });
  }

  function closePopoversOnOutsidePointer(event: PointerEvent) {
    if (!(event.target instanceof Element)) return;
    if (viewOptionsOpen && !event.target.closest('.view-options-trigger, .view-options-popover')) {
      viewOptionsOpen = false;
    }
    if (labelMenuOpen && !event.target.closest('.label-menu-trigger, .label-popover')) {
      labelMenuOpen = false;
    }
    if (navMenu && !event.target.closest('.nav-row-menu, .nav-menu-trigger')) {
      navMenu = null;
    }
    if (organizerMenu && !event.target.closest('.organizer-row-menu, .organizer-menu-trigger')) {
      organizerMenu = null;
    }
    if (feedFolderPickerOpen && !event.target.closest('.membership-picker.feed-folder-picker')) {
      feedFolderPickerOpen = false;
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
    savePersistedScope(scope);
    labelFilter = labelID;
    tagFilters = [];
    selected = null;
    mobilePane = 'list';
    void loadArticles();
    if (filterPanelOpen) void loadTagFacets();
  }

  function filterByTag(tagID: number) {
    scope = { kind: 'all', title: 'All articles' };
    savePersistedScope(scope);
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
      !window.confirm(`Permanently delete ${cleanupPreview.candidateArticles} cleanup candidates?`)
    )
      return;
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
    // Escape still works from buttons/menus so layered dismissal is reachable.
    if (event.key === 'Escape') {
      event.preventDefault();
      if (closeTransientUI()) return;
      if (mobileLayout && mobilePane === 'nav') {
        mobilePane = 'list';
        return;
      }
      if (mobileLayout && mobilePane === 'reader') {
        mobilePane = 'list';
        return;
      }
      if (selected) {
        selected = null;
        if (mobileLayout) mobilePane = 'list';
        return;
      }
      return;
    }
    if (expandedFeedID || addFeedOpen || moveDialog || unsubscribeFeed) return;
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
      if (mobileLayout) {
        mobilePane = mobilePane === 'nav' ? 'list' : 'nav';
      } else {
        toggleSidebar();
      }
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
    return new Intl.DateTimeFormat(undefined, {
      month: 'short',
      day: 'numeric'
    }).format(timestamp);
  }

  function formatBytes(bytes: number) {
    if (bytes < 1024) return `${bytes} B`;
    if (bytes < 1024 * 1024) return `${Math.round(bytes / 1024)} KB`;
    return `${(bytes / 1024 / 1024).toFixed(1)} MB`;
  }

  function message(cause: unknown) {
    return cause instanceof Error ? cause.message : 'Something went wrong';
  }

  function showToast(value: string, actionLabel = '', action: (() => void) | null = null,
    duration = 2800
  ) {
    toast = value;
    toastActionLabel = actionLabel;
    toastAction = action;
    window.setTimeout(() => {
      if (toast === value) {
        toast = '';
        toastActionLabel = '';
        toastAction = null;
      }
    }, duration);
  }
</script>

<svelte:window
  on:click|capture={rememberModalTrigger}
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
        <button
          aria-label="Clear search"
          on:click={() => {
            search = '';
            loadArticles();
          }}>×</button
        >
      {/if}
    </div>
    <div class="top-actions">
      <button
        class="icon-button library-button"
        class:active={moreOpen && moreTab !== 'settings'}
        title="Library"
        aria-label="Open library"
        aria-expanded={moreOpen && moreTab !== 'settings'}
        aria-haspopup="dialog"
        on:click={() => {
          if (moreOpen && moreTab !== 'settings') closeMore();
          else openMore('feeds');
        }}
        ><svg viewBox="0 0 24 24" aria-hidden="true">
          <path d="M4 5.5h6.5v14H4zM13.5 5.5H20v14h-6.5z"></path>
          <path d="M7.25 9h0M16.75 9h0"></path>
        </svg></button
      >
      <button
        class="icon-button settings-shortcut"
        class:active={moreOpen && moreTab === 'settings'}
        title="Settings"
        aria-label="Open settings"
        aria-expanded={moreOpen && moreTab === 'settings'}
        aria-haspopup="dialog"
        on:click={() => {
          if (moreOpen && moreTab === 'settings') closeMore();
          else openMore('settings');
        }}
        ><svg viewBox="0 0 24 24" aria-hidden="true">
          <circle cx="12" cy="12" r="3"></circle>
          <path
            d="M19 12a7 7 0 0 0-.1-1.2l2-1.5-2-3.4-2.5 1a8 8 0 0 0-2-1.2L14 3h-4l-.4 2.7a8 8 0 0 0-2 1.2l-2.5-1-2 3.4 2 1.5A7 7 0 0 0 5 12c0 .4 0 .8.1 1.2l-2 1.5 2 3.4 2.5-1a8 8 0 0 0 2 1.2L10 21h4l.4-2.7a8 8 0 0 0 2-1.2l2.5 1 2-3.4-2-1.5c.1-.4.1-.8.1-1.2z"
          ></path>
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
        style:width={`${
          refreshOperation.total ? (refreshOperation.completed / refreshOperation.total) * 100 : 0
        }%`}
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

  <aside class="sidebar" aria-label="Collections">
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

    <div class="sidebar-scroll">
      <div class="sidebar-filter">
        <span aria-hidden="true">⌕</span>
        <input
          bind:value={sidebarFilter}
          placeholder="Filter collections"
          aria-label="Filter collections and feeds"
        />
        {#if sidebarFilter}
          <button
            type="button"
            aria-label="Clear collection filter"
            on:click={() => (sidebarFilter = '')}>×</button
          >
        {/if}
      </div>
      <div class="section-heading">
        <span>Collections</span>
        <button
          title="Manage collections"
          aria-label="Manage collections"
          on:click={() => openMore('feeds')}>Manage</button
        >
      </div>
      <nav class="subscription-tree" aria-label="Collections and feeds">
        {#each subscriptionNavRows as row, index (row.type === 'feed' ? `feed-${row.feed.id}-${index}` : row.type === 'folder' ? `folder-${row.id}` : 'unfoldered')}
          {#if row.type === 'folder'}
            {#if folderDropHint?.kind === 'before' && folderDropHint.targetID === row.id}
              <div
                class="collection-drop-line nav-drop-line"
                style:--depth={row.depth}
                aria-hidden="true"
              >
                <span class="collection-drop-line-dot"></span>
                <span class="collection-drop-line-bar"></span>
              </div>
            {/if}
            <div
              class="tree-row has-menu"
              role="group"
              aria-label={row.name}
              class:menu-open={navMenu?.kind === 'folder' && navMenu.id === row.id}
              class:feed-drop-target={feedDropTargetFolderID === row.id}
              class:folder-drop-into={folderDropHint?.kind === 'into' &&
                folderDropHint.targetID === row.id}
              class:folder-dragging={draggingFolderID === row.id}
              style:--depth={row.depth}
              draggable="true"
              on:dragstart={(event) => {
                endFeedDrag();
                folderDropHint = null;
                draggingFolderID = row.id;
                event.dataTransfer?.setData('text/plain', `folder:${row.id}`);
                if (event.dataTransfer) event.dataTransfer.effectAllowed = 'move';
              }}
              on:dragend={clearFolderDrag}
              on:dragover={(event) => {
                if (draggingFeed) {
                  indicateFeedDropTarget(row.id, event);
                } else {
                  updateFolderDropFromRow(row.id, event);
                }
              }}
              on:dragleave={(event) => {
                leaveFeedDropTarget(row.id, event);
                leaveFolderDropTarget(row.id, event);
              }}
              on:drop={(event) =>
                draggingFeed
                  ? dropFeedOnFolder(row.id, event)
                  : dropFolderIntoFolder(row.id, event)}
              on:contextmenu={(event) => toggleNavMenu('folder', row.id, event)}
            >
              <div
                class="tree-item tree-folder-item"
                class:active={scope.kind === 'folder' && scope.id === row.id}
              >
                <button
                  type="button"
                  class="tree-chevron-button"
                  title={row.expanded ? `Collapse ${row.name}` : `Expand ${row.name}`}
                  aria-label={row.expanded ? `Collapse ${row.name}` : `Expand ${row.name}`}
                  aria-expanded={row.expanded}
                  on:click={() => {
                    closeNavMenu();
                    if (!sidebarFilter.trim()) toggleFolderExpand(row.id);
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
                </button>
                <button
                  type="button"
                  class="tree-label-button"
                  on:click={() => {
                    closeNavMenu();
                    activateFolder(row.id, row.name);
                  }}
                >
                  <span class="truncate">{row.name}</span>
                </button>
                {#if row.unread}<span class="count">{row.unread}</span>{/if}
              </div>
              <button
                type="button"
                class="nav-menu-trigger"
                title="Collection actions"
                aria-label={`Actions for ${row.name}`}
                aria-expanded={navMenu?.kind === 'folder' && navMenu.id === row.id}
                on:click={(event) => toggleNavMenu('folder', row.id, event)}>⋯</button
              >
              {#if feedDropTargetFolderID === row.id}
                <span class="feed-drop-indicator" aria-hidden="true">
                  {draggingFeed?.fromFolderId === undefined ? 'Add here' : 'Move here'}
                </span>
              {/if}
              {#if folderDropHint?.kind === 'into' && folderDropHint.targetID === row.id}
                <span class="feed-drop-indicator folder-drop-into-label" aria-hidden="true"
                  >Nest here</span
                >
              {/if}
              {#if navMenu?.kind === 'folder' && navMenu.id === row.id}
                <div class="nav-row-menu" role="menu" tabindex="-1" on:keydown={navigateNavMenu}>
                  <button
                    type="button"
                    role="menuitem"
                    on:click={() => manageFolderInLibrary(row.id)}>Manage collection…</button
                  >
                  <button
                    type="button"
                    role="menuitem"
                    on:click={() => {
                      closeNavMenu();
                      void refreshScope({ folderId: row.id });
                    }}>Refresh now</button
                  >
                  <button
                    type="button"
                    role="menuitem"
                    on:click={() => {
                      closeNavMenu();
                      void markArticlesRead({ folderId: row.id });
                    }}>Mark all read</button
                  >
                  <button
                    type="button"
                    role="menuitem"
                    on:click={() => {
                      closeNavMenu();
                      openAddFeed(row.id);
                    }}>Add new feed here…</button
                  >
                  <button
                    type="button"
                    role="menuitem"
                    on:click={() => {
                      closeNavMenu();
                      void setCollectionHideFromAll(row.id, true);
                    }}>Hide feeds from All</button
                  >
                  <button
                    type="button"
                    role="menuitem"
                    on:click={() => {
                      closeNavMenu();
                      void setCollectionHideFromAll(row.id, false);
                    }}>Show feeds in All</button
                  >
                  <button
                    type="button"
                    role="menuitem"
                    class="danger"
                    on:click={() => {
                      closeNavMenu();
                      void deleteFolder(row.id, row.name);
                    }}>Delete collection…</button
                  >
                </div>
              {/if}
            </div>
            {#if folderDropHint?.kind === 'after' && navFolderDropAfterIndex === index}
              <div
                class="collection-drop-line nav-drop-line"
                style:--depth={navFolderDropLineDepth}
                aria-hidden="true"
              >
                <span class="collection-drop-line-dot"></span>
                <span class="collection-drop-line-bar"></span>
              </div>
            {/if}
          {:else if row.type === 'unfoldered'}
            <div class="tree-row" style:--depth={row.depth}>
              <div class="tree-item tree-folder-item" class:active={scope.kind === 'unfoldered'}>
                <button
                  type="button"
                  class="tree-chevron-button"
                  title={row.expanded ? 'Collapse Unfoldered' : 'Expand Unfoldered'}
                  aria-label={row.expanded ? 'Collapse Unfoldered' : 'Expand Unfoldered'}
                  aria-expanded={row.expanded}
                  on:click={() => {
                    if (!sidebarFilter.trim()) toggleFolderExpand(UNFOLDERED_ID);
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
                </button>
                <button
                  type="button"
                  class="tree-label-button"
                  title={`${row.feedCount} unfoldered feeds`}
                  on:click={activateUnfoldered}
                >
                  <span class="truncate">Unfoldered</span>
                </button>
                {#if row.unread}<span class="count">{row.unread}</span>{/if}
              </div>
            </div>
            {#if folderDropHint?.kind === 'after' && navFolderDropAfterIndex === index}
              <div
                class="collection-drop-line nav-drop-line"
                style:--depth={navFolderDropLineDepth}
                aria-hidden="true"
              >
                <span class="collection-drop-line-dot"></span>
                <span class="collection-drop-line-bar"></span>
              </div>
            {/if}
          {:else}
            <div
              class="tree-row tree-feed-row has-menu"
              role="group"
              aria-label={row.feed.title}
              class:menu-open={navMenu?.kind === 'feed' &&
                navMenu.id === row.feed.id &&
                navMenu.contextId === row.folderId}
              style:--depth={row.depth}
              draggable="true"
              on:dragstart={(event) =>
                startFeedDrag(row.feed.id, row.folderId ?? UNFOLDERED_ID, event)}
              on:dragend={endFeedDrag}
              on:dragover={(event) => {
                // Over a feed under a collection → nest into that collection.
                if (!draggingFolderID || !row.folderId) return;
                event.stopPropagation();
                if (!canAcceptFolderDrop(row.folderId)) {
                  if (event.dataTransfer) event.dataTransfer.dropEffect = 'none';
                  return;
                }
                event.preventDefault();
                if (event.dataTransfer) event.dataTransfer.dropEffect = 'move';
                folderDropHint = { kind: 'into', targetID: row.folderId };
              }}
              on:drop={(event) => {
                if (!draggingFolderID || !row.folderId) return;
                if (
                  !folderDropHint ||
                  folderDropHint.kind === 'root' ||
                  folderDropHint.targetID !== row.folderId
                ) {
                  folderDropHint = { kind: 'into', targetID: row.folderId };
                }
                void commitFolderDrop(event);
              }}
              on:contextmenu={(event) => toggleNavMenu('feed', row.feed.id, event, row.folderId)}
            >
              <button
                type="button"
                class="tree-item tree-feed-item"
                class:active={scope.kind === 'feed' && scope.id === row.feed.id}
                class:feed-error={row.feed.consecutiveFailures > 0}
                class:feed-disabled={!row.feed.enabled}
                class:feed-hidden={row.feed.hideFromAll}
                title={[
                  !row.feed.enabled ? 'Disabled' : '',
                  row.feed.hideFromAll ? 'Hidden from All' : '',
                  row.feed.lastError || row.feed.title
                ]
                  .filter(Boolean)
                  .join(' · ')}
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
                aria-expanded={navMenu?.kind === 'feed' &&
                  navMenu.id === row.feed.id &&
                  navMenu.contextId === row.folderId}
                on:click={(event) => toggleNavMenu('feed', row.feed.id, event, row.folderId)}
                >⋯</button
              >
              {#if navMenu?.kind === 'feed' && navMenu.id === row.feed.id && navMenu.contextId === row.folderId}
                <div class="nav-row-menu" role="menu" tabindex="-1" on:keydown={navigateNavMenu}>
                  <button
                    type="button"
                    role="menuitem"
                    on:click={() => {
                      closeNavMenu();
                      void refreshScope({ feedId: row.feed.id });
                    }}>Refresh now</button
                  >
                  <button
                    type="button"
                    role="menuitem"
                    on:click={() => {
                      closeNavMenu();
                      void markArticlesRead({ feedId: row.feed.id });
                    }}>Mark all read</button
                  >
                  <button
                    type="button"
                    role="menuitem"
                    on:click={() => editFeedFromSidebar(row.feed.id, true)}
                    >Organize in collections…</button
                  >
                  {#if row.folderId}
                    <button
                      type="button"
                      role="menuitem"
                      on:click={() => {
                        const feed = data?.feeds.find((item) => item.id === row.feed.id);
                        closeNavMenu();
                        if (feed && row.folderId) removeFeedFromFolder(feed, row.folderId);
                      }}>Remove from this collection</button
                    >
                  {/if}
                  <button
                    type="button"
                    role="menuitem"
                    on:click={() => {
                      const feed = data?.feeds.find((item) => item.id === row.feed.id);
                      closeNavMenu();
                      if (feed) void updateFeed(feed, { enabled: !feed.enabled }, { quiet: true });
                    }}
                    >{(data?.feeds.find((item) => item.id === row.feed.id)?.enabled ?? true)
                      ? 'Pause updates'
                      : 'Resume updates'}</button
                  >
                  <button
                    type="button"
                    role="menuitem"
                    on:click={() => {
                      const feed = data?.feeds.find((item) => item.id === row.feed.id);
                      closeNavMenu();
                      if (feed)
                        void updateFeed(
                          feed,
                          { hideFromAll: !feed.hideFromAll },
                          { quiet: true }
                        );
                    }}
                    >{(data?.feeds.find((item) => item.id === row.feed.id)?.hideFromAll ?? false)
                      ? 'Show in All'
                      : 'Hide from All'}</button
                  >
                  <button
                    type="button"
                    role="menuitem"
                    on:click={() => editFeedFromSidebar(row.feed.id, false)}>Feed settings…</button
                  >
                  <div role="separator" class="menu-separator"></div>
                  <button
                    type="button"
                    role="menuitem"
                    class="danger"
                    on:click={() => {
                      const feed = data?.feeds.find((item) => item.id === row.feed.id);
                      closeNavMenu();
                      if (feed) void deleteFeed(feed);
                    }}>Unsubscribe…</button
                  >
                </div>
              {/if}
            </div>
            {#if folderDropHint?.kind === 'after' && navFolderDropAfterIndex === index}
              <div
                class="collection-drop-line nav-drop-line"
                style:--depth={navFolderDropLineDepth}
                aria-hidden="true"
              >
                <span class="collection-drop-line-dot"></span>
                <span class="collection-drop-line-bar"></span>
              </div>
            {/if}
          {/if}
        {:else}
          <p class="sidebar-empty">
            {sidebarFilter.trim() ? 'No matching collections or feeds.' : 'No collections or feeds yet.'}
          </p>
        {/each}
        {#if draggingFolderID}
          <div
            class="collection-root-drop nav-root-drop"
            class:active={folderDropHint?.kind === 'root'}
            on:dragover={updateFolderDropRoot}
            on:drop={dropFolderAtRoot}
            role="presentation"
          >
            {#if folderDropHint?.kind === 'root'}
              <div class="collection-drop-line collection-drop-line-root" aria-hidden="true">
                <span class="collection-drop-line-dot"></span>
                <span class="collection-drop-line-bar"></span>
              </div>
              <span>Release to move to top level (end)</span>
            {:else}
              <span>Drop at end for top level</span>
            {/if}
          </div>
        {/if}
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
      <div class="column-heading-start">
        {#if mobileLayout}
          <button
            type="button"
            class="mobile-scope-back"
            title="Open collections"
            aria-label="Open collections"
            on:click={openMobileNav}
          >
            <span class="mobile-back-chevron" aria-hidden="true">‹</span>
            <span class="mobile-scope-title truncate">{scope.title}</span>
          </button>
        {:else}
          <h1>{scope.title}</h1>
        {/if}
        <span class="column-heading-count">{articles.length}{nextCursor ? '+' : ''}</span>
      </div>
      <div class="heading-actions">
        <button
          class="icon-button"
          title="Refresh this view"
          aria-label="Refresh this view"
          disabled={refreshOperation?.status === 'running'}
          on:click={refreshCurrentView}>↻</button
        >
        <button
          class="icon-button"
          title="Mark all read"
          aria-label="Mark all read"
          on:click={markScopeRead}>✓</button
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
                value={status}
                on:change={(event) => setStatus((event.currentTarget as HTMLSelectElement).value)}>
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
            on:click={() => setStatus(filter)}>{filter}</button
          >
        {/each}
      </div>
      <div class="filters-end">
        <button
          type="button"
          class="filter-icon-button"
          title={sort === 'newest'
            ? 'Newest first — click for oldest'
            : 'Oldest first — click for newest'}
          aria-label={sort === 'newest' ? 'Sort newest first' : 'Sort oldest first'}
          on:click={() => {
            sort = sort === 'newest' ? 'oldest' : 'newest';
            void loadArticles();
          }}>{sort === 'newest' ? '↓' : '↑'}</button
        >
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
          <span class="filter-mode-hint"
            >{tagMode === 'any' ? 'any' : tagMode === 'all' ? 'all' : 'none'}</span
          >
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
            {#if hasArticleFilters}
              <h2>No articles match these filters</h2>
              <p>Clear the filters to see all articles in this view.</p>
              <button on:click={() => { clearTimeout(searchTimer); search = ''; labelFilter = 0; tagFilters = []; tagMode = 'any'; status = 'all'; savePersistedStatus(status); void loadArticles(); }}>Clear filters</button>
            {:else if scopeFeed && !scopeFeed.lastSuccessAt}
              <h2>No articles fetched yet</h2>
              <p>{scopeFeed.lastError ? 'The last fetch failed. You can try again.' : 'Articles will appear after this feed is fetched.'}</p>
              <button disabled={refreshOperation?.status === 'running'} on:click={() => scopeFeed && refreshScope({ feedId: scopeFeed.id })}>Fetch now</button>
            {:else if status === 'unread'}
              <h2>You’re all caught up</h2>
              <p>No unread articles in this view.</p>
              <button on:click={() => setStatus('all')}>View all articles</button>
            {:else}
              <h2>No articles yet</h2>
              <p>{scope.kind === 'starred' ? 'Articles you star will appear here.' : 'New articles will appear here when they arrive.'}</p>
            {/if}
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
                  <span
                    class="feed-avatar article-feed-avatar"
                    style:--feed-hue={(article.feedId * 47) % 360}
                  >
                    <span>{feedInitial(article)}</span>
                    {#if article.feedIconUrl}
                      <img
                        src={feedIconURL(article.feedId, article.feedIconUrl)}
                        alt=""
                        loading="lazy"
                        on:error={hideBrokenImage}
                      />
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
                    <span class="label-dot" style:background={label.color || 'var(--accent)'}
                    ></span>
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
                {#each [{ id: 'any', label: 'Any' }, { id: 'all', label: 'All' }, { id: 'none', label: 'None' }] as mode}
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
          <button
            type="button"
            class="mobile-scope-back mobile-reader-back"
            title="Back to articles"
            aria-label="Back to articles"
            on:click={openMobileList}
          >
            <span class="mobile-back-chevron" aria-hidden="true">‹</span>
            <span class="mobile-scope-title truncate">Articles</span>
          </button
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
          <button title="Archive" aria-label="Archive" on:click={() => toggleState('archived')}
            >⌫</button
          >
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
                title="Create label and apply to this article">Add</button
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
              <span
                class="feed-avatar reader-feed-avatar"
                style:--feed-hue={(selected.feedId * 47) % 360}
              >
                <span>{feedInitial(selected)}</span>
                {#if selected.feedIconUrl}
                  <img
                    src={feedIconURL(selected.feedId, selected.feedIconUrl)}
                    alt=""
                    on:error={hideBrokenImage}
                  />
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
            <time
              >{new Intl.DateTimeFormat(undefined, {
                dateStyle: 'long'
              }).format(selected.publishedAt ?? selected.sortAt)}</time
            >
            {#if selected.readingTimeMinutes}<span>{selected.readingTimeMinutes} min read</span
              >{/if}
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
          <a href={selected.url} target="_blank" rel="noopener noreferrer"
            >View on original site ↗</a
          >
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

{#if unsubscribeFeed}
  <dialog open class="modal-backdrop unsubscribe-backdrop" on:click|self={() => { if (!managerBusy) unsubscribeFeed = null; }}>
    <form use:modalFocus class="modal" aria-label="Unsubscribe from feed" on:submit|preventDefault={confirmUnsubscribe}>
      <header><h2>Unsubscribe?</h2><button type="button" aria-label="Close" disabled={managerBusy} on:click={() => unsubscribeFeed = null}>×</button></header>
      <p>Unsubscribing from “{unsubscribeFeed.title}” permanently deletes all its articles, including starred and labelled articles.</p>
      <p>Pause updates instead to keep your reading history and saved articles.</p>
      <label class="unsubscribe-confirm"><input type="checkbox" bind:checked={unsubscribeAcknowledged} disabled={managerBusy} />I understand that all articles from this feed will be deleted.</label>
      {#if unsubscribeError}<p class="field-save-error" role="alert">{unsubscribeError}</p>{/if}
      <footer>
        <button type="button" disabled={managerBusy} on:click={() => unsubscribeFeed = null}>Cancel</button>
        {#if unsubscribeFeed.enabled}<button type="button" disabled={managerBusy} on:click={pauseInstead}>Pause instead</button>{/if}
        <button class="danger-button" disabled={managerBusy || !unsubscribeAcknowledged}>{managerBusy ? 'Working…' : 'Unsubscribe and delete'}</button>
      </footer>
    </form>
  </dialog>
{/if}

{#if expandedFeed}
  {@const feed = expandedFeed}
  <div
    class="manager-editor-backdrop"
    role="presentation"
    on:click|self={closeFeedEditor}
  >
    <div
      use:modalFocus
      class="manage-editor feed-editor"
      role="dialog"
      aria-modal="true"
      aria-label={`Edit ${feed.title}`}
    >
      <header class="feed-editor-header">
        <div>
          <small>Feed settings <span class="feed-save-status" role="status">{feedSaveStatus || 'Changes save automatically'}</span></small>
          <h3>{feed.title}</h3>
        </div>
        <button type="button" aria-label="Close feed editor" on:click={closeFeedEditor}
          >×</button
        >
      </header>
      <label class="feed-url-field">
        {feed.webFeed ? 'Website URL' : 'Feed URL'}
        <input readonly value={feed.webFeed ? feed.url : feed.selfUrl || feed.url} />
      </label>
      <div class="feed-refresh-status">
        <span>{!feed.enabled ? 'Paused · ' : ''}{feed.lastSuccessAt
          ? `Last fetched ${new Date(feed.lastSuccessAt).toLocaleString()}`
          : 'Not fetched yet'}</span>
        {#if feed.lastError}
          <details>
            <summary>Last refresh failed</summary>
            <p>{feed.lastError}</p>
          </details>
        {/if}
      </div>
      <label
        >Title
        <input
          disabled={managerBusy}
          value={feed.title}
          on:change={(event) =>
            updateFeed(feed, {
              title: (event.currentTarget as HTMLInputElement).value
            })}
        />
      </label>
      {#if feedSaveError?.field === 'title'}<p class="field-save-error" role="alert">{feedSaveError.message}</p>{/if}
      <label class="checkbox-row">
        <input
          type="checkbox"
          checked={feed.hideFromAll}
          disabled={managerBusy}
          on:change={(event) =>
            updateFeed(
              feed,
              { hideFromAll: (event.currentTarget as HTMLInputElement).checked },
              { quiet: true }
            )}
        />
        Hide from All articles
      </label>
      {#if feedSaveError?.field === 'hideFromAll'}<p class="field-save-error" role="alert">{feedSaveError.message}</p>{/if}
      <small class="field-hint"
        >Still available from this feed or its collections; excluded from the main
        stream and its unread count.</small
      >
      <label
        >Reader extraction
        <select
          disabled={managerBusy}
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
      {#if feedSaveError?.field === 'extractionMode'}<p class="field-save-error" role="alert">{feedSaveError.message}</p>{/if}
      <label class="checkbox-row">
        <input type="checkbox" checked={!feed.enabled} disabled={managerBusy}
          on:change={(event) => updateFeed(feed, { enabled: !event.currentTarget.checked })} />
        Pause updates
      </label>
      <small class="field-hint">Keep all articles and stop checking for new ones.</small>
      {#if feedSaveError?.field === 'enabled'}<p class="field-save-error" role="alert">{feedSaveError.message}</p>{/if}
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
          {#if feedSaveError?.field === 'webFeed'}<p class="field-save-error" role="alert">{feedSaveError.message}</p>{/if}
          <div class="web-feed-editor-actions">
            <button
              type="button"
              disabled={managedWebPreviewFeedID === feed.id}
              on:click={() => previewManagedWebFeed(feed)}
              >{managedWebPreviewFeedID === feed.id
                ? 'Testing…'
                : 'Test selectors'}</button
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
          <span>Collections</span>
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
          <p class="membership-empty">Not in any collection.</p>
        {/if}
        {#if data?.folders.length}
          <div class="membership-picker feed-folder-picker">
            <input
              id={`feed-folder-picker-${feed.id}`}
              bind:value={feedFolderAddQuery}
              placeholder="Add to collection…"
              aria-label="Add this feed to a collection"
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
                      ? 'No matching collections'
                      : 'Already in every collection'}
                  </li>
                {/each}
              </ul>
            {/if}
          </div>
        {:else}
          <p class="membership-empty">Create a collection to organize this feed.</p>
        {/if}
      </div>
      {#if feedSaveError?.field === 'folderIds'}<p class="field-save-error" role="alert">{feedSaveError.message}</p>{/if}
      <div class="editor-danger-zone">
        <button type="button" class="danger-button" on:click={() => deleteFeed(feed)}
          >Unsubscribe…</button
        >
      </div>
    </div>
  </div>
{/if}

{#if addFeedOpen}
  <dialog
    open
    class="modal-backdrop"
    on:click|self={() => {
      if (!addBusy && !webPreviewBusy) addFeedOpen = false;
    }}
  >
    <form use:modalFocus aria-label="Add a feed" class:modal-wide={addMode === 'web'} class="modal" on:submit|preventDefault={addFeed}>
      <header>
        <h2>Add a feed</h2>
        <button
          type="button"
          disabled={addBusy || webPreviewBusy}
          on:click={() => {
            if (!addBusy && !webPreviewBusy) addFeedOpen = false;
          }}>×</button
        >
      </header>
      <fieldset class="add-feed-fields" disabled={addBusy || webPreviewBusy}>
        <div class="mode-switch" aria-label="Feed type">
          <button
            type="button"
            class:active={addMode === 'feed'}
            on:click={() => {
              addMode = 'feed';
              addError = '';
              existingAddFeed = null;
              webFeedPreview = null;
            }}>RSS / Atom</button
          >
          <button
            type="button"
            class:active={addMode === 'web'}
            on:click={() => {
              addMode = 'web';
              addError = '';
              existingAddFeed = null;
            }}>Web Feed Builder</button
          >
        </div>
        <label>
          {addMode === 'web' ? 'Website URL' : 'Feed or website URL'}
          <input
            type="url"
            required
            bind:value={addURL}
            aria-invalid={!!addError && !existingAddFeed}
            aria-describedby="add-feed-feedback"
            on:input={() => {
              addError = '';
              existingAddFeed = null;
              webFeedPreview = null;
            }}
            placeholder={addMode === 'web'
              ? 'https://example.com/news'
              : 'https://example.com/feed.xml'}
          />
        </label>
        <div id="add-feed-feedback" class="add-feed-feedback">
          {#if addError}
            <p class="add-feed-error" role="alert">{addError}</p>
          {:else if addBusy}
            <p role="status">
              {addMode === 'web'
                ? 'Checking page and selectors…'
                : 'Checking the URL, advertised feeds, and common feed paths…'}
            </p>
          {/if}
          {#if existingAddFeed}
            <button type="button" on:click={() => existingAddFeed && viewAddedFeed(existingAddFeed)}
              >View feed</button
            >
            {#if addFolderIDs.some((id) => !existingAddFeed?.folderIds.includes(id))}
              <button type="button" on:click={addExistingFeedToCollections}
                >Add to selected collections</button
              >
            {/if}
          {/if}
        </div>
        <label>
          Title <span>optional</span>
          <input
            bind:value={addTitle}
            placeholder={addMode === 'web' ? 'Detected during preview' : 'Detected from the feed'}
          />
        </label>
        {#if addMode === 'web'}
          <p class="modal-note">
            Turn a static HTML page into a VoidRSS feed. Selectors run against the downloaded HTML;
            JavaScript-rendered pages are not supported in this first version.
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
            Use <code>:self</code> when the repeating item is itself the title or link element. Link,
            image, and time attributes are detected automatically.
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
        {#if data?.folders.length}
          <fieldset class="add-folder-fieldset">
            <legend>Collections <span>Optional; choose more than one</span></legend>
            <div class="add-folder-options">
              {#each orderedFolders as folder}
                <label style:padding-left={`${8 + folderDepth(folder.id) * 12}px`}>
                  <input
                    type="checkbox"
                    checked={addFolderIDs.includes(folder.id)}
                    on:change={() => toggleAddFolder(folder.id)}
                  />
                  <span>{folder.name}</span>
                </label>
              {/each}
            </div>
          </fieldset>
        {/if}
      </fieldset>
      <footer>
        <button
          type="button"
          disabled={addBusy || webPreviewBusy}
          on:click={() => {
            if (!addBusy && !webPreviewBusy) addFeedOpen = false;
          }}>Cancel</button
        >
        <button class="primary" disabled={addBusy || webPreviewBusy || !addURL.trim()}
          >{#if addBusy}<span class="feed-check-spinner" aria-hidden="true"></span>{/if}{addBusy
            ? 'Checking feed…'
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
      <div>
        <p>{moreKicker}</p>
        <h2>{moreTitle}</h2>
      </div>
      <button on:click={closeMore} aria-label="Close">×</button>
    </header>
    <nav class="manager-tabs more-tabs" aria-label="More sections">
      {#each [{ id: 'feeds', label: 'Feeds' }, { id: 'labels', label: 'Labels' }, { id: 'data', label: 'Data' }, { id: 'settings', label: 'Settings' }] as tab}
        <button class:active={moreTab === tab.id} on:click={() => (moreTab = tab.id as MoreTab)}
          >{tab.label}</button
        >
      {/each}
    </nav>

    {#if moreTab === 'feeds'}
      <section class="manager-list organizer-layout">
        <aside class="organizer-folder-rail" aria-label="Collections">
          <div class="organizer-rail-chrome">
            <div class="collection-views" aria-label="Feed views">
              <button
                type="button"
                class:active={feedManagerFolderID === 0}
                on:click={() => selectCollection(0)}
              >
                <span class="collection-pinned-icon" aria-hidden="true">≡</span>
                <span>All feeds</span><small>{data?.feeds.length ?? 0}</small>
              </button>
              <button
                type="button"
                class:active={feedManagerFolderID === UNFOLDERED_ID}
                on:click={() => selectCollection(UNFOLDERED_ID)}
              >
                <span class="collection-pinned-icon" aria-hidden="true">◇</span>
                <span>Unfoldered</span>
                <small>{data?.feeds.filter((feed) => !feed.folderIds.length).length ?? 0}</small>
              </button>
            </div>
            <div class="organizer-rail-heading">
              <span>Collections</span>
              <button
                type="button"
                title="New collection"
                aria-label="New collection"
                on:click={() => startCollectionCreate()}>＋</button
              >
            </div>
            {#if collectionCreateOpen && !newFolderParent}
              <form
                class="collection-create-row"
                style:--depth={0}
                on:submit|preventDefault={createFolder}
                aria-label="New collection"
              >
                <span class="collection-chevron-spacer" aria-hidden="true"></span>
                <input
                  id="new-collection-name"
                  bind:value={newFolderName}
                  placeholder="New collection"
                  maxlength="120"
                  aria-label="New collection name"
                  on:keydown={(event) => {
                    if (event.key === 'Escape') {
                      event.preventDefault();
                      cancelCollectionCreate();
                    }
                  }}
                />
                <button
                  type="submit"
                  class="collection-create-confirm"
                  disabled={managerBusy || !newFolderName.trim()}
                  aria-label="Create collection"
                  title="Create">✓</button
                >
                <button
                  type="button"
                  class="collection-create-cancel"
                  on:click={cancelCollectionCreate}
                  aria-label="Cancel"
                  title="Cancel">×</button
                >
              </form>
            {/if}
          </div>
          <div
            class="collection-tree"
            role="tree"
            tabindex="-1"
            aria-label="Collections"
            on:dragover={updateFolderDropRoot}
            on:drop={dropFolderAtRoot}
          >
            {#each collectionRows as row (row.folder.id)}
              {#if folderDropHint?.kind === 'before' && folderDropHint.targetID === row.folder.id}
                <div
                  class="collection-drop-line"
                  style:--depth={row.depth}
                  aria-hidden="true"
                >
                  <span class="collection-drop-line-dot"></span>
                  <span class="collection-drop-line-bar"></span>
                </div>
              {/if}
              <div
                class="collection-tree-row"
                class:active={feedManagerFolderID === row.folder.id}
                class:feed-drop-target={feedDropTargetFolderID === row.folder.id}
                class:folder-drop-into={folderDropHint?.kind === 'into' &&
                  folderDropHint.targetID === row.folder.id}
                class:folder-dragging={draggingFolderID === row.folder.id}
                style:--depth={row.depth}
                role="treeitem"
                tabindex={feedManagerFolderID === row.folder.id ? 0 : -1}
                aria-level={row.depth + 1}
                aria-selected={feedManagerFolderID === row.folder.id}
                aria-expanded={row.hasChildren ? row.expanded : undefined}
                draggable="true"
                on:dragstart={(event) => {
                  endFeedDrag();
                  folderDropHint = null;
                  draggingFolderID = row.folder.id;
                  event.dataTransfer?.setData('text/plain', `folder:${row.folder.id}`);
                  if (event.dataTransfer) event.dataTransfer.effectAllowed = 'move';
                }}
                on:dragend={clearFolderDrag}
                on:dragover={(event) => {
                  if (draggingFeed) {
                    indicateFeedDropTarget(row.folder.id, event);
                  } else {
                    updateFolderDropFromRow(row.folder.id, event);
                  }
                }}
                on:dragleave={(event) => {
                  leaveFeedDropTarget(row.folder.id, event);
                  leaveFolderDropTarget(row.folder.id, event);
                }}
                on:drop={(event) =>
                  draggingFeed
                    ? dropFeedOnFolder(row.folder.id, event)
                    : dropFolderIntoFolder(row.folder.id, event)}
                on:keydown={(event) => navigateCollectionTree(event, row)}
                on:contextmenu={(event) => toggleOrganizerMenu('folder', row.folder.id, event)}
              >
                {#if row.hasChildren}
                  <button
                    type="button"
                    class="collection-chevron"
                    aria-label={row.expanded
                      ? `Collapse ${row.folder.name}`
                      : `Expand ${row.folder.name}`}
                    on:click|stopPropagation={() => toggleCollection(row.folder.id)}
                  >
                    <svg viewBox="0 0 16 16" aria-hidden="true">
                      {#if row.expanded}
                        <path d="M4 6.5 L8 10.5 L12 6.5" />
                      {:else}
                        <path d="M6.5 4 L10.5 8 L6.5 12" />
                      {/if}
                    </svg>
                  </button>
                {:else}
                  <span class="collection-chevron-spacer" aria-hidden="true"></span>
                {/if}
                {#if collectionRenameID === row.folder.id}
                  <input
                    id={`collection-name-${row.folder.id}`}
                    class="collection-rename-input"
                    bind:value={collectionRenameDraft}
                    maxlength="120"
                    on:click|stopPropagation
                    on:keydown={(event) => {
                      if (event.key === 'Enter') {
                        event.preventDefault();
                        void finishCollectionRename(row.folder);
                      }
                      if (event.key === 'Escape') collectionRenameID = 0;
                    }}
                    on:blur={() => void finishCollectionRename(row.folder)}
                  />
                {:else}
                  <button
                    type="button"
                    class="collection-name"
                    title={row.folder.name}
                    on:click={() => selectCollection(row.folder.id)}>{row.folder.name}</button
                  >
                {/if}
                <small>{folderFeedCount(row.folder.id)}</small>
                <button
                  type="button"
                  class="organizer-menu-trigger"
                  aria-label={`Actions for ${row.folder.name}`}
                  aria-expanded={organizerMenu?.kind === 'folder' &&
                    organizerMenu.id === row.folder.id}
                  on:click={(event) => toggleOrganizerMenu('folder', row.folder.id, event)}
                  >⋯</button
                >
                {#if feedDropTargetFolderID === row.folder.id}
                  <span class="feed-drop-indicator" aria-hidden="true">
                    {draggingFeed?.fromFolderId === undefined ? 'Add here' : 'Move here'}
                  </span>
                {/if}
                {#if folderDropHint?.kind === 'into' && folderDropHint.targetID === row.folder.id}
                  <span class="feed-drop-indicator folder-drop-into-label" aria-hidden="true"
                    >Nest here</span
                  >
                {/if}
                {#if organizerMenu?.kind === 'folder' && organizerMenu.id === row.folder.id}
                  <div
                    class="nav-row-menu organizer-row-menu"
                    role="menu"
                    tabindex="-1"
                    on:keydown={navigateNavMenu}
                  >
                    <button
                      type="button"
                      role="menuitem"
                      on:click={() => {
                        organizerMenu = null;
                        closeMore();
                        void chooseScope({
                          kind: 'folder',
                          id: row.folder.id,
                          title: row.folder.name
                        });
                      }}>View articles</button
                    >
                    <button
                      type="button"
                      role="menuitem"
                      on:click={() => startCollectionRename(row.folder)}>Rename</button
                    >
                    <button
                      type="button"
                      role="menuitem"
                      on:click={() => startCollectionCreate(row.folder.id)}
                      >New subcollection</button
                    >
                    <button
                      type="button"
                      role="menuitem"
                      on:click={() => openMoveFolder(row.folder.id)}>Move to…</button
                    >
                    <button
                      type="button"
                      role="menuitem"
                      disabled={!canMoveFolderInOrder(row.folder, -1)}
                      on:click={() => {
                        organizerMenu = null;
                        void moveFolderInOrder(row.folder, -1);
                      }}>Move up</button
                    >
                    <button
                      type="button"
                      role="menuitem"
                      disabled={!canMoveFolderInOrder(row.folder, 1)}
                      on:click={() => {
                        organizerMenu = null;
                        void moveFolderInOrder(row.folder, 1);
                      }}>Move down</button
                    >
                    <button
                      type="button"
                      role="menuitem"
                      on:click={() => {
                        organizerMenu = null;
                        void setCollectionHideFromAll(row.folder.id, true);
                      }}>Hide feeds from All</button
                    >
                    <button
                      type="button"
                      role="menuitem"
                      on:click={() => {
                        organizerMenu = null;
                        void setCollectionHideFromAll(row.folder.id, false);
                      }}>Show feeds in All</button
                    >
                    <button
                      type="button"
                      role="menuitem"
                      class="danger"
                      on:click={() => {
                        organizerMenu = null;
                        void deleteFolder(row.folder.id, row.folder.name);
                      }}>Delete collection…</button
                    >
                  </div>
                {/if}
              </div>
              {#if collectionCreateOpen && newFolderParent === row.folder.id}
                <form
                  class="collection-create-row collection-create-inline"
                  style:--depth={row.depth + 1}
                  on:submit|preventDefault={createFolder}
                  aria-label={`New collection in ${row.folder.name}`}
                >
                  <span class="collection-chevron-spacer" aria-hidden="true"></span>
                  <input
                    id={`new-collection-name-${row.folder.id}`}
                    bind:value={newFolderName}
                    placeholder="New collection"
                    maxlength="120"
                    aria-label="New collection name"
                    on:keydown={(event) => {
                      if (event.key === 'Escape') {
                        event.preventDefault();
                        cancelCollectionCreate();
                      }
                    }}
                  />
                  <button
                    type="submit"
                    class="collection-create-confirm"
                    disabled={managerBusy || !newFolderName.trim()}
                    aria-label="Create collection"
                    title="Create">✓</button
                  >
                  <button
                    type="button"
                    class="collection-create-cancel"
                    on:click={cancelCollectionCreate}
                    aria-label="Cancel"
                    title="Cancel">×</button
                  >
                </form>
              {/if}
              {#if folderDropHint?.kind === 'after' && folderDropLineAfterID === row.folder.id}
                <div
                  class="collection-drop-line"
                  style:--depth={collectionRows.find((r) => r.folder.id === folderDropHint?.targetID)
                    ?.depth ?? row.depth}
                  aria-hidden="true"
                >
                  <span class="collection-drop-line-dot"></span>
                  <span class="collection-drop-line-bar"></span>
                </div>
              {/if}
            {:else}
              <p class="collection-empty">No collections yet.</p>
            {/each}
            {#if draggingFolderID}
              <div
                class="collection-root-drop"
                class:active={folderDropHint?.kind === 'root'}
                on:dragover={updateFolderDropRoot}
                on:drop={dropFolderAtRoot}
                role="presentation"
              >
                {#if folderDropHint?.kind === 'root'}
                  <div class="collection-drop-line collection-drop-line-root" aria-hidden="true">
                    <span class="collection-drop-line-dot"></span>
                    <span class="collection-drop-line-bar"></span>
                  </div>
                  <span>Release to move to top level (end)</span>
                {:else}
                  <span>Drop at end for top level</span>
                {/if}
              </div>
            {/if}
          </div>
        </aside>
        <div class="organizer-main">
          <div class="organizer-main-chrome">
            <div class="manager-heading">
              <div>
                <h3>{librarySearching ? 'Search results' : selectedCollectionName}</h3>
                <p>
                  {managedFeeds.length}
                  {managedFeeds.length === 1 ? 'feed' : 'feeds'}{librarySearching
                    ? ' across all collections'
                    : ''}
                </p>
              </div>
              <div class="manager-heading-actions">
                <button
                  type="button"
                  class="secondary"
                  on:click={() => setFeedSelectionMode(!feedSelectionMode)}
                  >{feedSelectionMode ? 'Done' : 'Select'}</button
                >
                <button
                  class="primary"
                  on:click={() => openAddFeed(feedManagerFolderID > 0 ? feedManagerFolderID : 0)}
                  >Add feed</button
                >
              </div>
            </div>
            <div class="manager-toolbar">
              <input
                class="manager-search"
                bind:value={feedManagerSearch}
                placeholder="Search feeds"
                aria-label="Search feeds by title, URL, or error"
              />
              <select bind:value={feedManagerFilter} aria-label="Filter feeds">
                <option value="all">All</option>
                <option value="enabled">Enabled</option>
                <option value="disabled">Disabled</option>
                <option value="hidden">Hidden from All</option>
                <option value="errors">Errors</option>
                <option value="unfoldered">Unfoldered</option>
              </select>
              <select bind:value={feedManagerSort} aria-label="Sort feeds">
                <option value="name">A–Z</option>
                <option value="unread">Unread</option>
                <option value="errors">Errors</option>
              </select>
            </div>
            {#if librarySearching}
              <div class="library-search-banner" role="status">
                <span>Searching all feeds</span>
                <button
                  type="button"
                  class="text-button"
                  on:click={() => {
                    feedManagerSearch = '';
                  }}
                  >Clear search</button
                >
              </div>
            {/if}
            {#if feedSelectionMode}
            <div class="bulk-toolbar" aria-label="Bulk feed actions">
              <span>{selectedFeedIDs.length} selected</span>
              <button
                type="button"
                disabled={!managedFeeds.length}
                on:click={() => {
                  selectedFeedIDs =
                    selectedFeedIDs.length === managedFeeds.length
                      ? []
                      : managedFeeds.map((feed) => feed.id);
                }}
                >{selectedFeedIDs.length === managedFeeds.length
                  ? 'Clear all'
                  : 'Select all'}</button
              >
              <select bind:value={bulkFolderID} aria-label="Bulk action collection">
                <option value={0}>Choose collection…</option>
                {#each data?.folders ?? [] as folder}
                  <option value={folder.id}
                    >{'—'.repeat(folderDepth(folder.id))} {folder.name}</option
                  >
                {/each}
              </select>
              <button
                type="button"
                disabled={!selectedFeedIDs.length || !bulkFolderID || managerBusy}
                on:click={() => runBulkFeedAction('add-folder')}>Add to</button
              >
              <button
                type="button"
                disabled={!selectedFeedIDs.length ||
                  !bulkFolderID ||
                  feedManagerFolderID === 0 ||
                  librarySearching ||
                  managerBusy}
                title={librarySearching
                  ? 'Clear search to move memberships within a collection'
                  : feedManagerFolderID === 0
                    ? 'Choose a collection before moving memberships'
                    : 'Move the membership shown in the current collection'}
                on:click={() => runBulkFeedAction('move-folder')}>Move to</button
              >
              <button
                type="button"
                disabled={!selectedFeedIDs.length || !bulkFolderID || managerBusy}
                on:click={() => runBulkFeedAction('remove-folder')}>Remove from</button
              >
              <button
                type="button"
                disabled={!selectedFeedIDs.length || managerBusy}
                on:click={() => runBulkFeedAction('enable')}>Enable</button
              >
              <button
                type="button"
                disabled={!selectedFeedIDs.length || managerBusy}
                on:click={() => runBulkFeedAction('disable')}>Disable</button
              >
              <button
                type="button"
                disabled={!selectedFeedIDs.length || managerBusy}
                on:click={() => runBulkFeedAction('hide-from-all')}>Hide from All</button
              >
              <button
                type="button"
                disabled={!selectedFeedIDs.length || managerBusy}
                on:click={() => runBulkFeedAction('show-in-all')}>Show in All</button
              >
            </div>
          {/if}
          </div>
          <div class="organizer-main-scroll">
          {#each managedFeeds as feed (feed.id)}
            <div
              class="manage-row feed-manage-row"
              class:feed-error={feed.consecutiveFailures > 0}
              role="group"
              aria-label={feed.title}
              draggable={!feedSelectionMode}
              on:dragstart={(event) =>
                startFeedDrag(
                  feed.id,
                  !librarySearching && feedManagerFolderID !== 0
                    ? feedManagerFolderID
                    : undefined,
                  event
                )}
              on:dragend={endFeedDrag}
              on:contextmenu={(event) => toggleOrganizerMenu('feed', feed.id, event)}
            >
              {#if feedSelectionMode}
                <input
                  class="feed-select"
                  type="checkbox"
                  checked={selectedFeedIDs.includes(feed.id)}
                  aria-label={`Select ${feed.title}`}
                  on:click|stopPropagation={() => toggleFeedSelection(feed.id)}
                />
              {:else}
                <span class="feed-select-spacer" aria-hidden="true"></span>
              {/if}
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
                <span class="feed-row-folders" title={feedCollectionLabels(feed)}>
                  {#if librarySearching || feed.folderIds.length <= 3}
                    {feedCollectionLabels(feed)}
                  {:else}
                    {feed.folderIds
                      .slice(0, 2)
                      .map((id) => folderName(id))
                      .join(' · ')}
                    +{feed.folderIds.length - 2}
                  {/if}
                </span>
              </div>
              <button
                class="status-toggle"
                class:is-off={!feed.enabled}
                disabled={managerBusy}
                title={feed.enabled ? 'Pause updates' : 'Resume updates'}
                aria-pressed={feed.enabled}
                on:click|stopPropagation={() =>
                  updateFeed(feed, { enabled: !feed.enabled }, { quiet: true })}
                >{feed.enabled ? 'On' : 'Off'}</button
              >
              <button
                type="button"
                class="organizer-menu-trigger feed-row-menu-trigger"
                aria-label={`Actions for ${feed.title}`}
                aria-expanded={organizerMenu?.kind === 'feed' && organizerMenu.id === feed.id}
                on:click={(event) => toggleOrganizerMenu('feed', feed.id, event)}>⋯</button
              >
              {#if organizerMenu?.kind === 'feed' && organizerMenu.id === feed.id}
                <div
                  class="nav-row-menu organizer-row-menu feed-organizer-menu"
                  role="menu"
                  tabindex="-1"
                  on:keydown={navigateNavMenu}
                >
                  <button
                    type="button"
                    role="menuitem"
                    on:click={() => {
                      organizerMenu = null;
                      closeMore();
                      void chooseScope({ kind: 'feed', id: feed.id, title: feed.title });
                    }}>View articles</button
                  >
                  <button
                    type="button"
                    role="menuitem"
                    on:click={() => {
                      organizerMenu = null;
                      void refreshScope({ feedId: feed.id });
                    }}>Refresh now</button
                  >
                  <button
                    type="button"
                    role="menuitem"
                    on:click={() => {
                      organizerMenu = null;
                      void markArticlesRead({ feedId: feed.id });
                    }}>Mark all read</button
                  >
                  {#if !librarySearching && feedManagerFolderID !== 0}
                    <button
                      type="button"
                      role="menuitem"
                      on:click={() => openMoveFeed(feed.id, 'move')}>Move to…</button
                    >
                  {/if}
                  <button
                    type="button"
                    role="menuitem"
                    on:click={() => openMoveFeed(feed.id, 'add')}>Add to another collection…</button
                  >
                  {#if !librarySearching && feedManagerFolderID > 0}
                    <button
                      type="button"
                      role="menuitem"
                      on:click={() => {
                        organizerMenu = null;
                        removeFeedFromFolder(feed, feedManagerFolderID);
                      }}>Remove from this collection</button
                    >
                  {/if}
                  <button
                    type="button"
                    role="menuitem"
                    on:click={() => {
                      organizerMenu = null;
                      void updateFeed(feed, { enabled: !feed.enabled }, { quiet: true });
                    }}>{feed.enabled ? 'Pause updates' : 'Resume updates'}</button
                  >
                  <button
                    type="button"
                    role="menuitem"
                    on:click={() => {
                      organizerMenu = null;
                      void updateFeed(feed, { hideFromAll: !feed.hideFromAll }, { quiet: true });
                    }}>{feed.hideFromAll ? 'Show in All' : 'Hide from All'}</button
                  >
                  <button type="button" role="menuitem" on:click={() => openFeedEditor(feed.id)}
                    >Feed settings…</button
                  >
                  <div role="separator" class="menu-separator"></div>
                  <button
                    type="button"
                    role="menuitem"
                    class="danger"
                    on:click={() => {
                      organizerMenu = null;
                      void deleteFeed(feed);
                    }}>Unsubscribe…</button
                  >
                </div>
              {/if}
            </div>
          {:else}
            <p class="manager-empty">
              {librarySearching
                ? 'No feeds match this search across your library.'
                : feedManagerFilter !== 'all'
                  ? 'No feeds match this filter.'
                  : feedManagerFolderID === UNFOLDERED_ID
                    ? 'No unfoldered feeds. Use Add feed above to subscribe.'
                    : feedManagerFolderID > 0
                      ? 'No feeds in this collection yet. Use Add feed above to subscribe.'
                      : 'No feeds yet. Use Add feed above to subscribe.'}
            </p>
          {/each}
          </div>
        </div>
      </section>
    {:else if moreTab === 'labels'}
      <section class="manager-list">
        <div class="manager-heading">
          <div>
            <h3>Labels</h3>
            <p>Organize articles with colored labels</p>
          </div>
        </div>
        <form class="inline-create label-create" on:submit|preventDefault={() => createLabel()}>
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
              Compatible with FreshRSS, Miniflux, and most RSS readers. Imported feeds keep existing
              articles and gain folder memberships.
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
                      >{'—'.repeat(folderDepth(folder.id))}
                      {folder.name}</option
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
            Folder exports include every child folder recursively. OPML carries subscriptions and
            folders, but not article state or Web Feed Builder selectors.
          </p>
        </div>

        <div class="transfer-card">
          <div>
            <h4>VoidRSS archive</h4>
            <p>
              A ZIP format for restoring VoidRSS-specific data. It includes a versioned manifest and
              validates contents before import.
            </p>
          </div>
          <div class="archive-options">
            <label
              ><input type="checkbox" bind:checked={archiveSubscriptions} /> Subscriptions</label
            >
            <label><input type="checkbox" bind:checked={archiveSaved} /> Saved articles</label>
            <label><input type="checkbox" bind:checked={archiveLabelled} /> Labelled articles</label
            >
            <label
              ><input type="checkbox" bind:checked={archiveState} /> Read and archived state</label
            >
            <label
              ><input type="checkbox" bind:checked={archiveContent} /> Stored article content</label
            >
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
            Saved means articles you marked with the save control. When content is selected, missing
            saved or labelled articles can be recreated instead of waiting for a feed refresh.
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
                    uiFont: (event.currentTarget as HTMLSelectElement).value as Appearance['uiFont']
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
                <button
                  type="button"
                  class="settings-text-action danger"
                  on:click={removeBackground}>Remove</button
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
              <input type="number" min="1" max="100000" bind:value={cleanup.maxArticlesPerFeed} />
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
            <button type="button" class="settings-button" on:click={saveCleanup}>Save policy</button
            >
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

{#if moveDialog}
  <dialog
    open
    class="modal-backdrop organizer-move-backdrop"
    on:click|self={() => { if (!managerBusy) moveDialog = null; }}
  >
    <form use:modalFocus aria-label="Organize feed or collection" class="modal organizer-move-modal" on:submit|preventDefault={applyMove}>
      <header>
        <div>
          <small>{moveDialog.kind === 'folder' ? 'Move collection' : 'Organize feed'}</small>
          <h2>{movingFolder?.name ?? movingFeed?.title ?? 'Move'}</h2>
        </div>
        <button type="button" aria-label="Close" disabled={managerBusy} on:click={() => (moveDialog = null)}>×</button>
      </header>
      <label>
        Destination
        <select bind:value={moveTargetID} required>
          {#if moveDialog.kind === 'folder'}
            <option value={0}>Top level</option>
          {:else}
            <option value={0} disabled>Choose a collection…</option>
          {/if}
          {#each moveTargetFolders as folder}
            <option value={folder.id}
              >{'—'.repeat(folderDepth(folder.id))}
              {folder.name}</option
            >
          {/each}
        </select>
      </label>
      {#if moveDialog.kind === 'feed' && !moveTargetFolders.length}
        <p class="modal-note">This feed is already in every available collection.</p>
      {:else if moveDialog.kind === 'feed' && moveDialog.mode === 'add'}
        <p class="modal-note">The feed will remain in its existing collections.</p>
      {:else if moveDialog.kind === 'folder'}
        <p class="modal-note">Nested collections and feed memberships move with this collection.</p>
      {/if}
      <footer>
        <button type="button" disabled={managerBusy} on:click={() => (moveDialog = null)}>Cancel</button>
        <button
          class="primary"
          disabled={managerBusy ||
            (moveDialog.kind === 'feed' && (!moveTargetID || !moveTargetFolders.length))}
          >{moveDialog.kind === 'feed' && moveDialog.mode === 'add' ? 'Add' : 'Move'}</button
        >
      </footer>
    </form>
  </dialog>
{/if}

{#if toast}
  <div class="toast" role="status">
    <span>{toast}</span>
    {#if toastAction && toastActionLabel}
      <button
        type="button"
        on:click={() => {
          const action = toastAction;
          toast = '';
          toastAction = null;
          toastActionLabel = '';
          action?.();
        }}>{toastActionLabel}</button
      >
    {/if}
  </div>
{/if}
