import { useInfiniteQuery } from '@tanstack/react-query';
import { useIsFocused } from 'expo-router';
import { useEffect, useRef, type ComponentRef } from 'react';
import {
  AccessibilityInfo,
  BackHandler,
  KeyboardAvoidingView,
  Pressable,
  StyleSheet,
  View,
} from 'react-native';
import { commentsQuery } from '../api/queries.ts';
import { CommentForm } from '../comments/CommentForm.tsx';
import { CommentItem } from '../comments/CommentItem.tsx';
import { useMessages } from '../i18n/messages.ts';
import { Button } from '../ui/Button.tsx';
import { PagedList } from '../ui/PagedList.tsx';
import { Empty } from '../ui/States.tsx';
import { Txt } from '../ui/Txt.tsx';
import { radius, space, useColors } from '../ui/theme.ts';

type Props = { videoId: string; bottomInset: number; onClose: () => void };

/** The comments over the lower part of a video, which goes on playing. */
export function CommentsSheet({ videoId, bottomInset, onClose }: Props) {
  const t = useMessages();
  const colors = useColors();
  const isFocused = useIsFocused();
  const comments = useInfiniteQuery(commentsQuery(videoId));
  const sheet = useRef<ComponentRef<typeof View>>(null);

  useEffect(() => {
    if (!isFocused) return;
    const { remove } = BackHandler.addEventListener('hardwareBackPress', () => {
      onClose();
      return true;
    });
    return remove;
  }, [isFocused, onClose]);
  useEffect(() => {
    if (sheet.current) AccessibilityInfo.sendAccessibilityEvent(sheet.current, 'focus');
  }, []);

  return (
    <KeyboardAvoidingView behavior="padding" style={StyleSheet.absoluteFill}>
      {/* A screen reader has the button below. */}
      <Pressable style={styles.rest} importantForAccessibility="no" onPress={onClose} />
      <View testID="comments" style={[styles.sheet, { backgroundColor: colors.wall }]}>
        <View style={styles.head}>
          <View ref={sheet} accessible accessibilityRole="header" style={styles.title}>
            <Txt kind="heading">{t.social.comments}</Txt>
          </View>
          <Button isQuiet label={t.common.close} onPress={onClose} />
        </View>
        <PagedList
          list={comments}
          keyOf={({ id }) => id}
          renderItem={(comment) => <CommentItem comment={comment} />}
          loadingLabel={t.social.loadingComments}
          empty={<Empty text={t.social.noComments} />}
          header={<CommentForm videoId={videoId} />}
          bottomInset={bottomInset}
        />
      </View>
    </KeyboardAvoidingView>
  );
}

const styles = StyleSheet.create({
  rest: { flex: 1 },
  sheet: {
    flex: 2,
    overflow: 'hidden',
    borderTopLeftRadius: radius.l,
    borderTopRightRadius: radius.l,
  },
  head: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: space.s,
    paddingHorizontal: space.m,
    paddingTop: space.s,
  },
  title: { flex: 1 },
});
