import { screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import type { Video } from '../api/client.ts';
import { mockServer, openPage, user } from '../test/app.tsx';
import { count } from '../ui/format.ts';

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
    nextLevel = -1;
    destroyed = false;
    recoverMediaError = vi.fn();
    startLoad = vi.fn();
    stopLoad = vi.fn();
    once = vi.fn();
    attachMedia = vi.fn();
    constructor(readonly config: { startPosition: number }) {
      FakeHls.last = this;
    }
    on(event: string, listener: Listener) {
      this.listeners.set(event, listener);
    }
    emit(event: string, data: Record<string, unknown> = {}) {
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
  category: { id: 7, slug: 'travel', name: 'Подорожі' },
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
const manifest = `/api/v1${path}/hls/master.m3u8`;

async function open(change: Partial<Video> = {}, me?: object) {
  mockServer({
    ...(me && { 'GET /me': { status: 200, body: { ...user, ...me } } }),
    [`GET ${path}`]: { status: 200, body: { ...video, ...change } },
    [`GET ${path}/comments`]: { status: 200, body: { items: [], nextCursor: null } },
  });
  const page = openPage(path);
  await screen.findByRole('heading', { name: video.title });
  await waitFor(() => expect(FakeHls.last.sources).toEqual([manifest]));
  return page;
}

beforeEach(() => vi.stubGlobal('scrollTo', vi.fn()));
afterEach(() => vi.unstubAllGlobals());

it('shows a published video to everyone and starts where the viewer stopped', async () => {
  await open();
  expect(screen.getByText('Карпати щодня')).toBeInTheDocument();
  expect(screen.getByText(/1\s234 перегляди/)).toBeInTheDocument();
  expect(screen.getByText('гори')).toBeInTheDocument();
  expect(screen.queryByText(/ще не опубліковане/)).not.toBeInTheDocument();
  expect(screen.queryByRole('link', { name: 'Редагувати' })).not.toBeInTheDocument();
  expect(FakeHls.last.config.startPosition).toBe(5);
});

it('tells the author that others do not see the video yet', async () => {
  await open({ status: 'moderation', publishedAt: null }, { channelId: 'c1' });
  expect(screen.getByText(/ще не опубліковане/)).toBeInTheDocument();
  expect(await screen.findByRole('link', { name: 'Редагувати' })).toHaveAttribute(
    'href',
    `/studio${path}`,
  );
});

it('lets the viewer choose the quality', async () => {
  const { actions } = await open();
  expect(screen.queryByLabelText('Якість')).not.toBeInTheDocument();
  FakeHls.last.emit('parsed', { levels: [{ name: '360p' }, { name: '720p' }] });
  FakeHls.last.emit('switched', { level: 1 });

  const select = await screen.findByLabelText('Якість');
  expect(await screen.findByRole('option', { name: 'Автоматично (720p)' })).toBeInTheDocument();
  await actions.selectOptions(select, '360p');
  expect(FakeHls.last.nextLevel).toBe(0);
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

it.each([
  [0, '0 переглядів'],
  [1, '1 перегляд'],
  [22, '22 перегляди'],
  [11, '11 переглядів'],
])('count(%d) is %s', (n, want) => {
  expect(count(n, { one: 'перегляд', few: 'перегляди', many: 'переглядів' })).toBe(want);
});
