import { fireEvent, screen, waitFor, within } from '@testing-library/react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import type { Playlist, PlaylistDetails, Video, VideoCard } from '../api/client.ts';
import { mockServer, openPage, user } from '../test/app.tsx';

/** Stands for hls.js: jsdom cannot play videos. */
const { FakeHls } = vi.hoisted(() => {
  class FakeHls {
    static Events = {};
    static isSupported = () => true;
    on = vi.fn();
    once = vi.fn();
    loadSource = vi.fn();
    attachMedia = vi.fn();
    destroy = vi.fn();
  }
  return { FakeHls };
});
vi.mock('hls.js/light', () => ({ default: FakeHls }));

const channel = { id: 'c1', handle: 'karpaty', title: 'Карпати щодня' };
const card = (id: string, title: string): VideoCard => ({
  id,
  title,
  channel,
  thumbnailUrl: null,
  durationMs: 120_000,
  isShort: false,
  viewCount: 3,
  publishedAt: '2026-12-20T09:00:00Z',
});
const list = (id: string, title: string, change: Partial<Playlist> = {}): Playlist => ({
  id,
  ownerId: user.id,
  title,
  isPublic: false,
  itemCount: 0,
  check: null,
  ...change,
});
const me = { status: 200, body: user };
const saved = { status: 204 };

/** One playlist with three videos. */
const details = (change: Partial<PlaylistDetails> = {}): PlaylistDetails => ({
  ...list('p1', 'Гори', { isPublic: true, itemCount: 3 }),
  videos: [card('v1', 'Говерла'), card('v2', 'Петрос'), card('v3', 'Синевир')],
  ...change,
});

const titles = () => screen.getAllByRole('heading', { level: 2 }).map((h) => h.textContent);

beforeEach(() => {
  vi.stubGlobal('scrollTo', vi.fn());
});
afterEach(() => vi.unstubAllGlobals());

it('creates, changes and deletes a playlist', async () => {
  let playlists: Playlist[] = [];
  const calls = mockServer({
    'GET /me': me,
    'GET /playlists': () => ({ status: 200, body: playlists }),
    'POST /playlists': (body) => {
      playlists = [{ ...list('p1', ''), ...(body as object) }];
      return { status: 201, body: playlists[0] };
    },
    'PUT /playlists/p1': (body) => {
      playlists = [{ ...list('p1', ''), ...(body as object) }];
      return { status: 200, body: playlists[0] };
    },
    'DELETE /playlists/p1': () => {
      playlists = [];
      return { status: 404, body: { error: 'playlist not found' } }; // deleted in another tab
    },
  });
  const { actions } = openPage('/playlists');

  await screen.findByText('У вас ще немає плейлистів.');
  await actions.click(screen.getByRole('button', { name: 'Створити плейлист' }));
  await actions.click(screen.getByRole('button', { name: 'Створити' }));
  expect(screen.getByText('Вкажіть назву')).toBeInTheDocument();
  await actions.type(screen.getByLabelText('Назва плейлиста'), ' Гори ');
  await actions.click(screen.getByRole('button', { name: 'Створити' }));

  expect(await screen.findByRole('link', { name: 'Гори' })).toHaveAttribute(
    'href',
    '/playlists/p1',
  );
  expect(screen.getByText('Приватний · 0 відео')).toBeInTheDocument();
  expect(screen.queryByRole('dialog')).not.toBeInTheDocument();

  await actions.click(screen.getByRole('button', { name: 'Змінити «Гори»' }));
  const row = within(screen.getByRole('dialog', { name: 'Змінити «Гори»' }));
  await actions.click(row.getByRole('checkbox'));
  await actions.click(row.getByRole('button', { name: 'Зберегти' }));
  expect(await screen.findByText('Публічний · 0 відео')).toBeInTheDocument();
  expect(calls.filter(({ body }) => body).map(({ body }) => body)).toEqual([
    { title: 'Гори', isPublic: false },
    { title: 'Гори', isPublic: true },
  ]);

  await actions.click(screen.getByRole('button', { name: 'Видалити «Гори»' }));
  expect(calls.some(({ key }) => key.startsWith('DELETE'))).toBe(false);
  await actions.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Видалити' }));
  expect(await screen.findByText('У вас ще немає плейлистів.')).toBeInTheDocument();
});

