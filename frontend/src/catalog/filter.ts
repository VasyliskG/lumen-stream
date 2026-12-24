import type { VideoFilter } from '../api/client.ts';

/** The part of the filter that is kept in the address of the catalog. */
export type CatalogFilter = Pick<VideoFilter, 'q' | 'categoryId' | 'tag' | 'sort'>;
type Sort = NonNullable<CatalogFilter['sort']>;

export const sortLabels: Record<Sort, string> = {
  relevance: 'За відповідністю',
  newest: 'Спочатку нові',
  popular: 'Спочатку популярні',
};

export const isSort = (value: string | null): value is Sort =>
  value !== null && value in sortLabels;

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
  return params.size > 0 ? `/?${params}` : '/';
}
