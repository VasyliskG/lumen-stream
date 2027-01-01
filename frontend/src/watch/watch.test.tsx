import { screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import type { Video } from '../api/client.ts';
import { count } from '../i18n/uk/format.ts';
import { menuItem, mockServer, openPage, user } from '../test/app.tsx';

type Listener = (event: string, data: Record<string, unknown>) => void;

/** Stands for hls.js: jsdom cannot play videos. */
const { FakeHls } = vi.hoisted(() => {
  class FakeHls {
    static Events = {
      MANIFEST_PARSED: 'parsed',
      LEVEL_SWITCHED: 'switched',
      FRAG_BUFFERED: 'buffered',
      ERROR: 'error',
    };
    static ErrorDetails = { FRAG_LOAD_ERROR: 'fragLoadError' };
    static ErrorTypes = { MEDIA_ERROR: 'media', NETWORK_ERROR: 'network' };
    static last: FakeHls;
    static isSupported = () => true;
    listeners = new Map<string, Listener>();
    sources: string[] = [];
    levels: unknown[] = [];
    nextLevel = -1;
    destroyed = false;
    recoverMediaError = vi.fn();
    startLoad = vi.fn();
    stopLoad = vi.fn();
    once = vi.fn();
    attachMedia = vi.fn();
    constructor(readonly config: { startPosition: number; startLevel: number }) {
      FakeHls.last = this;
    }
    on(event: string, listener: Listener) {
      this.listeners.set(event, listener);
    }
    emit(event: string, data: Record<string, unknown> = {}) {
      if (Array.isArray(data.levels)) this.levels = data.levels;
      this.listeners.get(event)?.(event, data);
    }
    loadSource(url: string) {
      this.sources.push(url);
    }
    destroy() {
      this.destroyed = true;
    }
  }
  return { FakeHls };
});
vi.mock('hls.js/light', () => ({ default: FakeHls }));

const video: Video = {
  id: 'b2ef50a8-2fd5-4004-8e08-b3cfb94b2e43',
  title: 'Похід на Говерлу',
  description: 'Перший рядок\nДругий рядок',
  status: 'published',
  channel: { id: 'c1', handle: 'karpaty', title: 'Карпати щодня' },
  category: { id: 7, slug: 'travel', name: 'Подорожі', nameEn: 'Travel' },
  tags: ['гори'],
  thumbnailUrl: null,
  durationMs: 12_000,
  viewCount: 1234,
  likeCount: 0,
  isLiked: false,
  resumeAtMs: 5000,
  publishedAt: '2026-12-24T09:00:00Z',
};
const path = `/videos/${video.id}`;
const similar = {
  id: 'f3a1c9f8-7c55-4c0e-9c59-0a4f5e8f2d11',
  title: 'Озеро Синевир',
  channel: { id: 'c2', handle: 'lakes', title: 'Озера' },
  thumbnailUrl: null,
  durationMs: 60_000,
  viewCount: 5,
  publishedAt: '2026-12-20T09:00:00Z',
};
const manifest = `/api/v1${path}/hls/master.m3u8`;

async function open(
  change: Partial<Video> = {},
  me?: object,
  similarReply: { status: number; body?: unknown } = { status: 200, body: [similar] },
  query = '',
) {
  mockServer({
    ...(me && { 'GET /me': { status: 200, body: { ...user, ...me } } }),
    [`GET ${path}`]: { status: 200, body: { ...video, ...change } },
    [`GET ${path}/similar`]: similarReply,
    [`GET ${path}/comments`]: { status: 200, body: { items: [], nextCursor: null } },
  });
  const page = openPage(path + query);
  await screen.findByRole('heading', { name: video.title });
  await waitFor(() => expect(FakeHls.last.sources).toEqual([manifest]));
  return page;
}

beforeEach(() => vi.stubGlobal('scrollTo', vi.fn()));
afterEach(() => vi.unstubAllGlobals());

it.each([
  ['?t=7', 7],
  ['?t=0', -1], // from the beginning
  ['?t=soon', 5],
])('starts at the time of the address: %s', async (query, seconds) => {
  await open({}, undefined, undefined, query);
  expect(FakeHls.last.config.startPosition).toBe(seconds);
});

it('shows a published video to everyone and starts where the viewer stopped', async () => {
  await open();
  expect(screen.getByText('Карпати щодня')).toBeInTheDocument();
  expect(screen.getByText(/1\s234 перегляди/)).toBeInTheDocument();
  expect(screen.getByText('гори')).toBeInTheDocument();
  expect(screen.queryByText(/ще не опубліковане/)).not.toBeInTheDocument();
  expect(screen.queryByRole('link', { name: 'Редагувати' })).not.toBeInTheDocument();
  expect(FakeHls.last.config.startPosition).toBe(5);
  expect(FakeHls.last.config.startLevel).toBe(-1);
});

it('tells the author that others do not see the video yet', async () => {
  await open({ status: 'moderation', publishedAt: null }, { channelId: 'c1' });
  expect(screen.getByText(/ще не опубліковане/)).toBeInTheDocument();
  expect(await screen.findByRole('link', { name: 'Редагувати' })).toHaveAttribute(
    'href',
    `/studio${path}`,
  );
});

it('shows similar videos before the comments', async () => {
  await open();
  const link = await screen.findByRole('link', { name: similar.title });
  expect(link).toHaveAttribute('href', `/videos/${similar.id}`);
  const comments = screen.getByRole('heading', { name: 'Коментарі' });
  expect(link.compareDocumentPosition(comments)).toBe(Node.DOCUMENT_POSITION_FOLLOWING);
});

it('hides the list when there is nothing similar', async () => {
  await open({}, undefined, { status: 200, body: [] });
  await waitFor(() =>
    expect(screen.queryByRole('heading', { name: 'Схожі відео' })).not.toBeInTheDocument(),
  );
});

it('plays the video when similar ones cannot be loaded', async () => {
  await open({}, undefined, { status: 404, body: { error: 'video not found' } });
  expect(await screen.findByText('Схожі відео не вдалося завантажити.')).toBeInTheDocument();
  expect(screen.getByLabelText(video.title, { selector: 'video' })).toBeInTheDocument();
  expect(screen.getByRole('heading', { name: 'Коментарі' })).toBeInTheDocument();
});

it('lets the viewer choose the quality', async () => {
  const { actions } = await open();
  expect(screen.queryByLabelText('Якість')).not.toBeInTheDocument();
  FakeHls.last.emit('parsed', { levels: [{ name: '360p' }, { name: '720p' }] });
  FakeHls.last.emit('switched', { level: 1 });

  await actions.click(screen.getByRole('button', { name: 'Швидкість і якість' }));
  const select = await screen.findByRole('combobox', { name: 'Якість' });
  expect(await screen.findByRole('option', { name: 'Автоматично (720p)' })).toBeInTheDocument();
  await actions.selectOptions(select, '360p');
  expect(FakeHls.last.nextLevel).toBe(0);
});

it('shows a quality in two codecs once and keeps the codec that plays', async () => {
  const { actions } = await open();
  const level = (name: string, codecSet: string) => ({ name, codecSet });
  FakeHls.last.emit('parsed', {
    levels: [
      level('480p', 'av01,mp4a'),
      level('480p', 'avc1,mp4a'),
      level('720p', 'av01,mp4a'),
      level('720p', 'avc1,mp4a'),
    ],
  });
  FakeHls.last.emit('switched', { level: 3 });
  await actions.click(screen.getByRole('button', { name: 'Швидкість і якість' }));
  const select = await screen.findByRole('combobox', { name: 'Якість' });
  expect(await screen.findByRole('option', { name: 'Автоматично (720p)' })).toBeInTheDocument();
  expect(screen.getAllByRole('option', { name: /^\d+p$/ })).toHaveLength(2);
  await actions.selectOptions(select, '480p');
  expect(FakeHls.last.nextLevel).toBe(1);
  FakeHls.last.emit('switched', { level: 0 });
  await actions.selectOptions(select, '720p');
  expect(FakeHls.last.nextLevel).toBe(2);
});

it('goes on playing when the language changes', async () => {
  const { actions } = await open();
  const player = FakeHls.last;
  const element = screen.getByLabelText(video.title, { selector: 'video' });
  await actions.click(screen.getByRole('button', { name: 'EN, English', hidden: true }));
  expect(await screen.findByText('1,234 views')).toBeInTheDocument();
  expect(screen.getByLabelText(video.title, { selector: 'video' })).toBe(element);
  expect(FakeHls.last).toBe(player);
  expect(player.destroyed).toBe(false);
  expect(player.sources).toHaveLength(1);
});

it('loads the playlist again when the links have expired', async () => {
  await open();
  const failure = { fatal: false, type: 'network', details: 'fragLoadError' };
  FakeHls.last.emit('error', { ...failure, response: { code: 500 } });
  expect(FakeHls.last.sources).toHaveLength(1);
  FakeHls.last.emit('error', { ...failure, response: { code: 403 } });
  expect(FakeHls.last.sources).toEqual([manifest, manifest]);
  expect(FakeHls.last.startLoad).toHaveBeenCalledWith(5);
});

it('offers another try when the video cannot be played', async () => {
  const { actions } = await open();
  const first = FakeHls.last;
  for (let i = 0; i < 3; i++) first.emit('error', { fatal: true, type: 'media' });
  expect(first.recoverMediaError).toHaveBeenCalledTimes(2);

  await actions.click(await screen.findByRole('button', { name: 'Спробувати ще раз' }));
  await waitFor(() => expect(FakeHls.last).not.toBe(first));
  expect(first.destroyed).toBe(true);
  expect(screen.queryByText(/не вдалося відтворити/)).not.toBeInTheDocument();
});

it('hides a missing video', async () => {
  mockServer({ [`GET ${path}`]: { status: 404, body: { error: 'video not found' } } });
  openPage(path);
  expect(await screen.findByRole('heading', { name: 'Такої сторінки немає' })).toBeInTheDocument();
});

/** Moves the video like a browser does: jsdom has no playback. */
function screenOf(element: HTMLVideoElement) {
  const state = { readyState: 4, currentTime: 0, paused: true, ended: false };
  for (const key of Object.keys(state) as (keyof typeof state)[]) {
    Object.defineProperty(element, key, { get: () => state[key], set: () => undefined });
  }
  return (event: string, change: Partial<typeof state>) => {
    Object.assign(state, change);
    element.dispatchEvent(new Event(event));
  };
}

async function openTracked(me?: object, reply = { status: 204 }) {
  const calls = mockServer({
    ...(me && { 'GET /me': { status: 200, body: me } }),
    [`GET ${path}`]: { status: 200, body: video },
    [`GET ${path}/similar`]: { status: 200, body: [] },
    [`GET ${path}/comments`]: { status: 200, body: { items: [], nextCursor: null } },
    'GET /channels/c1': { status: 200, body: { ...video.channel, subscriberCount: 0 } },
    'GET /videos': { status: 200, body: { items: [], nextCursor: null } },
    'GET /categories': { status: 200, body: [] },
    [`POST ${path}/watch-events`]: reply,
  });
  const page = openPage(path);
  await screen.findByRole('heading', { name: video.title });
  if (me) await menuItem('link', 'Студія');
  else await screen.findByRole('link', { name: 'Увійти' });
  const events = () =>
    calls
      .filter(({ key }) => key.startsWith('POST'))
      .map(({ body }) => body as { viewId: string; kind: string; positionMs: number });
  return { ...page, events, move: screenOf(screen.getByLabelText<HTMLVideoElement>(video.title)) };
}

const facts = (events: { kind: string; positionMs: number }[]) =>
  events.map(({ kind, positionMs }) => `${kind} ${positionMs}`);

it('reports the start, every ten seconds, pauses and the end of a view', async () => {
  const { events, move } = await openTracked(user);
  vi.useFakeTimers();
  try {
    move('playing', { currentTime: 5, paused: false });
    move('timeupdate', { currentTime: 11 });
    vi.advanceTimersByTime(6000);
    move('playing', {}); // after a wait for the network
    move('timeupdate', { currentTime: 15 });
    vi.advanceTimersByTime(4000);
    move('pause', { currentTime: 16.5, paused: true });
    vi.advanceTimersByTime(60_000);
    move('playing', { paused: false });
    move('pause', { currentTime: 20, paused: true, ended: true });
    move('ended', {});
    move('playing', { currentTime: 0, paused: false, ended: false });
  } finally {
    vi.useRealTimers();
  }
  await waitFor(() =>
    expect(facts(events())).toEqual([
      'start 5000',
      'progress 15000',
      'progress 16500',
      'finish 20000',
      'start 0',
    ]),
  );
  const ids = events().map(({ viewId }) => viewId);
  expect(new Set(ids.slice(0, 4)).size).toBe(1);
  expect(ids[4]).not.toBe(ids[0]);
  expect(events()[0]).toMatchObject({ source: 'external' });
});

it('reports the last position when the tab closes and when the user leaves the page', async () => {
  const { events, move, actions } = await openTracked(user);
  window.dispatchEvent(new Event('pagehide')); // nothing was watched yet
  move('playing', { currentTime: 5, paused: false });
  move('timeupdate', { currentTime: 7 });
  window.dispatchEvent(new Event('pagehide'));
  // The links are loading again: the element is empty, but the user was at the ninth second.
  move('timeupdate', { currentTime: 9 });
  window.dispatchEvent(new Event('pagehide'));
  move('emptied', { currentTime: 0, readyState: 0 });
  window.dispatchEvent(new Event('pagehide'));
  move('playing', { currentTime: 9.5, readyState: 4 });
  await actions.click(screen.getByRole('link', { name: 'lumen-stream, на головну' }));
  await waitFor(() =>
    expect(facts(events())).toEqual([
      'start 5000',
      'progress 7000',
      'progress 9000',
      'progress 9500',
    ]),
  );
});

it('sends nothing for a guest', async () => {
  const { events, move } = await openTracked();
  move('playing', { currentTime: 5, paused: false });
  move('pause', { currentTime: 8, paused: true });
  window.dispatchEvent(new Event('pagehide'));
  expect(events()).toEqual([]);
});

it('goes on when an event cannot be sent', async () => {
  const { events, move } = await openTracked(user, { status: 500 });
  move('playing', { currentTime: 5, paused: false });
  move('pause', { currentTime: 8, paused: true });
  await waitFor(() => expect(events()).toHaveLength(2));
  expect(screen.getByLabelText(video.title)).toBeInTheDocument();
  expect(screen.queryByText(/Сервер тимчасово/)).not.toBeInTheDocument();
});

it.each([
  [0, '0 переглядів'],
  [1, '1 перегляд'],
  [22, '22 перегляди'],
  [11, '11 переглядів'],
])('count(%d) is %s', (n, want) => {
  expect(count(n, { one: 'перегляд', few: 'перегляди', many: 'переглядів' })).toBe(want);
});

it('tells that the viewer has found the video in the search', async () => {
  const card = { ...video, durationMs: 20_000, isShort: false, moment: null };
  const calls = mockServer({
    'GET /me': { status: 200, body: user },
    'GET /categories': { status: 200, body: [] },
    'GET /videos': { status: 200, body: { items: [card], nextCursor: null } },
    [`GET ${path}`]: { status: 200, body: video },
    [`GET ${path}/similar`]: { status: 200, body: [] },
    'GET /channels/c1': { status: 200, body: { ...video.channel, subscriberCount: 0 } },
    [`GET ${path}/comments`]: { status: 200, body: { items: [], nextCursor: null } },
    [`POST ${path}/watch-events`]: { status: 204 },
  });
  const { actions, location } = openPage('/videos?q=Говерла');
  await actions.click(await screen.findByRole('link', { name: video.title }));
  expect(location()).toBe(path); // a shared address must not tell how it was found
  await screen.findByRole('heading', { name: video.title });
  const move = screenOf(screen.getByLabelText<HTMLVideoElement>(video.title));
  move('playing', { currentTime: 0, paused: false });
  await waitFor(() =>
    expect(calls.at(-1)?.body).toMatchObject({ source: 'search', searchQuery: 'Говерла' }),
  );
});
