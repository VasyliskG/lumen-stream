import { useQuery } from '@tanstack/react-query';
import { useLocalSearchParams } from 'expo-router';
import { FlatList, StyleSheet, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { hasStatus } from '../../api/client.ts';
import { playlistQuery } from '../../api/queries.ts';
import { useMessages } from '../../i18n/messages.ts';
import { Empty, Failure, Loading } from '../../ui/States.tsx';
import { Txt } from '../../ui/Txt.tsx';
import { space } from '../../ui/theme.ts';
import { useProgress } from '../../videos/useProgress.ts';
import { VideoItem } from '../../videos/VideoItem.tsx';

export default function PlaylistScreen() {
  const t = useMessages();
  const { playlistId } = useLocalSearchParams<{ playlistId: string }>();
  const { data: playlist, error, refetch } = useQuery(playlistQuery(playlistId));
  const progress = useProgress();
  const { bottom } = useSafeAreaInsets();

  if (hasStatus(error, 404) || hasStatus(error, 400)) return <Empty text={t.mobile.playlistGone} />;
  if (!playlist && error) return <Failure error={error} onRetry={() => void refetch()} />;
  if (!playlist) return <Loading label={t.playlists.loadingOne} />;
  return (
    <FlatList
      data={playlist.videos}
      keyExtractor={({ id }) => id}
      contentContainerStyle={[styles.list, { paddingBottom: space.m + bottom }]}
      ListHeaderComponent={
        <View style={styles.head}>
          <Txt kind="title">{playlist.title}</Txt>
          <Txt tone="muted">{t.playlists.facts(playlist.isPublic, playlist.itemCount)}</Txt>
        </View>
      }
      ListEmptyComponent={<Empty text={t.playlists.empty} />}
      renderItem={({ item }) => <VideoItem video={item} progress={progress.get(item.id)} />}
    />
  );
}

const styles = StyleSheet.create({
  list: { paddingVertical: space.m, gap: space.l },
  head: { paddingHorizontal: space.m, gap: space.xs },
});
