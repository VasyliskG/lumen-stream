import type { VideoCard } from '../api/client.ts';
import { watchUrl } from '../watch/watchUrl.ts';

export const shortUrl = (videoId: string) => `/shorts/${videoId}`;

/** Where a video opens: a short one in its feed, the others on their own page. */
export function cardUrl({ id, isShort }: VideoCard, playlistId?: string): string {
  return isShort ? shortUrl(id) : watchUrl(id, playlistId);
}
