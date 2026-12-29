import { useQuery } from '@tanstack/react-query';
import { View } from 'react-native';
import { channelQuery, meQuery } from '../api/queries.ts';
import { useMessages } from '../i18n/messages.ts';
import { useSession } from '../session/session.ts';
import { Button } from '../ui/Button.tsx';
import { errorMessage } from '../ui/errorMessage.ts';
import { Txt } from '../ui/Txt.tsx';
import { useSubscription } from './useSubscription.ts';

export function SubscribeButton({ channelId }: { channelId: string }) {
  const t = useMessages();
  const { token } = useSession();
  const { data: user } = useQuery(meQuery);
  const { data: channel } = useQuery({ ...channelQuery(channelId), enabled: token !== null });
  const { setSubscribed, error } = useSubscription(channelId);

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
        onPress={() => setSubscribed(!isSubscribed)}
      />
      {error && (
        <Txt kind="small" tone="error" accessibilityLiveRegion="polite">
          {errorMessage(error)(t)}
        </Txt>
      )}
    </View>
  );
}
