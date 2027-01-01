import { fireEvent, screen, waitFor, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { ChannelStats, DayViews, VideoStats } from '../api/client.ts';
import { timezone } from '../api/queries.ts';
import { mockServer, openPage, user } from '../test/app.tsx';
import { axisMarks, everyNth } from './axis.ts';
import { toCsv } from './csv.ts';
import { groupDays } from './period.ts';

const author = {
  ...user,
  roles: ['author', 'viewer'],
  channelId: 'b1c0f17d-6f15-4d99-8f96-6b5ef2133b15',
};
const videoId = 'b2ef50a8-2fd5-4004-8e08-b3cfb94b2e43';
const me = { 'GET /me': { status: 200, body: author } };

const daily = (...views: number[]): DayViews[] =>
  views.map((n, i) => ({ date: `2026-12-${19 + i}`, views: n }));
const watching = {
  watchedMinutes: 34,
  averageWatchedMs: 65_000,
  averageShare: 0.5,
  finishedShare: 0.25,
};
const row = {
  title: 'Похід на Говерлу',
  isShort: false,
  publishedAt: '2026-12-01T10:00:00Z',
  likes: 1,
  comments: 2,
};
const channelStats: ChannelStats = {
  viewCount: 1240,
  current: { views: 12, viewers: 7, watchedMinutes: 34, newSubscribers: 2 },
  previous: { views: 8, viewers: 4, watchedMinutes: null, newSubscribers: 0 },
  daily: daily(0, 5, 0, 0, 7, 0, 0),
  topVideos: [{ id: videoId, title: 'Похід на Говерлу', views: 12 }],
  sources: [
    { source: 'home', views: 5 },
    { source: 'search', views: 7 },
    { source: 'external', views: null },
  ],
  audience: { newViewers: 6, returningViewers: 5, subscriberShare: null },
  subscribers: { joined: 3, left: 1, leftCountedFrom: '2026-12-20T10:00:00Z' },
  weekdays: [null, 0, 12, 0, 0, null, 0],
  hours: Array.from({ length: 24 }, (_, i) => (i === 20 ? 12 : 0)),
  formats: { regular: { views: 12, watching }, short: { views: 0, watching: null } },
  videos: [
    { ...row, id: videoId, views: 9, watching, newSubscribers: 1 },
    { ...row, id: 'v2', title: '=Море', views: 3, likes: 8, watching: null, newSubscribers: null },
    { ...row, id: 'v3', title: 'Ліс', views: 0, likes: 4, watching: null, newSubscribers: 0 },
  ],
};
const videoStats: VideoStats = {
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
    { positionMs: 0, share: 1, channelShare: 1 },
    { positionMs: 10_000, share: 0.5, channelShare: 0.6 },
    { positionMs: 14_000, share: 0.25, channelShare: 0.3 },
  ],
  firstDay: { views: 6, isOver: true, usualViews: 4, comparedVideos: 2 },
  firstWeek: { views: 6, isOver: false, usualViews: null, comparedVideos: 0 },
  searchQueries: [{ query: 'говерла', views: 5 }],
};

