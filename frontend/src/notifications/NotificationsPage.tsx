import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useEffect } from 'react';
import { Link } from 'react-router';
import { api, unwrap, type Notification } from '../api/client.ts';
import { notificationsQuery, unreadQuery } from '../api/queries.ts';
import { useMessages } from '../i18n/context.ts';
import { labelOf, type Messages } from '../i18n/messages.ts';
import { useVisible } from '../live/useLive.ts';
import { EmptyState } from '../ui/EmptyState.tsx';
import { errorMessage } from '../ui/errorMessage.ts';
import { Icon, type IconName } from '../ui/Icon.tsx';
import { PageHead } from '../ui/PageHead.tsx';
import { reasonText } from '../ui/reasonText.ts';
import { pageTitle } from '../ui/title.ts';
import { from } from '../watch/origin.ts';

/** News of the user. What is on the screen counts as read. */
export function NotificationsPage() {
  const t = useMessages();
  const { data, error, isPending, hasNextPage, isFetchingNextPage, fetchNextPage } =
    useInfiniteQuery(notificationsQuery);
  const items = data?.pages.flatMap((page) => page.items) ?? [];
  useReading(items);

  return (
    <main className="page page-wide">
      <title>{pageTitle(t.notifications.title)}</title>
      <PageHead title={t.notifications.title} />
      {isPending && <p role="status">{t.notifications.loading}</p>}
      <div role="alert">{error && <p className="form-error">{errorMessage(error)(t)}</p>}</div>
      {data && items.length === 0 && <EmptyState icon="bell">{t.notifications.empty}</EmptyState>}
      <ul className="notifications">
        {items.map((item) => (
          <NotificationRow key={item.id} item={item} />
        ))}
      </ul>
      {hasNextPage && (
        <button
          type="button"
          className="button"
          disabled={isFetchingNextPage}
          onClick={() => void fetchNextPage()}
        >
          {t.common.showMore}
        </button>
      )}
    </main>
  );
}

/**
 * Loads news that comes while the page is open and marks everything on it as
 * read. The marks stay in the loaded list, so the user sees what was new.
 */
function useReading(items: Notification[]) {
  const queryClient = useQueryClient();
  const isVisible = useVisible();
  const { data: unread = 0, dataUpdatedAt } = useQuery(unreadQuery);
  const { mutate: markRead } = useMutation({
    mutationFn: (until: string) => unwrap(api.POST('/notifications/read', { body: { until } })),
    onSuccess: () => queryClient.invalidateQueries(unreadQuery),
  });

  useEffect(() => {
    if (unread === 0) return;
    // The first load of the page may be running already.
    void queryClient.invalidateQueries(notificationsQuery, { cancelRefetch: false });
    // The number can stay the same when one is read and another one comes, so the
    // time of the answer counts too.
  }, [queryClient, unread, dataUpdatedAt]);

  // Only the time of the newest one goes to the server, so one that comes in the
  // meantime stays unread.
  const newest = items[0]?.createdAt;
  const hasUnread = items.some((item) => !item.readAt);
  useEffect(() => {
    if (isVisible && hasUnread && newest) markRead(newest);
  }, [isVisible, hasUnread, newest, markRead]);
}

function NotificationRow({ item }: { item: Notification }) {
  const t = useMessages();
  const { kind, payload, readAt, createdAt } = item;
  const page = pageOf(item);
  const text = describe(t, item);
  const { reason } = payload;
  const quote = payload.commentBody ?? payload.postBody;
  const unavailable =
    kind === 'new_post' ? t.notifications.postUnavailable : t.notifications.unavailable;
  const explanation =
    reason &&
    (kind === 'video_failed' ? labelOf(t.studio.failures, reason) : reasonText(t, reason));

  return (
    <li className={`notification${readAt ? '' : ' notification-new'}`}>
      <span className={`notification-icon${isBad(kind) ? ' danger' : ''}`}>
        <Icon name={icons[kind]} />
      </span>
      <div>
        <p className="notification-text">
          {!readAt && <span className="visually-hidden">{t.notifications.isNew} </span>}
          {page ? (
            <Link to={page} state={kind === 'new_video' ? from('subscriptions') : undefined}>
              {text}
            </Link>
          ) : (
            text
          )}
        </p>
        {quote && <p className="notification-quote">{quote}</p>}
        {explanation && <p>{explanation}</p>}
        <p className="notification-facts">
          <time dateTime={createdAt} title={t.format.dateTime(createdAt)}>
            {t.format.ago(createdAt)}
          </time>
          {!page && <span>{unavailable}</span>}
        </p>
      </div>
    </li>
  );
}

