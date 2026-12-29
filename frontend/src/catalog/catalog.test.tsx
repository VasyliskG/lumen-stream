import { screen, waitFor, within } from '@testing-library/react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import type { VideoCard } from '../api/client.ts';
import { mockServer, openPage, user } from '../test/app.tsx';

const channel = { id: 'c1', handle: 'karpaty', title: 'Карпати щодня' };
const card = (id: string, title: string): VideoCard => ({
  id,
  title,
  channel,
  thumbnailUrl: null,
  durationMs: 65_000,
  isShort: false,
  viewCount: 5,
  publishedAt: '2026-12-24T09:00:00Z',
});
const page = (items: VideoCard[], nextCursor: string | null = null) => ({
  status: 200,
  body: { items, nextCursor },
});
const categories = {
  status: 200,
  body: [
    { id: 3, slug: 'games', name: 'Ігри', nameEn: null },
    { id: 7, slug: 'travel', name: 'Подорожі', nameEn: 'Travel' },
  ],
};

/** Answers every search and remembers its parameters. */
function openCatalog(path: string, reply = page([card('v1', 'Похід на Говерлу')])) {
  const calls = mockServer({ 'GET /categories': categories, 'GET /videos': reply });
  const searches = () => calls.filter(({ key }) => key === 'GET /videos').map(({ query }) => query);
  return { ...openPage(path), searches };
}

beforeEach(() => vi.stubGlobal('scrollTo', vi.fn()));
afterEach(() => vi.unstubAllGlobals());

it('shows the newest videos to everyone', async () => {
  const { searches } = openCatalog('/videos');
  const link = await screen.findByRole('link', { name: 'Похід на Говерлу' });
  expect(link).toHaveAttribute('href', '/videos/v1');
  expect(screen.getByRole('link', { name: channel.title })).toHaveAttribute('href', '/channels/c1');
  expect(screen.getByText('5 переглядів')).toBeInTheDocument();
  expect(screen.getByText('1:05')).toBeInTheDocument();
  expect(searches()).toEqual([{ sort: 'newest', limit: '24' }]);
});

it('names categories in the chosen language without new requests', async () => {
  const { actions, searches } = openCatalog('/videos?category=7');
  expect(await screen.findByRole('heading', { name: 'Подорожі' })).toBeVisible();
  await actions.click(screen.getByRole('button', { name: 'EN, English', hidden: true }));
  expect(await screen.findByRole('heading', { name: 'Travel' })).toBeVisible();
  expect(screen.getByRole('link', { name: 'Travel' })).toHaveAttribute('aria-current', 'page');
  // Nobody has translated this one yet.
  expect(screen.getByRole('link', { name: 'Ігри' })).toBeVisible();
  expect(searches()).toHaveLength(1);
});

it('searches from the header and puts the best matches first', async () => {
  const { actions, location, searches } = openCatalog('/videos?category=7');
  await actions.type(await screen.findByRole('searchbox'), ' карпати {Enter}');

  expect(await screen.findByRole('heading', { name: 'Пошук: карпати' })).toBeInTheDocument();
  expect(decodeURI(location())).toBe('/videos?q=карпати');
  expect(screen.getByRole('searchbox')).toHaveValue('карпати');
  await waitFor(() =>
    expect(searches().at(-1)).toEqual({ q: 'карпати', sort: 'relevance', limit: '24' }),
  );
});

it('opens a video found by speech at the found words', async () => {
  const found = {
    ...card('v1', 'Ранок'),
    moment: { phrase: 'ми бачимо Говерлу', startMs: 65_400 },
  };
  openCatalog('/videos?q=говерлу', page([found, card('v2', 'Похід на Говерлу')]));
  const link = await screen.findByRole('link', { name: 'Дивитися з 1:05: «ми бачимо Говерлу»' });
  expect(link).toHaveAttribute('href', '/videos/v1?t=65');
  expect(screen.getAllByRole('link', { name: /^Дивитися з/ })).toHaveLength(1);
});

