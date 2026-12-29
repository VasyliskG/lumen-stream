import { screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import type { FeedItem } from '../api/client.ts';
import { mockServer, openPage } from '../test/app.tsx';

const item = (
  id: string,
  title: string,
  source: FeedItem['source'],
  change: Partial<FeedItem> = {},
): FeedItem => ({
  video: {
    id,
    title,
    channel: { id: 'c1', handle: 'karpaty', title: 'Карпати щодня' },
    thumbnailUrl: null,
    durationMs: 65_000,
    isShort: false,
    viewCount: 5,
    publishedAt: '2026-12-24T09:00:00Z',
  },
  source,
  similarTo: null,
  isSubscribed: false,
  ...change,
});
const page = (items: FeedItem[], nextCursor: string | null = null) => ({
  status: 200,
  body: { items, nextCursor },
});

beforeEach(() => vi.stubGlobal('scrollTo', vi.fn()));
afterEach(() => vi.unstubAllGlobals());

it('explains why every video is on the home page', async () => {
  mockServer({
    'GET /feed': page([
      item('v1', 'Говерла', 'item_based'),
      item('v2', 'Синевир', 'content'),
      item('v3', 'Львів', 'popular'),
      item('v4', 'Одеса', 'new'),
    ]),
  });
  openPage('/');
  const notes = ['Схоже на те, що вам сподобалося', 'За вашими темами', 'Популярне', 'Нове відео'];
  const cards = await screen.findAllByRole('listitem');
  expect(cards).toHaveLength(4);
  cards.forEach((card, i) => expect(card).toHaveTextContent(notes[i] ?? ''));
  expect(screen.getByRole('link', { name: 'Говерла' })).toHaveAttribute('href', '/videos/v1');
  expect(screen.getByText(/Це всі рекомендації/)).toBeVisible();
});

it('leads to the catalog and back', async () => {
  mockServer({
    'GET /feed': page([]),
    'GET /categories': { status: 200, body: [] },
    'GET /videos': page([]),
  });
  const { actions, location } = openPage('/', 'en');
  expect(await screen.findByText(/There are no new recommendations/)).toBeVisible();
  expect(screen.getByRole('link', { name: 'Home' })).toHaveAttribute('aria-current', 'page');
  await actions.click(screen.getByRole('link', { name: 'Catalog' }));
  expect(await screen.findByRole('heading', { name: 'Videos' })).toBeVisible();
  expect(location()).toBe('/videos');
  await actions.click(screen.getByRole('link', { name: 'Home' }));
  expect(await screen.findByRole('heading', { name: 'Recommendations' })).toBeVisible();
});

it('asks for the feed again at every visit', async () => {
  let liked = false;
  mockServer({
    'GET /feed': () => page([liked ? item('v2', 'Після', 'content') : item('v1', 'До', 'popular')]),
    'GET /categories': { status: 200, body: [] },
    'GET /videos': page([]),
  });
  const { actions } = openPage('/');
  expect(await screen.findByRole('link', { name: 'До' })).toBeVisible();
  await actions.click(screen.getByRole('link', { name: 'Каталог' }));
  liked = true;
  await actions.click(await screen.findByRole('link', { name: 'Головна' }));
  expect(await screen.findByRole('link', { name: 'Після' })).toBeVisible();
  expect(screen.queryByRole('link', { name: 'До' })).not.toBeInTheDocument();
});

it('starts again when the server has forgotten the order', async () => {
  let isForgotten = true;
  const calls = mockServer({
    'GET /feed': (_body, query) => {
      if (!query.cursor) {
        return page([item('v1', isForgotten ? 'Стара' : 'Нова', 'popular')], 'next');
      }
      isForgotten = false;
      return { status: 400, body: { error: 'cursor is not valid' } };
    },
  });
  const { actions } = openPage('/');
  await actions.click(await screen.findByRole('button', { name: 'Показати ще' }));
  expect(await screen.findByRole('link', { name: 'Нова' })).toBeVisible();
  await waitFor(() => expect(screen.getByRole('alert')).toBeEmptyDOMElement());
  expect(calls.filter(({ key }) => key === 'GET /feed')).toHaveLength(3);
});
