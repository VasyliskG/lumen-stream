import { useInfiniteQuery, useQuery, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { api, unwrap, type PostInput } from '../api/client.ts';
import { channelPostsQuery, meQuery } from '../api/queries.ts';
import { ConfirmEmailNotice } from '../auth/ConfirmEmailNotice.tsx';
import { useMessages } from '../i18n/context.ts';
import { EmptyState } from '../ui/EmptyState.tsx';
import { showToast } from '../ui/showToast.ts';
import { refreshPosts } from './postCache.ts';
import { PostForm } from './PostForm.tsx';
import { PostList } from './PostList.tsx';

/** The tab of a channel with its posts. The owner writes new ones here. */
export function ChannelPosts({ channelId, isOwner }: { channelId: string; isOwner: boolean }) {
  const t = useMessages();
  const queryClient = useQueryClient();
  const { data: user } = useQuery(meQuery);
  const list = useInfiniteQuery(channelPostsQuery(channelId));
  const [formKey, setFormKey] = useState(0);

  async function create(body: PostInput) {
    await unwrap(api.POST('/studio/posts', { body }));
    setFormKey((n) => n + 1);
    showToast((t) => t.community.sent);
    void refreshPosts(queryClient);
  }

  return (
    <div className="channel-posts">
      {isOwner &&
        (user?.mustConfirmEmail ? (
          <ConfirmEmailNotice reason={t.community.confirmToPost} />
        ) : (
          <section className="post-new" aria-label={t.community.newPost}>
            <PostForm key={formKey} submitLabel={t.community.publish} onSave={create} />
          </section>
        ))}
      <PostList
        list={list}
        empty={
          <EmptyState icon="community">
            {isOwner ? t.community.emptyOwn : t.community.emptyChannel}
          </EmptyState>
        }
      />
    </div>
  );
}
