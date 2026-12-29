import { useQuery } from '@tanstack/react-query';
import { Image } from 'expo-image';
import { useEffect, useRef, useState } from 'react';
import { AppState, Pressable, Share, StyleSheet, View } from 'react-native';
import type { Short } from '../api/client.ts';
import { meQuery } from '../api/queries.ts';
import { useMessages } from '../i18n/messages.ts';
import { getSession, useSession } from '../session/session.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import { Txt } from '../ui/Txt.tsx';
import { darkColors, overVideo, radius, space } from '../ui/theme.ts';
import { useLike } from '../watch/useLike.ts';
import { useSubscription } from '../watch/useSubscription.ts';
import type { Reporter } from '../watch/useWatchEvents.ts';
import { OverlayButton } from './OverlayButton.tsx';
import { fitOf } from './reel.ts';
import { ShortPlayer } from './ShortPlayer.tsx';

type Props = {
  short: Short;
  size: { width: number; height: number };
  /** The place from the current video: 0 is on the screen, -1 is the one before it. */
  distance: number;
  hasPlayer: boolean;
  reporter: Reporter;
  bottomInset: number;
  /** Buttons in place of the gesture, for a screen reader. */
  onNext?: () => void;
  onPrevious?: () => void;
  onComments: () => void;
};

/** One short video on the whole screen with everything that can be done with it. */
export function ShortSlide(props: Props) {
  const { short, size, distance, reporter, bottomInset, onNext, onPrevious, onComments } = props;
  const { video, description, likeCount, commentCount } = short;
  const t = useMessages();
  const { token } = useSession();
  const { data: user } = useQuery(meQuery);
  const like = useLike(video.id);
  const subscription = useSubscription(video.channel.id);
  const [isOpen, setOpen] = useState(false);
  const [tracker] = useState(() => reporter.trackerFor(video.id));
  const positionRef = useRef(0);

  useEffect(() => {
    if (distance === 0) return;
    tracker.left(distance < 0);
    positionRef.current = 0;
  }, [distance, tracker]);
  useEffect(() => {
    const { remove } = AppState.addEventListener('change', (state) => {
      if (state !== 'active') tracker.flush();
    });
    return remove;
  }, [tracker]);

  const isCurrent = distance === 0;
  const isLiked = token !== null && short.isLiked;
  const isSubscribed = token !== null && short.isSubscribed;
  const isOwn = token !== null && user?.channelId === video.channel.id;
  const error = like.error ?? subscription.error;
  const fit = fitOf(short, size);
  const { thumbnailUrl } = video;

  function share() {
    // The page of the video exists on the site for any video.
    const message = `${getSession().server ?? ''}/videos/${video.id}`;
    // A closed window of the system is not an error for the viewer.
    void Share.share({ message, title: video.title }).catch(() => undefined);
  }

  return (
    <View
      style={[styles.slide, size]}
      // The neighbours are outside of the screen, but a screen reader would still find them.
      importantForAccessibility={isCurrent ? 'auto' : 'no-hide-descendants'}
    >
      {thumbnailUrl && (
        <Image
          source={{ uri: thumbnailUrl, cacheKey: thumbnailUrl.split('?', 1)[0] }}
          style={StyleSheet.absoluteFill}
          contentFit={fit}
          accessible={false}
        />
      )}
      {props.hasPlayer && (
        <ShortPlayer
          short={short}
          fit={fit}
          isCurrent={isCurrent}
          positionRef={positionRef}
          tracker={tracker}
          // Two touches never take a like back.
          onDoubleTap={() => {
            if (!isLiked) like.setLiked(true);
          }}
        />
      )}
      <View
        style={[styles.over, { paddingBottom: space.s + bottomInset }]}
        pointerEvents="box-none"
      >
        <View style={styles.about}>
          <View style={styles.channel}>
            <Txt kind="strong" style={[styles.text, styles.name]} numberOfLines={1}>
              {video.channel.title}
            </Txt>
            {!isOwn && (
              <OverlayButton
                text={isSubscribed ? t.social.subscribed : t.social.subscribe}
                label={isSubscribed ? t.social.subscribed : t.social.subscribe}
                isPressed={isSubscribed}
                onPress={() => subscription.setSubscribed(!isSubscribed)}
              />
            )}
          </View>
          <Txt testID={isCurrent ? 'short-title' : undefined} style={styles.text} numberOfLines={2}>
            {video.title}
          </Txt>
          {description !== '' && (
            <Pressable
              accessibilityRole="button"
              accessibilityLabel={description}
              accessibilityState={{ expanded: isOpen }}
              onPress={() => setOpen(!isOpen)}
            >
              <Txt kind="small" style={styles.text} numberOfLines={isOpen ? 10 : 1}>
                {description}
              </Txt>
            </Pressable>
          )}
          {error && (
            <Txt kind="small" style={styles.text} accessibilityLiveRegion="polite">
              {errorMessage(error)(t)}
            </Txt>
          )}
        </View>
        <View style={styles.actions}>
          <OverlayButton
            icon="like"
            text={t.format.number(likeCount)}
            label={t.social.likes(likeCount)}
            isPressed={isLiked}
            onPress={() => like.setLiked(!isLiked)}
          />
          <OverlayButton
            icon="comments"
            text={t.format.number(commentCount)}
            label={t.mobile.shorts.comments(commentCount)}
            onPress={onComments}
          />
          <OverlayButton icon="share" label={t.mobile.shorts.share} onPress={share} />
          {onPrevious && (
            <OverlayButton icon="up" label={t.mobile.shorts.previous} onPress={onPrevious} />
          )}
          {onNext && <OverlayButton icon="down" label={t.mobile.shorts.next} onPress={onNext} />}
        </View>
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  slide: { overflow: 'hidden', backgroundColor: darkColors.room },
  over: {
    position: 'absolute',
    left: 0,
    right: 0,
    bottom: 0,
    flexDirection: 'row',
    alignItems: 'flex-end',
    gap: space.s,
    paddingHorizontal: space.s,
  },
  about: {
    flex: 1,
    gap: space.xs,
    padding: space.s,
    borderRadius: radius.m,
    backgroundColor: overVideo.shade,
  },
  channel: { flexDirection: 'row', alignItems: 'center', gap: space.s },
  name: { flexShrink: 1 },
  text: { color: overVideo.ink },
  actions: { gap: space.s },
});
