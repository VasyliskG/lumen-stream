import { act, fireEvent, screen, waitFor, within } from '@testing-library/react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import type { Short, VideoCard } from '../api/client.ts';
import { mockServer, openPage, user } from '../test/app.tsx';
import { reportBandwidth } from './network.ts';

/** Stands for hls.js: jsdom cannot play videos. */
const { FakeHls } = vi.hoisted(() => {
  class FakeHls {
    static Events = { FRAG_BUFFERED: 'buffered', ERROR: 'error' };
    static ErrorDetails = {};
    static ErrorTypes = {};
    static all: FakeHls[] = [];
    static isSupported = () => true;
    static playing = () =>
      FakeHls.all.filter((hls) => !hls.destroyed).map((hls) => hls.source.split('/')[4] ?? '');
    source = '';
    destroyed = false;
    bandwidthEstimate = 5_000_000;
    config = { maxMaxBufferLength: 600 };
    on = vi.fn();
    once = vi.fn();
    attachMedia = vi.fn();
    constructor(readonly options: object) {
      FakeHls.all.push(this);
    }
    loadSource(url: string) {
      this.source = url;
    }
    destroy() {
      this.destroyed = true;
    }
  }
  return { FakeHls };
});
vi.mock('hls.js/light', () => ({ default: FakeHls }));

const height = 600;

const card = (id: string): VideoCard => ({
  id,
  title: `Відео ${id}`,
  channel: { id: 'c1', handle: 'karpaty', title: 'Карпати щодня' },
  thumbnailUrl: null,
  durationMs: 12_000,
  isShort: true,
  viewCount: 5,
  publishedAt: '2026-12-24T09:00:00Z',
});
const short = (id: string, change: Partial<Short> = {}): Short => ({
  video: card(id),
  description: '',
  playlistUrl: `/api/v1/videos/${id}/hls/master.m3u8`,
  width: 1080,
  height: 1920,
  likeCount: 3,
  commentCount: 2,
  isLiked: false,
  isSubscribed: false,
  source: 'popular',
  similarTo: null,
  ...change,
});
const page = (items: Short[], nextCursor: string | null = null) => ({
  status: 200,
  body: { items, nextCursor },
});
const five = page(['v1', 'v2', 'v3', 'v4', 'v5'].map((id) => short(id)));
const signedIn = { 'GET /me': { status: 200, body: user } };
const events = Object.fromEntries(
  ['v1', 'v2', 'v3'].map((id) => [`POST /videos/${id}/watch-events`, { status: 204 }]),
);

const play = vi.fn<(this: HTMLMediaElement) => Promise<void>>();

beforeEach(() => {
  FakeHls.all = [];
  reportBandwidth(5_000_000);
  vi.stubGlobal('scrollTo', vi.fn());
  vi.stubGlobal('matchMedia', () => ({ matches: false }));
  play.mockReset().mockResolvedValue();
  vi.spyOn(HTMLMediaElement.prototype, 'play').mockImplementation(play);
  vi.spyOn(HTMLMediaElement.prototype, 'pause').mockImplementation(() => undefined);
  vi.spyOn(HTMLMediaElement.prototype, 'readyState', 'get').mockReturnValue(4);
  vi.spyOn(Element.prototype, 'clientHeight', 'get').mockReturnValue(height);
  Element.prototype.scrollTo = function (this: Element, options) {
    this.scrollTop = (options as ScrollToOptions).top ?? 0;
    fireEvent.scroll(this);
  } as Element['scrollTo'];
});
afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  Reflect.deleteProperty(Element.prototype, 'scrollTo');
  Reflect.deleteProperty(navigator, 'connection');
});

const shown = (id: string) => screen.findByRole('heading', { name: `Відео ${id}` });
const playerOf = (id: string) => screen.getByLabelText<HTMLVideoElement>(`Відео ${id}`);
/** The button of the first video. jsdom does not know "inert", so it sees the next one too. */
async function firstButton(name: string) {
  const [button] = await screen.findAllByRole('button', { name });
  if (!button) throw new Error(`No button ${name}`);
  return button;
}
const kinds = (calls: { key: string; body: unknown }[], id: string) =>
  calls
    .filter(({ key }) => key === `POST /videos/${id}/watch-events`)
    .map(({ body }) => (body as { kind: string }).kind);