it('tells the owner why others do not see a public playlist', async () => {
  const waiting = { check: { status: 'moderation', reason: null }, isPublic: true } as const;
  const rejected = { status: 'rejected', reason: 'Образа в назві' } as const;
  mockServer({
    'GET /me': me,
    'GET /playlists': {
      status: 200,
      body: [
        list('p1', 'Гори', waiting),
        list('p2', 'Море', { check: rejected }),
        list('p3', 'Ліс', { check: { status: 'published', reason: null }, isPublic: true }),
      ],
    },
    'GET /playlists/p1': { status: 200, body: details(waiting) },
  });
  const { actions } = openPage('/playlists');
  const row = async (name: string) =>
    within((await screen.findByRole('link', { name })).closest('li') as HTMLElement);
  const hidden = 'Інші відкриють плейлист, коли його назву схвалять.';

  expect((await row('Гори')).getByText('На перевірці')).toBeVisible();
  expect((await row('Гори')).getByText(hidden)).toBeVisible();
  expect((await row('Море')).getByText('Відхилено')).toBeVisible();
  expect((await row('Море')).getByText('Образа в назві')).toBeVisible();
  // It is private anyway.
  expect((await row('Море')).queryByText(hidden)).not.toBeInTheDocument();
  expect((await row('Ліс')).queryByText('Опубліковано')).not.toBeInTheDocument();

  await actions.click(screen.getByRole('link', { name: 'Гори' }));
  expect(await screen.findByRole('heading', { name: 'Гори', level: 1 })).toBeVisible();
  expect(screen.getByText('На перевірці')).toBeVisible();
});

it('explains the limit of playlists', async () => {
  mockServer({
    'GET /me': me,
    'GET /playlists': { status: 200, body: [] },
    'POST /playlists': { status: 409, body: { error: 'too many' } },
  });
  const { actions } = openPage('/playlists');
  await actions.click(await screen.findByRole('button', { name: 'Створити плейлист' }));
  await actions.type(screen.getByLabelText('Назва плейлиста'), 'Гори{Enter}');
  expect(await screen.findByText(/У вас уже 200 плейлистів/)).toBeInTheDocument();
});

it('shows a public playlist to a guest without the tools of the owner', async () => {
  mockServer({ 'GET /playlists/p1': { status: 200, body: details() } });
  openPage('/playlists/p1');
  await screen.findByRole('heading', { name: 'Гори' });
  expect(titles()).toEqual(['Говерла', 'Петрос', 'Синевир']);
  expect(screen.queryByRole('button', { name: /Вище|Нижче|Прибрати/ })).not.toBeInTheDocument();
});

it('shows a private playlist of someone else as a missing page', async () => {
  mockServer({ 'GET /playlists/p1': { status: 404, body: { error: 'playlist not found' } } });
  openPage('/playlists/p1');
  expect(await screen.findByRole('heading', { level: 1 })).not.toHaveTextContent('Гори');
  expect(screen.queryByRole('alert')).not.toBeInTheDocument();
});

it('moves and removes videos from the keyboard', async () => {
  const calls = mockServer({
    'GET /me': me,
    'GET /playlists/p1': { status: 200, body: details() },
    'PUT /playlists/p1/videos': saved,
    'DELETE /playlists/p1/videos/v2': saved,
  });
  const { actions } = openPage('/playlists/p1');

  const up = await screen.findByRole('button', { name: 'Вище: «Петрос»' });
  up.focus();
  await actions.keyboard('{Enter}');
  expect(await screen.findByText('Місце 1 з 3')).toBeInTheDocument();
  expect(titles()).toEqual(['Петрос', 'Говерла', 'Синевир']);
  expect(up).toHaveFocus();

  // The first video cannot go higher.
  await actions.keyboard('{Enter}');
  const orders = calls.filter(({ key }) => key === 'PUT /playlists/p1/videos');
  expect(orders.map(({ body }) => body)).toEqual([{ videoIds: ['v2', 'v1', 'v3'] }]);

  await actions.click(screen.getByRole('button', { name: 'Прибрати «Петрос» з плейлиста' }));
  await waitFor(() => expect(titles()).toEqual(['Говерла', 'Синевир']));
  expect(screen.getByText('Публічний · 2 відео')).toBeInTheDocument();
});

