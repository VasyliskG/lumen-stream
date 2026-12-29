import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useRef, useState } from 'react';
import { useSearchParams } from 'react-router';
import { api, unwrap, type CommentInput } from '../api/client.ts';
import { commentsQuery, threadQuery } from '../api/queries.ts';
import { ConfirmEmailNotice } from '../auth/ConfirmEmailNotice.tsx';
import { useMessages } from '../i18n/context.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import { TextAreaField } from '../ui/Field.tsx';
import { Form, type FormFailure } from '../ui/Form.tsx';
import type { Drafts } from './CommentItem.tsx';
import { commentFailure, readComment, validateComment } from './commentForm.ts';
import { useSignInRedirect } from './signIn.ts';
import { Thread } from './Thread.tsx';
import { useComments } from './useComments.ts';

type Props = {
  videoId: string;
  onAdded?: () => void;
};

export function Comments({ videoId, onAdded }: Props) {
  const t = useMessages();
  const { user, goToSignIn, recover401 } = useSignInRedirect();
  const queryClient = useQueryClient();
  const { list, comments, newCount, showNew, isShowing } = useComments(videoId, user?.id);
  const listElement = useRef<HTMLUListElement>(null);
  const [formKey, setFormKey] = useState(0);
  const key = commentsQuery(videoId).queryKey;
  // The drafts of replies live here: a comment can leave the page when new ones
  // come, or its thread can be closed.
  const [drafts, setDrafts] = useState<Drafts>({});
  function setDraft(commentId: string, text: string | undefined) {
    setDrafts((old) => ({ ...old, [commentId]: text }));
  }

  // The thread from a notification may be far down the list, so it stands first.
  const [search] = useSearchParams();
  const linkedId = search.get('thread') ?? '';
  const linkedReplyId = search.get('reply') ?? undefined;
  const { data: linked } = useQuery({
    ...threadQuery(videoId, linkedId),
    enabled: linkedId !== '',
  });
  const others = linked ? comments.filter(({ id }) => id !== linked.id) : comments;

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
      onAdded?.();
      return undefined;
    } catch (error) {
      if (recover401(error)) return undefined;
      return commentFailure(error);
    }
  }

  return (
    <section className="comments" aria-labelledby="comments-heading">
      <h2 id="comments-heading">{t.social.comments}</h2>
      {user?.mustConfirmEmail ? (
        <ConfirmEmailNotice reason={t.account.confirmToComment} />
      ) : user ? (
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
      {list.data && comments.length === 0 && !linked && (
        <p className="comment-empty">{t.social.noComments}</p>
      )}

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
      {linkedId && linked === null && <p role="status">{t.social.commentGone}</p>}
      <ul ref={listElement} className="comment-list" tabIndex={-1}>
        {linked && (
          <Thread
            key={`linked ${linked.id} ${linkedReplyId}`}
            videoId={videoId}
            comment={linked}
            isLinked
            linkedReplyId={linkedReplyId}
            drafts={drafts}
            onDraft={setDraft}
          />
        )}
        {others.map((comment) => (
          <Thread
            key={comment.id}
            videoId={videoId}
            comment={comment}
            drafts={drafts}
            onDraft={setDraft}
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
