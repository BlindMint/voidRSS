import { afterEach, describe, expect, it, vi } from 'vitest';

import { api } from './api';

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('API client', () => {
  it('loads bootstrap data from the versioned API', async () => {
    const payload = {
      folders: [],
      feeds: [],
      labels: [],
      settings: {},
      stats: { feeds: 0, articles: 0, unread: 0, starred: 0 },
      version: 'test',
      viewer: { name: 'local' }
    };
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(JSON.stringify(payload), {
        status: 200,
        headers: { 'Content-Type': 'application/json' }
      })
    );
    vi.stubGlobal('fetch', fetchMock);

    await expect(api.bootstrap()).resolves.toMatchObject({ version: 'test' });
    expect(fetchMock).toHaveBeenCalledWith(
      '/api/v1/bootstrap',
      expect.objectContaining({ credentials: 'same-origin' })
    );
  });

  it('surfaces structured API errors', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(
        new Response(JSON.stringify({ error: { message: 'feed already exists' } }), {
          status: 409,
          headers: { 'Content-Type': 'application/json' }
        })
      )
    );

    await expect(api.createFeed({ url: 'https://example.com/rss' })).rejects.toThrow(
      'feed already exists'
    );
  });

  it('preserves the existing subscription when adding a duplicate', async () => {
    const existingFeed = { id: 7, title: 'News', folderIds: [2] };
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(JSON.stringify({
      error: { message: 'You’re already subscribed to this feed.', existingFeed }
    }), { status: 409 })));

    await expect(api.createFeed({ url: 'https://example.com' })).rejects.toMatchObject({
      message: 'You’re already subscribed to this feed.', existingFeed
    });
  });

  it('starts a scoped refresh operation', async () => {
    const operation = {
      id: 'refresh-one',
      scope: 'folder:7',
      status: 'running',
      total: 4,
      completed: 0,
      succeeded: 0,
      failed: 0,
      createdAt: 1,
      updatedAt: 1
    };
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(JSON.stringify(operation), {
        status: 202,
        headers: { 'Content-Type': 'application/json' }
      })
    );
    vi.stubGlobal('fetch', fetchMock);

    await expect(api.startRefresh({ folderId: 7 })).resolves.toMatchObject({
      id: 'refresh-one',
      total: 4
    });
    expect(fetchMock).toHaveBeenCalledWith(
      '/api/v1/refresh',
      expect.objectContaining({
        method: 'POST',
        body: JSON.stringify({ folderId: 7 })
      })
    );
  });
});
