import { useQuery } from '@tanstack/react-query';
import { Link } from 'react-router';
import { similarVideosQuery } from '../api/queries.ts';
import { useMessages } from '../i18n/context.ts';
import { cardUrl } from '../shorts/shortUrl.ts';
import { Thumbnail } from '../ui/Thumbnail.tsx';
import { from } from './origin.ts';

export function SimilarVideos({ videoId }: { videoId: string }) {
  const t = useMessages();
  const { data: videos, isPending } = useQuery(similarVideosQuery(videoId));
  if (videos?.length === 0) return null;

  return (
    <section className="similar" aria-labelledby="similar-heading">
      <h2 id="similar-heading">{t.watch.similar}</h2>
      {isPending && <p role="status">{t.common.loadingVideos}</p>}
      {/* Not an alert: the video still plays, so nothing has to interrupt the viewer. */}
      {!isPending && !videos && <p className="similar-failed">{t.watch.similarFailed}</p>}
      {videos && (
        <ul className="side-videos">
          {videos.map((video) => (
            <li key={video.id}>
              <Thumbnail video={video} />
              <div>
                <h3>
                  <Link to={cardUrl(video)} state={from('similar')}>
                    {video.title}
                  </Link>
                </h3>
                <p>{video.channel.title}</p>
                <p>{t.common.views(video.viewCount)}</p>
              </div>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
