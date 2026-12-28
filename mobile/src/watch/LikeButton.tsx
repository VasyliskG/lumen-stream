import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useRouter } from 'expo-router';
import { View } from 'react-native';
import { api, hasStatus, unwrap, type Video } from '../api/client.ts';
import { videoQuery } from '../api/queries.ts';
import { useMessages } from '../i18n/messages.ts';
import { useSession } from '../session/session.ts';
import { Button } from '../ui/Button.tsx';
import { errorMessage } from '../ui/errorMessage.ts';
import { Txt } from '../ui/Txt.tsx';

export function LikeButton({ video }: { video: Video }) {
  const t = useMessages();
  const queryClient = useQueryClient();
  const router = useRouter();
  const { token } = useSession();
  const { queryKey } = videoQuery(video.id);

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
      await queryClient.cancelQueries({ queryKey });
      show(nextLiked);
    },
    onError: (error, nextLiked) => {
      // After 401 the data of the user is already gone from the cache.
      if (hasStatus(error, 401)) router.push('/login');
      else show(!nextLiked);
    },
  });

  function show(isLiked: boolean) {
    queryClient.setQueryData(queryKey, (old) =>
      old && old.isLiked !== isLiked
        ? { ...old, isLiked, likeCount: Math.max(0, old.likeCount + (isLiked ? 1 : -1)) }
        : old,
    );
  }

  const isLiked = token !== null && video.isLiked;
  return (
    <View>
      <Button
        isQuiet
        icon="like"
        label={t.format.number(video.likeCount)}
        fullLabel={t.social.likes(video.likeCount)}
        isPressed={isLiked}
        onPress={() => {
          if (!token) router.push('/login');
          else if (!toggle.isPending) toggle.mutate(!isLiked);
        }}
      />
      {toggle.error && !hasStatus(toggle.error, 401) && (
        <Txt kind="small" tone="error" accessibilityLiveRegion="polite">
          {errorMessage(toggle.error)(t)}
        </Txt>
      )}
    </View>
  );
}
