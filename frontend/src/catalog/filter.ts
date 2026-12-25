import type { VideoFilter } from '../api/client.ts';

/** The part of the filter that is kept in the address of the catalog. */
export type CatalogFilter = Pick<VideoFilter, 'q' | 'categoryId' | 'tag' | 'sort'>;
type Sort = NonNullable<CatalogFilter['sort']>;

export const sorts: readonly Sort[] = ['relevance', 'newest', 'popular'];

export const isSort = (value: string | null): value is Sort => sorts.some((sort) => sort === value);

/** The best matches come first in a search, the newest videos in other lists. */
const defaultSort = (filter: CatalogFilter): Sort => (filter.q ? 'relevance' : 'newest');

export function readFilter(params: URLSearchParams): CatalogFilter {
  const sort = params.get('sort');
  const filter: CatalogFilter = {
    q: params.get('q')?.trim() || undefined,
    categoryId: Number(params.get('category')) || undefined,
    tag: params.get('tag')?.trim() || undefined,
  };
  const known = isSort(sort) && (sort !== 'relevance' || filter.q);
  filter.sort = known ? sort : defaultSort(filter);
  return filter;
}

export function catalogUrl(filter: CatalogFilter): string {
  const params = new URLSearchParams();
  if (filter.q) params.set('q', filter.q);
  if (filter.categoryId) params.set('category', String(filter.categoryId));
  if (filter.tag) params.set('tag', filter.tag);
  if (filter.sort && filter.sort !== defaultSort(filter)) params.set('sort', filter.sort);
  return params.size > 0 ? `/videos?${params}` : '/videos';
}

/** The catalog used to be the home page, and people have saved its addresses. */
export function movedCatalogUrl(request: Request): string | null {
  const { search, searchParams } = new URL(request.url);
  const isCatalog = ['q', 'category', 'tag', 'sort'].some((name) => searchParams.has(name));
  return isCatalog ? `/videos${search}` : null;
}
