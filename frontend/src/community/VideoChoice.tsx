import { useInfiniteQuery } from '@tanstack/react-query';
import type { Post } from '../api/client.ts';
import { studioVideosQuery } from '../api/queries.ts';
import { useMessages } from '../i18n/context.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import { Thumbnail } from '../ui/Thumbnail.tsx';

type Props = { onChoose: (video: NonNullable<Post['video']>) => void };

/** Published videos of the author. Nobody else could open the others. */
export function VideoChoice({ onChoose }: Props) {
  const t = useMessages();
  const list = useInfiniteQuery(studioVideosQuery('published'));
  const videos = list.data?.pages.flatMap((page) => page.items) ?? [];
  return (
    <>
      {list.isPending && <p role="status">{t.common.loadingVideos}</p>}
      <div role="alert">
        {list.error && <p className="form-error">{errorMessage(list.error)(t)}</p>}
      </div>
      {list.data && videos.length === 0 && <p>{t.community.noVideos}</p>}
      <ul className="video-choice">
        {videos.map(({ id, title, thumbnailUrl, durationMs }) => (
          <li key={id}>
            <button type="button" onClick={() => onChoose({ id, title, thumbnailUrl, durationMs })}>
              <Thumbnail video={{ thumbnailUrl, durationMs }} />
              <span>{title}</span>
            </button>
          </li>
        ))}
      </ul>
      {list.hasNextPage && (
        <button
          type="button"
          className="button button-quiet"
          disabled={list.isFetchingNextPage}
          onClick={() => void list.fetchNextPage()}
        >
          {t.common.showMore}
        </button>
      )}
    </>
  );
}
