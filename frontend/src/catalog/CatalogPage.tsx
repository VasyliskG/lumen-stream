import { useInfiniteQuery, useQuery } from '@tanstack/react-query';
import { Link, useNavigate, useSearchParams } from 'react-router';
import { catalogQuery, categoriesQuery } from '../api/queries.ts';
import { catalogUrl, isSort, readFilter, sortLabels, type CatalogFilter } from './filter.ts';
import { VideoGrid } from './VideoGrid.tsx';

/** All published videos. The address keeps the search, the filters and the order. */
export function CatalogPage() {
  const [params] = useSearchParams();
  const filter = readFilter(params);
  const { data: categories = [] } = useQuery(categoriesQuery);
  const category = categories.find(({ id }) => id === filter.categoryId);
  const list = useInfiniteQuery(catalogQuery(filter));
  const isFiltered = Boolean(filter.q || filter.tag || filter.categoryId);

  const heading = filter.q ? `Пошук: ${filter.q}` : (category?.name ?? 'Відео');

  return (
    <main className="page page-catalog">
      <title>{heading === 'Відео' ? 'lumen-stream' : `${heading} — lumen-stream`}</title>
      <div className="page-head">
        <h1>{heading}</h1>
        <SortSelect filter={filter} />
      </div>
      <nav className="categories" aria-label="Категорії">
        <CategoryLink filter={filter} id={undefined} name="Усі" />
        {categories.map(({ id, name }) => (
          <CategoryLink key={id} filter={filter} id={id} name={name} />
        ))}
      </nav>
      {filter.tag && (
        <p className="catalog-tag">
          Лише з тегом <strong>{filter.tag}</strong>.{' '}
          <Link to={catalogUrl({ ...filter, tag: undefined })}>Прибрати тег</Link>
        </p>
      )}
      <VideoGrid
        list={list}
        empty={
          isFiltered ? (
            <p className="lead">
              Нічого не знайдено. Спробуйте інші слова або <Link to="/">перегляньте всі відео</Link>
              .
            </p>
          ) : (
            <p className="lead">
              Тут поки немає відео. <Link to="/studio">Додайте перше</Link>.
            </p>
          )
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
  const navigate = useNavigate();
  const options = Object.entries(sortLabels).filter(([sort]) => filter.q || sort !== 'relevance');

  return (
    <div className="filter">
      <label htmlFor="sort">Порядок</label>
      <select
        id="sort"
        value={filter.sort}
        onChange={({ target }) => {
          if (!isSort(target.value)) return;
          void navigate(catalogUrl({ ...filter, sort: target.value }), { replace: true });
        }}
      >
        {options.map(([sort, label]) => (
          <option key={sort} value={sort}>
            {label}
          </option>
        ))}
      </select>
    </div>
  );
}