/** The number and the comparison under a name. */
const total = (name: string) =>
  within(screen.getByText(name, { selector: 'dt' }).parentElement!)
    .getAllByRole('definition')
    .slice(0, 2) // the third one explains the number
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
    expect(screen.getByRole('img', { name: /Усього 12, найбільше в одному — 7/ })).toBeVisible();
    const table = screen.getByRole('table', { name: 'Перегляди за днями', hidden: true });
    expect(rows(table)).toHaveLength(7);
    expect(rows(table)[0]).toBe('19 груд. 2026 р.0');
    const rule = screen.getByText(/лише глядачі, які ввійшли/);
    expect(rule).not.toBeVisible();
    await actions.click(screen.getByText('Як це пораховано'));
    expect(rule).toBeVisible();
    expect(screen.getAllByRole('link', { name: 'Похід на Говерлу' })[0]).toHaveAttribute(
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

  it('shows where the viewers come from and hides small groups', async () => {
    mockServer({ ...me, 'GET /studio/stats': { status: 200, body: channelStats } });
    openPage('/studio/stats');
    const sources = await screen.findByRole('table', { name: 'Звідки прийшли' });
    expect(rows(sources)).toEqual([
      'Пошук7',
      'Головна сторінка5',
      'Зовнішнє або пряме посиланняменше 5 глядачів',
    ]);
    const weekdays = screen.getByRole('table', { name: 'Дні тижня', hidden: true });
    expect(rows(weekdays).slice(0, 3)).toEqual([
      'понеділокменше 5 глядачів',
      'вівторок0',
      'середа12',
    ]);
    expect(total('Повернулися')[0]).toBe('5 ');
    expect(total('Перегляди підписників')).toEqual(['— ', 'Видно від 5 глядачів']);
    expect(total('Підсумок')[0]).toBe('2 ');
    expect(screen.getByText(/З 20 груд\. 2026 р\. рахуються й відписки/)).toBeVisible();
  });

  it('sorts the videos and keeps the hidden numbers at the end', async () => {
    mockServer({ ...me, 'GET /studio/stats': { status: 200, body: channelStats } });
    const { actions } = openPage('/studio/stats');
    const table = await screen.findByRole('table', { name: 'Усі відео' });
    const titles = () =>
      within(table)
        .getAllByRole('link')
        .map((link) => link.textContent);
    expect(titles()).toEqual(['Похід на Говерлу', '=Море', 'Ліс']);
    const sort = screen.getByLabelText('Сортувати за');
    await actions.selectOptions(sort, 'Уподобання');
    expect(titles()).toEqual(['=Море', 'Ліс', 'Похід на Говерлу']);
    await actions.selectOptions(sort, 'Підписки');
    await actions.click(screen.getByRole('button', { name: 'Спершу більші' }));
    expect(titles()).toEqual(['Ліс', 'Похід на Говерлу', '=Море']);
  });

  it('saves the numbers of a table as a file', async () => {
    mockServer({ ...me, 'GET /studio/stats': { status: 200, body: channelStats } });
    const files: Blob[] = [];
    vi.stubGlobal(
      'URL',
      Object.assign(URL, {
        createObjectURL: (file: Blob) => (files.push(file), 'blob:csv'),
        revokeObjectURL: vi.fn(),
      }),
    );
    const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockReturnValue();
    const { actions } = openPage('/studio/stats');
    await actions.click(await screen.findByRole('button', { name: 'Завантажити CSV: Усі відео' }));
    expect(click).toHaveBeenCalledOnce();
    click.mockRestore();
    const lines = (await files[0]!.text()).replace('\uFEFF', '').split('\r\n');
    expect(lines[0]).toBe(
      'Відео,Перегляди,"Середній час, с",Додивилися,Уподобання,Коментарі,Підписки,Опубліковано',
    );
    expect(lines[1]).toBe('Похід на Говерлу,9,65,0.25,1,2,1,2026-12-01T10:00:00Z');
    expect(lines[2]).toBe("'=Море,3,,,8,2,,2026-12-01T10:00:00Z");
  });

  it('asks for all time and for an own period', async () => {
    const body = { ...channelStats, previous: null };
    const calls = mockServer({ ...me, 'GET /studio/stats': { status: 200, body } });
    const { actions, location } = openPage('/studio/stats');
    const query = () => calls.at(-1)?.query;
    const period = await screen.findByLabelText('Період');
    await actions.selectOptions(period, 'Увесь час');
    await waitFor(() => expect(query()).toEqual({ allTime: 'true', timezone: timezone() }));
    await screen.findByRole('heading', { name: 'Глядачі' });
    expect(screen.queryByText('Нові глядачі')).not.toBeInTheDocument();

    await actions.selectOptions(period, 'Власний період');
    expect(location()).toBe('/studio/stats?allTime=true'); // until the dates are chosen
    // The dates in the wrong order are put right.
    fireEvent.change(screen.getByLabelText('Від'), { target: { value: '2026-12-09' } });
    fireEvent.change(screen.getByLabelText('До'), { target: { value: '2026-12-01' } });
    await actions.click(screen.getByRole('button', { name: 'Показати' }));
    expect(location()).toBe('/studio/stats?from=2026-12-01&to=2026-12-09');
    await waitFor(() =>
      expect(query()).toEqual({ from: '2026-12-01', to: '2026-12-09', timezone: timezone() }),
    );
    await actions.selectOptions(screen.getByLabelText('Період'), '7');
    expect(location()).toBe('/studio/stats?days=7');
  });

  it('explains an empty page of a new channel', async () => {
    const none = { views: 0, viewers: 0, watchedMinutes: null, newSubscribers: 0 };
    mockServer({
      ...me,
      'GET /studio/stats': {
        status: 200,
        body: {
          ...channelStats,
          viewCount: 0,
          current: none,
          previous: none,
          daily: daily(0),
          topVideos: [],
          sources: [],
          videos: [],
        },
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
    expect(rows(table)).toEqual(['0:00100%100%', '0:1050%60%', '0:1425%30%']);
  });

  it('opens the chosen place of the video', async () => {
    mockServer({
      ...me,
      ...ownVideo,
      [key]: { status: 200, body: videoStats },
      [`GET /videos/${videoId}`]: { status: 404, body: { error: 'video not found' } },
    });
    const { location } = openPage(`/studio/videos/${videoId}/stats`);
    const chart = await screen.findByRole('img', { name: /Лінія утримання/ });
    const table = screen.getByRole('table', { name: 'Утримання глядачів', hidden: true });
    expect(within(table).getByRole('link', { name: '0:10', hidden: true })).toHaveAttribute(
      'href',
      `/videos/${videoId}?t=10`,
    );
    chart.getBoundingClientRect = () => ({ left: 100, width: 140 }) as DOMRect;
    fireEvent.click(chart, { clientX: 195 });
    await waitFor(() => expect(location()).toBe(`/videos/${videoId}?t=10`));
  });

  it('compares the first days and shows the searches', async () => {
    mockServer({ ...me, ...ownVideo, [key]: { status: 200, body: videoStats } });
    openPage(`/studio/videos/${videoId}/stats`);
    await screen.findByRole('heading', { name: 'Перші дні після публікації' });
    expect(total('Перші 24 години')).toEqual(['6 +50%', 'зазвичай 4 (2 відео)']);
    expect(total('Перші 7 днів')).toEqual(['6 ', 'порівнювати ще немає з чим · ще триває']);
    const searches = screen.getByRole('table', { name: 'За чим знайшли в пошуку' });
    expect(rows(searches)).toEqual(['говерла5']);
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

it('groups the days of a long period', () => {
  const days = (n: number) =>
    Array.from({ length: n }, (_, i) => ({
      date: new Date(Date.UTC(2026, 0, 1 + i)).toISOString().slice(0, 10),
      views: 1,
    }));
  expect(groupDays(days(92))).toMatchObject({ step: 'day', bars: { length: 92 } });
  // 1 January 2026 is a Thursday.
  const weeks = groupDays(days(93));
  expect(weeks.step).toBe('week');
  expect(weeks.bars.slice(0, 2)).toEqual([
    { from: '2026-01-01', to: '2026-01-04', views: 4 },
    { from: '2026-01-05', to: '2026-01-11', views: 7 },
  ]);
  const months = groupDays(days(730));
  expect(months).toMatchObject({ step: 'month', bars: { length: 24 } });
  expect(months.bars[1]).toEqual({ from: '2026-02-01', to: '2026-02-28', views: 28 });
});

it('writes a file that spreadsheets read safely', () => {
  expect(
    toCsv([
      ['а,б', 'в "г"', null, 0.5],
      ['=1+1', '-2', -2, ''],
    ]),
  ).toBe(`"а,б","в ""г""",,0.5\r\n'=1+1,'-2,-2,\r\n`);
});