it('keeps the search when the category and the order change', async () => {
  const { actions, location, searches } = openCatalog('/?q=сніг');
  const nav = await screen.findByRole('navigation', { name: 'Категорії' });
  await actions.click(await within(nav).findByRole('link', { name: 'Подорожі' }));
  expect(within(nav).getByRole('link', { name: 'Подорожі' })).toHaveAttribute(
    'aria-current',
    'page',
  );
  await actions.selectOptions(screen.getByLabelText('Порядок'), 'Спочатку популярні');

  expect(decodeURI(location())).toBe('/videos?q=сніг&category=7&sort=popular');
  await waitFor(() =>
    expect(searches().at(-1)).toEqual({ q: 'сніг', categoryId: '7', sort: 'popular', limit: '24' }),
  );
});

it('opens the old addresses of the catalog', async () => {
  const { location, searches } = openCatalog('/?category=7&sort=popular');
  expect(await screen.findByRole('heading', { name: 'Подорожі' })).toBeInTheDocument();
  expect(location()).toBe('/videos?category=7&sort=popular');
  expect(searches()).toEqual([{ categoryId: '7', sort: 'popular', limit: '24' }]);
});

it('filters by a tag and lets remove it', async () => {
  const { actions, location, searches } = openCatalog('/?tag=гори', page([]));
  expect(await screen.findByText(/Нічого не знайдено/)).toBeInTheDocument();
  expect(searches()).toEqual([{ tag: 'гори', sort: 'newest', limit: '24' }]);
  await actions.click(screen.getByRole('link', { name: 'Прибрати тег' }));
  expect(location()).toBe('/videos');
});

it('loads the next page by a button', async () => {
  mockServer({
    'GET /categories': categories,
    'GET /videos': (_body, query) =>
      query.cursor === 'next' ? page([card('v2', 'Друге')]) : page([card('v1', 'Перше')], 'next'),
  });
  const { actions } = openPage('/videos');
  await actions.click(await screen.findByRole('button', { name: 'Показати ще' }));
  expect(await screen.findByRole('link', { name: 'Друге' })).toBeInTheDocument();
  expect(screen.getByRole('link', { name: 'Перше' })).toBeInTheDocument();
  expect(screen.queryByRole('button', { name: 'Показати ще' })).not.toBeInTheDocument();
});

it('shows a channel with its videos', async () => {
  mockServer({
    'GET /me': { status: 200, body: { ...user, channelId: 'c1' } },
    'GET /channels/c1': {
      status: 200,
      body: {
        ...channel,
        description: 'Про гори',
        subscriberCount: 2,
        isSubscribed: false,
        check: null,
      },
    },
    'GET /channels/c1/videos': page([card('v1', 'Похід на Говерлу')]),
  });
  openPage('/channels/c1');
  expect(await screen.findByRole('heading', { name: channel.title })).toBeInTheDocument();
  expect(screen.getByText('2 підписники')).toBeInTheDocument();
  expect(await screen.findByRole('link', { name: 'Похід на Говерлу' })).toBeInTheDocument();
  expect(await screen.findByRole('link', { name: 'Редагувати канал' })).toBeInTheDocument();
});

it('marks where the user stopped, but not in finished videos', async () => {
  const watched = (video: VideoCard, positionMs: number, isFinished: boolean) => ({
    video,
    positionMs,
    isFinished,
    watchedAt: '2026-12-25T09:00:00Z',
  });
  const [started, finished, other] = [
    card('v1', 'Почате'),
    card('v2', 'Доглянуте'),
    card('v3', 'Нове'),
  ];
  mockServer({
    'GET /me': { status: 200, body: user },
    'GET /categories': categories,
    'GET /videos': page([started, finished, other]),
    'GET /history': {
      status: 200,
      body: {
        items: [watched(started, 13_000, false), watched(finished, 65_000, true)],
        nextCursor: null,
      },
    },
  });
  openPage('/videos');
  expect(await screen.findByRole('progressbar', { name: 'Переглянуто' })).toHaveAttribute(
    'value',
    '0.2',
  );
  const [first] = screen.getAllByRole('listitem');
  expect(within(first as HTMLElement).getByRole('progressbar')).toBeInTheDocument();
});

it('says that a channel does not exist', async () => {
  mockServer({ 'GET /channels/none': { status: 404, body: { error: 'not found' } } });
  openPage('/channels/none');
  expect(await screen.findByRole('heading', { name: 'Такої сторінки немає' })).toBeInTheDocument();
});
