import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useEffect, useRef, useState, type ReactNode } from 'react';
import { api, ApiError, unwrap, type Comment, type CommentInput } from '../api/client.ts';
import { useMessages } from '../i18n/context.ts';
import { Avatar } from '../ui/Avatar.tsx';
import { errorMessage } from '../ui/errorMessage.ts';
import { TextAreaField } from '../ui/Field.tsx';
import { Form, type FormFailure } from '../ui/Form.tsx';
import { AppealBox } from './AppealBox.tsx';
import { putComment, refreshThread } from './commentCache.ts';
import { commentFailure, readComment, validateComment } from './commentForm.ts';
import { ReportButton } from './ReportButton.tsx';
import { useSignInRedirect } from './signIn.ts';

/** Unfinished replies by the comment they answer. The form is open while there is one. */
export type Drafts = Readonly<Record<string, string | undefined>>;

type Props = {
  videoId: string;
  comment: Comment;
  /** The address of the page leads to this comment. */
  isLinked: boolean;
  drafts: Drafts;
  onDraft: (commentId: string, text: string | undefined) => void;
  onReplied: (created: Comment) => Promise<void>;
  children?: ReactNode;
};

export function CommentItem(props: Props) {
  const { videoId, comment, isLinked, drafts, onDraft, onReplied, children } = props;
  const t = useMessages();
  const queryClient = useQueryClient();
  const { user, goToSignIn, recover401 } = useSignInRedirect();
  const [editing, setEditing] = useState(false);
  // A draft that comes back with its comment must not take the focus.
  const [hasAskedToReply, setAskedToReply] = useState(false);
  const item = useRef<HTMLLIElement>(null);
  const replyButton = useRef<HTMLButtonElement>(null);
  const isOwn = user?.id === comment.author.id;
  const draft = user ? drafts[comment.id] : undefined;

  useEffect(() => {
    if (isLinked) item.current?.focus();
  }, [isLinked]);

  async function save(body: CommentInput): Promise<FormFailure<CommentInput> | undefined> {
    try {
      const updated = await unwrap(
        api.PUT('/comments/{commentId}', { params: { path: { commentId: comment.id } }, body }),
      );
      putComment(queryClient, videoId, comment.id, updated);
      if (comment.threadId) {
        void refreshThread(queryClient, videoId, comment.threadId).catch(() => undefined);
      }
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
    onSuccess: async () => {
      const holdsReplies = comment.replyCount > 0 || comment.hasOwnHiddenReplies;
      if (!holdsReplies) putComment(queryClient, videoId, comment.id, null);
      const threadId = comment.threadId ?? (holdsReplies ? comment.id : undefined);
      if (!threadId) return;
      await refreshThread(queryClient, videoId, threadId).catch(() => {
        // The text must go in any case.
        if (holdsReplies) putComment(queryClient, videoId, comment.id, null);
      });
    },
    onError: (error) => {
      recover401(error);
    },
  });

  function closeReply() {
    onDraft(comment.id, undefined);
    replyButton.current?.focus();
  }

  async function reply({ body }: CommentInput): Promise<FormFailure<CommentInput> | undefined> {
    try {
      const created = await unwrap(
        api.POST('/videos/{videoId}/comments', {
          params: { path: { videoId } },
          body: { body, replyToId: comment.id },
        }),
      );
      await onReplied(created);
      closeReply();
      return undefined;
    } catch (error) {
      if (recover401(error)) return undefined;
      if (error instanceof ApiError && error.status === 404) {
        return { message: (t) => t.social.commentGone };
      }
      return commentFailure(error);
    }
  }

  const removeError =
    remove.error && !(remove.error instanceof ApiError && remove.error.status === 401)
      ? remove.error
      : null;

  if (comment.isDeleted) {
    return (
      <li ref={item} className="comment" tabIndex={isLinked ? -1 : undefined}>
        <span className="avatar comment-deleted-avatar" aria-hidden="true" />
        <p className="comment-deleted">{t.social.commentDeleted}</p>
        {children}
      </li>
    );
  }

  return (
    <li
      ref={item}
      className={`comment${isLinked ? ' comment-linked' : ''}`}
      tabIndex={isLinked ? -1 : undefined}
    >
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
          <p className="comment-body">
            {comment.replyToName && (
              <>
                <span className="comment-answered">{comment.replyToName}</span>{' '}
              </>
            )}
            {comment.body}
          </p>
          <div className="comment-actions">
            {comment.status === 'published' && (
              <button
                ref={replyButton}
                type="button"
                className="link-button"
                aria-label={t.social.replyTo(comment.author.displayName)}
                aria-expanded={draft !== undefined}
                onClick={() => {
                  if (!user) return goToSignIn();
                  setAskedToReply(true);
                  if (draft === undefined) onDraft(comment.id, '');
                }}
              >
                {t.social.reply}
              </button>
            )}
            {isOwn && (
              <>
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
              </>
            )}
            {!isOwn && comment.status === 'published' && (
              <ReportButton
                contentType="comment"
                contentId={comment.id}
                className="link-button"
                fullLabel={t.social.reportComment(comment.author.displayName)}
              />
            )}
          </div>
          {isOwn && comment.status === 'rejected' && (
            <AppealBox contentType="comment" contentId={comment.id} withReason />
          )}
          <div role="alert">
            {removeError && <p className="form-error">{errorMessage(removeError)(t)}</p>}
          </div>
        </>
      )}
      {draft !== undefined && (
        <Form<CommentInput>
          submitLabel={t.social.sendReply}
          read={readComment}
          validate={validateComment}
          onSubmit={reply}
          actions={
            <button type="button" className="link-button" onClick={closeReply}>
              {t.common.cancel}
            </button>
          }
        >
          {(errors) => (
            <TextAreaField
              label={t.social.yourReply(comment.author.displayName)}
              name="body"
              rows={2}
              // The user has just asked for this form.
              // eslint-disable-next-line jsx-a11y-x/no-autofocus
              autoFocus={hasAskedToReply}
              defaultValue={draft}
              onChange={(event) => onDraft(comment.id, event.target.value)}
              error={errors.body}
            />
          )}
        </Form>
      )}
      {children}
    </li>
  );
}
