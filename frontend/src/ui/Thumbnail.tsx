import { useMessages } from '../i18n/context.ts';

const reuseTime = 30 * 60 * 1000; // the links are valid for an hour
const known = new Map<string, { url: string; since: number }>();

/**
 * Every answer of the server has a new signature in the link. The first one is
 * kept, otherwise the picture would load again with every status update.
 */
function stableUrl(url: string): string {
  const path = url.split('?', 1)[0] ?? url;
  const saved = known.get(path);
  if (saved && Date.now() - saved.since < reuseTime) return saved.url;
  known.set(path, { url, since: Date.now() });
  return url;
}

type Pictured = { thumbnailUrl: string | null; durationMs: number | null };

export function Thumbnail({ video }: { video: Pictured }) {
  const t = useMessages();
  return (
    <div className="thumbnail">
      {video.thumbnailUrl && <img src={stableUrl(video.thumbnailUrl)} alt="" loading="lazy" />}
      {video.durationMs !== null && (
        <span className="thumbnail-duration">{t.format.duration(video.durationMs)}</span>
      )}
    </div>
  );
}
