import {
  infiniteQueryOptions,
  keepPreviousData,
  QueryClient,
  queryOptions,
  type InfiniteData,
  type QueryKey,
} from '@tanstack/react-query';
import {
  api,
  ApiError,
  unwrap,
  type ContentType,
  type NameCheck,
  type Post,
  type QueueSource,
  type StatsPeriod,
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

/**
 * Reads the data again after a signal from the server. The first request of a query
 * is not repeated by invalidateQueries, and its answer may be older than the signal.
 */
export async function reload(queryClient: QueryClient, queryKey: QueryKey) {
  await queryClient.cancelQueries({ queryKey });
  await queryClient.invalidateQueries({ queryKey });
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

/** What the platform can do for accounts. */
export const authSettingsQuery = queryOptions({
  queryKey: ['auth-settings'],
  queryFn: () => unwrap(api.GET('/auth/settings')),
  staleTime: Infinity,
});

export const sessionsQuery = queryOptions({
  queryKey: ['sessions'],
  queryFn: () => unwrap(api.GET('/me/sessions')),
  staleTime: 0,
});

export const categoriesQuery = queryOptions({
  queryKey: ['categories'],
  queryFn: () => unwrap(api.GET('/categories')),
  staleTime: Infinity,
});

const pollInterval = 3000;

/** The service checks the name now. A moderator would take longer. */
function isChecked(named: { check: NameCheck } | undefined): boolean {
  return named?.check?.status === 'moderation';
}

export const channelQuery = (channelId: string) =>
  queryOptions({
    queryKey: ['channel', channelId],
    queryFn: () => unwrap(api.GET('/channels/{channelId}', { params: { path: { channelId } } })),
    refetchInterval: ({ state }) => (isChecked(state.data) ? pollInterval : false),
  });

const firstPage = null as string | null;
const pageSize = 24; // full rows with two, three and four columns

/** The server keeps the order for the next pages, so the list has no repeats. */
export const feedQuery = infiniteQueryOptions({
  queryKey: ['feed'],
  queryFn: ({ pageParam }) =>
    unwrap(
      api.GET('/feed', {
        params: { query: { cursor: pageParam ?? undefined, limit: pageSize } },
      }),
    ),
  initialPageParam: firstPage,
  getNextPageParam: (page) => page.nextCursor,
  // A like must be visible at the next visit, but the videos must not move
  // while the user looks at them.
  refetchOnMount: 'always',
  refetchOnWindowFocus: false,
  refetchOnReconnect: false,
});

/** All feeds of short videos that the browser remembers. */
export const shortsKey = ['shorts'];

/** The feed of short videos, from the given one if there is any. */
export const shortsQuery = (start?: string) =>
  infiniteQueryOptions({
    queryKey: [...shortsKey, start ?? null],
    queryFn: ({ pageParam }) =>
      unwrap(
        api.GET('/shorts', {
          params: {
            query: pageParam === null ? { start, limit: 10 } : { cursor: pageParam, limit: 10 },
          },
        }),
      ),
    initialPageParam: firstPage,
    getNextPageParam: (page) => page.nextCursor,
    // The order stays while the viewer goes through it, and every visit gets a new one.
    staleTime: Infinity,
    gcTime: 0,
  });

/** A few short videos for the home page. */
export const shortsShelfQuery = queryOptions({
  queryKey: ['shorts-shelf'],
  queryFn: async () =>
    (await unwrap(api.GET('/shorts', { params: { query: { limit: 12 } } }))).items,
});

/** What the user has asked not to recommend. */
export const interestsKey = ['interests'];

export const hiddenVideosQuery = infiniteQueryOptions({
  queryKey: [...interestsKey, 'videos'],
  queryFn: ({ pageParam }) =>
    unwrap(
      api.GET('/me/hidden-videos', {
        params: { query: { cursor: pageParam ?? undefined, limit: 20 } },
      }),
    ),
  initialPageParam: firstPage,
  getNextPageParam: (page) => page.nextCursor,
});

export const hiddenChannelsQuery = infiniteQueryOptions({
  queryKey: [...interestsKey, 'channels'],
  queryFn: ({ pageParam }) =>
    unwrap(
      api.GET('/me/hidden-channels', {
        params: { query: { cursor: pageParam ?? undefined, limit: 20 } },
      }),
    ),
  initialPageParam: firstPage,
  getNextPageParam: (page) => page.nextCursor,
});

/** Favourite categories. A form begins with them, so an old answer must not be shown. */
export const topicsQuery = queryOptions({
  queryKey: ['topics'],
  queryFn: async () => (await unwrap(api.GET('/me/categories'))).categoryIds,
  gcTime: 0,
  refetchOnWindowFocus: false,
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
  });

export const channelVideosQuery = (channelId: string, format: 'regular' | 'short') =>
  infiniteQueryOptions({
    queryKey: ['channel', channelId, 'videos', format],
    queryFn: ({ pageParam }) =>
      unwrap(
        api.GET('/channels/{channelId}/videos', {
          params: {
            path: { channelId },
            query: { format, cursor: pageParam ?? undefined, limit: pageSize },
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

/** All lists of similar videos that the browser remembers. */
export const similarVideosKey = ['similar-videos'];

/** Has its own key, because a like or a comment does not change the list. */
export const similarVideosQuery = (videoId: string) =>
  queryOptions({
    queryKey: [...similarVideosKey, videoId],
    queryFn: () => unwrap(api.GET('/videos/{videoId}/similar', { params: { path: { videoId } } })),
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
    refetchInterval: ({ state }) => (state.data?.some(isChecked) ? pollInterval : false),
  });

export const playlistQuery = (playlistId: string) =>
  queryOptions({
    queryKey: ['playlist', playlistId],
    queryFn: () => unwrap(api.GET('/playlists/{playlistId}', { params: { path: { playlistId } } })),
    refetchInterval: ({ state }) => (isChecked(state.data) ? pollInterval : false),
  });

/** What people comment on. */
export type Subject = { kind: 'video' | 'post'; id: string };

type PageQuery = { cursor?: string; limit: number };

function readComments({ kind, id }: Subject, query: PageQuery) {
  return unwrap(
    kind === 'video'
      ? api.GET('/videos/{videoId}/comments', { params: { path: { videoId: id }, query } })
      : api.GET('/posts/{postId}/comments', { params: { path: { postId: id }, query } }),
  );
}

function readReplies({ kind, id }: Subject, commentId: string, query: PageQuery) {
  return unwrap(
    kind === 'video'
      ? api.GET('/videos/{videoId}/comments/{commentId}/replies', {
          params: { path: { videoId: id, commentId }, query },
        })
      : api.GET('/posts/{postId}/comments/{commentId}/replies', {
          params: { path: { postId: id, commentId }, query },
        }),
  );
}

function readComment({ kind, id }: Subject, commentId: string) {
  return unwrap(
    kind === 'video'
      ? api.GET('/videos/{videoId}/comments/{commentId}', {
          params: { path: { videoId: id, commentId } },
        })
      : api.GET('/posts/{postId}/comments/{commentId}', {
          params: { path: { postId: id, commentId } },
        }),
  );
}

export const commentsQuery = (subject: Subject) =>
  infiniteQueryOptions({
    queryKey: [subject.kind, subject.id, 'comments'],
    queryFn: ({ pageParam }) =>
      readComments(subject, { cursor: pageParam ?? undefined, limit: 20 }),
    initialPageParam: firstPage,
    getNextPageParam: (page) => page.nextCursor,
    // New comments would move the text that the user reads, see useComments.
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
  });

/** The open threads under a video or a post. */
export const repliesKey = ({ kind, id }: Subject) => [kind, id, 'replies'];

export const repliesQuery = (subject: Subject, commentId: string) =>
  infiniteQueryOptions({
    queryKey: [...repliesKey(subject), commentId],
    queryFn: ({ pageParam }) =>
      readReplies(subject, commentId, { cursor: pageParam ?? undefined, limit: 50 }),
    initialPageParam: firstPage,
    getNextPageParam: (page) => page.nextCursor,
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
  });

export const threadsKey = ({ kind, id }: Subject) => [kind, id, 'thread'];

/** One comment of the first level, or null when it is not available. */
export const threadQuery = (subject: Subject, commentId: string) =>
  queryOptions({
    queryKey: [...threadsKey(subject), commentId],
    queryFn: async () => {
      try {
        return await readComment(subject, commentId);
      } catch (error) {
        // 400: the address has something else in place of the identifier.
        if (error instanceof ApiError && [400, 404].includes(error.status)) return null;
        throw error;
      }
    },
  });

/** The newest comments, to compare with the list on the page. */
export const latestCommentsQuery = (subject: Subject) =>
  queryOptions({
    queryKey: [subject.kind, subject.id, 'latest-comments'],
    queryFn: () => readComments(subject, { limit: 20 }),
  });

/** All lists of posts. */
export const postsKey = ['posts'];

const isPostChecked = ({ check }: Post) =>
  check?.status === 'processing' || check?.status === 'moderation';

type PostList = InfiniteData<{ items: Post[] }>;

/** The author waits for the check, which takes seconds without a moderator. */
const pollPosts = ({ state }: { state: { data?: PostList } }) =>
  state.data?.pages.some((page) => page.items.some(isPostChecked)) ? pollInterval : false;

export const channelPostsQuery = (channelId: string) =>
  infiniteQueryOptions({
    queryKey: [...postsKey, 'channel', channelId],
    queryFn: ({ pageParam }) =>
      unwrap(
        api.GET('/channels/{channelId}/posts', {
          params: { path: { channelId }, query: { cursor: pageParam ?? undefined, limit: 20 } },
        }),
      ),
    initialPageParam: firstPage,
    getNextPageParam: (page) => page.nextCursor,
    refetchInterval: pollPosts,
  });

/** Posts of the channels that the user follows. */
export const subscriptionPostsQuery = infiniteQueryOptions({
  queryKey: [...postsKey, 'subscriptions'],
  queryFn: ({ pageParam }) =>
    unwrap(
      api.GET('/subscriptions/posts', {
        params: { query: { cursor: pageParam ?? undefined, limit: 20 } },
      }),
    ),
  initialPageParam: firstPage,
  getNextPageParam: (page) => page.nextCursor,
});

export const postQuery = (postId: string) =>
  queryOptions({
    queryKey: ['post', postId],
    queryFn: () => unwrap(api.GET('/posts/{postId}', { params: { path: { postId } } })),
    refetchInterval: ({ state }) =>
      state.data && isPostChecked(state.data) ? pollInterval : false,
  });

export const notificationsQuery = infiniteQueryOptions({
  queryKey: ['notifications'],
  queryFn: ({ pageParam }) =>
    unwrap(
      api.GET('/notifications', {
        params: { query: { cursor: pageParam ?? undefined, limit: 20 } },
      }),
    ),
  initialPageParam: firstPage,
  getNextPageParam: (page) => page.nextCursor,
  // What was new on an earlier visit must not look new again.
  refetchOnMount: 'always',
});

export const notificationSettingsQuery = queryOptions({
  queryKey: ['notification-settings'],
  queryFn: () => unwrap(api.GET('/notifications/settings')),
});

/** The number of unread notifications, 100 means 100 or more. */
export const unreadQuery = queryOptions({
  queryKey: ['unread-notifications'],
  queryFn: async () => (await unwrap(api.GET('/notifications/unread-count'))).count,
});

/** Everything the author sees in the studio. */
export const studioKey = ['studio'];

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

/** The check of a correction takes seconds, a moderator needs more time. */
export const subtitlesQuery = (videoId: string) =>
  queryOptions({
    queryKey: [...studioKey, 'video', videoId, 'subtitles'],
    queryFn: () =>
      unwrap(api.GET('/studio/videos/{videoId}/subtitles', { params: { path: { videoId } } })),
    refetchInterval: ({ state }) => (state.data?.status === 'moderation' ? pollInterval : false),
  });

/** Days of the statistics start at midnight where the author is. */
export function timezone(): string {
  const { timeZone } = Intl.DateTimeFormat().resolvedOptions();
  // Browsers still give the old name, and the page shows it to the author.
  return timeZone === 'Europe/Kiev' ? 'Europe/Kyiv' : timeZone;
}

export const channelStatsQuery = (period: StatsPeriod) =>
  queryOptions({
    queryKey: [...studioKey, 'stats', period],
    queryFn: () =>
      unwrap(api.GET('/studio/stats', { params: { query: { ...period, timezone: timezone() } } })),
  });

export const videoStatsQuery = (videoId: string, period: StatsPeriod) =>
  queryOptions({
    queryKey: [...studioKey, 'video', videoId, 'stats', period],
    queryFn: () =>
      unwrap(
        api.GET('/studio/videos/{videoId}/stats', {
          params: { path: { videoId }, query: { ...period, timezone: timezone() } },
        }),
      ),
  });

/** Why own content is rejected, and the appeal of the author. */
export const rejectionQuery = (contentType: ContentType, contentId: string) =>
  queryOptions({
    queryKey: [...studioKey, 'rejection', contentType, contentId],
    queryFn: () =>
      unwrap(
        api.GET('/rejections/{contentType}/{contentId}', {
          params: { path: { contentType, contentId } },
        }),
      ),
    // The next version of the content has another rejection.
    gcTime: 0,
  });

/** Everything on the page of moderators. */
export const moderationKey = ['moderation'];
export const moderationQueueKey = [...moderationKey, 'queue'];

/** Content that waits for a moderator. An empty category or source means any. */
export const moderationQueueQuery = (category: string, source: QueueSource | '') =>
  infiniteQueryOptions({
    queryKey: [...moderationQueueKey, category, source],
    queryFn: ({ pageParam }) =>
      unwrap(
        api.GET('/moderation/queue', {
          params: {
            query: {
              category: category || undefined,
              source: source || undefined,
              cursor: pageParam ?? undefined,
              limit: 20,
            },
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

/** Everything in the administrator's panel. */
export const adminKey = ['admin'];
export const adminUsersKey = [...adminKey, 'users'];

/** Users, the newest first. An empty search means all of them. */
export const adminUsersQuery = (search: string) =>
  infiniteQueryOptions({
    queryKey: [...adminUsersKey, search],
    queryFn: ({ pageParam }) =>
      unwrap(
        api.GET('/admin/users', {
          params: {
            query: { q: search || undefined, cursor: pageParam ?? undefined, limit: 20 },
          },
        }),
      ),
    initialPageParam: firstPage,
    getNextPageParam: (page) => page.nextCursor,
    placeholderData: keepPreviousData,
  });

export const auditQuery = infiniteQueryOptions({
  queryKey: [...adminKey, 'audit'],
  queryFn: ({ pageParam }) =>
    unwrap(
      api.GET('/admin/audit-log', {
        params: { query: { cursor: pageParam ?? undefined, limit: 20 } },
      }),
    ),
  initialPageParam: firstPage,
  getNextPageParam: (page) => page.nextCursor,
  // The administrator comes here to see what has just been done.
  refetchOnMount: 'always',
});

/** Applications that use the moderation service, the oldest first. */
export const clientsQuery = queryOptions({
  queryKey: [...adminKey, 'clients'],
  queryFn: () => unwrap(api.GET('/admin/moderation-clients')),
});

/** Keys without their secret part, the oldest first. */
export const clientKeysQuery = (clientId: string) =>
  queryOptions({
    queryKey: [...adminKey, 'clients', clientId, 'keys'],
    queryFn: () =>
      unwrap(
        api.GET('/admin/moderation-clients/{clientId}/keys', { params: { path: { clientId } } }),
      ),
  });
