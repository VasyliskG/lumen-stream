import { useQueryClient, type QueryClient } from '@tanstack/react-query';
import { randomUUID } from 'expo-crypto';
import { useEffect, useState } from 'react';
import { AppState } from 'react-native';
import { api, type WatchEvent } from '../api/client.ts';
import { historyQuery, videoQuery } from '../api/queries.ts';
import { getSession } from '../session/session.ts';
import { trackWatching, type Memory, type Tracker } from './trackWatching.ts';

/** Sends the events of the videos of one page. */
export function createReporter(queryClient: QueryClient) {
  let isOpen = true;
  const { queryKey } = historyQuery;
  const memories = new Map<string, Memory>();

  async function send(videoId: string, event: WatchEvent) {
    if (!getSession().token) return;
    // Whoever comes back to this page soon gets the video from the cache.
    queryClient.setQueryData(
      videoQuery(videoId).queryKey,
      (old) =>
        old && { ...old, resumeAtMs: event.kind === 'finish' ? null : event.positionMs || null },
    );
    await api.POST('/videos/{videoId}/watch-events', {
      params: { path: { videoId } },
      body: event,
    });
    // The lists under this page show the watched part. They load it once, at the end.
    await queryClient.invalidateQueries({ queryKey, refetchType: isOpen ? 'none' : 'active' });
  }

  return {
    // A lost event must not disturb the viewer; the next one brings a newer position.
    trackerFor(videoId: string) {
      const memory = memories.get(videoId) ?? { isWatched: false };
      memories.set(videoId, memory);
      const report = (event: WatchEvent) => void send(videoId, event).catch(() => undefined);
      return trackWatching(report, randomUUID, Date.now, memory);
    },
    open() {
      isOpen = true;
    },
    close() {
      isOpen = false;
      // The last position may be sent already, for example by a pause.
      void queryClient.refetchQueries({ queryKey, type: 'active', stale: true });
    },
  };
}

export type Reporter = ReturnType<typeof createReporter>;

/** Sends what a signed-in user watches to the server. Guests have no history. */
export function useWatchEvents(videoId: string): Tracker {
  const queryClient = useQueryClient();
  const [reporter] = useState(() => createReporter(queryClient));
  const [tracker] = useState(() => reporter.trackerFor(videoId));

  useEffect(() => {
    reporter.open();
    const { remove } = AppState.addEventListener('change', (state) => {
      if (state !== 'active') tracker.flush();
    });
    return () => {
      remove();
      reporter.close();
      tracker.flush();
    };
  }, [reporter, tracker]);

  return tracker;
}
