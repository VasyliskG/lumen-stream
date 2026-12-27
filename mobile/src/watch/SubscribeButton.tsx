import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useRouter } from 'expo-router';
import { View } from 'react-native';
import { api, hasStatus, unwrap } from '../api/client.ts';
import { channelQuery, meQuery } from '../api/queries.ts';
import { useMessages } from '../i18n/messages.ts';
import { useSession } from '../session/session.ts';
import { Button } from '../ui/Button.tsx';
import { errorMessage } from '../ui/errorMessage.ts';
import { Txt } from '../ui/Txt.tsx';

export function SubscribeButton({ channelId }: { channelId: string }) {
  const t = useMessages();
  const queryClient = useQueryClient();
  const router = useRouter();
  const { token } = useSession();
  const { data: user } = useQuery(meQuery);
  const { queryKey } = channelQuery(channelId);
  const { data: channel } = useQuery({ ...channelQuery(channelId), enabled: token !== null });

  const toggle = useMutation({
    mutationFn: (nextSubscribed: boolean) => {
      const params = { path: { channelId } };
      return unwrap(
        nextSubscribed
          ? api.PUT('/channels/{channelId}/subscription', { params })
          : api.DELETE('/channels/{channelId}/subscription', { params }),
      );
    },
    onMutate: async (nextSubscribed) => {
      await queryClient.cancelQueries({ queryKey });
      show(nextSubscribed);
    },
    onError: (error, nextSubscribed) => {
      if (hasStatus(error, 401)) router.push('/login');
      else show(!nextSubscribed);
    },
  });

  function show(isSubscribed: boolean) {
    queryClient.setQueryData(queryKey, (old) => old && { ...old, isSubscribed });
  }

  if (token && user?.channelId === channelId) return null;
  const isSubscribed = token !== null && channel?.isSubscribed === true;
  return (
    <View>
      <Button
        isQuiet
        label={isSubscribed ? t.social.subscribed : t.social.subscribe}
        isPressed={isSubscribed}
        // Without the channel it is not known what the press would do.
        isDisabled={token !== null && !channel}
        onPress={() => {
          if (!token) router.push('/login');
          else if (!toggle.isPending) toggle.mutate(!isSubscribed);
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
