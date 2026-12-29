import type { components } from '../api/platform.ts';

type Schemas = components['schemas'];
type Answer = { status?: number; body?: unknown; text?: string };
type Handler = Answer | ((request: Request) => Answer | Promise<Answer>);

type Call = { route: string; authorization: string | null; body: unknown };

/** Answers in place of the platform. A route without an answer is a lost network. */
export function fakeServer(initial: Record<string, Handler>) {
  // A test may change the answers, and the next one starts from the same ones.
  const routes = { ...initial };
  const calls: Call[] = [];
  globalThis.fetch = (async (input: Request) => {
    const { pathname } = new URL(input.url);
    const route = `${input.method} ${pathname.replace('/api/v1', '')}`;
    const text = input.method === 'GET' ? '' : await input.clone().text();
    calls.push({
      route,
      authorization: input.headers.get('Authorization'),
      body: text ? JSON.parse(text) : undefined,
    });
    const handler = routes[route];
    if (!handler) throw new TypeError('Network request failed');
    const {
      status = 200,
      body,
      text: plain,
    } = await (typeof handler === 'function' ? handler(input) : handler);
    const content = plain ?? (body === undefined ? null : JSON.stringify(body));
    return new Response(content, {
      status,
      headers: { 'Content-Type': plain ? 'text/plain' : 'application/json' },
    });
  }) as typeof fetch;
  return { calls, routes };
}

export const server = 'https://lumen.test';

export const card = (id: string, title: string): Schemas['VideoCard'] => ({
  id,
  title,
  channel: { id: 'channel-1', handle: 'olena', title: 'Канал Олени' },
  thumbnailUrl: null,
  durationMs: 65_000,
  isShort: false,
  viewCount: 3,
  publishedAt: new Date().toISOString(),
});

export const video = (id: string, title: string): Schemas['Video'] => ({
  ...card(id, title),
  description: '',
  status: 'published',
  category: { id: 1, slug: 'music', name: 'Музика', nameEn: 'Music' },
  tags: [],
  likeCount: 4,
  isLiked: false,
  resumeAtMs: 30_000,
});

export const short = (id: string, title: string): Schemas['Short'] => ({
  video: { ...card(id, title), durationMs: 20_000, isShort: true },
  description: '',
  playlistUrl: `/api/v1/videos/${id}/hls/master.m3u8`,
  width: 720,
  height: 1280,
  likeCount: 4,
  commentCount: 2,
  isLiked: false,
  isSubscribed: false,
  source: 'popular',
  similarTo: null,
});

export const page = (...items: unknown[]) => ({ body: { items, nextCursor: null } });
