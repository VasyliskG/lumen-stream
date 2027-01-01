import { useQuery } from '@tanstack/react-query';
import { useNavigate, useParams } from 'react-router';
import { ApiError } from '../api/client.ts';
import { postQuery } from '../api/queries.ts';
import { useMessages } from '../i18n/context.ts';
import { NotFoundPage } from '../pages/ErrorPage.tsx';
import { Comments } from '../social/Comments.tsx';
import { errorMessage } from '../ui/errorMessage.ts';
import { PageHead } from '../ui/PageHead.tsx';
import { pageTitle } from '../ui/title.ts';
import { PostCard } from './PostCard.tsx';

/** One post with its comments. */
export function PostPage() {
  const t = useMessages();
  const { postId = '' } = useParams();
  const navigate = useNavigate();
  const { data: post, error, isPending } = useQuery(postQuery(postId));

  // A moderator can hide the post while it is open.
  if (error instanceof ApiError && error.status === 404) return <NotFoundPage />;
  const channelPosts = post && `/channels/${post.channel.id}/community`;
  return (
    <main className="page">
      <title>{pageTitle(post ? t.community.postOf(post.channel.title) : t.community.post)}</title>
      <PageHead
        title={t.community.post}
        back={channelPosts ? { to: channelPosts, text: t.community.allPosts } : undefined}
      />
      {isPending && <p role="status">{t.community.loadingOne}</p>}
      <div role="alert">
        {error && !post && <p className="form-error">{errorMessage(error)(t)}</p>}
      </div>
      {post && channelPosts && (
        <>
          <PostCard
            post={post}
            isPage
            onDeleted={() => void navigate(channelPosts, { replace: true })}
          />
          {(!post.check || post.check.isVisible) && (
            <Comments key={post.id} subject={{ kind: 'post', id: post.id }} />
          )}
        </>
      )}
    </main>
  );
}
