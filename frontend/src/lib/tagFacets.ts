export type TagFacetItem = {
  id: number;
  name: string;
  count: number;
};

/** Build the visible tag list for the article-column filter panel. */
export function buildVisibleTagFacets(
  facets: TagFacetItem[],
  selectedIDs: number[],
  query: string,
  sortMode: 'alpha' | 'count',
  fallbackTags: { id: number; name: string }[] = []
): TagFacetItem[] {
  const q = query.trim().toLowerCase();
  let list = facets.slice();
  if (q) {
    list = list.filter((tag) => tag.name.toLowerCase().includes(q));
  }

  const selectedMissing = selectedIDs
    .filter((id) => !list.some((tag) => tag.id === id))
    .map((id) => {
      const fromFacets = facets.find((tag) => tag.id === id);
      const fromBootstrap = fallbackTags.find((tag) => tag.id === id);
      return {
        id,
        name: fromFacets?.name ?? fromBootstrap?.name ?? `Tag ${id}`,
        count: Number(fromFacets?.count ?? 0)
      };
    });

  list = [...list, ...selectedMissing];
  list.sort((a, b) => {
    const countA = Number(a.count) || 0;
    const countB = Number(b.count) || 0;
    if (sortMode === 'count') {
      return countB - countA || a.name.localeCompare(b.name, undefined, { sensitivity: 'base' });
    }
    return a.name.localeCompare(b.name, undefined, { sensitivity: 'base' });
  });
  return list;
}
