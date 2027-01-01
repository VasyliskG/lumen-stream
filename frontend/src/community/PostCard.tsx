import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useId, useRef, useState } from 'react';
import { Link } from 'react-router';
import { api, ApiError, unwrap, type Post, type PostInput } from '../api/client.ts';
import { useMessages } from '../i18n/context.ts';
import { AppealBox } from '../social/AppealBox.tsx';
import { LikeButton } from '../social/LikeButton.tsx';
import { ReportButton } from '../social/ReportButton.tsx';
import { useSignInRedirect } from '../social/signIn.ts';
import { Avatar } from '../ui/Avatar.tsx';
import { ConfirmButton } from '../ui/ConfirmButton.tsx';
import { errorMessage } from '../ui/errorMessage.ts';
import { Icon } from '../ui/Icon.tsx';
import { showToast } from '../ui/showToast.ts';
import { Status } from '../ui/Status.tsx';
import { Thumbnail } from '../ui/Thumbnail.tsx';
import { PollBox } from './PollBox.tsx';
import { changePost, refreshPosts } from './postCache.ts';
import { PostForm } from './PostForm.tsx';
import { PostImages } from './PostImages.tsx';

type Props = {
  post: Post;
  /** The comments are on the same page, so there is no link to them. */
  isPage?: boolean;
  onDeleted?: () => void;
};

export function PostCard({ post, isPage = false, onDeleted }: Props) {
  const t = useMessages();
  const queryClient = useQueryClient();
  const { user } = useSignInRedirect();
  const [editing, setEditing] = useState(false);
  const card = useRef<HTMLElement>(null);
  const titleId = useId();
  const { id, channel, check, publishedAt } = post;
  const isOwner = user?.channelId === channel.id;
  const isVisible = !check || check.isVisible;
  const address = `/posts/${id}`;
  const time = publishedAt ?? post.createdAt;

  function closeForm() {
    setEditing(false);
    // The button of the form is gone, so the focus goes to what has replaced it.
    card.current?.focus();
  }

  async function save(body: PostInput) {
    const updated = await unwrap(
      api.PUT('/studio/posts/{postId}', { params: { path: { postId: id } }, body }),
    );
    changePost(queryClient, id, () => updated);
    showToast((t) => t.community.sent);
    closeForm();
  }

  return (
    <article ref={card} className="post" aria-labelledby={titleId} tabIndex={-1}>
      <header className="post-head">
        <Avatar name={channel.title} />
        <div>
          <h2 id={titleId}>
            <Link to={`/channels/${channel.id}`}>{channel.title}</Link>
          </h2>
          <p className="post-facts">
            <Link to={address}>
              <time dateTime={time} title={t.format.dateTime(time)}>
                {t.format.ago(time)}
              </time>
            </Link>
            {post.isEdited && <span>{t.community.edited}</span>}
            {post.isPinned && (
              <span className="post-pinned">
                <Icon name="pin" />
                {t.community.pinned}
              </span>
            )}
          </p>
        </div>
      </header>

      {isOwner && check && check.status !== 'published' && <CheckState post={post} />}

      {editing ? (
        <PostForm
          post={post}
          submitLabel={t.common.saveChanges}
          onSave={save}
          onCancel={closeForm}
        />
      ) : (
        <>
          <p className="post-body">{post.body}</p>
          <PostImages images={post.images} />
          {post.video && (
            <div className="post-video">
              <Thumbnail video={post.video} />
              <Link to={`/videos/${post.video.id}`}>{post.video.title}</Link>
            </div>
          )}
          {post.poll && <PollBox postId={id} poll={post.poll} canVote={isVisible && !isOwner} />}
        </>
      )}

      {isVisible && (
        <div className="post-actions">
          <LikeButton
            subject={{ kind: 'post', id }}
            likeCount={post.likeCount}
            isLiked={post.isLiked}
          />
          {!isPage && (
            <Link
              to={address}
              className="toggle"
              aria-label={t.community.comments(post.commentCount)}
            >
              <Icon name="comment" />
              {t.format.number(post.commentCount)}
            </Link>
          )}
          {!isOwner && (
            <ReportButton
              contentType="post"
              contentId={id}
              className="toggle"
              fullLabel={t.community.report(channel.title)}
            />
          )}
        </div>
      )}
      {isOwner && !editing && (
        <OwnerActions post={post} onEdit={() => setEditing(true)} onDeleted={onDeleted} />
      )}
    </article>
  );
}

/** Tells the author what happens to the newest version. */
function CheckState({ post: { id, check } }: { post: Post }) {
  const t = useMessages();
  if (!check) return null;
  return (
    <div className="name-status">
      <Status status={check.status}>{t.community.statuses[check.status]}</Status>
      {check.status === 'failed' && <p className="status-reason">{t.community.failed}</p>}
      {check.isVisible && <p className="status-reason">{t.community.oldShown}</p>}
      {check.status === 'rejected' && <AppealBox contentType="post" contentId={id} withReason />}
    </div>
  );
}

type ActionsProps = { post: Post; onEdit: () => void; onDeleted?: () => void };

function OwnerActions({ post, onEdit, onDeleted }: ActionsProps) {
  const t = useMessages();
  const queryClient = useQueryClient();
  const { recover401 } = useSignInRedirect();
  const params = { path: { postId: post.id } };
  const pin = useMutation({
    mutationFn: (isPinned: boolean) =>
      unwrap(
        isPinned
          ? api.PUT('/studio/posts/{postId}/pin', { params })
          : api.DELETE('/studio/posts/{postId}/pin', { params }),
      ),
    onError: (error) => {
      recover401(error);
    },
    // Another post may have lost its pin.
    onSettled: () => refreshPosts(queryClient, post.id),
  });
  const pinError =
    pin.error && !(pin.error instanceof ApiError && pin.error.status === 401) ? pin.error : null;

  async function remove() {
    try {
      await unwrap(api.DELETE('/studio/posts/{postId}', { params }));
    } catch (error) {
      if (recover401(error)) return null;
      // Deleted in another tab, so the work is done.
      if (!(error instanceof ApiError && error.status === 404)) return errorMessage(error);
    }
    return undefined;
  }

  return (
    <div className="post-owner">
      <button type="button" className="link-button" onClick={onEdit}>
        {t.social.edit}
      </button>
      {post.publishedAt && post.check?.isVisible && (
        <button
          type="button"
          className="link-button"
          aria-disabled={pin.isPending}
          onClick={() => {
            if (!pin.isPending) pin.mutate(!post.isPinned);
          }}
        >
          {post.isPinned ? t.community.unpin : t.community.pin}
        </button>
      )}
      <ConfirmButton
        label={t.common.delete}
        question={t.community.deleteQuestion}
        text={t.community.deleteText}
        isDanger
        onConfirm={remove}
        onDone={() => {
          onDeleted?.();
          changePost(queryClient, post.id, () => null);
          void refreshPosts(queryClient);
        }}
      />
      <div role="alert">
        {pinError && <p className="form-error">{errorMessage(pinError)(t)}</p>}
      </div>
    </div>
  );
}
