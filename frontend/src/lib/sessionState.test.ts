import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import {
  loadPersistedScope,
  loadPersistedStatus,
  resolvePersistedScope,
  savePersistedScope,
  savePersistedStatus
} from './sessionState';

function installMemoryStorage() {
  const store = new Map<string, string>();
  const storage = {
    getItem: (key: string) => store.get(key) ?? null,
    setItem: (key: string, value: string) => {
      store.set(key, String(value));
    },
    removeItem: (key: string) => {
      store.delete(key);
    },
    clear: () => {
      store.clear();
    },
    key: (index: number) => [...store.keys()][index] ?? null,
    get length() {
      return store.size;
    }
  };
  vi.stubGlobal('localStorage', storage);
  return storage;
}

beforeEach(() => {
  installMemoryStorage();
});

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('sessionState', () => {
  it('round-trips scope and status', () => {
    savePersistedScope({ kind: 'folder', id: 7, title: 'News' });
    savePersistedStatus('all');
    expect(loadPersistedScope()).toEqual({ kind: 'folder', id: 7, title: 'News' });
    expect(loadPersistedStatus()).toBe('all');
  });

  it('rejects invalid status values', () => {
    localStorage.setItem('voidrss.readerStatus', 'nope');
    expect(loadPersistedStatus()).toBeNull();
  });

  it('resolves missing feeds to All articles', () => {
    const resolved = resolvePersistedScope(
      { kind: 'feed', id: 99, title: 'Gone' },
      { feeds: [], folders: [], labels: [] }
    );
    expect(resolved).toEqual({ kind: 'all', title: 'All articles' });
  });

  it('refreshes titles from the catalog', () => {
    const resolved = resolvePersistedScope(
      { kind: 'feed', id: 1, title: 'Old name' },
      {
        feeds: [{ id: 1, title: 'New name' }],
        folders: [],
        labels: []
      }
    );
    expect(resolved).toEqual({ kind: 'feed', id: 1, title: 'New name' });
  });
});