it('goes through the videos and keeps three players', async () => {
  mockServer({ 'GET /shorts': five });
  const { actions, location } = openPage('/shorts');
  await shown('v1');
  await waitFor(() => expect(location()).toBe('/shorts/v1'));
  await waitFor(() => expect(FakeHls.playing()).toEqual(['v1', 'v2']));
  const [first, second] = FakeHls.all;
  expect(first?.config.maxMaxBufferLength).toBe(600);
  // The next video loads only its first segment.
  expect(second?.config.maxMaxBufferLength).toBe(1);

  await actions.keyboard('{ArrowDown}');
  await waitFor(() => expect(location()).toBe('/shorts/v2'));
  expect(second?.config.maxMaxBufferLength).toBe(600);
  await actions.keyboard('{ArrowDown}');
  await waitFor(() => expect(FakeHls.playing().sort()).toEqual(['v2', 'v3', 'v4']));
  expect(document.querySelectorAll('video')).toHaveLength(3);
  expect(screen.getByText('Відео v3', { selector: '[role=status]' })).toBeInTheDocument();

  await actions.click(screen.getByRole('button', { name: 'Попереднє відео' }));
  await waitFor(() => expect(location()).toBe('/shorts/v2'));
});

it('takes one movement of the wheel for one video', async () => {
  mockServer({ 'GET /shorts': five });
  const { location } = openPage('/shorts');
  await shown('v1');
  const scroller = playerOf('v1').closest('.shorts-scroll');
  if (!scroller) throw new Error('No feed');
  const wheel = (timeStamp: number, deltaY = 100) => {
    const event = new WheelEvent('wheel', { deltaY, bubbles: true, cancelable: true });
    Object.defineProperty(event, 'timeStamp', { value: timeStamp });
    fireEvent(scroller, event);
  };
  [1000, 1050, 1100, 1200].forEach((at) => wheel(at));
  await waitFor(() => expect(location()).toBe('/shorts/v2'));
  wheel(2000);
  await waitFor(() => expect(location()).toBe('/shorts/v3'));
  wheel(3000, -100);
  await waitFor(() => expect(location()).toBe('/shorts/v2'));
});

it('starts from the video of the address', async () => {
  const calls = mockServer({ 'GET /shorts': page([short('v7')]) });
  openPage('/shorts/v7');
  await shown('v7');
  expect(calls.find(({ key }) => key === 'GET /shorts')?.query).toEqual({
    start: 'v7',
    limit: '10',
  });
});

it('says that there is no such video', async () => {
  mockServer({ 'GET /shorts': { status: 404, body: { error: 'video not found' } } });
  openPage('/shorts/v7');
  expect(await screen.findByRole('heading', { name: 'Такої сторінки немає' })).toBeVisible();
});

it('begins again when its section is chosen once more', async () => {
  const calls = mockServer({ 'GET /shorts': five });
  const { actions, location } = openPage('/shorts/v1');
  await shown('v1');
  await actions.keyboard('{ArrowDown}');
  await waitFor(() => expect(location()).toBe('/shorts/v2'));
  await actions.click(screen.getByRole('link', { name: 'Короткі' }));
  await waitFor(() => expect(location()).toBe('/shorts/v1'));
  expect(calls.filter(({ key }) => key === 'GET /shorts').map(({ query }) => query)).toEqual([
    { start: 'v1', limit: '10' },
    { limit: '10' },
  ]);
});

it('loads the next page in advance and starts anew when the order is forgotten', async () => {
  const calls = mockServer({
    'GET /shorts': (_body, { cursor, start }) =>
      cursor
        ? { status: 400, body: { error: 'cursor is not valid' } }
        : start === 'v1'
          ? page([short('v1'), short('v9')])
          : page([short('v1'), short('v2')], 'next'),
  });
  openPage('/shorts');
  await waitFor(() => expect(screen.getAllByText('Відео v9').length).toBeGreaterThan(0));
  expect(calls.filter(({ key }) => key === 'GET /shorts').map(({ query }) => query)).toEqual([
    { limit: '10' },
    { cursor: 'next', limit: '10' },
    { start: 'v1', limit: '10' },
  ]);
});

it('loads nothing in advance when the viewer saves traffic', async () => {
  const connection = Object.assign(new EventTarget(), { saveData: true });
  Object.defineProperty(navigator, 'connection', { value: connection, configurable: true });
  mockServer({ 'GET /shorts': five });
  const { actions } = openPage('/shorts');
  await waitFor(() => expect(FakeHls.playing()).toEqual(['v1']));
  await actions.keyboard('{ArrowDown}');
  await waitFor(() => expect(FakeHls.playing()).toEqual(['v2']));
});

