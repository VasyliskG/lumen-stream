import { screen, waitFor, within } from '@testing-library/react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import type { HistoryItem } from '../api/client.ts';
import { mockServer, openPage, user } from '../test/app.tsx';

const item = (id: string, title: string, change: Partial<HistoryItem> = {}): HistoryItem => ({
  video: {
    id,
    title,
    channel: { id: 'c1', handle: 'karpaty', title: 'Карпати щодня' },
    thumbnailUrl: null,
    durationMs: 120_000,
    isShort: false,
    viewCount: 3,
    publishedAt: '2026-12-20T09:00:00Z',
  },
  positionMs: 65_000,
  isFinished: false,
  watchedAt: '2026-12-24T09:00:00Z',
  ...change,
});

/** A server that remembers what was removed. */
function historyServer(items: HistoryItem[], failures: Record<string, number> = {}) {
  let left = items;
  const calls = mockServer({
    'GET /me': { status: 200, body: user },
    'GET /history': () => ({ status: 200, body: { items: left, nextCursor: null } }),
    'DELETE /history': () => {
      if (failures.all) return { status: failures.all };
      left = [];
      return { status: 204 };
    },
    ...Object.fromEntries(
      items.map(({ video }) => [
        `DELETE /history/${video.id}`,
        () => {
          const status = failures[video.id] ?? 204;
          if (status < 500) left = left.filter((other) => other.video.id !== video.id);
          return { status };
        },
      ]),
    ),
  });
  return calls;
}

beforeEach(() => {
  vi.stubGlobal('scrollTo', vi.fn());
});
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

it('shows where the user stopped and removes a video', async () => {
  historyServer([item('v1', 'Говерла'), item('v2', 'Море', { isFinished: true })]);
  const { actions } = openPage('/history');

  expect(await screen.findByRole('link', { name: 'Говерла' })).toHaveAttribute(
    'href',
    '/videos/v1',
  );
  expect(screen.getByText('Зупинка на 1:05')).toBeInTheDocument();
  expect(screen.getByText('Переглянуто до кінця')).toBeInTheDocument();
  expect(screen.getAllByRole('progressbar').map((bar) => bar.getAttribute('value'))).toEqual([
    String(65 / 120),
    '1',
  ]);

  await actions.click(screen.getByRole('button', { name: 'Прибрати «Говерла» з історії' }));
  await waitFor(() => expect(screen.queryByText('Говерла')).not.toBeInTheDocument());
  expect(screen.getByText('Море')).toBeInTheDocument();
});

it('keeps a video when the server fails, and drops one that is already removed', async () => {
  historyServer([item('v1', 'Говерла'), item('v2', 'Море')], { v1: 500, v2: 404 });
  const { actions } = openPage('/history');

  await actions.click(await screen.findByRole('button', { name: /Говерла/ }));
  expect(await screen.findByText(/Сервер тимчасово не працює/)).toBeInTheDocument();
  expect(screen.getByRole('link', { name: 'Говерла' })).toBeInTheDocument();

  await actions.click(screen.getByRole('button', { name: /Море/ }));
  await waitFor(() => expect(screen.queryByText('Море')).not.toBeInTheDocument());
});

it('clears everything after a confirmation', async () => {
  const calls = historyServer([item('v1', 'Говерла'), item('v2', 'Море')]);
  const { actions } = openPage('/history');

  await actions.click(await screen.findByRole('button', { name: 'Очистити історію' }));
  expect(calls.some(({ key }) => key.startsWith('DELETE'))).toBe(false);
  await actions.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Очистити' }));
  expect(await screen.findByText('Тут з’являться відео, які ви дивилися.')).toBeInTheDocument();
  expect(screen.queryByRole('button', { name: 'Очистити історію' })).not.toBeInTheDocument();
  // Its button is gone, and the keyboard must not start from the top of the page.
  expect(screen.getByRole('heading', { name: 'Історія' })).toHaveFocus();
});

it('puts videos under the days when they were watched', async () => {
  vi.useFakeTimers({ now: new Date(2026, 11, 28, 0, 30), toFake: ['Date'] });
  const at = (...day: [number, number, number, number]) => ({
    watchedAt: new Date(...day).toISOString(),
  });
  historyServer([
    item('v1', 'Говерла', at(2026, 11, 28, 0)),
    item('v2', 'Море', at(2026, 11, 27, 23)),
    item('v3', 'Ліс', at(2026, 11, 27, 1)),
    item('v4', 'Степ', at(2026, 11, 25, 12)),
    item('v5', 'Дніпро', at(2025, 11, 27, 12)),
  ]);
  openPage('/history');

  await screen.findByText('Говерла');
  const days = screen.getAllByRole('region').map((day) => [
    within(day).getByRole('heading', { level: 2 }).textContent,
    within(day)
      .getAllByRole('heading', { level: 3 })
      .map((title) => title.textContent),
  ]);
  expect(days).toEqual([
    ['Сьогодні', ['Говерла']],
    ['Учора', ['Море', 'Ліс']],
    ['Пʼятниця, 25 грудня', ['Степ']],
    ['27 груд. 2025 р.', ['Дніпро']],
  ]);
});

it('sends a guest to sign in', async () => {
  mockServer({});
  const { location } = openPage('/history');
  await screen.findByRole('heading', { name: 'Вхід' });
  expect(location()).toBe('/login?next=%2Fhistory');
});
