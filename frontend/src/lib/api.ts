import type {
  Article,
  ArticlePage,
  Bootstrap,
  Feed,
  Folder,
  Label,
  RefreshOperation,
  SourceTagFacet,
  WebFeedDefinition,
  WebFeedPreview
} from './types';

export class APIError extends Error {
  constructor(
    message: string,
    public existingFeed?: Feed
  ) {
    super(message);
  }
}

const apiRoot = '/api/v1';

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const headers = new Headers(init?.headers);
  if (init?.body && !(init.body instanceof FormData)) {
    headers.set('Content-Type', 'application/json');
  }
  const response = await fetch(`${apiRoot}${path}`, {
    ...init,
    headers,
    credentials: 'same-origin'
  });
  if (!response.ok) {
    let message = `${response.status} ${response.statusText}`;
    let existingFeed: Feed | undefined;
    try {
      const body = await response.json();
      message = body.error?.message ?? message;
      existingFeed = body.error?.existingFeed;
    } catch {
      // The generic status is still useful when a proxy returns HTML.
    }
    throw new APIError(message, existingFeed);
  }
  if (response.status === 204) {
    return undefined as T;
  }
  return response.json() as Promise<T>;
}

export const api = {
  bootstrap: () => request<Bootstrap>('/bootstrap'),
  articles: (params: URLSearchParams) =>
    request<ArticlePage>(`/articles?${params.toString()}`),
  tagFacets: (params: URLSearchParams) =>
    request<{ tags: SourceTagFacet[] }>(`/tags?${params.toString()}`),
  article: (id: number) => request<Article>(`/articles/${id}`),
  patchArticle: (id: number, patch: Record<string, unknown>) =>
    request<Article>(`/articles/${id}`, {
      method: 'PATCH',
      body: JSON.stringify(patch)
    }),
  extractArticle: (id: number) =>
    request<Article>(`/articles/${id}/extract`, { method: 'POST' }),
  markRead: (scope: { feedId?: number; folderId?: number; before?: number }) =>
    request<{ updated: number }>('/articles/mark-read', {
      method: 'POST',
      body: JSON.stringify(scope)
    }),
  createFeed: (payload: {
    url: string;
    title?: string;
    folderIds?: number[];
    webFeed?: WebFeedDefinition;
  }) =>
    request<Feed & { initialCount: number }>('/feeds', {
      method: 'POST',
      body: JSON.stringify(payload)
    }),
  previewWebFeed: (url: string, webFeed: WebFeedDefinition) =>
    request<WebFeedPreview>('/web-feeds/preview', {
      method: 'POST',
      body: JSON.stringify({ url, webFeed })
    }),
  patchFeed: (
    id: number,
    payload: {
      title: string;
      enabled: boolean;
      hideFromAll: boolean;
      refreshIntervalSeconds: number;
      extractionMode: string;
      folderIds: number[];
      webFeed?: WebFeedDefinition;
    }
  ) =>
    request<Feed>(`/feeds/${id}`, {
      method: 'PATCH',
      body: JSON.stringify(payload)
    }),
  deleteFeed: (id: number) =>
    request<void>(`/feeds/${id}`, { method: 'DELETE' }),
  bulkFeeds: (payload: {
    feedIds: number[];
    action:
      | 'enable'
      | 'disable'
      | 'hide-from-all'
      | 'show-in-all'
      | 'add-folder'
      | 'remove-folder'
      | 'move-folder';
    folderId?: number;
    fromFolderId?: number;
  }) =>
    request<void>('/feeds/bulk', {
      method: 'POST',
      body: JSON.stringify(payload)
    }),
  refreshFeed: (id: number) =>
    request<RefreshOperation>(`/feeds/${id}/refresh`, { method: 'POST' }),
  startRefresh: (scope: { feedId?: number; folderId?: number }) =>
    request<RefreshOperation>('/refresh', {
      method: 'POST',
      body: JSON.stringify(scope)
    }),
  activeRefresh: async () => {
    const response = await fetch(`${apiRoot}/refresh/active`, {
      credentials: 'same-origin'
    });
    if (response.status === 204) return null;
    if (!response.ok)
      throw new Error(`${response.status} ${response.statusText}`);
    return response.json() as Promise<RefreshOperation>;
  },
  refreshProgress: (id: string) =>
    request<RefreshOperation>(`/refresh/${encodeURIComponent(id)}`),
  createFolder: (payload: { name: string; parentId?: number }) =>
    request<Folder>('/folders', {
      method: 'POST',
      body: JSON.stringify(payload)
    }),
  patchFolder: (id: number, payload: { name: string; parentId?: number }) =>
    request<void>(`/folders/${id}`, {
      method: 'PATCH',
      body: JSON.stringify(payload)
    }),
  deleteFolder: (id: number) =>
    request<void>(`/folders/${id}`, { method: 'DELETE' }),
  reorderFolders: (payload: { parentId?: number; folderIds: number[] }) =>
    request<void>('/folders/reorder', {
      method: 'POST',
      body: JSON.stringify(payload)
    }),
  createLabel: (payload: { name: string; color: string }) =>
    request<Label>('/labels', {
      method: 'POST',
      body: JSON.stringify(payload)
    }),
  deleteLabel: (id: number) =>
    request<void>(`/labels/${id}`, { method: 'DELETE' }),
  importOPML: (file: File) => {
    const form = new FormData();
    form.set('opml', file);
    return request<{
      imported: number;
      skipped: number;
      foldersCreated: number;
      membershipsMerged: number;
    }>('/import/opml', { method: 'POST', body: form });
  },
  importArchive: (file: File) => {
    const form = new FormData();
    form.set('archive', file);
    return request<{
      subscriptions: {
        imported: number;
        skipped: number;
        foldersCreated: number;
        membershipsMerged: number;
      };
      webFeedsRestored: number;
      articlesRestored: number;
      articlesCreated: number;
      skipped: number;
    }>('/import/archive', { method: 'POST', body: form });
  },
  putSetting: <T>(group: string, value: T) =>
    request<T>(`/settings/${group}`, {
      method: 'PUT',
      body: JSON.stringify(value)
    }),
  uploadBackground: (file: File) => {
    const form = new FormData();
    form.set('background', file);
    return request<{ url: string }>('/background', {
      method: 'POST',
      body: form
    });
  },
  deleteBackground: () => request<void>('/background', { method: 'DELETE' }),
  cleanupPreview: () =>
    request<{
      enabled: boolean;
      candidateArticles: number;
      estimatedBytes: number;
      oldestCandidateAt?: number;
    }>('/cleanup/preview'),
  runCleanup: () =>
    request<{ deleted: number }>('/cleanup/run', { method: 'POST' })
};
