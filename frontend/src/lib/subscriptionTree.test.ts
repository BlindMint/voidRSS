import { describe, expect, it } from 'vitest';

import {
  UNFOLDERED_ID,
  buildCollectionRows,
  buildSubscriptionNavRows,
  expandForScope,
  folderBranchMatches
} from './subscriptionTree';

const folders = [
  { id: 1, name: 'News', unread: 3, position: 0 },
  { id: 2, name: 'Tech', parentId: 1, unread: 1, position: 0 },
  { id: 3, name: 'Comics', unread: 0, position: 1 }
];

const feeds = [
  {
    id: 10,
    title: 'Ars Technica',
    url: 'https://arstechnica.com/feed',
    lastError: '',
    folderIds: [1, 2],
    unread: 2,
    consecutiveFailures: 0,
    iconUrl: '',
    enabled: true,
    hideFromAll: false
  },
  {
    id: 11,
    title: 'XKCD',
    url: 'https://xkcd.com/rss.xml',
    lastError: '',
    folderIds: [3],
    unread: 0,
    consecutiveFailures: 0,
    iconUrl: '',
    enabled: true,
    hideFromAll: false
  },
  {
    id: 12,
    title: 'Loose Blog',
    url: 'https://example.com/rss',
    lastError: '',
    folderIds: [],
    unread: 1,
    consecutiveFailures: 0,
    iconUrl: '',
    enabled: true,
    hideFromAll: false
  }
];

describe('buildSubscriptionNavRows', () => {
  it('nests feeds under folders when expanded', () => {
    const rows = buildSubscriptionNavRows(
      folders,
      feeds,
      [1, 2, 3, UNFOLDERED_ID],
      ''
    );
    const types = rows.map((row) =>
      row.type === 'feed'
        ? `feed:${row.feed.title}`
        : `${row.type}:${'name' in row ? row.name : row.type}`
    );
    expect(types).toContain('folder:News');
    expect(types).toContain('feed:Ars Technica');
    expect(types).toContain('folder:Tech');
    expect(types).toContain('unfoldered:unfoldered');
    expect(types).toContain('feed:Loose Blog');
  });

  it('hides nested feeds when folder is collapsed', () => {
    const rows = buildSubscriptionNavRows(folders, feeds, [], '');
    expect(rows.every((row) => row.type !== 'feed')).toBe(true);
    expect(rows.filter((row) => row.type === 'folder')).toHaveLength(2); // News, Comics roots only
  });

  it('filters and auto-expands matching branches', () => {
    const rows = buildSubscriptionNavRows(folders, feeds, [], 'ars');
    expect(
      rows.some(
        (row) => row.type === 'feed' && row.feed.title === 'Ars Technica'
      )
    ).toBe(true);
    expect(
      rows.some((row) => row.type === 'feed' && row.feed.title === 'XKCD')
    ).toBe(false);
  });

  it('shows a multi-folder feed under each expanded parent', () => {
    const rows = buildSubscriptionNavRows(folders, feeds, [1, 2], '');
    const ars = rows.filter((row) => row.type === 'feed' && row.feed.id === 10);
    expect(ars.length).toBeGreaterThanOrEqual(2);
  });
});

describe('buildCollectionRows', () => {
  it('shows only roots until a collection is expanded', () => {
    expect(
      buildCollectionRows(folders, [], '').map((row) => row.folder.name)
    ).toEqual(['News', 'Comics']);
    expect(
      buildCollectionRows(folders, [1], '').map((row) => row.folder.name)
    ).toEqual(['News', 'Tech', 'Comics']);
  });

  it('keeps ancestors and expands paths while searching', () => {
    const rows = buildCollectionRows(folders, [], 'tech');
    expect(rows.map((row) => row.folder.name)).toEqual(['News', 'Tech']);
    expect(rows[0]).toMatchObject({
      depth: 0,
      expanded: true,
      hasChildren: true
    });
    expect(rows[1]).toMatchObject({ depth: 1 });
  });
});

describe('folderBranchMatches', () => {
  it('matches nested feed titles', () => {
    expect(folderBranchMatches(folders, feeds, 1, 'xkcd')).toBe(false);
    expect(folderBranchMatches(folders, feeds, 3, 'xkcd')).toBe(true);
  });
});

describe('expandForScope', () => {
  it('expands ancestors for a folder scope', () => {
    expect(
      expandForScope(folders, feeds, { kind: 'folder', id: 2 }, [])
    ).toEqual(expect.arrayContaining([1, 2]));
  });

  it('expands unfoldered for a loose feed', () => {
    expect(
      expandForScope(folders, feeds, { kind: 'feed', id: 12 }, [])
    ).toContain(UNFOLDERED_ID);
  });

  it('expands unfoldered for its collection scope', () => {
    expect(
      expandForScope(folders, feeds, { kind: 'unfoldered' }, [])
    ).toContain(UNFOLDERED_ID);
  });
});
