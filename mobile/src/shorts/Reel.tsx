import { useIsFocused } from 'expo-router';
import {
  useCallback,
  useDeferredValue,
  useEffect,
  useRef,
  useState,
  type ReactElement,
} from 'react';
import { FlatList, StyleSheet, View } from 'react-native';
import type { Short } from '../api/client.ts';
import { useScreenReader } from '../ui/phone.ts';
import type { Reporter } from '../watch/useWatchEvents.ts';
import { CommentsSheet } from './CommentsSheet.tsx';
import { isSavingData } from './dataSaver.ts';
import { hasPlayer, pageAfter, pageAt } from './reel.ts';
import { ShortSlide } from './ShortSlide.tsx';

/** How many videos before the end of the list the next page is asked for. */
const pageAhead = 5;

type Props = {
  shorts: Short[];
  reporter: Reporter;
  bottomInset: number;
  /** The page after the last video. */
  footer: ReactElement;
  onNearEnd: () => void;
  onRefresh: () => void;
};

/** Short videos one under another, each on a page of its own. */
export function Reel({ shorts, reporter, bottomInset, footer, onNearEnd, onRefresh }: Props) {
  const isFocused = useIsFocused();
  const isRead = useScreenReader();
  const list = useRef<FlatList<Short>>(null);
  const pageHeight = useRef(0);
  const flickedTo = useRef<number>(null);
  const [size, setSize] = useState({ width: 0, height: 0 });
  const [current, setCurrent] = useState(0);
  const settled = useDeferredValue(current);
  const [isSaving, setSaving] = useState(isSavingData);
  const [commentedId, setCommented] = useState<string>();
  const closeComments = useCallback(() => setCommented(undefined), []);
  const { height } = size;

  // One more for the page after the last video.
  const pages = Array.from({ length: shorts.length + 1 }, (_page, index) => index * height);

  const isNearEnd = current >= shorts.length - pageAhead;
  useEffect(() => {
    if (isNearEnd) onNearEnd();
  }, [isNearEnd, onNearEnd]);

  function show(page: number) {
    if (page === current || page > shorts.length) return;
    setCurrent(page);
    // The viewer may have turned the mode on or left a Wi-Fi network meanwhile.
    setSaving(isSavingData());
  }

  /** Without a movement: it would report the pages that it passes. */
  function goTo(page: number) {
    list.current?.scrollToOffset({ offset: page * height, animated: false });
    show(page);
  }

  return (
    <View
      testID="shorts"
      style={styles.reel}
      onLayout={({ nativeEvent: { layout } }) => {
        setSize({ width: layout.width, height: layout.height });
      }}
    >
      {height > 0 && (
        <FlatList
          ref={list}
          testID="shorts-list"
          data={shorts}
          keyExtractor={({ video }) => video.id}
          importantForAccessibility={commentedId ? 'no-hide-descendants' : 'auto'}
          // Any flick leads to the next video and never further. With pagingEnabled a short
          // one would come back, because it needs a half of the screen.
          snapToOffsets={pages}
          disableIntervalMomentum
          showsVerticalScrollIndicator={false}
          getItemLayout={(_data, index) => ({ length: height, offset: height * index, index })}
          initialNumToRender={2}
          // One page before and one after the current one.
          windowSize={3}
          onContentSizeChange={() => {
            // The pages have a new height, and the list would stand between two of them.
            // More pages at the end change the size too, but must not stop a movement.
            if (pageHeight.current !== height) {
              list.current?.scrollToOffset({ offset: current * height, animated: false });
            }
            pageHeight.current = height;
          }}
          scrollEventThrottle={16}
          onScroll={({ nativeEvent }) => {
            const page = pageAt(nativeEvent.contentOffset.y, height);
            console.warn('REEL scroll', Math.round(nativeEvent.contentOffset.y), page, Date.now());
            if (page !== null) show(page);
          }}
          onScrollBeginDrag={() => {
            flickedTo.current = null;
          }}
          onScrollEndDrag={({ nativeEvent: { contentOffset, velocity } }) => {
            const page = pageAfter(contentOffset.y, height, velocity?.y ?? 0);
            console.warn('REEL end-drag', contentOffset.y / height, velocity?.y, page);
            flickedTo.current = Math.min(page, shorts.length);
          }}
          onMomentumScrollEnd={({ nativeEvent }) => {
            // When a phone is late with a frame, the list takes it for the end of the
            // movement and goes back to the nearest page.
            const page = flickedTo.current;
            flickedTo.current = null;
            console.warn('REEL momentum-end', nativeEvent.contentOffset.y / height, page);
            if (page !== null && page !== pageAt(nativeEvent.contentOffset.y, height)) {
              list.current?.scrollToOffset({ offset: page * height, animated: true });
            }
          }}
          refreshing={false}
          onRefresh={onRefresh}
          renderItem={({ item, index }) => (
            <ShortSlide
              short={item}
              size={size}
              distance={index - current}
              // Another page or tab needs the decoders of the phone, too.
              hasPlayer={
                isFocused && hasPlayer({ index, current, settled, isSavingData: isSaving })
              }
              reporter={reporter}
              bottomInset={bottomInset}
              onNext={isRead ? () => goTo(index + 1) : undefined}
              onPrevious={isRead && index > 0 ? () => goTo(index - 1) : undefined}
              onComments={() => setCommented(item.video.id)}
            />
          )}
          ListFooterComponent={<View style={[styles.footer, { height }]}>{footer}</View>}
        />
      )}
      {commentedId && (
        <CommentsSheet
          key={commentedId}
          videoId={commentedId}
          bottomInset={bottomInset}
          onClose={closeComments}
        />
      )}
    </View>
  );
}

const styles = StyleSheet.create({
  reel: { flex: 1 },
  footer: { justifyContent: 'center' },
});
