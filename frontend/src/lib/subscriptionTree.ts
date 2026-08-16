export type TreeFolder = {
  id: number;
  parentId?: number;
  name: string;
  unread: number;
  position: number;
};

export type TreeFeed = {
  id: number;
  title: string;
  url: string;
  lastError: string;
  folderIds: number[];
  unread: number;
  consecutiveFailures: number;
  iconUrl: string;
  enabled: boolean;
  hideFromAll: boolean;
};

export type NavRow =
  | {
      type: 'folder';
      id: number;
      name: string;
      depth: number;
      unread: number;
      expanded: boolean;
    }
  | {
      type: 'unfoldered';
      depth: number;
      expanded: boolean;
      unread: number;
      feedCount: number;
    }
  | {
      type: 'feed';
      feed: TreeFeed;
      depth: number;
      folderId?: number;
    };

export type CollectionRow = {
  folder: TreeFolder;
  depth: number;
  expanded: boolean;
  hasChildren: boolean;
};

export const UNFOLDERED_ID = -1;

const EXPANDED_STORAGE_KEY = 'voidrss.sidebarExpanded';

export function loadExpandedFolderIDs(): number[] {
  if (typeof localStorage === 'undefined') return [];
  try {
    const raw = localStorage.getItem(EXPANDED_STORAGE_KEY);
    if (!raw) return [];
    const parsed = JSON.parse(raw) as unknown;
    if (!Array.isArray(parsed)) return [];
    return parsed.filter((id): id is number => typeof id === 'number');
  } catch {
    return [];
  }
}

export function saveExpandedFolderIDs(ids: number[]) {
  if (typeof localStorage === 'undefined') return;
  try {
    localStorage.setItem(EXPANDED_STORAGE_KEY, JSON.stringify(ids));
  } catch {
    // Quota or private mode — ignore.
  }
}

export function feedMatchesQuery(feed: TreeFeed, query: string): boolean {
  const q = query.trim().toLowerCase();
  if (!q) return true;
  return (
    feed.title.toLowerCase().includes(q) ||
    feed.url.toLowerCase().includes(q) ||
    feed.lastError.toLowerCase().includes(q)
  );
}

export function folderNameMatches(name: string, query: string): boolean {
  const q = query.trim().toLowerCase();
  if (!q) return true;
  return name.toLowerCase().includes(q);
}

function childFolders(
  folders: TreeFolder[],
  parentId: number | null
): TreeFolder[] {
  return folders
    .filter((folder) =>
      parentId == null ? !folder.parentId : folder.parentId === parentId
    )
    .sort(
      (a, b) =>
        a.position - b.position ||
        a.name.localeCompare(b.name, undefined, { sensitivity: 'base' })
    );
}

/**
 * Builds the folder-only tree used by the Library collection browser. Searching
 * keeps matching ancestors visible and expands their paths automatically.
 */
export function buildCollectionRows(
  folders: TreeFolder[],
  expandedIds: number[],
  query: string
): CollectionRow[] {
  const q = query.trim().toLowerCase();
  const expanded = new Set(expandedIds);
  const rows: CollectionRow[] = [];
  const branchMatches = (folder: TreeFolder): boolean =>
    folder.name.toLowerCase().includes(q) ||
    childFolders(folders, folder.id).some(branchMatches);

  const visit = (folder: TreeFolder, depth: number) => {
    if (q && !branchMatches(folder)) return;
    const children = childFolders(folders, folder.id);
    const expandedNow = Boolean(q) || expanded.has(folder.id);
    rows.push({
      folder,
      depth,
      expanded: expandedNow,
      hasChildren: children.length > 0
    });
    if (!expandedNow) return;
    for (const child of children) visit(child, depth + 1);
  };

  for (const root of childFolders(folders, null)) visit(root, 0);
  return rows;
}

export function feedsInFolder(feeds: TreeFeed[], folderId: number): TreeFeed[] {
  return feeds
    .filter((feed) => feed.folderIds.includes(folderId))
    .sort(
      (a, b) =>
        a.title.localeCompare(b.title, undefined, {
          sensitivity: 'base',
          numeric: true
        }) || a.id - b.id
    );
}

export function unfolderedFeeds(feeds: TreeFeed[]): TreeFeed[] {
  return feeds
    .filter((feed) => feed.folderIds.length === 0)
    .sort(
      (a, b) =>
        a.title.localeCompare(b.title, undefined, {
          sensitivity: 'base',
          numeric: true
        }) || a.id - b.id
    );
}

