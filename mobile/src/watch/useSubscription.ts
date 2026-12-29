import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useRouter } from 'expo-router';
import { api, hasStatus, unwrap } from '../api/client.ts';
import { cancelShorts, channelQuery, updateShorts } from '../api/queries.ts';
import { useSession } from '../session/session.ts';

/** Shows the subscription at once, everywhere where the channel is. */
export function useSubscription(channelId: string) {
  const queryClient = useQueryClient();
  const router = useRouter();
  const { token } = useSession();
  const { queryKey } = channelQuery(channelId);

  const { mutate, error, isPending } = useMutation({
    mutationFn: (nextSubscribed: boolean) => {
      const params = { path: { channelId } };
      return unwrap(
        nextSubscribed
          ? api.PUT('/channels/{channelId}/subscription', { params })
          : api.DELETE('/channels/{channelId}/subscription', { params }),
      );
    },
    onMutate: async (nextSubscribed) => {
      await Promise.all([queryClient.cancelQueries({ queryKey }), cancelShorts(queryClient)]);
      show(nextSubscribed);
    },
    onError: (error, nextSubscribed) => {
      if (hasStatus(error, 401)) router.push('/login');
      else show(!nextSubscribed);
    },
  });

  function show(isSubscribed: boolean) {
    queryClient.setQueryData(queryKey, (old) => old && { ...old, isSubscribed });
    updateShorts(queryClient, (short) =>
      short.video.channel.id === channelId ? { ...short, isSubscribed } : short,
    );
  }

  return {
    setSubscribed(isSubscribed: boolean) {
      if (!token) router.push('/login');
      else if (!isPending) mutate(isSubscribed);
    },
    error: hasStatus(error, 401) ? null : error,
  };
}
