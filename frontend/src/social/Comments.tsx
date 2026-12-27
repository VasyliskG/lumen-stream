import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useRef, useState } from 'react';
import { api, ApiError, unwrap, type Comment, type CommentInput } from '../api/client.ts';
import { commentsQuery } from '../api/queries.ts';
import { useMessages } from '../i18n/context.ts';
import { Avatar } from '../ui/Avatar.tsx';
import { errorMessage } from '../ui/errorMessage.ts';
import { TextAreaField } from '../ui/Field.tsx';
import { Form, type FieldErrors, type FormFailure } from '../ui/Form.tsx';
import { characters, onlyErrors } from '../ui/validate.ts';
import { AppealBox } from './AppealBox.tsx';
import { ReportButton } from './ReportButton.tsx';
import { useSignInRedirect } from './signIn.ts';
import { useComments } from './useComments.ts';

const maxCommentLength = 2000;

export function Comments({ videoId }: { videoId: string }) {
  const t = useMessages();
  const { user, goToSignIn, recover401 } = useSignInRedirect();
  const queryClient = useQueryClient();
  const { list, comments, newCount, showNew, isShowing } = useComments(videoId, user?.id);
  const listElement = useRef<HTMLUListElement>(null);
  const [formKey, setFormKey] = useState(0);
  const key = commentsQuery(videoId).queryKey;

  async function add(body: CommentInput): Promise<FormFailure<CommentInput> | undefined> {
    try {
      const created = await unwrap(
        api.POST('/videos/{videoId}/comments', { params: { path: { videoId } }, body }),
      );
      queryClient.setQueryData(key, (old) => {
        const first = old?.pages[0];
        if (!old || !first) {
          return { pages: [{ items: [created], nextCursor: null }], pageParams: [null] };
        }
        return {
          ...old,
          pages: [
            { ...first, items: [created, ...first.items.filter((c) => c.id !== created.id)] },
            ...old.pages.slice(1),
          ],
        };
      });
      setFormKey((n) => n + 1);
      return undefined;
    } catch (error) {
      if (recover401(error)) return undefined;
      return commentFailure(error);
    }
  }

  return (
    <section className="comments" aria-labelledby="comments-heading">
      <h2 id="comments-heading">{t.social.comments}</h2>
      {user ? (
        <Form<CommentInput>
          key={formKey}
          submitLabel={t.social.send}
          read={readComment}
          validate={validateComment}
          onSubmit={add}
        >
          {(errors) => (
            <TextAreaField label={t.social.yourComment} name="body" rows={3} error={errors.body} />
          )}
        </Form>
      ) : (
        <p>
          <button type="button" className="button" onClick={goToSignIn}>
            {t.social.writeComment}
          </button>
        </p>
      )}

      {list.isPending && <p role="status">{t.social.loadingComments}</p>}
      <div role="alert">
        {list.error && <p className="form-error">{errorMessage(list.error)(t)}</p>}
      </div>
      {list.data && comments.length === 0 && <p className="comment-empty">{t.social.noComments}</p>}

      {user && (
        // Always takes its place, so the list does not move when the button appears.
        <div className="comment-news" role="status">
          {newCount > 0 && (
            <button
              type="button"
              className="toggle"
              disabled={isShowing}
              onClick={() => {
                // The button disappears, so the focus goes to what it has shown.
                void showNew().then(() => listElement.current?.focus());
              }}
            >
              {t.social.showNew(newCount)}
            </button>
          )}
        </div>
      )}
      <ul ref={listElement} className="comment-list" tabIndex={-1}>
        {comments.map((comment) => (
          <CommentItem
            key={comment.id}
            videoId={videoId}
            comment={comment}
            isOwn={user?.id === comment.author.id}
          />
        ))}
      </ul>

      {list.hasNextPage && (
        <button
          type="button"
          className="button"
          disabled={list.isFetchingNextPage}
          onClick={() => void list.fetchNextPage()}
        >
          {t.common.showMore}
        </button>
      )}
    </section>
  );
}

