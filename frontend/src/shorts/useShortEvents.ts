import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useEffect, useEffectEvent, type RefObject } from 'react';
import { api, type WatchEvent } from '../api/client.ts';
import { historyQuery, meQuery } from '../api/queries.ts';
import { trackShort } from './trackShort.ts';

type Place = {
  videoId: string | undefined;
  /** The number of the video in the feed, and of the one on the screen. */
  place: number;
  current: number;
  /** Videos that the viewer has not skipped: passing them again is not a skip. */
  watched: RefObject<Set<string>>;
};

/** Sends what a signed-in user watches to the server. */
export function useShortEvents(video: RefObject<HTMLVideoElement | null>, props: Place) {
  const { videoId, place, current, watched } = props;
  const queryClient = useQueryClient();
  const { data: user } = useQuery(meQuery);
  const userId = user?.id;
  const isCurrent = place === current;

  async function send(id: string, body: WatchEvent) {
    await api.POST('/videos/{videoId}/watch-events', {
      params: { path: { videoId: id } },
      body,
      keepalive: true, // the request outlives the tab
    });
    await queryClient.invalidateQueries({ queryKey: historyQuery.queryKey });
  }
  // A lost event must not disturb the viewer.
  const report = useEffectEvent((id: string, event: WatchEvent) => {
    send(id, event).catch(() => undefined);
  });
  // The effect is over when the page already shows the next video.
  const leave = useEffectEvent((id: string, from: number, stop: (wentOn: boolean) => boolean) => {
    const isSkipped = stop(current > from && !watched.current.has(id));
    if (!isSkipped) watched.current.add(id);
  });

  useEffect(() => {
    if (!video.current || !videoId || !userId || !isCurrent) return undefined;
    const stop = trackShort(video.current, (event) => report(videoId, event));
    return () => leave(videoId, place, stop);
  }, [video, videoId, userId, isCurrent, place]);
}
