import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useRouter } from 'expo-router';
import { api, hasStatus, unwrap } from '../api/client.ts';
import { cancelShorts, updateShorts, videoQuery } from '../api/queries.ts';
import { useSession } from '../session/session.ts';

type Likes = { isLiked: boolean; likeCount: number };

const withLike = <Item extends Likes>(item: Item, isLiked: boolean): Item =>
  item.isLiked === isLiked
    ? item
    : { ...item, isLiked, likeCount: Math.max(0, item.likeCount + (isLiked ? 1 : -1)) };

/** Shows the like at once, on the page of the video and in the feed of short videos. */
export function useLike(videoId: string) {
  const queryClient = useQueryClient();
  const router = useRouter();
  const { token } = useSession();
  const { queryKey } = videoQuery(videoId);

  const { mutate, error, isPending } = useMutation({
    mutationFn: (nextLiked: boolean) => {
      const params = { path: { videoId } };
      return unwrap(
        nextLiked
          ? api.PUT('/videos/{videoId}/like', { params })
          : api.DELETE('/videos/{videoId}/like', { params }),
      );
    },
    onMutate: async (nextLiked) => {
      await Promise.all([queryClient.cancelQueries({ queryKey }), cancelShorts(queryClient)]);
      show(nextLiked);
    },
    onError: (error, nextLiked) => {
      // After 401 the data of the user is already gone from the cache.
      if (hasStatus(error, 401)) router.push('/login');
      else show(!nextLiked);
    },
  });

  function show(isLiked: boolean) {
    queryClient.setQueryData(queryKey, (old) => old && withLike(old, isLiked));
    updateShorts(queryClient, (short) =>
      short.video.id === videoId ? withLike(short, isLiked) : short,
    );
  }

  return {
    setLiked(isLiked: boolean) {
      if (!token) router.push('/login');
      else if (!isPending) mutate(isLiked);
    },
    error: hasStatus(error, 401) ? null : error,
  };
}
