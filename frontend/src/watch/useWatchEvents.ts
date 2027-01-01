import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useEffect, type RefObject } from 'react';
import { api, type WatchEvent } from '../api/client.ts';
import { historyQuery, meQuery, videoQuery } from '../api/queries.ts';
import { useOrigin } from './origin.ts';
import { trackWatching } from './watchEvents.ts';

/** Sends what a signed-in user watches to the server. Guests have no history. */
export function useWatchEvents(video: RefObject<HTMLVideoElement | null>, videoId: string) {
  const queryClient = useQueryClient();
  const { data: user } = useQuery(meQuery);
  const userId = user?.id;
  const origin = useOrigin();

  useEffect(() => {
    if (!video.current || !userId) return;

    async function send(event: WatchEvent) {
      // Whoever comes back to this page soon gets the video from the cache.
      queryClient.setQueryData(
        videoQuery(videoId).queryKey,
        (old) =>
          old && { ...old, resumeAtMs: event.kind === 'finish' ? null : event.positionMs || null },
      );
      await api.POST('/videos/{videoId}/watch-events', {
        params: { path: { videoId } },
        body: { ...event, ...origin },
        keepalive: true, // the request outlives the tab
      });
      await queryClient.invalidateQueries({ queryKey: historyQuery.queryKey });
    }
    // A lost event must not disturb the viewer; the next one brings a newer position.
    return trackWatching(video.current, (event) => void send(event).catch(() => undefined));
  }, [video, videoId, userId, origin, queryClient]);
}