it('plays without sound when the browser refuses, and turns it on for all videos', async () => {
  play.mockImplementation(function (this: HTMLMediaElement) {
    return this.muted
      ? Promise.resolve()
      : Promise.reject(new DOMException('no gesture', 'NotAllowedError'));
  });
  mockServer({ 'GET /shorts': five });
  const { actions } = openPage('/shorts');
  const button = await screen.findByText('Увімкнути звук');
  expect(playerOf('v1').muted).toBe(true);
  play.mockResolvedValue();
  await actions.click(button);
  expect(playerOf('v1').muted).toBe(false);
  await actions.keyboard('{ArrowDown}');
  await shown('v2');
  expect(playerOf('v2').muted).toBe(false);
  // The letter of the same key in the Ukrainian layout.
  fireEvent.keyDown(document.body, { key: 'ь', code: 'KeyM' });
  expect(playerOf('v2').muted).toBe(true);
  fireEvent.keyDown(document.body, { key: 'ь', code: 'KeyM' });
});

it('likes and subscribes without asking for the video or the channel', async () => {
  let isLikeBroken = false;
  const calls = mockServer({
    ...signedIn,
    ...events,
    'GET /shorts': five,
    'PUT /videos/v1/like': () => ({ status: isLikeBroken ? 500 : 204 }),
    'DELETE /videos/v1/like': { status: 500 },
    'PUT /channels/c1/subscription': { status: 204 },
  });
  const { actions } = openPage('/shorts');
  const like = await firstButton('Подобається · 3');
  await actions.click(like);
  expect(await screen.findByRole('button', { name: 'Подобається · 4', pressed: true })).toBe(like);
  isLikeBroken = true;
  await actions.click(like);
  await screen.findByText(/Сервер тимчасово не працює/);
  expect(like).toHaveAccessibleName('Подобається · 4');

  await actions.click(await firstButton('Підписатися'));
  // The next video is of the same channel.
  await waitFor(() => expect(screen.getAllByText('Підписано')).toHaveLength(2));
  expect(calls.filter(({ key }) => key.startsWith('GET ')).map(({ key }) => key)).toEqual([
    'GET /me',
    'GET /shorts',
  ]);
});

it('shows the comments over the video and leaves the keys to the text', async () => {
  mockServer({
    ...signedIn,
    ...events,
    'GET /shorts': five,
    'GET /videos/v1/comments': { status: 200, body: { items: [], nextCursor: null } },
    'POST /videos/v1/comments': {
      status: 202,
      body: {
        id: 'k1',
        author: { id: user.id, displayName: user.displayName },
        body: 'Гарно',
        status: 'moderation',
        reason: null,
        isDeleted: false,
        replyCount: 0,
        hasOwnHiddenReplies: false,
        createdAt: '2026-12-29T09:00:00Z',
        updatedAt: '2026-12-29T09:00:00Z',
      },
    },
  });
  const { actions, location } = openPage('/shorts/v1');
  const button = await firstButton('Коментарі · 2');
  await actions.click(button);
  const text = await screen.findByLabelText('Ваш коментар');
  await actions.type(text, 'Гарно m');
  await actions.keyboard('{ArrowDown}{Escape}');
  expect(location()).toBe('/shorts/v1');
  expect(text).toHaveValue('Гарно m');
  expect(screen.getByRole('button', { name: 'Пауза' })).toBeInTheDocument();
  await actions.click(screen.getByRole('button', { name: 'Коментувати' }));
  await waitFor(() => expect(button).toHaveAccessibleName('Коментарі · 3'));

  await actions.click(screen.getByRole('button', { name: 'Закрити коментарі' }));
  expect(button).toHaveFocus();
  await actions.keyboard('{ArrowDown}');
  await shown('v2');
  // The button of the previous video does not work any more.
  expect(button).not.toHaveFocus();
});

it('tells the server about a skipped video, but not about one that was watched', async () => {
  const calls = mockServer({ ...signedIn, ...events, 'GET /shorts': five });
  const { actions, location } = openPage('/shorts/v1');
  await shown('v1');
  await waitFor(() => expect(calls.some(({ key }) => key === 'GET /me')).toBe(true));
  await act(() => new Promise((resolve) => setTimeout(resolve)));
  const begin = (id: string) => fireEvent(playerOf(id), new Event('playing'));

  begin('v1');
  await actions.keyboard('{ArrowDown}');
  await waitFor(() => expect(location()).toBe('/shorts/v2'));
  await waitFor(() => expect(kinds(calls, 'v1')).toEqual(['start', 'skip']));

  // One full round, and the next one has begun.
  begin('v2');
  playerOf('v2').currentTime = 12;
  fireEvent(playerOf('v2'), new Event('ended'));
  begin('v2');
  await actions.keyboard('{ArrowDown}');
  await waitFor(() => expect(location()).toBe('/shorts/v3'));
  await waitFor(() => expect(kinds(calls, 'v2').slice(0, 3)).toEqual(['start', 'finish', 'start']));
  expect(kinds(calls, 'v2')).not.toContain('skip');
  const views = calls
    .filter(({ key }) => key === 'POST /videos/v2/watch-events')
    .map(({ body }) => (body as { viewId: string }).viewId);
  expect(new Set(views).size).toBe(2);
  const sourceOf = (id: string) =>
    (calls.find(({ key }) => key === `POST /videos/${id}/watch-events`)?.body as object) ?? {};
  expect(sourceOf('v1')).toMatchObject({ source: 'external' }); // the address was opened
  expect(sourceOf('v2')).toMatchObject({ source: 'shorts' });

  // Back is not "went on".
  begin('v3');
  await actions.keyboard('{ArrowUp}');
  await waitFor(() => expect(location()).toBe('/shorts/v2'));
  expect(kinds(calls, 'v3')).not.toContain('skip');
});

