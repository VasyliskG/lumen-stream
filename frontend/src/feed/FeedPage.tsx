import { useInfiniteQuery } from '@tanstack/react-query';
import { useEffect } from 'react';
import { Link } from 'react-router';
import { ApiError, type FeedItem } from '../api/client.ts';
import { feedQuery } from '../api/queries.ts';
import { catalogUrl } from '../catalog/filter.ts';
import { VideoGrid } from '../catalog/VideoGrid.tsx';
import { useMessages } from '../i18n/context.ts';
import { siteName } from '../ui/title.ts';
import { HomeTabs } from './HomeTabs.tsx';

/** The home page: videos chosen for the user, or the popular ones for a guest. */
export function FeedPage() {
  const t = useMessages();
  const list = useInfiniteQuery({ ...feedQuery, select: toVideos });
  const { data, error, isFetchNextPageError, hasNextPage, refetch } = list;

  // The server forgets the order of a feed that was open for hours.
  const isExpired = isFetchNextPageError && error instanceof ApiError && error.status === 400;
  useEffect(() => {
    if (isExpired) void refetch();
  }, [isExpired, refetch]);

  const toCatalog = (text: string) => <Link to={catalogUrl({})}>{text}</Link>;
  return (
    <main className="page page-catalog">
      <title>{siteName}</title>
      <HomeTabs />
      <h1>{t.catalog.feed}</h1>
      <VideoGrid
        list={list}
        note={({ id }) => {
          const source = data?.sources.get(id);
          return source && t.catalog.sources[source];
        }}
        empty={<p className="lead">{t.catalog.feedEmpty(toCatalog)}</p>}
      />
      {data && data.sources.size > 0 && !hasNextPage && (
        <p className="feed-end">{t.catalog.feedEnd(toCatalog)}</p>
      )}
    </main>
  );
}

type FeedPages = { pages: { items: FeedItem[] }[]; pageParams: unknown[] };

function toVideos({ pages, pageParams }: FeedPages) {
  return {
    pages: pages.map(({ items }) => ({ items: items.map(({ video }) => video) })),
    pageParams,
    sources: new Map(
      pages.flatMap(({ items }) => items.map((item) => [item.video.id, item.source])),
    ),
  };
}