function CommentItem({
  videoId,
  comment,
  isOwn,
}: {
  videoId: string;
  comment: Comment;
  isOwn: boolean;
}) {
  const t = useMessages();
  const queryClient = useQueryClient();
  const { recover401 } = useSignInRedirect();
  const [editing, setEditing] = useState(false);
  const key = commentsQuery(videoId).queryKey;

  async function save(body: CommentInput): Promise<FormFailure<CommentInput> | undefined> {
    try {
      const updated = await unwrap(
        api.PUT('/comments/{commentId}', { params: { path: { commentId: comment.id } }, body }),
      );
      queryClient.setQueryData(key, (old) =>
        old
          ? {
              ...old,
              pages: old.pages.map((page) => ({
                ...page,
                items: page.items.map((item) => (item.id === updated.id ? updated : item)),
              })),
            }
          : old,
      );
      setEditing(false);
      return undefined;
    } catch (error) {
      if (recover401(error)) return undefined;
      return commentFailure(error);
    }
  }

  const remove = useMutation({
    mutationFn: () =>
      unwrap(api.DELETE('/comments/{commentId}', { params: { path: { commentId: comment.id } } })),
    onSuccess: () => {
      queryClient.setQueryData(key, (old) =>
        old
          ? {
              ...old,
              pages: old.pages.map((page) => ({
                ...page,
                items: page.items.filter((item) => item.id !== comment.id),
              })),
            }
          : old,
      );
    },
    onError: (error) => {
      recover401(error);
    },
  });

  const removeError =
    remove.error && !(remove.error instanceof ApiError && remove.error.status === 401)
      ? remove.error
      : null;

  return (
    <li className="comment">
      <Avatar name={comment.author.displayName} />
      <div className="comment-head">
        <span className="comment-author">{comment.author.displayName}</span>
        <time
          className="comment-date"
          dateTime={comment.createdAt}
          title={t.format.dateTime(comment.createdAt)}
        >
          {t.format.ago(comment.createdAt)}
        </time>
        {isOwn && comment.status !== 'published' && (
          <span className={`status status-${comment.status}`}>
            {comment.status === 'rejected' ? t.social.rejected : t.social.inReview}
          </span>
        )}
      </div>

      {editing ? (
        <Form<CommentInput>
          submitLabel={t.common.save}
          read={readComment}
          validate={validateComment}
          onSubmit={save}
          actions={
            <button type="button" className="link-button" onClick={() => setEditing(false)}>
              {t.common.cancel}
            </button>
          }
        >
          {(errors) => (
            <TextAreaField
              label={t.social.editComment}
              name="body"
              rows={3}
              defaultValue={comment.body}
              error={errors.body}
            />
          )}
        </Form>
      ) : (
        <>
          <p className="comment-body">{comment.body}</p>
          {isOwn && (
            <div className="comment-actions">
              <button type="button" className="link-button" onClick={() => setEditing(true)}>
                {t.social.edit}
              </button>
              <button
                type="button"
                className="link-button danger"
                disabled={remove.isPending}
                onClick={() => remove.mutate()}
              >
                {t.common.delete}
              </button>
            </div>
          )}
          {isOwn && comment.status === 'rejected' && (
            <AppealBox contentType="comment" contentId={comment.id} withReason />
          )}
          {!isOwn && comment.status === 'published' && (
            <div className="comment-actions">
              <ReportButton
                contentType="comment"
                contentId={comment.id}
                className="link-button"
                fullLabel={t.social.reportComment(comment.author.displayName)}
              />
            </div>
          )}
          <div role="alert">
            {removeError && <p className="form-error">{errorMessage(removeError)(t)}</p>}
          </div>
        </>
      )}
    </li>
  );
}

function readComment(data: FormData): CommentInput {
  return { body: String(data.get('body') ?? '').trim() };
}

function validateComment({ body }: CommentInput): FieldErrors<CommentInput> {
  return onlyErrors({
    body: !body
      ? (t) => t.social.commentRequired
      : characters(body) > maxCommentLength
        ? (t) => t.social.commentLong(maxCommentLength)
        : undefined,
  });
}

function commentFailure(error: unknown): FormFailure<CommentInput> {
  if (error instanceof ApiError && error.status === 400 && error.fields.body) {
    return { fields: { body: (t) => t.social.commentRefused } };
  }
  return { message: errorMessage(error) };
}
