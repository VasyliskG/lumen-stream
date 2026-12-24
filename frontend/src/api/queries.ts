import { infiniteQueryOptions, QueryClient, queryOptions } from '@tanstack/react-query';
import { api, ApiError, unwrap, type StudioVideo, type VideoStatus } from './client.ts';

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

export const videoQuery = (videoId: string) =>
  queryOptions({
    queryKey: ['video', videoId],
    queryFn: () => unwrap(api.GET('/videos/{videoId}', { params: { path: { videoId } } })),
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
    initialPageParam: null as string | null,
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
