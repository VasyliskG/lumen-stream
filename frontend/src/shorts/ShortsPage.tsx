import { useState } from 'react';
import { useLocation, useNavigate, useNavigationType, useParams } from 'react-router';
import { from, originOf } from '../watch/origin.ts';
import { ShortsFeed } from './ShortsFeed.tsx';
import { shortUrl } from './shortUrl.ts';

const moved = { isMoved: true, ...from('shorts') };

/** The feed of short videos. The address follows the video on the screen. */
export function ShortsPage() {
  const { videoId } = useParams();
  const location = useLocation();
  const { key, state } = location;
  const type = useNavigationType();
  const navigate = useNavigate();
  const origin = originOf(location, document.referrer);
  const [feed, setFeed] = useState({ key, start: videoId, origin, attempt: 0 });

  // The feed changes the address by itself. Any other change is a link or "Back", and it
  // needs another feed.
  const isMoved = type === 'REPLACE' && Boolean((state as typeof moved | null)?.isMoved);
  if (!isMoved && feed.key !== key) setFeed({ key, start: videoId, origin, attempt: 0 });

  return (
    <ShortsFeed
      key={`${feed.key} ${feed.attempt}`}
      start={feed.start}
      origin={feed.origin}
      onShow={(id) => {
        if (id === videoId) return;
        // "Back" leads to the page before the feed, not to every video.
        void navigate(shortUrl(id), { replace: true, state: moved, preventScrollReset: true });
      }}
      onExpired={(id) =>
        setFeed({ ...feed, start: id, ...from('shorts'), attempt: feed.attempt + 1 })
      }
    />
  );
}
