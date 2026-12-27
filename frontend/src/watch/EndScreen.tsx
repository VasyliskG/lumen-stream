import { Link } from 'react-router';
import type { VideoCard } from '../api/client.ts';
import { useMessages } from '../i18n/context.ts';
import { Icon } from '../ui/Icon.tsx';
import { Thumbnail } from '../ui/Thumbnail.tsx';

export type NextVideo = { video: VideoCard; to: string };

/** Covers the last frame. The next video waits for the viewer and never starts by itself. */
export function EndScreen({ next, onReplay }: { next?: NextVideo; onReplay: () => void }) {
  const t = useMessages();
  return (
    <div className="player-end">
      {next && (
        <div className="player-next">
          <Thumbnail video={next.video} />
          <div>
            <p>{t.watch.next}</p>
            <Link to={next.to}>{next.video.title}</Link>
          </div>
        </div>
      )}
      <button type="button" className="button button-quiet" onClick={onReplay}>
        <Icon name="replay" />
        {t.watch.replay}
      </button>
    </div>
  );
}
