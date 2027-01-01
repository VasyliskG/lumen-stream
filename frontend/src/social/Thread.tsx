import { useInfiniteQuery, useQueryClient } from '@tanstack/react-query';
import { useEffect, useId, useRef, useState } from 'react';
import type { Comment } from '../api/client.ts';
import { repliesQuery, type Subject } from '../api/queries.ts';
import { useMessages } from '../i18n/context.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import { refreshThread } from './commentCache.ts';
import { CommentItem, type Drafts } from './CommentItem.tsx';
import { useSignInRedirect } from './signIn.ts';

type Props = {
  subject: Subject;
  comment: Comment;
  /** The address of the page leads to this thread, or to one reply in it. */
  isLinked?: boolean;
  linkedReplyId?: string;
  drafts: Drafts;
  onDraft: (commentId: string, text: string | undefined) => void;
};

/** A comment of the first level with its replies, which are closed at first. */
export function Thread(props: Props) {
  const { subject, comment, isLinked = false, linkedReplyId, drafts, onDraft } = props;
  const t = useMessages();
  const queryClient = useQueryClient();
  const [isOpen, setOpen] = useState(isLinked);
  // The reply that must be on the page: from the address or just written.
  const [target, setTarget] = useState(linkedReplyId);
  const repliesId = useId();
  const { replyCount, hasOwnHiddenReplies } = comment;
  const hasReplies = replyCount > 0 || hasOwnHiddenReplies;

  async function showReply(created: Comment) {
    await queryClient.invalidateQueries({ queryKey: repliesQuery(subject, comment.id).queryKey });
    setTarget(created.id);
    setOpen(true);
    // Only the number on the button depends on it.
    await refreshThread(queryClient, subject, comment.id).catch(() => undefined);
  }

  return (
    <CommentItem
      subject={subject}
      comment={comment}
      isLinked={isLinked && !linkedReplyId}
      drafts={drafts}
      onDraft={onDraft}
      onReplied={showReply}
    >
      {hasReplies && (
        <div>
          <button
            type="button"
            className="link-button"
            aria-expanded={isOpen}
            aria-controls={isOpen ? repliesId : undefined}
            onClick={() => setOpen(!isOpen)}
          >
            {isOpen
              ? t.social.hideReplies
              : replyCount > 0
                ? t.social.showReplies(replyCount)
                : t.social.showOwnReplies}
          </button>
        </div>
      )}
      {isOpen && (hasReplies || target) && (
        <div id={repliesId} className="replies">
          <Replies
            subject={subject}
            comment={comment}
            target={target}
            linkedReplyId={linkedReplyId}
            drafts={drafts}
            onDraft={onDraft}
            onReplied={showReply}
          />
        </div>
      )}
    </CommentItem>
  );
}

type RepliesProps = Omit<Props, 'isLinked'> & {
  target: string | undefined;
  onReplied: (created: Comment) => Promise<void>;
};

function Replies(props: RepliesProps) {
  const { subject, comment, target, linkedReplyId, drafts, onDraft, onReplied } = props;
  const t = useMessages();
  const { user } = useSignInRedirect();
  const list = useInfiniteQuery(repliesQuery(subject, comment.id));
  const { hasNextPage, isFetching, isError, fetchNextPage } = list;
  const listElement = useRef<HTMLUListElement>(null);

  // A signal from the server brings new replies of others into the cache. They
  // stay behind a button, because they would move the text that the user reads or
  // writes. Undefined shows everything and lasts until the loading ends.
  const [shown, setShown] = useState<ReadonlySet<string>>();
  const [lastTarget, setLastTarget] = useState(target);
  if (target !== lastTarget) {
    setLastTarget(target);
    setShown(undefined);
  }

  const replies = [
    ...new Map(list.data?.pages.flatMap((page) => page.items).map((r) => [r.id, r])).values(),
  ];
  // The reply may be on one of the next pages.
  const isSearching =
    !!target && hasNextPage && !isError && !replies.some(({ id }) => id === target);
  useEffect(() => {
    if (isSearching && !isFetching) void fetchNextPage();
  }, [isSearching, isFetching, fetchNextPage]);
  if (!shown && list.data && !isFetching && !isSearching) {
    setShown(new Set(replies.map(({ id }) => id)));
  }

  const visible = replies.filter(
    ({ id, author }) => !shown || shown.has(id) || author.id === user?.id,
  );
  const newCount = replies.length - visible.length;

  return (
    <>
      {list.isPending && <p role="status">{t.social.loadingReplies}</p>}
      <ul
        ref={listElement}
        className="reply-list"
        tabIndex={-1}
        aria-label={
          comment.isDeleted
            ? t.social.repliesToDeleted
            : t.social.replies(comment.author.displayName)
        }
      >
        {visible.map((reply) => (
          <CommentItem
            key={reply.id}
            subject={subject}
            comment={reply}
            isLinked={reply.id === linkedReplyId}
            drafts={drafts}
            onDraft={onDraft}
            onReplied={onReplied}
          />
        ))}
      </ul>
      <div role="alert">
        {list.error && <p className="form-error">{errorMessage(list.error)(t)}</p>}
      </div>
      <div role="status">
        {(hasNextPage || newCount > 0) && (
          <button
            type="button"
            className="link-button"
            disabled={list.isFetchingNextPage}
            onClick={() => {
              setShown(undefined);
              if (hasNextPage) void fetchNextPage();
              // The button may disappear, so the focus goes to what it has shown.
              listElement.current?.focus({ preventScroll: true });
            }}
          >
            {hasNextPage ? t.social.moreReplies : t.social.newReplies(newCount)}
          </button>
        )}
      </div>
    </>
  );
}
