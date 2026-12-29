import { useInfiniteQuery } from '@tanstack/react-query';
import { Link, useSearchParams } from 'react-router';
import type { StudioVideo } from '../api/client.ts';
import { studioVideosQuery } from '../api/queries.ts';
import { useLive } from '../live/useLive.ts';
import { useMessages } from '../i18n/context.ts';
import { shortUrl } from '../shorts/shortUrl.ts';
import { AppealBox } from '../social/AppealBox.tsx';
import { EmptyState } from '../ui/EmptyState.tsx';
import { errorMessage } from '../ui/errorMessage.ts';
import { Icon } from '../ui/Icon.tsx';
import { PageHead } from '../ui/PageHead.tsx';
import { focusTitle, pageTitle } from '../ui/title.ts';
import { DeleteVideo } from './DeleteVideo.tsx';
import { canWatch, isVideoStatus, videoStatuses } from './status.ts';
import { Thumbnail } from '../ui/Thumbnail.tsx';
import { StudioTabs } from './StudioTabs.tsx';
import { UploadProgress } from './UploadProgress.tsx';
import { useUpload } from './uploads.ts';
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
      <PageHead
        title={t.studio.myVideos}
        actions={
          <Link to="/studio/new" className="button">
            <Icon name="add" />
            {t.studio.addVideo}
          </Link>
        }
        tabs={<StudioTabs />}
      />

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
        <EmptyState icon="video">{status ? t.studio.noneWithStatus : t.studio.empty}</EmptyState>
      )}
      {videos.length > 0 && (
        // Every value in the list explains itself, so screen readers skip the headings.
        <div className="studio-row studio-columns" aria-hidden="true">
          <span>{t.common.video}</span>
          <span>{t.studio.status}</span>
          <span>{t.studio.stats.date}</span>
          <span>{t.studio.stats.views}</span>
        </div>
      )}
      <ul className="studio-videos">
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
  const { id, title, status, isShort } = video;
  const upload = useUpload(id);
  const isReady = canWatch(status);
  // The tab with the form was closed, or the file did not get to the server.
  const isDraft = status === 'awaiting_upload' && !upload;
  const page = isDraft ? `/studio/new?draft=${id}` : `/studio/videos/${id}`;
  return (
    <li className="studio-row">
      <Thumbnail video={video} />
      <h2>
        <Link to={page}>{title}</Link>
      </h2>
      <div className="studio-row-state">
        <VideoStatus video={video} />
        {isShort && (
          <p className="studio-row-short">
            <Icon name="shorts" />
            {t.studio.short}
          </p>
        )}
        {status === 'rejected' && <AppealBox contentType="video" contentId={id} />}
        <UploadProgress videoId={id} />
      </div>
      <p className="studio-row-date">{t.studio.created(t.format.date(video.createdAt))}</p>
      <p className="studio-row-views">{isReady && t.common.views(video.viewCount)}</p>
      <div className="studio-row-actions">
        {isReady && (
          <>
            <Link
              // The feed has only what everybody can see.
              to={isShort && status === 'published' ? shortUrl(id) : `/videos/${id}`}
              aria-label={t.studio.watchVideo(title)}
            >
              {t.studio.watch}
            </Link>
            <Link to={`/studio/videos/${id}/stats`} aria-label={t.studio.stats.ofVideo(title)}>
              {t.studio.stats.title}
            </Link>
          </>
        )}
        {isDraft && (
          <>
            <Link to={page} aria-label={t.studio.continueDraft(title)}>
              {t.studio.continue}
            </Link>
            <DeleteVideo
              video={video}
              label={t.common.delete}
              fullLabel={t.studio.deleteOne(title)}
              onDone={focusTitle}
            />
          </>
        )}
      </div>
    </li>
  );
}
