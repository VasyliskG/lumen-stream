import { screen, waitFor, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { DayViews } from '../api/client.ts';
import { timezone } from '../api/queries.ts';
import { mockServer, openPage, user } from '../test/app.tsx';
import { axisMarks, everyNth } from './axis.ts';

const author = {
  ...user,
  roles: ['author', 'viewer'],
  channelId: 'b1c0f17d-6f15-4d99-8f96-6b5ef2133b15',
};
const videoId = 'b2ef50a8-2fd5-4004-8e08-b3cfb94b2e43';
const me = { 'GET /me': { status: 200, body: author } };

const daily = (...views: number[]): DayViews[] =>
  views.map((n, i) => ({ date: `2026-12-${19 + i}`, views: n }));
const channelStats = {
  viewCount: 1240,
  current: { views: 12, viewers: 7, watchedMinutes: 34, newSubscribers: 2 },
  previous: { views: 8, viewers: 4, watchedMinutes: null, newSubscribers: 0 },
  daily: daily(0, 5, 0, 0, 7, 0, 0),
  topVideos: [{ id: videoId, title: 'Похід на Говерлу', views: 12 }],
};
const videoStats = {
  title: 'Похід на Говерлу',
  viewCount: 40,
  current: { views: 6, viewers: 6, watchedMinutes: 2, averageShare: 0.36, likes: 1, comments: 3 },
  previous: {
    views: 0,
    viewers: 0,
    watchedMinutes: null,
    averageShare: null,
    likes: 0,
    comments: 0,
  },
  daily: daily(6, 0, 0, 0, 0, 0, 0),
  retention: [
    { positionMs: 0, share: 1 },
    { positionMs: 10_000, share: 0.5 },
    { positionMs: 14_000, share: 0.25 },
  ],
};

/** The number and the comparison under a name. */
const total = (name: string) =>
  within(screen.getByText(name, { selector: 'dt' }).parentElement!)
    .getAllByRole('definition')
    .map((element) => element.textContent?.replaceAll('\u00a0', ' '));

const rows = (table: HTMLElement) =>
  within(table)
    .getAllByRole('row', { hidden: true })
    .slice(1)
    .map((row) => row.textContent?.replaceAll('\u00a0', ' '));

beforeEach(() => vi.stubGlobal('scrollTo', vi.fn()));
afterEach(() => vi.unstubAllGlobals());

describe('statistics of the channel', () => {
  it('compares the periods and shows the days in a chart and a table', async () => {
    const calls = mockServer({ ...me, 'GET /studio/stats': { status: 200, body: channelStats } });
    const { actions, location } = openPage('/studio/stats?days=7');

    await screen.findByRole('heading', { name: 'Перегляди за днями' });
    expect(total('Перегляди')).toEqual(['12 +50%', 'раніше 8']);
    expect(total('Хвилини перегляду')).toEqual(['34 ', '']);
    expect(total('Нові підписники')).toEqual(['2 ', 'раніше 0']);
    expect(screen.getByRole('img', { name: /Усього 12, найбільше за день — 7/ })).toBeVisible();
    const table = screen.getByRole('table', { name: 'Перегляди за днями', hidden: true });
    expect(rows(table)).toHaveLength(7);
    expect(rows(table)[0]).toBe('19 груд. 2026 р.0');
    const rule = screen.getByText(/лише глядачі, які ввійшли/);
    expect(rule).not.toBeVisible();
    await actions.click(screen.getByText('Як це пораховано'));
    expect(rule).toBeVisible();
    expect(screen.getByRole('link', { name: 'Похід на Говерлу' })).toHaveAttribute(
      'href',
      `/studio/videos/${videoId}/stats?days=7`,
    );

    await actions.selectOptions(screen.getByLabelText('Період'), '90');
    expect(location()).toBe('/studio/stats?days=90');
    await waitFor(() =>
      expect(calls.at(-1)).toEqual({
        key: 'GET /studio/stats',
        body: undefined,
        query: { days: '90', timezone: timezone() },
      }),
    );
  });

  it('explains an empty page of a new channel', async () => {
    const none = { views: 0, viewers: 0, watchedMinutes: null, newSubscribers: 0 };
    mockServer({
      ...me,
      'GET /studio/stats': {
        status: 200,
        body: { viewCount: 0, current: none, previous: none, daily: daily(0), topVideos: [] },
      },
    });
    openPage('/studio/stats');
    await screen.findByText(/Переглядів ще немає/);
    expect(screen.queryByRole('img')).not.toBeInTheDocument();
  });
});

describe('statistics of a video', () => {
  const key = `GET /studio/videos/${videoId}/stats`;
  // The picture beside the curve is optional.
  const ownVideo = { [`GET /studio/videos/${videoId}`]: { status: 404, body: { error: '' } } };

  it('shows how far the views have reached', async () => {
    mockServer({ ...me, ...ownVideo, [key]: { status: 200, body: videoStats } });
    openPage(`/studio/videos/${videoId}/stats`, 'en');

    await screen.findByRole('heading', { name: 'Похід на Говерлу' });
    expect(total('Watched on average')).toEqual(['36% ', '']);
    expect(screen.getByRole('img', { name: /25% of views reached the end/ })).toBeVisible();
    const table = screen.getByRole('table', { name: 'Audience retention', hidden: true });
    expect(rows(table)).toEqual(['0:00100%', '0:1050%', '0:1425%']);
  });

  it('hides the curve of a few viewers', async () => {
    const current = { ...videoStats.current, viewers: 2, watchedMinutes: null, averageShare: null };
    mockServer({
      ...me,
      ...ownVideo,
      [key]: { status: 200, body: { ...videoStats, current, retention: null } },
    });
    openPage(`/studio/videos/${videoId}/stats`);

    await screen.findByText(/Крива з’явиться/);
    expect(total('Хвилини перегляду')).toEqual(['— ', 'Видно від 5 глядачів']);
    expect(screen.queryByRole('img', { name: /Лінія утримання/ })).not.toBeInTheDocument();
  });

  it('does not exist for others', async () => {
    mockServer({
      ...me,
      ...ownVideo,
      [key]: { status: 404, body: { error: 'statistics not found' } },
    });
    openPage(`/studio/videos/${videoId}/stats`);
    await screen.findByRole('heading', { name: 'Такої сторінки немає' });
  });
});

it('puts round marks on the axes', () => {
  expect(axisMarks(1)).toEqual([0, 1]);
  expect(axisMarks(7)).toEqual([0, 2, 4, 6, 8]);
  expect(axisMarks(1240)).toEqual([0, 500, 1000, 1500]);
  expect(everyNth(7)).toEqual([0, 2, 4, 6]);
  expect(everyNth(90)).toEqual([20, 43, 66, 89]);
});
