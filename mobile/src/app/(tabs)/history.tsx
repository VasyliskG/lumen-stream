import { useInfiniteQuery } from '@tanstack/react-query';
import { historyQuery } from '../../api/queries.ts';
import { useMessages } from '../../i18n/messages.ts';
import { useSession } from '../../session/session.ts';
import { SignInPrompt } from '../../session/SignInPrompt.tsx';
import { PagedList } from '../../ui/PagedList.tsx';
import { Empty } from '../../ui/States.tsx';
import { VideoItem } from '../../videos/VideoItem.tsx';

export default function HistoryScreen() {
  const t = useMessages();
  const { token } = useSession();
  const list = useInfiniteQuery({ ...historyQuery, enabled: token !== null });
  if (!token) return <SignInPrompt text={t.mobile.signInForHistory} />;
  return (
    <PagedList
      list={list}
      keyOf={({ video }) => video.id}
      renderItem={({ video, positionMs, isFinished }) => (
        <VideoItem
          video={video}
          progress={isFinished ? 1 : Math.min(1, positionMs / (video.durationMs || 1))}
          note={
            isFinished ? t.history.finished : t.history.stoppedAt(t.format.duration(positionMs))
          }
        />
      )}
      loadingLabel={t.history.loading}
      empty={<Empty text={t.history.empty} />}
    />
  );
}
