import { useQuery } from '@tanstack/react-query';
import { ScrollView, StyleSheet, useWindowDimensions, View } from 'react-native';
import { similarVideosQuery } from '../api/queries.ts';
import { useMessages } from '../i18n/messages.ts';
import { Txt } from '../ui/Txt.tsx';
import { space } from '../ui/theme.ts';
import { VideoItem } from '../videos/VideoItem.tsx';

export function SimilarVideos({ videoId }: { videoId: string }) {
  const t = useMessages();
  const { width } = useWindowDimensions();
  const { data: videos, isPending } = useQuery(similarVideosQuery(videoId));
  if (isPending || videos?.length === 0) return null;
  return (
    <View style={styles.section}>
      <Txt kind="heading" style={styles.text}>
        {t.watch.similar}
      </Txt>
      {!videos && (
        <Txt tone="muted" style={styles.text}>
          {t.watch.similarFailed}
        </Txt>
      )}
      <ScrollView horizontal showsHorizontalScrollIndicator={false}>
        {videos?.map((video) => (
          // A part of the next one tells that the row can be moved.
          <View key={video.id} style={{ width: width * 0.7 }}>
            <VideoItem video={video} />
          </View>
        ))}
      </ScrollView>
    </View>
  );
}

const styles = StyleSheet.create({
  section: { gap: space.s },
  text: { paddingHorizontal: space.m },
});
