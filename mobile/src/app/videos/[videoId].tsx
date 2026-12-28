import { useInfiniteQuery, useQuery } from '@tanstack/react-query';
import { useLocalSearchParams, useRouter } from 'expo-router';
import { useState } from 'react';
import { KeyboardAvoidingView, StyleSheet, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { hasStatus, type Video } from '../../api/client.ts';
import { commentsQuery, videoQuery } from '../../api/queries.ts';
import { CommentForm } from '../../comments/CommentForm.tsx';
import { CommentItem } from '../../comments/CommentItem.tsx';
import { useMessages } from '../../i18n/messages.ts';
import { Button } from '../../ui/Button.tsx';
import { PagedList } from '../../ui/PagedList.tsx';
import { Empty, Failure, Loading } from '../../ui/States.tsx';
import { Txt } from '../../ui/Txt.tsx';
import { space, useColors } from '../../ui/theme.ts';
import { LikeButton } from '../../watch/LikeButton.tsx';
import { Player } from '../../watch/Player.tsx';
import { SimilarVideos } from '../../watch/SimilarVideos.tsx';
import { SubscribeButton } from '../../watch/SubscribeButton.tsx';

export default function VideoScreen() {
  const t = useMessages();
  const router = useRouter();
  const { videoId } = useLocalSearchParams<{ videoId: string }>();
  const { data, error, isFetching, isFetchedAfterMount, refetch } = useQuery(videoQuery(videoId));

  // The viewer may have watched further on the site, so the player waits for the new
  // position. Later answers must not stop a video that plays.
  const [isReady, setReady] = useState(false);
  const isNew = data !== undefined && (!isFetching || isFetchedAfterMount);
  if (isNew && !isReady) setReady(true);

  // Also when the video was open and a moderator has hidden it.
  if (hasStatus(error, 404) || hasStatus(error, 400)) {
    return (
      <Empty title={t.mobile.goneTitle} text={t.mobile.goneText}>
        <Button label={t.common.home} onPress={() => router.dismissTo('/')} />
      </Empty>
    );
  }
  if (data && (isReady || isNew)) return <Watch video={data} onProblem={() => void refetch()} />;
  if (error && !isFetching) return <Failure error={error} onRetry={() => void refetch()} />;
  return <Loading label={t.common.loadingVideo} />;
}

function Watch({ video, onProblem }: { video: Video; onProblem: () => void }) {
  const t = useMessages();
  const colors = useColors();
  const { bottom } = useSafeAreaInsets();
  const comments = useInfiniteQuery(commentsQuery(video.id));

  const about = (
    <View style={styles.about}>
      <View style={styles.text}>
        {video.status !== 'published' && <Txt tone="muted">{t.watch.notPublished}</Txt>}
        <Txt kind="title">{video.title}</Txt>
        <Txt tone="muted">
          {[
            t.common.views(video.viewCount),
            video.publishedAt && t.format.ago(video.publishedAt),
            t.common.categoryName(video.category),
          ]
            .filter(Boolean)
            .join(' · ')}
        </Txt>
        <Txt kind="strong">{video.channel.title}</Txt>
        <View style={styles.actions}>
          <SubscribeButton channelId={video.channel.id} />
          <LikeButton video={video} />
        </View>
        {video.description !== '' && <Description text={video.description} />}
        {video.tags.length > 0 && (
          <Txt kind="small" tone="muted">
            {t.common.tags}: {video.tags.join(', ')}
          </Txt>
        )}
      </View>
      <SimilarVideos videoId={video.id} />
      <Txt kind="heading" style={styles.text}>
        {t.social.comments}
      </Txt>
      <CommentForm videoId={video.id} />
    </View>
  );

  return (
    <KeyboardAvoidingView
      behavior="padding"
      // The height of the header above, which this view does not know about.
      keyboardVerticalOffset={100}
      style={[styles.page, { backgroundColor: colors.wall }]}
    >
      <Player video={video} onProblem={onProblem} />
      <PagedList
        list={comments}
        keyOf={({ id }) => id}
        renderItem={(comment) => <CommentItem comment={comment} />}
        loadingLabel={t.social.loadingComments}
        empty={<Empty text={t.social.noComments} />}
        header={about}
        bottomInset={bottom}
      />
    </KeyboardAvoidingView>
  );
}

const foldedLines = 3;
/** A shorter text fits, so it needs no button. */
const longText = 160;

function Description({ text }: { text: string }) {
  const t = useMessages();
  const [isOpen, setOpen] = useState(false);
  const isLong = text.length > longText || text.split('\n').length > foldedLines;
  return (
    <>
      <Txt numberOfLines={isLong && !isOpen ? foldedLines : undefined}>{text}</Txt>
      {isLong && (
        <Button
          isQuiet
          label={isOpen ? t.watch.hideDescription : t.watch.showDescription}
          onPress={() => setOpen(!isOpen)}
        />
      )}
    </>
  );
}

const styles = StyleSheet.create({
  page: { flex: 1 },
  about: { gap: space.l },
  text: { gap: space.s, paddingHorizontal: space.m },
  actions: { flexDirection: 'row', flexWrap: 'wrap', gap: space.s },
});