it('moves a video with a pointer', async () => {
  const calls = mockServer({
    'GET /me': me,
    'GET /playlists/p1': { status: 200, body: details() },
    'PUT /playlists/p1/videos': saved,
  });
  const { actions } = openPage('/playlists/p1');
  await screen.findByRole('heading', { name: 'Гори' });
  const rows = screen.getAllByRole('listitem').filter((row) => row.closest('ol'));
  // jsdom has no layout: three rows of 100 pixels in the middle of the window.
  rows.forEach((row, i) => {
    row.getBoundingClientRect = () => new DOMRect(0, 200 + i * 100, 300, 100);
  });
  const handle = rows[0]?.querySelector('.drag-handle');
  if (!handle) throw new Error('The row has no handle');
  const press = (y: number) => fireEvent.pointerDown(handle, { button: 0, clientY: y });
  const move = (y: number) => fireEvent.pointerMove(window, { clientY: y });
  const orders = () => calls.filter(({ key }) => key.startsWith('PUT')).map((call) => call.body);

  // Escape leaves everything as it was.
  press(250);
  move(460);
  await waitFor(() => expect(rows[2]).toHaveStyle({ transform: 'translateY(-100px)' }));
  await actions.keyboard('{Escape}');
  fireEvent.pointerUp(window);
  expect(rows[2]).not.toHaveAttribute('style', expect.stringContaining('transform'));
  expect(orders()).toEqual([]);

  press(250);
  move(380);
  await waitFor(() => expect(rows[1]).toHaveStyle({ transform: 'translateY(-100px)' }));
  fireEvent.pointerUp(window);
  await waitFor(() => expect(titles()).toEqual(['Петрос', 'Говерла', 'Синевир']));
  expect(orders()).toEqual([{ videoIds: ['v2', 'v1', 'v3'] }]);
});

it('takes the cover from the first video of a playlist on the screen', async () => {
  vi.stubGlobal(
    'IntersectionObserver',
    class {
      constructor(private readonly onChange: (entries: object[]) => void) {}
      observe = () => this.onChange([{ isIntersecting: true }]);
      disconnect = vi.fn();
    },
  );
  const calls = mockServer({
    'GET /me': me,
    'GET /playlists': {
      status: 200,
      body: [list('p1', 'Гори', { itemCount: 3 }), list('p2', 'Порожній')],
    },
    'GET /playlists/p1': {
      status: 200,
      body: details({ videos: [{ ...card('v1', 'Говерла'), thumbnailUrl: '/media/v1.jpg?a=1' }] }),
    },
  });
  openPage('/playlists');
  const link = await screen.findByRole('link', { name: 'Гори' });
  await waitFor(() =>
    expect(link.closest('li')?.querySelector('img')).toHaveAttribute('src', '/media/v1.jpg?a=1'),
  );
  // An empty playlist has nothing to ask for.
  expect(calls.some(({ key }) => key === 'GET /playlists/p2')).toBe(false);
});

it('takes a move back and loads the list again when it has changed', async () => {
  let body = details();
  mockServer({
    'GET /me': me,
    'GET /playlists/p1': () => ({ status: 200, body }),
    'PUT /playlists/p1/videos': () => {
      body = details({ videos: [card('v1', 'Говерла'), card('v3', 'Синевир')], itemCount: 2 });
      return { status: 409, body: { error: 'changed' } };
    },
  });
  const { actions } = openPage('/playlists/p1');
  await actions.click(await screen.findByRole('button', { name: 'Нижче: «Петрос»' }));
  expect(await screen.findByText(/тим часом змінився/)).toBeInTheDocument();
  await waitFor(() => expect(titles()).toEqual(['Говерла', 'Синевир']));
  expect(screen.getByText(/тим часом змінився/)).toBeInTheDocument();
});