const icons: Record<Notification['kind'], IconName> = {
  video_published: 'done',
  video_rejected: 'blocked',
  video_failed: 'warning',
  comment_rejected: 'blocked',
  new_video: 'video',
  new_comment: 'comment',
  comment_reply: 'comment',
  new_post: 'community',
  post_rejected: 'blocked',
  post_failed: 'warning',
  channel_rejected: 'blocked',
  playlist_rejected: 'blocked',
  appeal_approved: 'appeal',
  appeal_rejected: 'appeal',
};

const isBad = (kind: Notification['kind']) => /_(rejected|failed)$/.test(kind);

/** Where the news can be seen or fixed. Nothing if it is not available. */
function pageOf({ kind, payload }: Notification): string | undefined {
  const { videoId, postId, appealAbout, commentId, threadId } = payload;
  if (kind === 'channel_rejected' || appealAbout === 'channel') return '/studio/channel';
  if (kind === 'playlist_rejected' || appealAbout === 'playlist') return '/playlists';
  // A reply is hidden in its thread, so the page has to open it.
  const thread = commentId && threadId ? `?thread=${threadId}&reply=${commentId}` : '';
  if (postId) return `/posts/${postId}${thread}`;
  if (!videoId) return undefined;
  const isAboutFile =
    kind === 'video_failed' || kind === 'video_rejected' || appealAbout === 'video';
  if (isAboutFile) return `/studio/videos/${videoId}`;
  return `/videos/${videoId}${thread}`;
}

function describe(t: Messages, { kind, payload }: Notification): string {
  const { videoTitle: title, channelTitle, commentAuthor } = payload;
  switch (kind) {
    case 'video_published':
      return t.notifications.videoPublished(title);
    case 'video_rejected':
      return t.notifications.videoRejected(title);
    case 'video_failed':
      return t.notifications.videoFailed(title);
    case 'comment_rejected':
      return payload.postId
        ? t.notifications.postCommentRejected
        : t.notifications.commentRejected(title);
    case 'new_video':
      return t.notifications.newVideo(title, channelTitle);
    case 'new_comment':
      return payload.postId
        ? t.notifications.postComment(commentAuthor)
        : t.notifications.newComment(title, commentAuthor);
    case 'comment_reply':
      return payload.postId
        ? t.notifications.postCommentReply(commentAuthor)
        : t.notifications.commentReply(title, commentAuthor);
    case 'new_post':
      return t.notifications.newPost(channelTitle);
    case 'post_rejected':
      return t.notifications.postRejected;
    case 'post_failed':
      return t.notifications.postFailed;
    case 'channel_rejected':
      return t.notifications.channelRejected;
    case 'playlist_rejected':
      return t.notifications.playlistRejected(payload.playlistTitle);
    case 'appeal_approved':
    case 'appeal_rejected': {
      const { appealAbout, playlistTitle, postId } = payload;
      const about =
        appealAbout === 'comment' && postId
          ? t.notifications.appealAbout.postComment
          : t.notifications.appealAbout[appealAbout ?? 'video'](
              appealAbout === 'playlist' ? playlistTitle : title,
            );
      return kind === 'appeal_approved'
        ? t.notifications.appealApproved(about)
        : t.notifications.appealRejected(about);
    }
  }
}
