import { describe, expect, it } from 'vitest';

import { buildVisibleTagFacets } from './tagFacets';

const sample = [
  { id: 1, name: 'Zebra', count: 2 },
  { id: 2, name: 'Alpha', count: 40 },
  { id: 3, name: 'Middle', count: 10 }
];

describe('buildVisibleTagFacets', () => {
  it('sorts by name for alpha mode', () => {
    const result = buildVisibleTagFacets(sample, [], '', 'alpha');
    expect(result.map((t) => t.name)).toEqual(['Alpha', 'Middle', 'Zebra']);
  });

  it('sorts by count descending for count mode', () => {
    const result = buildVisibleTagFacets(sample, [], '', 'count');
    expect(result.map((t) => t.name)).toEqual(['Alpha', 'Middle', 'Zebra']);
    expect(result.map((t) => t.count)).toEqual([40, 10, 2]);
  });

  it('filters by search query before sorting', () => {
    const result = buildVisibleTagFacets(sample, [], 'a', 'count');
    expect(result.map((t) => t.name)).toEqual(['Alpha', 'Zebra']);
  });

  it('keeps selected tags that are missing from facets', () => {
    const result = buildVisibleTagFacets(
      sample,
      [99],
      '',
      'count',
      [{ id: 99, name: 'Selected' }]
    );
    expect(result.some((t) => t.id === 99 && t.name === 'Selected')).toBe(true);
  });
});
