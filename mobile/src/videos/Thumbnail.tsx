import { Image } from 'expo-image';
import { StyleSheet, View } from 'react-native';
import type { VideoCard } from '../api/client.ts';
import { useMessages } from '../i18n/messages.ts';
import { Icon } from '../ui/Icon.tsx';
import { Txt } from '../ui/Txt.tsx';
import { darkColors, radius, space, useColors } from '../ui/theme.ts';

type Props = {
  video: Pick<VideoCard, 'thumbnailUrl' | 'durationMs'>;
  /** The watched part, from 0 to 1. */
  progress?: number;
};

/** The card around it says the same in words. */
export function Thumbnail({ video, progress }: Props) {
  const t = useMessages();
  const colors = useColors();
  const { thumbnailUrl } = video;
  return (
    <View style={[styles.box, { backgroundColor: colors.raised }]}>
      {thumbnailUrl ? (
        <Image
          // Every answer of the server has a new signature in the link, but the picture is
          // the same, so it is kept under the address without the signature.
          source={{ uri: thumbnailUrl, cacheKey: thumbnailUrl.split('?', 1)[0] }}
          style={StyleSheet.absoluteFill}
          contentFit="cover"
          accessible={false}
        />
      ) : (
        <Icon name="video" color={colors.muted} size={40} />
      )}
      <View style={styles.duration}>
        <Txt kind="small" style={styles.durationText} maxFontSizeMultiplier={1.5}>
          {t.format.duration(video.durationMs)}
        </Txt>
      </View>
      {progress !== undefined && (
        <View style={styles.track}>
          <View style={[styles.watched, { width: `${progress * 100}%` }]} />
        </View>
      )}
    </View>
  );
}

const styles = StyleSheet.create({
  box: {
    aspectRatio: 16 / 9,
    borderRadius: radius.m,
    overflow: 'hidden',
    alignItems: 'center',
    justifyContent: 'center',
  },
  duration: {
    position: 'absolute',
    right: space.s,
    bottom: space.s,
    paddingHorizontal: space.s,
    borderRadius: radius.s,
    backgroundColor: darkColors.room,
  },
  durationText: { color: darkColors.ink },
  track: {
    position: 'absolute',
    left: 0,
    right: 0,
    bottom: 0,
    height: 4,
    backgroundColor: darkColors.room,
  },
  watched: { height: 4, backgroundColor: darkColors.light },
});
