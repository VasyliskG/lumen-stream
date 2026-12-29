import { useQuery } from '@tanstack/react-query';
import { useRouter } from 'expo-router';
import { FlatList, Pressable, StyleSheet } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { playlistsQuery } from '../../api/queries.ts';
import { useMessages } from '../../i18n/messages.ts';
import { useSession } from '../../session/session.ts';
import { SignInPrompt } from '../../session/SignInPrompt.tsx';
import { Empty, Failure, Loading } from '../../ui/States.tsx';
import { Txt } from '../../ui/Txt.tsx';
import { radius, space, touchSize, useColors } from '../../ui/theme.ts';

export default function PlaylistsScreen() {
  const t = useMessages();
  const colors = useColors();
  const router = useRouter();
  const { bottom } = useSafeAreaInsets();
  const { token } = useSession();
  const { data, error, refetch } = useQuery({ ...playlistsQuery, enabled: token !== null });

  if (!token) return <SignInPrompt text={t.mobile.signInForPlaylists} />;
  if (!data && error) return <Failure error={error} onRetry={() => void refetch()} />;
  if (!data) return <Loading label={t.playlists.loadingAll} />;
  return (
    <FlatList
      data={data}
      keyExtractor={({ id }) => id}
      contentContainerStyle={[styles.list, { paddingBottom: space.m + bottom }]}
      refreshing={false}
      onRefresh={() => void refetch()}
      ListEmptyComponent={<Empty text={t.playlists.none} />}
      renderItem={({ item }) => (
        <Pressable
          accessibilityRole="link"
          onPress={() => router.push(`/playlists/${item.id}`)}
          style={[styles.item, { backgroundColor: colors.screen, borderColor: colors.hairline }]}
        >
          <Txt kind="strong">{item.title}</Txt>
          <Txt kind="small" tone="muted">
            {t.playlists.facts(item.isPublic, item.itemCount)}
          </Txt>
        </Pressable>
      )}
    />
  );
}

const styles = StyleSheet.create({
  list: { padding: space.m, gap: space.s },
  item: {
    minHeight: touchSize,
    padding: space.m,
    borderWidth: 1,
    borderRadius: radius.m,
  },
});
