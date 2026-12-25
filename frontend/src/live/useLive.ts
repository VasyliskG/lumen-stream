import { useQueryClient } from '@tanstack/react-query';
import { useEffect, useSyncExternalStore } from 'react';
import { meQuery, reload, studioKey, unreadQuery } from '../api/queries.ts';
import { shareStream } from './stream.ts';

let isLive = false;
const listeners = new Set<() => void>();

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

function setLive(next: boolean) {
  isLive = next;
  for (const listener of listeners) listener();
}

/** Whether the server tells about changes. If not, the pages ask from time to time. */
export function useLive(): boolean {
  return useSyncExternalStore(subscribe, () => isLive);
}

/** Keeps the data of the signed-in user fresh on all pages. */
export function useLiveUpdates(userId: string | undefined) {
  const queryClient = useQueryClient();
  useEffect(() => {
    if (!userId) return undefined;
    const readNotifications = () => void reload(queryClient, unreadQuery.queryKey);
    const readStudio = () => void reload(queryClient, studioKey);
    return shareStream('/notifications/stream', {
      onEvent: (event) => {
        if (event !== 'video_status') readNotifications();
        if (event !== 'notification') readStudio();
      },
      onLive: (live) => {
        setLive(live);
        if (!live) return;
        // Something could happen while there was no connection.
        readNotifications();
        readStudio();
      },
      onRefused: () => void queryClient.invalidateQueries(meQuery),
    });
  }, [queryClient, userId]);
}

function onVisibility(listener: () => void) {
  document.addEventListener('visibilitychange', listener);
  return () => document.removeEventListener('visibilitychange', listener);
}

/** Whether the tab is on the screen. */
export function useVisible(): boolean {
  return useSyncExternalStore(onVisibility, () => document.visibilityState === 'visible');
}
