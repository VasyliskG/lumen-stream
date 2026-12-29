import { View } from 'react-native';
import type { Video } from '../api/client.ts';
import { useMessages } from '../i18n/messages.ts';
import { useSession } from '../session/session.ts';
import { Button } from '../ui/Button.tsx';
import { errorMessage } from '../ui/errorMessage.ts';
import { Txt } from '../ui/Txt.tsx';
import { useLike } from './useLike.ts';

export function LikeButton({ video }: { video: Video }) {
  const t = useMessages();
  const { token } = useSession();
  const { setLiked, error } = useLike(video.id);
  const isLiked = token !== null && video.isLiked;
  return (
    <View>
      <Button
        isQuiet
        icon="like"
        label={t.format.number(video.likeCount)}
        fullLabel={t.social.likes(video.likeCount)}
        isPressed={isLiked}
        onPress={() => setLiked(!isLiked)}
      />
      {error && (
        <Txt kind="small" tone="error" accessibilityLiveRegion="polite">
          {errorMessage(error)(t)}
        </Txt>
      )}
    </View>
  );
}
