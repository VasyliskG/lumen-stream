import { Link } from 'react-router';
import type { VideoCard } from '../api/client.ts';
import { useMessages } from '../i18n/context.ts';
import { Thumbnail } from '../ui/Thumbnail.tsx';
import { shortUrl } from './shortUrl.ts';

/** An upright card. The heading depends on where the card stands. */
export function ShortCard({ video, heading: Heading }: { video: VideoCard; heading: 'h2' | 'h3' }) {
  const t = useMessages();
  return (
    <li className="card short-card">
      <Thumbnail video={video} />
      <Heading>
        <Link to={shortUrl(video.id)}>{video.title}</Link>
      </Heading>
      <p className="card-facts">{t.common.views(video.viewCount)}</p>
    </li>
  );
}
