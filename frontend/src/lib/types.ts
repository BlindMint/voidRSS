export type Folder = {
  id: number;
  parentId?: number;
  name: string;
  position: number;
  unread: number;
};

export type Feed = {
  id: number;
  url: string;
  selfUrl: string;
  siteUrl: string;
  title: string;
  description: string;
  iconUrl: string;
  enabled: boolean;
  hideFromAll: boolean;
  lastCheckedAt?: number;
  lastSuccessAt?: number;
  nextFetchAt: number;
  consecutiveFailures: number;
  lastError: string;
  refreshIntervalSeconds: number;
  extractionMode: string;
  folderIds: number[];
  unread: number;
  webFeed?: WebFeedDefinition;
};

export type WebFeedDefinition = {
  itemSelector: string;
  titleSelector: string;
  linkSelector: string;
  contentSelector: string;
  summarySelector: string;
  dateSelector: string;
  dateFormat: string;
  authorSelector: string;
  thumbnailSelector: string;
};

export type WebFeedPreview = {
  title: string;
  count: number;
  items: Array<{
    title: string;
    url: string;
    summary: string;
    author: string;
    thumbnailUrl: string;
    publishedAt?: number;
  }>;
};

export type Label = {
  id: number;
  name: string;
  color: string;
};

export type SourceTag = {
  id: number;
  name: string;
};

export type SourceTagFacet = {
  id: number;
  name: string;
  count: number;
};

export type TagMatchMode = 'any' | 'all' | 'none';

export type Article = {
  id: number;
  feedId: number;
  feedTitle: string;
  feedIconUrl: string;
  externalId: string;
  url: string;
  title: string;
  author: string;
  contentHtml?: string;
  extractedHtml?: string;
  summary: string;
  thumbnailUrl: string;
  publishedAt?: number;
  sortAt: number;
  fetchedAt: number;
  updatedAt: number;
  readAt?: number;
  starredAt?: number;
  archivedAt?: number;
  extractionStatus: string;
  readingTimeMinutes: number;
  labelIds: number[];
  sourceTags: SourceTag[];
};

export type Appearance = {
  theme: 'system' | 'light' | 'dark';
  density: 'compact' | 'comfortable';
  uiFont: 'system' | 'humanist' | 'mono';
  readerFont: 'spectral' | 'source-serif' | 'sans' | 'mono';
  readerWidth: number;
  fontSize: number;
  lineHeight: number;
  sidebarWidth: number;
  sidebarCollapsed: boolean;
  articleListRatio: number;
  showFeedIcons: boolean;
  background?: boolean;
};

export type Reading = {
  markRead: 'open' | 'manual';
  defaultView: 'split' | 'list' | 'reader';
  showThumbnails: boolean;
  extractionMode: 'manual' | 'smart';
};

export type Cleanup = {
  enabled: boolean;
  maxAgeDays: number;
  maxArticlesPerFeed: number;
  protectUnread: boolean;
  protectStarred: boolean;
  protectLabelled: boolean;
};

export type Bootstrap = {
  folders: Folder[];
  feeds: Feed[];
  labels: Label[];
  sourceTags: SourceTag[];
  settings: {
    appearance: Appearance;
    reading: Reading;
    cleanup: Cleanup;
  };
  stats: {
    feeds: number;
    articles: number;
    unread: number;
    starred: number;
  };
  version: string;
  viewer: { name: string };
};

export type ArticlePage = {
  articles: Article[];
  nextCursor?: string;
};

export type RefreshOperation = {
  id: string;
  scope: string;
  status: 'running' | 'complete';
  total: number;
  completed: number;
  succeeded: number;
  failed: number;
  createdAt: number;
  updatedAt: number;
};
