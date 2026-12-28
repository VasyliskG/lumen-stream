import type { InfiniteData, UseInfiniteQueryResult } from '@tanstack/react-query';
import { useState, type ReactElement } from 'react';
import { ActivityIndicator, FlatList, StyleSheet, View } from 'react-native';
import { hasStatus } from '../api/client.ts';
import { Failure, Loading } from './States.tsx';
import { space, useColors } from './theme.ts';

type Props<Item> = {
  list: UseInfiniteQueryResult<InfiniteData<{ items: Item[] }>>;
  keyOf: (item: Item) => string;
  renderItem: (item: Item) => ReactElement;
  loadingLabel: string;
  empty: ReactElement;
  header?: ReactElement;
  /** For a page without the tabs: the height of the buttons of the system. */
  bottomInset?: number;
};

/** A list that loads by pages: the next one comes when the user gets near the end. */
export function PagedList<Item>(props: Props<Item>) {
  const { list, keyOf, renderItem, loadingLabel, empty, header, bottomInset = 0 } = props;
  const colors = useColors();
  const [isPulled, setPulled] = useState(false);
  const { data, error, isPending, isFetchingNextPage, isFetchNextPageError, hasNextPage } = list;

  // A video that was published meanwhile may move another one to the next page.
  const items = new Map(
    data?.pages.flatMap((page) => page.items).map((item) => [keyOf(item), item]) ?? [],
  );

  async function refresh() {
    setPulled(true);
    await list.refetch();
    setPulled(false);
  }

  function retry() {
    // The server forgets the order of a feed that was open for hours, so it starts anew.
    if (isFetchNextPageError && !hasStatus(error, 400)) void list.fetchNextPage();
    else void list.refetch();
  }

  return (
    <FlatList
      data={[...items]}
      keyExtractor={([key]) => key}
      renderItem={({ item: [, item] }) => renderItem(item)}
      ListHeaderComponent={header}
      ListEmptyComponent={isPending ? <Loading label={loadingLabel} /> : error ? undefined : empty}
      ListFooterComponent={
        <View>
          {error && !list.isRefetching && <Failure error={error} onRetry={retry} />}
          {isFetchingNextPage && <ActivityIndicator color={colors.action} />}
        </View>
      }
      contentContainerStyle={[styles.content, { paddingBottom: space.m + bottomInset }]}
      keyboardShouldPersistTaps="handled"
      refreshing={isPulled}
      onRefresh={() => void refresh()}
      onEndReached={() => {
        // After a failure the user decides when to try again.
        if (hasNextPage && !isFetchingNextPage && !error) void list.fetchNextPage();
      }}
    />
  );
}

const styles = StyleSheet.create({
  content: { gap: space.l, paddingVertical: space.m },
});