/** True if this folder or any nested content matches the filter. */
export function folderBranchMatches(
  folders: TreeFolder[],
  feeds: TreeFeed[],
  folderId: number,
  query: string
): boolean {
  const q = query.trim();
  if (!q) return true;
  const folder = folders.find((item) => item.id === folderId);
  if (folder && folderNameMatches(folder.name, q)) return true;
  if (feedsInFolder(feeds, folderId).some((feed) => feedMatchesQuery(feed, q)))
    return true;
  return childFolders(folders, folderId).some((child) =>
    folderBranchMatches(folders, feeds, child.id, q)
  );
}

export function buildSubscriptionNavRows(
  folders: TreeFolder[],
  feeds: TreeFeed[],
  expandedIds: number[],
  query: string
): NavRow[] {
  const q = query.trim();
  const expanded = new Set(expandedIds);
  const rows: NavRow[] = [];

  function isExpanded(folderId: number, autoExpand: boolean): boolean {
    if (q) return autoExpand;
    return expanded.has(folderId);
  }

  function visitFolder(folder: TreeFolder, depth: number) {
    if (q && !folderBranchMatches(folders, feeds, folder.id, q)) return;

    const nameHit = !q || folderNameMatches(folder.name, q);
    const matchingFeeds = feedsInFolder(feeds, folder.id).filter(
      (feed) => nameHit || feedMatchesQuery(feed, q)
    );
    // When the folder name matches, show all its feeds under an expanded branch.
    const feedsToShow =
      nameHit && q ? feedsInFolder(feeds, folder.id) : matchingFeeds;
    const matchingChildren = childFolders(folders, folder.id).filter((child) =>
      folderBranchMatches(folders, feeds, child.id, q)
    );
    const shouldAutoExpand =
      Boolean(q) &&
      (nameHit || feedsToShow.length > 0 || matchingChildren.length > 0);
    const expandedNow = isExpanded(folder.id, shouldAutoExpand);

    rows.push({
      type: 'folder',
      id: folder.id,
      name: folder.name,
      depth,
      unread: folder.unread,
      expanded: expandedNow
    });

    if (!expandedNow) return;

    for (const child of childFolders(folders, folder.id)) {
      visitFolder(child, depth + 1);
    }
    for (const feed of feedsToShow) {
      rows.push({ type: 'feed', feed, depth: depth + 1, folderId: folder.id });
    }
  }

  for (const root of childFolders(folders, null)) {
    visitFolder(root, 0);
  }

  const allLoose = unfolderedFeeds(feeds);
  const loose = allLoose.filter((feed) => feedMatchesQuery(feed, q));
  const unfolderedLabelHit = folderNameMatches('Unfoldered', q);
  if (allLoose.length > 0 && (!q || loose.length > 0 || unfolderedLabelHit)) {
    const feedsToShow = unfolderedLabelHit && q ? allLoose : loose;
    const shouldAutoExpand =
      Boolean(q) && (unfolderedLabelHit || feedsToShow.length > 0);
    const expandedNow = isExpanded(UNFOLDERED_ID, shouldAutoExpand);
    rows.push({
      type: 'unfoldered',
      depth: 0,
      expanded: expandedNow,
      unread: allLoose.reduce((total, feed) => total + feed.unread, 0),
      feedCount: allLoose.length
    });
    if (expandedNow) {
      for (const feed of feedsToShow) {
        rows.push({ type: 'feed', feed, depth: 1 });
      }
    }
  }

  return rows;
}

export function expandFolderAncestors(
  folders: TreeFolder[],
  folderId: number,
  expandedIds: number[]
): number[] {
  const next = new Set(expandedIds);
  let current: number | undefined = folderId;
  let guard = 0;
  while (current != null && guard < 32) {
    next.add(current);
    current = folders.find((folder) => folder.id === current)?.parentId;
    guard += 1;
  }
  return [...next];
}

export function expandForScope(
  folders: TreeFolder[],
  feeds: TreeFeed[],
  scope: { kind: string; id?: number },
  expandedIds: number[]
): number[] {
  if (scope.kind === 'folder' && scope.id) {
    return expandFolderAncestors(folders, scope.id, expandedIds);
  }
  if (scope.kind === 'unfoldered') {
    return expandedIds.includes(UNFOLDERED_ID)
      ? expandedIds
      : [...expandedIds, UNFOLDERED_ID];
  }
  if (scope.kind === 'feed' && scope.id) {
    const feed = feeds.find((item) => item.id === scope.id);
    if (!feed) return expandedIds;
    if (feed.folderIds.length === 0) {
      return expandedIds.includes(UNFOLDERED_ID)
        ? expandedIds
        : [...expandedIds, UNFOLDERED_ID];
    }
    let next = expandedIds;
    for (const folderId of feed.folderIds) {
      next = expandFolderAncestors(folders, folderId, next);
    }
    return next;
  }
  return expandedIds;
}
