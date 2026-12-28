import { useInfiniteQuery } from '@tanstack/react-query';
import { feedQuery } from '../../api/queries.ts';
import { useMessages } from '../../i18n/messages.ts';
import { PagedList } from '../../ui/PagedList.tsx';
import { Empty } from '../../ui/States.tsx';
import { useProgress } from '../../videos/useProgress.ts';
import { VideoItem } from '../../videos/VideoItem.tsx';

/** Videos chosen for the user, or the popular ones for a guest. */
export default function HomeScreen() {
  const t = useMessages();
  const list = useInfiniteQuery(feedQuery);
  const progress = useProgress();
  return (
    <PagedList
      list={list}
      keyOf={({ video }) => video.id}
      renderItem={({ video, source }) => (
        <VideoItem
          video={video}
          progress={progress.get(video.id)}
          note={t.catalog.sources[source]}
        />
      )}
      loadingLabel={t.common.loadingVideos}
      empty={<Empty text={t.mobile.feedEmpty} />}
    />
  );
}
