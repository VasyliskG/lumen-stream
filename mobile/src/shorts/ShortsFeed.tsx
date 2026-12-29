import { useInfiniteQuery, useQueryClient } from '@tanstack/react-query';
import { useIsFocused, useRouter } from 'expo-router';
import { StatusBar } from 'expo-status-bar';
import { useCallback, useEffect, useState } from 'react';
import { StyleSheet, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { hasStatus } from '../api/client.ts';
import { shortsQuery } from '../api/queries.ts';
import { useMessages } from '../i18n/messages.ts';
import { Button } from '../ui/Button.tsx';
import { Empty, Failure, Loading } from '../ui/States.tsx';
import { overVideo, space, useColors } from '../ui/theme.ts';
import { createReporter } from '../watch/useWatchEvents.ts';
import { OverlayButton } from './OverlayButton.tsx';
import { Reel } from './Reel.tsx';

type Props = {
  /** The video to begin with. */
  start?: string;
  /** For a page without the tabs: the height of the buttons of the system. */
  bottomInset?: number;
  onBack?: () => void;
};

export function ShortsFeed({ start, bottomInset = 0, onBack }: Props) {
  const t = useMessages();
  const colors = useColors();
  const router = useRouter();
  const isFocused = useIsFocused();
  const queryClient = useQueryClient();
  const { top } = useSafeAreaInsets();
  const [reporter] = useState(() => createReporter(queryClient));
  const { queryKey } = shortsQuery(start ?? null);
  const feed = useInfiniteQuery(shortsQuery(start ?? null));
  const { data, error, isPending, hasNextPage, isFetching, fetchNextPage } = feed;

  useEffect(() => {
    if (!isFocused) return;
    reporter.open();
    return () => reporter.close();
  }, [isFocused, reporter]);

  const onNearEnd = useCallback(() => {
    // After a failure the viewer decides when to try again.
    if (hasNextPage && !isFetching && !error) void fetchNextPage();
  }, [hasNextPage, isFetching, error, fetchNextPage]);
  const startAnew = () => void queryClient.resetQueries({ queryKey, exact: true });

  // A video that was published meanwhile may move another one to the next page.
  const shorts = new Map(
    data?.pages.flatMap(({ items }) => items).map((short) => [short.video.id, short]) ?? [],
  );

  const back = onBack && (
    <View style={[styles.back, { top: top + space.s }]}>
      <OverlayButton icon="back" label={t.mobile.shorts.back} onPress={onBack} />
    </View>
  );

  if (shorts.size === 0) {
    const isGone = hasStatus(error, 404) || hasStatus(error, 400);
    return (
      <View style={[styles.state, { backgroundColor: colors.wall, paddingTop: top }]}>
        {back}
        {isPending && !error ? (
          <Loading label={t.mobile.shorts.loading} />
        ) : isGone ? (
          <Empty title={t.mobile.goneTitle} text={t.mobile.goneText}>
            <Button label={t.common.home} onPress={() => router.dismissTo('/')} />
          </Empty>
        ) : error ? (
          <Failure error={error} onRetry={startAnew} />
        ) : (
          <Empty text={t.mobile.shorts.none}>
            <Button label={t.mobile.shorts.refresh} onPress={startAnew} />
          </Empty>
        )}
      </View>
    );
  }

  const footer = error ? (
    <Failure
      error={error}
      // The server forgets the order of a feed that was open for hours, so it starts anew.
      onRetry={() => (hasStatus(error, 400) ? startAnew() : void fetchNextPage())}
    />
  ) : hasNextPage ? (
    <Loading label={t.mobile.shorts.loading} />
  ) : (
    <Empty text={t.mobile.shorts.end}>
      <Button label={t.mobile.shorts.refresh} onPress={startAnew} />
    </Empty>
  );
  return (
    <View style={[styles.page, { backgroundColor: colors.wall }]}>
      {isFocused && <StatusBar style="light" />}
      {back}
      <Reel
        shorts={[...shorts.values()]}
        reporter={reporter}
        bottomInset={bottomInset}
        footer={footer}
        onNearEnd={onNearEnd}
        onRefresh={startAnew}
      />
      <View pointerEvents="none" style={[styles.statusBar, { height: top }]} />
    </View>
  );
}

const styles = StyleSheet.create({
  page: { flex: 1 },
  state: { flex: 1, justifyContent: 'center' },
  back: { position: 'absolute', left: space.s, zIndex: 1 },
  /** The clock of the phone stays readable on a white picture. */
  statusBar: {
    position: 'absolute',
    top: 0,
    left: 0,
    right: 0,
    backgroundColor: overVideo.shade,
  },
});
