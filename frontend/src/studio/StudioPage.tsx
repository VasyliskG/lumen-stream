import { useInfiniteQuery } from '@tanstack/react-query';
import { Link, useSearchParams } from 'react-router';
import type { StudioVideo } from '../api/client.ts';
import { studioVideosQuery } from '../api/queries.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import { formatDate } from '../ui/format.ts';
import { isVideoStatus, statusLabels } from './status.ts';
import { Thumbnail } from '../ui/Thumbnail.tsx';
import { UploadProgress } from './UploadProgress.tsx';
import { VideoStatus } from './VideoStatus.tsx';

/** All videos of the author. */
export function StudioPage() {
  const [params, setParams] = useSearchParams();
  const wanted = params.get('status');
  const status = isVideoStatus(wanted) ? wanted : undefined;
  const { data, error, isPending, hasNextPage, isFetchingNextPage, fetchNextPage } =
    useInfiniteQuery(studioVideosQuery(status));
  const videos = data?.pages.flatMap((page) => page.items) ?? [];

  return (
    <main className="page page-wide">
      <title>Мої відео — lumen-stream</title>
      <div className="page-head">
        <h1>Мої відео</h1>
        <div className="page-actions">
          <Link to="/studio/channel">Канал</Link>
          <Link to="/studio/new" className="button">
            Додати відео
          </Link>
        </div>
      </div>

      {(status || videos.length > 0) && (
        <div className="filter">
          <label htmlFor="status">Стан</label>
          <select
            id="status"
            value={status ?? ''}
            onChange={({ target }) =>
              setParams(target.value ? { status: target.value } : {}, { replace: true })
            }
          >
            <option value="">Усі</option>
            {Object.entries(statusLabels).map(([value, label]) => (
              <option key={value} value={value}>
                {label}
              </option>
            ))}
          </select>
        </div>
      )}

      {isPending && <p role="status">Завантажуємо список…</p>}
      <div role="alert">{error && <p className="form-error">{errorMessage(error)}</p>}</div>
      {data && videos.length === 0 && (
        <p className="lead">
          {status
            ? 'Відео в такому стані немає.'
            : 'Тут з’являться ваші відео. Додайте перше: MP4, MOV, WebM або MKV до 500 МБ і 15 хвилин.'}
        </p>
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
          Показати ще
        </button>
      )}
    </main>
  );
}

function VideoRow({ video }: { video: StudioVideo }) {
  return (
    <li className="video">
      <Thumbnail video={video} />
      <div className="video-text">
        <h2>
          <Link to={`/studio/videos/${video.id}`}>{video.title}</Link>
        </h2>
        <VideoStatus video={video} />
        <UploadProgress videoId={video.id} />
        <p className="video-date">Створено {formatDate(video.createdAt)}</p>
      </div>
    </li>
  );
}
