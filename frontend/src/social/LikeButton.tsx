import { useMutation, useQueryClient } from '@tanstack/react-query';
import { api, ApiError, unwrap, type Video } from '../api/client.ts';
import { videoQuery } from '../api/queries.ts';
import { useMessages } from '../i18n/context.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import { Icon } from '../ui/Icon.tsx';
import { useSignInRedirect } from './signIn.ts';

export function LikeButton({ video }: { video: Video }) {
  const t = useMessages();
  const queryClient = useQueryClient();
  const { user, goToSignIn, recover401 } = useSignInRedirect();
  const key = videoQuery(video.id).queryKey;

  const toggle = useMutation({
    mutationFn: (nextLiked: boolean) => {
      const params = { path: { videoId: video.id } };
      return unwrap(
        nextLiked
          ? api.PUT('/videos/{videoId}/like', { params })
          : api.DELETE('/videos/{videoId}/like', { params }),
      );
    },
    onMutate: async (nextLiked) => {
      await queryClient.cancelQueries({ queryKey: key, exact: true });
      const previous = queryClient.getQueryData<Video>(key);
      if (previous) {
        queryClient.setQueryData<Video>(key, {
          ...previous,
          isLiked: nextLiked,
          likeCount: Math.max(0, previous.likeCount + (nextLiked ? 1 : -1)),
        });
      }
      return { previous };
    },
    onError: (error, _nextLiked, context) => {
      if (context?.previous) queryClient.setQueryData(key, context.previous);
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
        aria-label={t.social.likes(video.likeCount)}
        aria-pressed={Boolean(user && video.isLiked)}
        onClick={() => {
          if (!user) return goToSignIn();
          if (!toggle.isPending) toggle.mutate(!video.isLiked);
        }}
      >
        <Icon name="like" />
        {t.format.number(video.likeCount)}
      </button>
      <div role="alert">{failed && <p className="form-error">{errorMessage(failed)(t)}</p>}</div>
    </div>
  );
}
