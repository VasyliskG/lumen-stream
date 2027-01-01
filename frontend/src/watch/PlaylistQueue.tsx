import { useEffect, useRef } from 'react';
import { Link } from 'react-router';
import type { PlaylistDetails } from '../api/client.ts';
import { useMessages } from '../i18n/context.ts';
import { Thumbnail } from '../ui/Thumbnail.tsx';
import { from } from './origin.ts';
import { watchUrl } from './watchUrl.ts';

/** The playlist that the viewer goes through, open at the current video. */
export function PlaylistQueue({
  playlist,
  videoId,
}: {
  playlist: PlaylistDetails;
  videoId: string;
}) {
  const t = useMessages();
  const list = useRef<HTMLOListElement>(null);
  const { videos } = playlist;

  useEffect(() => {
    const current = list.current?.querySelector<HTMLElement>('[data-current]');
    // Not scrollIntoView: that one also moves the page.
    if (list.current && current) list.current.scrollTop = current.offsetTop;
  }, [videoId]);

  return (
    <section className="watch-queue" aria-labelledby="queue-heading">
      <h2 id="queue-heading">
        <Link to={`/playlists/${playlist.id}`}>{playlist.title}</Link>
      </h2>
      <p className="watch-queue-place">
        {t.watch.playlistPlace(videos.findIndex(({ id }) => id === videoId) + 1, videos.length)}
      </p>
      <ol ref={list} className="side-videos">
        {videos.map((video) => {
          const isCurrent = video.id === videoId;
          return (
            <li key={video.id} data-current={isCurrent || undefined}>
              <Thumbnail video={video} />
              <div>
                <h3>
                  <Link
                    to={watchUrl(video.id, playlist.id)}
                    state={from('playlist')}
                    aria-current={isCurrent ? 'true' : undefined}
                  >
                    {video.title}
                  </Link>
                </h3>
                <p>{video.channel.title}</p>
              </div>
            </li>
          );
        })}
      </ol>
    </section>
  );
}