const video: Video = {
  ...card('v1', 'Говерла'),
  description: '',
  status: 'published',
  category: { id: 7, slug: 'travel', name: 'Подорожі', nameEn: 'Travel' },
  tags: [],
  likeCount: 0,
  isLiked: false,
  resumeAtMs: null,
};
const videoPage = {
  'GET /videos/v1': { status: 200, body: video },
  'GET /videos/v1/comments': { status: 200, body: { items: [], nextCursor: null } },
  'GET /channels/c1': {
    status: 200,
    body: { ...channel, description: '', subscriberCount: 0, isSubscribed: false, check: null },
  },
};

it('sends a guest from the video page to sign in', async () => {
  mockServer(videoPage);
  const { actions, location } = openPage('/videos/v1');
  await actions.click(await screen.findByRole('button', { name: 'Додати до плейлиста' }));
  await screen.findByRole('heading', { name: 'Вхід' });
  expect(location()).toBe('/login?next=%2Fvideos%2Fv1');
});

it('marks the playlists of a video', async () => {
  const inside = new Set(['p2']);
  let full = true;
  const calls = mockServer({
    ...videoPage,
    'GET /me': me,
    'GET /playlists': () => ({
      status: 200,
      body: [list('p1', 'Гори'), list('p2', 'Море')].map((p) => ({
        ...p,
        itemCount: inside.has(p.id) ? 1 : 0,
        containsVideo: inside.has(p.id),
      })),
    }),
    'PUT /playlists/p1/videos/v1': () => {
      if (full) return { status: 409, body: { error: 'full' } };
      inside.add('p1');
      return saved;
    },
    'DELETE /playlists/p2/videos/v1': () => {
      inside.delete('p2');
      return saved;
    },
  });
  const { actions } = openPage('/videos/v1');
  const open = await screen.findByRole('button', { name: 'Додати до плейлиста' });
  await screen.findByRole('button', { name: 'Підписатися' });
  expect(calls.some(({ key }) => key === 'GET /playlists')).toBe(false);
  await actions.click(open);

  const mountains = await screen.findByRole('checkbox', { name: /Гори/ });
  const sea = screen.getByRole('checkbox', { name: /Море/ });
  expect(mountains).not.toBeChecked();
  expect(sea).toBeChecked();
  expect(calls.find(({ key }) => key === 'GET /playlists')?.query).toEqual({ videoId: 'v1' });

  await actions.click(mountains);
  expect(await screen.findByText(/вже 500 відео/)).toBeInTheDocument();
  expect(mountains).not.toBeChecked();

  full = false;
  await actions.click(mountains);
  await actions.click(sea);
  await waitFor(() => expect(sea).not.toBeChecked());
  expect(mountains).toBeChecked();
  expect([...inside]).toEqual(['p1']);
});

it('creates a playlist from the video page without copies after a failure', async () => {
  let playlists: Playlist[] = [];
  mockServer({
    ...videoPage,
    'GET /me': me,
    'GET /playlists': () => ({ status: 200, body: playlists }),
    'POST /playlists': () => {
      playlists = [list('p1', 'Гори', { containsVideo: false })];
      return { status: 201, body: playlists[0] };
    },
    'PUT /playlists/p1/videos/v1': { status: 500, body: { error: 'boom' } },
  });
  const { actions } = openPage('/videos/v1');
  await screen.findByRole('button', { name: 'Підписатися' });
  await actions.click(screen.getByRole('button', { name: 'Додати до плейлиста' }));
  await actions.type(await screen.findByLabelText('Назва плейлиста'), 'Гори{Enter}');

  expect(await screen.findByText(/створено, але відео не додано/)).toBeInTheDocument();
  expect(await screen.findByRole('checkbox', { name: /Гори/ })).not.toBeChecked();
  expect(screen.getByLabelText('Назва плейлиста')).toHaveValue('');
});
