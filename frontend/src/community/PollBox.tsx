import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useRef } from 'react';
import { api, ApiError, unwrap, type Poll } from '../api/client.ts';
import { useMessages } from '../i18n/context.ts';
import { useSignInRedirect } from '../social/signIn.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import { changePost, refreshPosts, stopReadingPost } from './postCache.ts';

type Props = { postId: string; poll: Poll; canVote: boolean };

/** A poll. The results come from the server only after the vote. */
export function PollBox({ postId, poll, canVote }: Props) {
  const t = useMessages();
  const queryClient = useQueryClient();
  const { user, goToSignIn, recover401 } = useSignInRedirect();
  const { options, voteCount, ownOption } = poll;
  const list = useRef<HTMLUListElement>(null);
  const hasResults = options.every(({ votes }) => votes !== null);

  const vote = useMutation({
    mutationFn: (option: number) =>
      unwrap(api.PUT('/posts/{postId}/vote', { params: { path: { postId } }, body: { option } })),
    onMutate: () => stopReadingPost(queryClient, postId),
    onSuccess: (next) => {
      changePost(queryClient, postId, (old) => ({ ...old, poll: next }));
      // The buttons are gone, so the focus goes to the results.
      list.current?.focus();
    },
    onError: (error) => {
      if (recover401(error)) return;
      // Voted in another tab, or the post is hidden now.
      void refreshPosts(queryClient, postId);
    },
  });
  const failed =
    vote.error && !(vote.error instanceof ApiError && [401, 409].includes(vote.error.status))
      ? vote.error
      : null;

  return (
    <div className="poll">
      <ul ref={list} tabIndex={-1} aria-label={t.community.poll}>
        {options.map(({ text, votes }, i) => {
          const share = votes !== null && voteCount > 0 ? votes / voteCount : 0;
          return (
            <li key={text}>
              {hasResults || !canVote ? (
                <div className={`poll-option${i === ownOption ? ' poll-own' : ''}`}>
                  <span className="poll-text">
                    {text}
                    {i === ownOption && (
                      <span className="visually-hidden"> ({t.community.ownVote})</span>
                    )}
                  </span>
                  {hasResults && (
                    <>
                      <span>{t.format.percent(share)}</span>
                      <meter value={share} aria-label={t.community.votes(votes ?? 0)} />
                    </>
                  )}
                </div>
              ) : (
                <button
                  type="button"
                  className="poll-option"
                  aria-disabled={vote.isPending}
                  onClick={() => {
                    if (!user) return goToSignIn();
                    if (!vote.isPending) vote.mutate(i);
                  }}
                >
                  {text}
                </button>
              )}
            </li>
          );
        })}
      </ul>
      <p className="post-facts" role="status">
        <span>{t.community.votes(voteCount)}</span>
        {canVote && !hasResults && <span>{t.community.voteHint}</span>}
      </p>
      <div role="alert">{failed && <p className="form-error">{errorMessage(failed)(t)}</p>}</div>
    </div>
  );
}