it('hides a video or a channel and goes on from the same place', async () => {
  const other = { id: 'c2', handle: 'more', title: 'Море' };
  mockServer({
    ...signedIn,
    ...events,
    'GET /shorts': page([
      short('v1'),
      short('v2', { video: { ...card('v2'), channel: other } }),
      short('v3'),
    ]),
    'PUT /me/hidden-channels/c1': { status: 204 },
    'DELETE /me/hidden-channels/c1': { status: 204 },
  });
  const { actions, location } = openPage('/shorts');
  await shown('v1');
  const [button] = await screen.findAllByRole('button', {
    name: 'Не рекомендувати канал',
    hidden: true,
  });
  if (!button) throw new Error('No button');
  await actions.click(button);
  const undo = await screen.findByRole('button', { name: 'Скасувати' });
  expect(undo).toHaveFocus();
  // The hidden video does not play, and v3 of the same channel is gone.
  await waitFor(() => expect(FakeHls.playing()).toEqual(['v2']));
  await actions.click(undo);
  await waitFor(() => expect(FakeHls.playing().sort()).toEqual(['v1', 'v2']));

  const [again] = await screen.findAllByRole('button', {
    name: 'Не рекомендувати канал',
    hidden: true,
  });
  if (!again) throw new Error('No button');
  await actions.click(again);
  await actions.keyboard('{ArrowDown}');
  await waitFor(() => expect(location()).toBe('/shorts/v2'));
  await actions.keyboard('{ArrowDown}');
  expect(await screen.findByText(/Це всі короткі відео/)).toBeVisible();
});

it('stands on the home page and leads to the feed', async () => {
  mockServer({
    'GET /feed': { status: 200, body: { items: [], nextCursor: null } },
    'GET /shorts': page([short('v1'), short('v2')]),
  });
  openPage('/');
  const heading = await screen.findByRole('heading', { name: 'Короткі' });
  const shelf = heading.closest('li');
  if (!shelf) throw new Error('No shelf');
  expect(within(shelf).getByRole('link', { name: 'Відео v2' })).toHaveAttribute(
    'href',
    '/shorts/v2',
  );
});

it('has a tab on the page of a channel', async () => {
  mockServer({
    'GET /channels/c1': {
      status: 200,
      body: { ...card('v1').channel, description: '', subscriberCount: 1, isSubscribed: false },
    },
    'GET /channels/c1/videos': (_body, { format }) => ({
      status: 200,
      body: { items: format === 'short' ? [card('v1')] : [], nextCursor: null },
    }),
  });
  const { actions, location } = openPage('/channels/c1');
  expect(await screen.findByText(/Тут лише короткі відео/)).toBeVisible();
  const tabs = within(screen.getByRole('navigation', { name: 'Розділи каналу' }));
  await actions.click(tabs.getByRole('link', { name: 'Короткі' }));
  expect(location()).toBe('/channels/c1/shorts');
  expect(await screen.findByRole('link', { name: 'Відео v1' })).toHaveAttribute(
    'href',
    '/shorts/v1',
  );
});

it('opens from the catalog and the history', async () => {
  mockServer({
    ...signedIn,
    'GET /categories': { status: 200, body: [] },
    'GET /videos': { status: 200, body: { items: [card('v1')], nextCursor: null } },
    'GET /history': {
      status: 200,
      body: {
        items: [
          {
            video: card('v2'),
            positionMs: 1,
            isFinished: false,
            watchedAt: '2026-12-29T09:00:00Z',
          },
        ],
        nextCursor: null,
      },
    },
  });
  const { actions } = openPage('/videos');
  expect(await screen.findByRole('link', { name: 'Відео v1' })).toHaveAttribute(
    'href',
    '/shorts/v1',
  );
  await actions.click(screen.getByRole('link', { name: 'Історія' }));
  expect(await screen.findByRole('link', { name: 'Відео v2' })).toHaveAttribute(
    'href',
    '/shorts/v2',
  );
});
