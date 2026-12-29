import { screen, waitFor, within } from '@testing-library/react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import type { FeedItem } from '../api/client.ts';
import { mockServer, openPage, user } from '../test/app.tsx';

const channel = (id: string) => ({ id, handle: id, title: `Канал ${id}` });
const item = (id: string, change: Partial<FeedItem> = {}, channelId = `c-${id}`): FeedItem => ({
  video: {
    id,
    title: `Відео ${id}`,
    channel: channel(channelId),
    thumbnailUrl: null,
    durationMs: 65_000,
    isShort: false,
    viewCount: 5,
    publishedAt: '2026-12-24T09:00:00Z',
  },
  source: 'popular',
  similarTo: null,
  isSubscribed: false,
  ...change,
});
const page = (items: unknown[], nextCursor: string | null = null) => ({
  status: 200,
  body: { items, nextCursor },
});
const signedIn = { 'GET /me': { status: 200, body: user } };
const done = { status: 204 };

beforeEach(() => vi.stubGlobal('scrollTo', vi.fn()));
afterEach(() => vi.unstubAllGlobals());

/** jsdom cannot open a popover, so its items are always hidden. */
async function inMenu(video: string, name: string) {
  const button = await screen.findByRole('button', { name: `Рекомендації: Відео ${video}` });
  const menu = document.getElementById(button.getAttribute('popovertarget') ?? '');
  if (!menu) throw new Error('The button has no menu');
  return within(menu).getByRole('button', { name, hidden: true });
}
const titles = () =>
  screen.queryAllByRole('heading', { level: 2 }).map((heading) => heading.textContent);

it('hides a video at once and brings it back to its place', async () => {
  const calls = mockServer({
    ...signedIn,
    'GET /feed': page([item('v1'), item('v2'), item('v3')]),
    'PUT /me/hidden-videos/v2': done,
    'DELETE /me/hidden-videos/v2': done,
  });
  const { actions } = openPage('/');
  await actions.click(await inMenu('v2', 'Не цікавить'));
  expect(titles()).toEqual(['Відео v1', 'Відео v3']);
  const undo = screen.getByRole('button', { name: 'Скасувати' });
  expect(undo).toHaveFocus();
  expect(undo).toHaveAccessibleDescription(/Відео приховано/);

  await actions.click(undo);
  expect(titles()).toEqual(['Відео v1', 'Відео v2', 'Відео v3']);
  expect(screen.getByRole('button', { name: 'Рекомендації: Відео v2' })).toHaveFocus();
  await waitFor(() =>
    expect(calls.map(({ key }) => key).filter((key) => key.includes('hidden'))).toEqual([
      'PUT /me/hidden-videos/v2',
      'DELETE /me/hidden-videos/v2',
    ]),
  );
  // The other videos must not move.
  expect(calls.filter(({ key }) => key === 'GET /feed')).toHaveLength(1);
});

it('returns the video when the server fails', async () => {
  mockServer({
    ...signedIn,
    'GET /feed': page([item('v1')]),
    'PUT /me/hidden-videos/v1': { status: 500 },
  });
  const { actions } = openPage('/');
  await actions.click(await inMenu('v1', 'Не цікавить'));
  expect(await screen.findByText(/Сервер тимчасово не працює/)).toBeVisible();
  expect(titles()).toEqual(['Відео v1']);
});

it('hides all videos of a channel', async () => {
  mockServer({
    ...signedIn,
    'GET /feed': page([item('v1', {}, 'c1'), item('v2'), item('v3', {}, 'c1')]),
    'PUT /me/hidden-channels/c1': done,
    'DELETE /me/hidden-channels/c1': done,
  });
  const { actions } = openPage('/');
  await actions.click(await inMenu('v1', 'Не рекомендувати канал'));
  expect(titles()).toEqual(['Відео v2']);
  expect(screen.getByText('Канал «Канал c1» більше не рекомендуємо.')).toBeVisible();
  await actions.click(screen.getByRole('button', { name: 'Скасувати' }));
  expect(titles()).toEqual(['Відео v1', 'Відео v2', 'Відео v3']);
});

it('explains first that the subscription stays', async () => {
  const calls = mockServer({
    ...signedIn,
    'GET /feed': page([item('v1', { isSubscribed: true })]),
    'PUT /me/hidden-channels/c-v1': done,
  });
  const { actions } = openPage('/');
  await actions.click(await inMenu('v1', 'Не рекомендувати канал'));
  const dialog = screen.getByRole('dialog', { name: 'Не рекомендувати «Канал c-v1»?' });
  expect(dialog).toHaveTextContent(/підписка залишиться/);
  expect(calls.some(({ key }) => key.startsWith('PUT'))).toBe(false);
  await actions.click(within(dialog).getByRole('button', { name: 'Не рекомендувати канал' }));
  await waitFor(() => expect(calls.at(-1)?.key).toBe('PUT /me/hidden-channels/c-v1'));
  expect(titles()).toEqual([]);
});

