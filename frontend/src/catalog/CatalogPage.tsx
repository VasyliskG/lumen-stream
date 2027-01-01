import { useInfiniteQuery, useQuery } from '@tanstack/react-query';
import { Link, useNavigate, useSearchParams } from 'react-router';
import { catalogQuery, categoriesQuery } from '../api/queries.ts';
import { useMessages } from '../i18n/context.ts';
import { EmptyState } from '../ui/EmptyState.tsx';
import { PageHead } from '../ui/PageHead.tsx';
import { pageTitle } from '../ui/title.ts';
import { useCurrentInView } from '../ui/useCurrentInView.ts';
import { from } from '../watch/origin.ts';
import { catalogUrl, isSort, readFilter, sorts, type CatalogFilter } from './filter.ts';
import { VideoGrid } from './VideoGrid.tsx';

/** All published videos. The address keeps the search, the filters and the order. */
export function CatalogPage() {
  const t = useMessages();
  const [params] = useSearchParams();
  const filter = readFilter(params);
  const { data: categories = [] } = useQuery(categoriesQuery);
  const category = categories.find(({ id }) => id === filter.categoryId);
  const list = useInfiniteQuery(catalogQuery(filter));
  const isFiltered = Boolean(filter.q || filter.tag || filter.categoryId);

  const row = useCurrentInView(category?.id);

  const name = filter.q
    ? t.catalog.searchHeading(filter.q)
    : category && t.common.categoryName(category);

  return (
    <main className="page page-catalog">
      <title>{pageTitle(name ?? t.catalog.heading)}</title>
      <PageHead title={name ?? t.catalog.heading} actions={<SortSelect filter={filter} />} />
      <nav ref={row} className="categories" aria-label={t.catalog.categories}>
        <CategoryLink filter={filter} id={undefined} name={t.catalog.allCategories} />
        {categories.map((category) => (
          <CategoryLink
            key={category.id}
            filter={filter}
            id={category.id}
            name={t.common.categoryName(category)}
          />
        ))}
      </nav>
      {filter.tag && (
        <p className="catalog-tag">
          {t.catalog.onlyTag(<strong>{filter.tag}</strong>, (text) => (
            <Link to={catalogUrl({ ...filter, tag: undefined })}>{text}</Link>
          ))}
        </p>
      )}
      <VideoGrid
        list={list}
        origin={filter.q ? from('search', filter.q.slice(0, 200)) : undefined}
        empty={
          <EmptyState icon={isFiltered ? 'search' : 'video'}>
            {isFiltered
              ? t.catalog.nothingFound((text) => <Link to={catalogUrl({})}>{text}</Link>)
              : t.catalog.empty((text) => <Link to="/studio">{text}</Link>)}
          </EmptyState>
        }
      />
    </main>
  );
}

function CategoryLink(props: { filter: CatalogFilter; id: number | undefined; name: string }) {
  const { filter, id, name } = props;
  return (
    <Link
      to={catalogUrl({ ...filter, categoryId: id })}
      aria-current={filter.categoryId === id ? 'page' : undefined}
    >
      {name}
    </Link>
  );
}

function SortSelect({ filter }: { filter: CatalogFilter }) {
  const t = useMessages();
  const navigate = useNavigate();
  const options = sorts.filter((sort) => filter.q || sort !== 'relevance');

  return (
    <div className="filter">
      <label htmlFor="sort">{t.catalog.order}</label>
      <select
        id="sort"
        value={filter.sort}
        onChange={({ target }) => {
          if (!isSort(target.value)) return;
          void navigate(catalogUrl({ ...filter, sort: target.value }), { replace: true });
        }}
      >
        {options.map((sort) => (
          <option key={sort} value={sort}>
            {t.catalog.sorts[sort]}
          </option>
        ))}
      </select>
    </div>
  );
}
