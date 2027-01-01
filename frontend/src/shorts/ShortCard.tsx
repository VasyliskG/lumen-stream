import { Link } from 'react-router';
import type { VideoCard } from '../api/client.ts';
import { useMessages } from '../i18n/context.ts';
import { Thumbnail } from '../ui/Thumbnail.tsx';
import { from } from '../watch/origin.ts';
import { shortUrl } from './shortUrl.ts';

type Props = {
  video: VideoCard;
  /** The page with the card. */
  source: 'home' | 'channel';
  heading: 'h2' | 'h3';
};

/** An upright card. The heading depends on where the card stands. */
export function ShortCard({ video, source, heading: Heading }: Props) {
  const t = useMessages();
  return (
    <li className="card short-card">
      <Thumbnail video={video} />
      <Heading>
        <Link to={shortUrl(video.id)} state={from(source)}>
          {video.title}
        </Link>
      </Heading>
      <p className="card-facts">{t.common.views(video.viewCount)}</p>
    </li>
  );
}