it('does not show a hidden video at the next visit even for a moment', async () => {
  let isHidden = false;
  mockServer({
    ...signedIn,
    'GET /feed': () => page(isHidden ? [item('v2')] : [item('v1'), item('v2')]),
    'PUT /me/hidden-videos/v1': () => {
      isHidden = true;
      return done;
    },
    'GET /categories': { status: 200, body: [] },
    'GET /videos': page([]),
  });
  const { actions } = openPage('/');
  await actions.click(await inMenu('v1', 'Не цікавить'));
  await actions.click(screen.getByRole('link', { name: 'Каталог' }));
  await screen.findByRole('heading', { name: 'Відео' });
  await actions.click(screen.getByRole('link', { name: 'Головна' }));
  expect(titles()).not.toContain('Відео v1');
  expect(await screen.findByRole('link', { name: 'Відео v2' })).toBeVisible();
});

it('names the video that has brought another one', async () => {
  mockServer({
    ...signedIn,
    'GET /feed': page([
      item('v1', { source: 'item_based', similarTo: 'Говерла' }),
      item('v2', { source: 'content', similarTo: 'Синевир' }),
      item('v3', { source: 'content' }),
    ]),
  });
  openPage('/');
  const cards = await screen.findAllByRole('listitem');
  expect(cards[0]).toHaveTextContent('Схоже на «Говерла»');
  expect(cards[0]).toHaveTextContent('Воно подобається тим самим глядачам, що й «Говерла».');
  expect(cards[1]).toHaveTextContent('У ньому ті самі теми, що й у відео «Синевир».');
  expect(cards[2]).toHaveTextContent('За вашими темами');
});

it('gives a guest no menu', async () => {
  mockServer({ 'GET /feed': page([item('v1')]) });
  openPage('/');
  expect(await screen.findByRole('link', { name: 'Відео v1' })).toBeVisible();
  expect(screen.queryByRole('button', { name: /Рекомендації:/ })).not.toBeInTheDocument();
  expect(screen.queryByRole('link', { name: 'Мої інтереси' })).not.toBeInTheDocument();
});

const lists = {
  ...signedIn,
  'GET /categories': {
    status: 200,
    body: [
      { id: 1, slug: 'music', name: 'Музика', nameEn: 'Music' },
      { id: 2, slug: 'nature', name: 'Природа', nameEn: 'Nature' },
    ],
  },
  'GET /me/categories': { status: 200, body: { categoryIds: [2] } },
  'GET /me/hidden-videos': page([]),
  'GET /me/hidden-channels': page([]),
};

it('changes the topics', async () => {
  const calls = mockServer({ ...lists, 'PUT /me/categories': done });
  const { actions } = openPage('/interests');
  expect(await screen.findByRole('checkbox', { name: 'Природа' })).toBeChecked();
  const save = screen.getByRole('button', { name: 'Зберегти теми' });
  expect(save).toHaveAttribute('aria-disabled', 'true');
  await actions.click(screen.getByRole('checkbox', { name: 'Музика' }));
  await actions.click(save);
  expect(await screen.findByText('Теми збережено.')).toBeVisible();
  expect(calls.find(({ key }) => key === 'PUT /me/categories')?.body).toEqual({
    categoryIds: [2, 1],
  });
});

it('brings hidden videos and channels back', async () => {
  let videos = [item('v1').video];
  let channels = [channel('c1')];
  mockServer({
    ...lists,
    'GET /me/hidden-videos': () => page(videos),
    'GET /me/hidden-channels': () => page(channels),
    'DELETE /me/hidden-videos/v1': () => {
      videos = [];
      return done;
    },
    'DELETE /me/hidden-channels/c1': () => {
      channels = [];
      return done;
    },
  });
  const { actions } = openPage('/interests');
  await actions.click(
    await screen.findByRole('button', { name: 'Повернути «Відео v1» до рекомендацій' }),
  );
  expect(await screen.findByText(/які ви позначили «Не цікавить»/)).toBeVisible();
  expect(screen.getByRole('heading', { name: 'Мої інтереси' })).toHaveFocus();
  await actions.click(
    await screen.findByRole('button', { name: 'Повернути «Канал c1» до рекомендацій' }),
  );
  expect(await screen.findByText(/які ви попросили не рекомендувати/)).toBeVisible();
});

it('starts from a clean slate only after a question', async () => {
  const calls = mockServer({ ...lists, 'POST /me/feed-reset': done });
  const { actions } = openPage('/interests', 'en');
  await actions.click(await screen.findByRole('button', { name: 'Start from a clean slate' }));
  const dialog = screen.getByRole('dialog');
  expect(dialog).toHaveTextContent(/The history, likes, playlists, subscriptions/);
  expect(calls.some(({ key }) => key === 'POST /me/feed-reset')).toBe(false);
  await actions.click(within(dialog).getByRole('button', { name: 'Start again' }));
  expect(await screen.findByRole('link', { name: 'See the new recommendations' })).toBeVisible();
  expect(calls.filter(({ key }) => key === 'POST /me/feed-reset')).toHaveLength(1);
});
