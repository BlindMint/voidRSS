/** Lightweight client preferences that are not server settings. */

export type PersistedScope = {
  kind: 'all' | 'starred' | 'feed' | 'folder' | 'unfoldered' | 'label';
  id?: number;
  title: string;
};

const SCOPE_KEY = 'voidrss.readerScope';
const STATUS_KEY = 'voidrss.readerStatus';

const VALID_STATUS = new Set(['unread', 'all', 'read', 'starred', 'archived']);

export function loadPersistedScope(): PersistedScope | null {
  if (typeof localStorage === 'undefined') return null;
  try {
    const raw = localStorage.getItem(SCOPE_KEY);
    if (!raw) return null;
    const parsed = JSON.parse(raw) as Partial<PersistedScope>;
    if (!parsed || typeof parsed !== 'object') return null;
    const kind = parsed.kind;
    if (
      kind !== 'all' &&
      kind !== 'starred' &&
      kind !== 'feed' &&
      kind !== 'folder' &&
      kind !== 'unfoldered' &&
      kind !== 'label'
    ) {
      return null;
    }
    const title = typeof parsed.title === 'string' ? parsed.title : defaultTitle(kind);
    const id =
      typeof parsed.id === 'number' && Number.isFinite(parsed.id) ? parsed.id : undefined;
    if ((kind === 'feed' || kind === 'folder' || kind === 'label') && !id) {
      return null;
    }
    return { kind, id, title };
  } catch {
    return null;
  }
}

export function savePersistedScope(scope: PersistedScope) {
  if (typeof localStorage === 'undefined') return;
  try {
    localStorage.setItem(
      SCOPE_KEY,
      JSON.stringify({
        kind: scope.kind,
        id: scope.id,
        title: scope.title
      })
    );
  } catch {
    // Quota or private mode — ignore.
  }
}

export function loadPersistedStatus(): string | null {
  if (typeof localStorage === 'undefined') return null;
  try {
    const raw = localStorage.getItem(STATUS_KEY);
    if (!raw || !VALID_STATUS.has(raw)) return null;
    return raw;
  } catch {
    return null;
  }
}

export function savePersistedStatus(status: string) {
  if (typeof localStorage === 'undefined') return;
  try {
    if (!VALID_STATUS.has(status)) return;
    localStorage.setItem(STATUS_KEY, status);
  } catch {
    // Quota or private mode — ignore.
  }
}

export type ScopeCatalog = {
  feeds: Array<{ id: number; title: string }>;
  folders: Array<{ id: number; name: string }>;
  labels: Array<{ id: number; name: string }>;
};

/** Rehydrate a saved scope against the current catalog; fall back to All. */
export function resolvePersistedScope(
  saved: PersistedScope | null,
  catalog: ScopeCatalog | null
): PersistedScope {
  if (!saved) {
    return { kind: 'all', title: 'All articles' };
  }
  if (!catalog) {
    return { kind: 'all', title: 'All articles' };
  }
  switch (saved.kind) {
    case 'all':
      return { kind: 'all', title: 'All articles' };
    case 'starred':
      return { kind: 'starred', title: 'Saved' };
    case 'unfoldered':
      return { kind: 'unfoldered', title: 'Unfoldered' };
    case 'feed': {
      const feed = catalog.feeds.find((item) => item.id === saved.id);
      if (!feed) return { kind: 'all', title: 'All articles' };
      return { kind: 'feed', id: feed.id, title: feed.title };
    }
    case 'folder': {
      const folder = catalog.folders.find((item) => item.id === saved.id);
      if (!folder) return { kind: 'all', title: 'All articles' };
      return { kind: 'folder', id: folder.id, title: folder.name };
    }
    case 'label': {
      const label = catalog.labels.find((item) => item.id === saved.id);
      if (!label) return { kind: 'all', title: 'All articles' };
      return { kind: 'label', id: label.id, title: label.name };
    }
    default:
      return { kind: 'all', title: 'All articles' };
  }
}

function defaultTitle(kind: PersistedScope['kind']): string {
  switch (kind) {
    case 'starred':
      return 'Saved';
    case 'unfoldered':
      return 'Unfoldered';
    case 'all':
    default:
      return 'All articles';
  }
}
