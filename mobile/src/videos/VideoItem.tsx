import { useRouter } from 'expo-router';
import { Pressable, StyleSheet, View } from 'react-native';
import type { VideoCard } from '../api/client.ts';
import { useMessages } from '../i18n/messages.ts';
import { Txt } from '../ui/Txt.tsx';
import { space, useColors } from '../ui/theme.ts';
import { Thumbnail } from './Thumbnail.tsx';

type Props = {
  video: VideoCard;
  progress?: number;
  /** A short remark under the video. */
  note?: string;
};

/** A video in a list. A screen reader reads it as one link. */
export function VideoItem({ video, progress, note }: Props) {
  const t = useMessages();
  const colors = useColors();
  const router = useRouter();
  const { id, title, channel, viewCount, publishedAt, durationMs, isShort } = video;
  const facts = `${t.common.views(viewCount)} · ${t.format.ago(publishedAt)}`;
  const watched =
    progress === undefined ? undefined : `${t.common.watchedPart}: ${t.format.percent(progress)}`;
  const label = [title, channel.title, t.format.duration(durationMs), facts, watched, note];
  return (
    <Pressable
      accessibilityRole="link"
      accessibilityLabel={label.filter(Boolean).join(', ')}
      onPress={() => router.push(isShort ? `/shorts/${id}` : `/videos/${id}`)}
      style={({ pressed }) => [styles.item, pressed && styles.pressed]}
    >
      <Thumbnail video={video} progress={progress} />
      <View>
        <Txt kind="strong">{title}</Txt>
        <Txt kind="small" tone="muted">
          {channel.title}
        </Txt>
        <Txt kind="small" tone="muted">
          {facts}
        </Txt>
        {note && (
          <Txt kind="small" style={{ color: colors.lightLine }}>
            {note}
          </Txt>
        )}
      </View>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  item: { gap: space.s, paddingHorizontal: space.m },
  pressed: { opacity: 0.7 },
});
