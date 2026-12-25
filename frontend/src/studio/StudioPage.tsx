import { useInfiniteQuery } from '@tanstack/react-query';
import { Link, useSearchParams } from 'react-router';
import type { StudioVideo } from '../api/client.ts';
import { studioVideosQuery } from '../api/queries.ts';
import { useLive } from '../live/useLive.ts';
import { useMessages } from '../i18n/context.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import { pageTitle } from '../ui/title.ts';
import { isVideoStatus, videoStatuses } from './status.ts';
import { Thumbnail } from '../ui/Thumbnail.tsx';
import { UploadProgress } from './UploadProgress.tsx';
import { VideoStatus } from './VideoStatus.tsx';

/** All videos of the author. */
export function StudioPage() {
  const t = useMessages();
  const [params, setParams] = useSearchParams();
  const wanted = params.get('status');
  const status = isVideoStatus(wanted) ? wanted : undefined;
  const isLive = useLive();
  const { data, error, isPending, hasNextPage, isFetchingNextPage, fetchNextPage } =
    useInfiniteQuery({
      ...studioVideosQuery(status),
      ...(isLive && { refetchInterval: false }),
    });
  const videos = data?.pages.flatMap((page) => page.items) ?? [];

  return (
    <main className="page page-wide">
      <title>{pageTitle(t.studio.myVideos)}</title>
      <div className="page-head">
        <h1>{t.studio.myVideos}</h1>
        <div className="page-actions">
          <Link to="/studio/stats">{t.studio.stats.title}</Link>
          <Link to="/studio/channel">{t.studio.channel}</Link>
          <Link to="/studio/new" className="button">
            {t.studio.addVideo}
          </Link>
        </div>
      </div>

      {(status || videos.length > 0) && (
        <div className="filter">
          <label htmlFor="status">{t.studio.status}</label>
          <select
            id="status"
            value={status ?? ''}
            onChange={({ target }) =>
              setParams(target.value ? { status: target.value } : {}, { replace: true })
            }
          >
            <option value="">{t.studio.allStatuses}</option>
            {videoStatuses.map((value) => (
              <option key={value} value={value}>
                {t.studio.statuses[value]}
              </option>
            ))}
          </select>
        </div>
      )}

      {isPending && <p role="status">{t.studio.loadingList}</p>}
      <div role="alert">{error && <p className="form-error">{errorMessage(error)(t)}</p>}</div>
      {data && videos.length === 0 && (
        <p className="lead">{status ? t.studio.noneWithStatus : t.studio.empty}</p>
      )}
      <ul className="videos">
        {videos.map((video) => (
          <VideoRow key={video.id} video={video} />
        ))}
      </ul>
      {hasNextPage && (
        <button
          type="button"
          className="button"
          disabled={isFetchingNextPage}
          onClick={() => void fetchNextPage()}
        >
          {t.common.showMore}
        </button>
      )}
    </main>
  );
}

function VideoRow({ video }: { video: StudioVideo }) {
  const t = useMessages();
  return (
    <li className="video">
      <Thumbnail video={video} />
      <div className="video-text">
        <h2>
          <Link to={`/studio/videos/${video.id}`}>{video.title}</Link>
        </h2>
        <VideoStatus video={video} />
        <UploadProgress videoId={video.id} />
        <p className="video-date">{t.studio.created(t.format.date(video.createdAt))}</p>
      </div>
    </li>
  );
}
