import {
  infiniteQueryOptions,
  type InfiniteData,
  keepPreviousData,
  QueryClient,
  queryOptions,
} from '@tanstack/react-query';
import { getSession, subscribe } from '../session/session.ts';
import { api, ApiError, unwrap, type Short, type VideoFilter } from './client.ts';

export function newQueryClient() {
  return new QueryClient({
    defaultOptions: {
      queries: {
        staleTime: 30_000,
        // A 4xx answer stays the same, only failures of the server are worth a retry.
        retry: (count, error) => count < 1 && !(error instanceof ApiError && error.status < 500),
      },
    },
  });
}

/** What one user saw must not stay on the screen of another one or of a guest. */
export function followSession(queryClient: QueryClient) {
  let { server, token } = getSession();
  return subscribe(() => {
    const next = getSession();
    if (next.server === server && next.token === token) return;
    ({ server, token } = next);
    // The answers on their way belong to the old session.
    void queryClient.cancelQueries().then(() => queryClient.resetQueries());
  });
}

/** The signed-in user, or null for a guest. */
export const meQuery = queryOptions({
  queryKey: ['me'],
  queryFn: () => (getSession().token ? unwrap(api.GET('/me')) : null),
});

export const categoriesQuery = queryOptions({
  queryKey: ['categories'],
  queryFn: () => unwrap(api.GET('/categories')),
  staleTime: Infinity,
});

export const channelQuery = (channelId: string) =>
  queryOptions({
    queryKey: ['channel', channelId],
    queryFn: () => unwrap(api.GET('/channels/{channelId}', { params: { path: { channelId } } })),
  });

const firstPage = null as string | null;
const pageSize = 20;

/** The server keeps the order for the next pages, so the list has no repeats. */
export const feedQuery = infiniteQueryOptions({
  queryKey: ['feed'],
  queryFn: ({ pageParam }) =>
    unwrap(
      api.GET('/feed', { params: { query: { cursor: pageParam ?? undefined, limit: pageSize } } }),
    ),
  initialPageParam: firstPage,
  getNextPageParam: (page) => page.nextCursor,
  // The videos must not move while the user looks at them.
  refetchOnWindowFocus: false,
});

const shortsKey = ['shorts'];

/** The feed of short videos, which can begin with a given one. */
export const shortsQuery = (start: string | null) =>
  infiniteQueryOptions({
    queryKey: [...shortsKey, start],
    queryFn: ({ pageParam }) =>
      unwrap(
        api.GET('/shorts', {
          params: {
            query: {
              start: pageParam ? undefined : (start ?? undefined),
              cursor: pageParam ?? undefined,
              limit: pageSize,
            },
          },
        }),
      ),
    initialPageParam: firstPage,
    getNextPageParam: (page) => page.nextCursor,
    // A new answer leaves out what was just watched, and the videos would move under the
    // viewer. Only the viewer asks for a new feed.
    staleTime: Infinity,
  });

/** Changes the videos of all loaded feeds. */
export function updateShorts(queryClient: QueryClient, change: (short: Short) => Short) {
  queryClient.setQueriesData<InfiniteData<{ items: Short[] }>>(
    { queryKey: shortsKey },
    (old) =>
      old && {
        ...old,
        pages: old.pages.map((page) => ({ ...page, items: page.items.map(change) })),
      },
  );
}

/** A page on its way would bring back the feed as it was before a change. */
export const cancelShorts = (queryClient: QueryClient) =>
  queryClient.cancelQueries({
    queryKey: shortsKey,
    // Without the first page nothing would ask for it again.
    predicate: ({ state }) => state.data !== undefined,
  });

export const catalogQuery = (filter: VideoFilter) =>
  infiniteQueryOptions({
    queryKey: ['videos', filter],
    queryFn: ({ pageParam }) =>
      unwrap(
        api.GET('/videos', {
          params: { query: { ...filter, cursor: pageParam ?? undefined, limit: pageSize } },
        }),
      ),
    initialPageParam: firstPage,
    getNextPageParam: (page) => page.nextCursor,
    placeholderData: keepPreviousData,
    refetchOnWindowFocus: false,
  });

export const videoQuery = (videoId: string) =>
  queryOptions({
    queryKey: ['video', videoId],
    queryFn: () => unwrap(api.GET('/videos/{videoId}', { params: { path: { videoId } } })),
  });

/** The main playlist of a video, which names its qualities. */
export const playlistFileQuery = (videoId: string) =>
  queryOptions({
    queryKey: ['hls', videoId],
    queryFn: () =>
      unwrap(
        api.GET('/videos/{videoId}/hls/{playlist}', {
          params: { path: { videoId, playlist: 'master.m3u8' } },
          parseAs: 'text',
        }),
      ),
    staleTime: Infinity,
  });

export const similarVideosQuery = (videoId: string) =>
  queryOptions({
    queryKey: ['similar-videos', videoId],
    queryFn: () => unwrap(api.GET('/videos/{videoId}/similar', { params: { path: { videoId } } })),
  });

export const historyQuery = infiniteQueryOptions({
  queryKey: ['history'],
  queryFn: ({ pageParam }) =>
    unwrap(
      api.GET('/history', {
        params: { query: { cursor: pageParam ?? undefined, limit: pageSize } },
      }),
    ),
  initialPageParam: firstPage,
  getNextPageParam: (page) => page.nextCursor,
});

export const playlistsQuery = queryOptions({
  queryKey: ['playlists'],
  queryFn: () => unwrap(api.GET('/playlists')),
});

export const playlistQuery = (playlistId: string) =>
  queryOptions({
    queryKey: ['playlist', playlistId],
    queryFn: () => unwrap(api.GET('/playlists/{playlistId}', { params: { path: { playlistId } } })),
  });

export const commentsQuery = (videoId: string) =>
  infiniteQueryOptions({
    queryKey: ['comments', videoId],
    queryFn: ({ pageParam }) =>
      unwrap(
        api.GET('/videos/{videoId}/comments', {
          params: { path: { videoId }, query: { cursor: pageParam ?? undefined, limit: pageSize } },
        }),
      ),
    initialPageParam: firstPage,
    getNextPageParam: (page) => page.nextCursor,
  });
