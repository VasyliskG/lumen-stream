import { useMutation, useQueryClient } from '@tanstack/react-query';
import { api, ApiError, unwrap, type Video } from '../api/client.ts';
import { videoQuery, type Subject } from '../api/queries.ts';
import { changePost, stopReadingPost } from '../community/postCache.ts';
import { useMessages } from '../i18n/context.ts';
import { changeShorts } from '../shorts/shortCache.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import { Icon } from '../ui/Icon.tsx';
import { useSignInRedirect } from './signIn.ts';

type Props = { subject: Subject; likeCount: number; isLiked: boolean };

export function LikeButton({ subject, likeCount, isLiked }: Props) {
  const t = useMessages();
  const queryClient = useQueryClient();
  const { user, goToSignIn, recover401 } = useSignInRedirect();
  const { kind, id } = subject;

  /** A video can be on its page and in the feed of short ones, a post also in lists. */
  function show(next: boolean) {
    const change = <T extends Pick<Video, 'likeCount' | 'isLiked'>>(old: T): T =>
      old.isLiked === next
        ? old
        : { ...old, isLiked: next, likeCount: Math.max(0, old.likeCount + (next ? 1 : -1)) };
    if (kind === 'post') {
      changePost(queryClient, id, change);
      return;
    }
    queryClient.setQueryData<Video>(videoQuery(id).queryKey, (old) => old && change(old));
    changeShorts(queryClient, (item) => (item.video.id === id ? change(item) : item));
  }

  const toggle = useMutation({
    mutationFn: (nextLiked: boolean) => sendLike(subject, nextLiked),
    onMutate: async (nextLiked) => {
      if (kind === 'post') await stopReadingPost(queryClient, id);
      else await queryClient.cancelQueries({ queryKey: videoQuery(id).queryKey, exact: true });
      show(nextLiked);
    },
    onError: (error, nextLiked) => {
      show(!nextLiked);
      recover401(error);
    },
  });

  const failed =
    toggle.error && !(toggle.error instanceof ApiError && toggle.error.status === 401)
      ? toggle.error
      : null;

  return (
    <div className="toggle-box">
      <button
        type="button"
        className="toggle"
        aria-label={t.social.likes(likeCount)}
        aria-pressed={Boolean(user && isLiked)}
        onClick={() => {
          if (!user) return goToSignIn();
          if (!toggle.isPending) toggle.mutate(!isLiked);
        }}
      >
        <Icon name="like" />
        {t.format.number(likeCount)}
      </button>
      <div role="alert">{failed && <p className="form-error">{errorMessage(failed)(t)}</p>}</div>
    </div>
  );
}

function sendLike({ kind, id }: Subject, isLiked: boolean) {
  if (kind === 'post') {
    const params = { path: { postId: id } };
    return unwrap(
      isLiked
        ? api.PUT('/posts/{postId}/like', { params })
        : api.DELETE('/posts/{postId}/like', { params }),
    );
  }
  const params = { path: { videoId: id } };
  return unwrap(
    isLiked
      ? api.PUT('/videos/{videoId}/like', { params })
      : api.DELETE('/videos/{videoId}/like', { params }),
  );
}
