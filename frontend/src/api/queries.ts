import {
  infiniteQueryOptions,
  keepPreviousData,
  QueryClient,
  queryOptions,
} from '@tanstack/react-query';
import {
  api,
  ApiError,
  unwrap,
  type StudioVideo,
  type User,
  type VideoFilter,
  type VideoStatus,
} from './client.ts';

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

/** The signed-in user, or null for a guest. */
export const meQuery = queryOptions({
  queryKey: ['me'],
  queryFn: async () => {
    try {
      return await unwrap(api.GET('/me'));
    } catch (error) {
      if (error instanceof ApiError && error.status === 401) return null;
      throw error;
    }
  },
});

/** What a guest saw has no likes, subscriptions or hidden comments of the user. */
export function startSession(queryClient: QueryClient, user: User) {
  // The header follows the user query, so that one stays.
  queryClient.removeQueries({ predicate: ({ queryKey }) => queryKey[0] !== meQuery.queryKey[0] });
  queryClient.setQueryData(meQuery.queryKey, user);
}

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
const pageSize = 24; // full rows with two, three and four columns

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
  });

export const channelVideosQuery = (channelId: string) =>
  infiniteQueryOptions({
    queryKey: ['channel', channelId, 'videos'],
    queryFn: ({ pageParam }) =>
      unwrap(
        api.GET('/channels/{channelId}/videos', {
          params: {
            path: { channelId },
            query: { cursor: pageParam ?? undefined, limit: pageSize },
          },
        }),
      ),
    initialPageParam: firstPage,
    getNextPageParam: (page) => page.nextCursor,
  });

export const videoQuery = (videoId: string) =>
  queryOptions({
    queryKey: ['video', videoId],
    queryFn: () => unwrap(api.GET('/videos/{videoId}', { params: { path: { videoId } } })),
  });

export const subscriptionsQuery = infiniteQueryOptions({
  queryKey: ['subscriptions'],
  queryFn: ({ pageParam }) =>
    unwrap(
      api.GET('/subscriptions', {
        params: { query: { cursor: pageParam ?? undefined, limit: 20 } },
      }),
    ),
  initialPageParam: firstPage,
  getNextPageParam: (page) => page.nextCursor,
});

export const historyQuery = infiniteQueryOptions({
  queryKey: ['history'],
  queryFn: ({ pageParam }) =>
    unwrap(
      api.GET('/history', {
        params: { query: { cursor: pageParam ?? undefined, limit: 20 } },
      }),
    ),
  initialPageParam: firstPage,
  getNextPageParam: (page) => page.nextCursor,
});

/** All lists of own playlists, with and without a video. */
export const playlistsKey = ['playlists'];

/** Own playlists. With a video, each one also tells whether it contains that video. */
export const playlistsQuery = (videoId?: string) =>
  queryOptions({
    queryKey: videoId ? [...playlistsKey, videoId] : playlistsKey,
    queryFn: () => unwrap(api.GET('/playlists', { params: { query: { videoId } } })),
  });

export const playlistQuery = (playlistId: string) =>
  queryOptions({
    queryKey: ['playlist', playlistId],
    queryFn: () => unwrap(api.GET('/playlists/{playlistId}', { params: { path: { playlistId } } })),
  });

export const commentsQuery = (videoId: string) =>
  infiniteQueryOptions({
    queryKey: ['video', videoId, 'comments'],
    queryFn: ({ pageParam }) =>
      unwrap(
        api.GET('/videos/{videoId}/comments', {
          params: {
            path: { videoId },
            query: { cursor: pageParam ?? undefined, limit: 20 },
          },
        }),
      ),
    initialPageParam: firstPage,
    getNextPageParam: (page) => page.nextCursor,
  });

/** Everything the author sees in the studio. */
export const studioKey = ['studio'];

const pollInterval = 3000;

/** The server works on the file, so the status will change by itself. */
function inProgress(video: StudioVideo | undefined): boolean {
  return video?.status === 'uploaded' || video?.status === 'processing';
}

export const studioVideosQuery = (status?: VideoStatus) =>
  infiniteQueryOptions({
    queryKey: [...studioKey, 'videos', status ?? 'all'],
    queryFn: ({ pageParam }) =>
      unwrap(
        api.GET('/studio/videos', {
          params: { query: { status, cursor: pageParam ?? undefined, limit: 20 } },
        }),
      ),
    initialPageParam: firstPage,
    getNextPageParam: (page) => page.nextCursor,
    refetchInterval: ({ state }) =>
      state.data?.pages.some((page) => page.items.some(inProgress)) ? pollInterval : false,
  });

export const studioVideoQuery = (videoId: string) =>
  queryOptions({
    queryKey: [...studioKey, 'video', videoId],
    queryFn: () => unwrap(api.GET('/studio/videos/{videoId}', { params: { path: { videoId } } })),
    refetchInterval: ({ state }) => (inProgress(state.data) ? pollInterval : false),
  });

/** Everything on the page of moderators. */
export const moderationKey = ['moderation'];
export const moderationQueueKey = [...moderationKey, 'queue'];

/** Content that waits for a moderator. An empty category means any. */
export const moderationQueueQuery = (category: string) =>
  infiniteQueryOptions({
    queryKey: [...moderationQueueKey, category],
    queryFn: ({ pageParam }) =>
      unwrap(
        api.GET('/moderation/queue', {
          params: {
            query: { category: category || undefined, cursor: pageParam ?? undefined, limit: 20 },
          },
        }),
      ),
    initialPageParam: firstPage,
    getNextPageParam: (page) => page.nextCursor,
    // Moderators often come back from a video in another tab. Loading all pages
    // again would replace the frames and spend the limit of the moderation service.
    refetchOnWindowFocus: false,
  });

export const moderationStatsQuery = (days: 7 | 30) =>
  queryOptions({
    queryKey: [...moderationKey, 'stats', days],
    queryFn: () => unwrap(api.GET('/moderation/stats', { params: { query: { days } } })),
  });

/** Rules of the moderation service, the oldest first. */
export const rulesQuery = queryOptions({
  queryKey: [...moderationKey, 'rules'],
  queryFn: () => unwrap(api.GET('/moderation/rules')),
});

export const thresholdsQuery = queryOptions({
  queryKey: [...moderationKey, 'thresholds'],
  queryFn: () => unwrap(api.GET('/moderation/thresholds')),
});
