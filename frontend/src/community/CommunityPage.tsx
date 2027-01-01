import { useInfiniteQuery } from '@tanstack/react-query';
import { Link } from 'react-router';
import { subscriptionPostsQuery } from '../api/queries.ts';
import { useMessages } from '../i18n/context.ts';
import { EmptyState } from '../ui/EmptyState.tsx';
import { PageHead } from '../ui/PageHead.tsx';
import { pageTitle } from '../ui/title.ts';
import { PostList } from './PostList.tsx';

/** Posts of the channels that the user follows. */
export function CommunityPage() {
  const t = useMessages();
  const list = useInfiniteQuery(subscriptionPostsQuery);
  return (
    <main className="page">
      <title>{pageTitle(t.community.title)}</title>
      <PageHead title={t.community.title} />
      <PostList
        list={list}
        empty={
          <EmptyState
            icon="community"
            actions={
              <Link to="/videos" className="button">
                {t.common.goToCatalog}
              </Link>
            }
          >
            {t.community.empty}
          </EmptyState>
        }
      />
    </main>
  );
}
