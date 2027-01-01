import { screen, waitFor, within } from '@testing-library/react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import type { Notification, StudioVideo } from '../api/client.ts';
import { menuItem, mockServer, openPage, user } from '../test/app.tsx';
import { FakeEventSource, mockStreams, onStream, removeStreams } from '../test/live.ts';

const stream = '/notifications/stream';
const me = { 'GET /me': { status: 200, body: user } };
const nothing: Notification['payload'] = {
  videoId: null,
  videoTitle: null,
  postId: null,
  postBody: null,
  channelTitle: null,
  commentId: null,
  threadId: null,
  commentAuthor: null,
  commentBody: null,
  playlistTitle: null,
  reason: null,
  appealAbout: null,
};
const news = (
  id: string,
  kind: Notification['kind'],
  payload: Partial<Notification['payload']>,
  readAt: string | null = null,
): Notification => ({
  id,
  kind,
  payload: { ...nothing, ...payload },
  readAt,
  createdAt: `2026-12-24T10:00:00.00000${id}Z`,
});

beforeEach(() => {
  vi.stubGlobal('scrollTo', vi.fn());
  mockStreams();
});
afterEach(() => {
  vi.unstubAllGlobals();
  removeStreams();
});

/** A server with a list that is marked as read like the real one. */
function server(list: Notification[], extra: Parameters<typeof mockServer>[0] = {}) {
  const calls = mockServer({
    ...me,
    'GET /notifications/unread-count': () => ({
      status: 200,
      body: { count: list.filter((n) => !n.readAt).length },
    }),
    'GET /notifications': () => ({ status: 200, body: { items: [...list], nextCursor: null } }),
    'POST /notifications/read': (body) => {
      const { until } = body as { until: string };
      list.forEach((n, i) => {
        if (n.createdAt <= until) list[i] = { ...n, readAt: '2026-12-24T11:00:00Z' };
      });
      return { status: 204 };
    },
    ...extra,
  });
  return () => calls.filter((call) => call.key === 'POST /notifications/read').map((c) => c.body);
}

it('shows what happened and marks it as read', async () => {
  const list = [
    news('6', 'video_rejected', { videoId: 'v1', videoTitle: 'Похід', reason: 'Чужа музика' }),
    news('5', 'video_failed', { videoId: 'v2', videoTitle: 'Довге', reason: 'too_long' }),
    news('4', 'new_video', { videoId: 'v3', videoTitle: 'Море', channelTitle: 'Подорожі' }),
    news('3', 'new_comment', {
      videoId: 'v1',
      videoTitle: 'Похід',
      commentAuthor: 'Тарас',
      commentBody: 'Гарно!',
    }),
    news('2', 'new_video', {}, '2026-12-24T10:30:00Z'),
  ];
  const marked = server(list);
  openPage('/notifications');

  const rejected = await screen.findByRole('link', { name: 'Ваше відео «Похід» відхилено' });
  expect(rejected).toHaveAttribute('href', '/studio/videos/v1');
  expect(screen.getByText('Чужа музика')).toBeVisible();
  expect(screen.getByText(/Відео довше за 15 хвилин/)).toBeVisible();
  expect(
    screen.getByRole('link', { name: 'Нове відео «Море» на каналі «Подорожі»' }),
  ).toHaveAttribute('href', '/videos/v3');
  expect(screen.getByRole('link', { name: 'Тарас коментує ваше відео «Похід»' })).toBeVisible();
  expect(screen.getByText('Гарно!')).toBeVisible();

  // A deleted video has no title and no link.
  const gone = screen.getByText('Відео недоступне').closest('li');
  expect(within(gone as HTMLElement).queryByRole('link')).toBeNull();

  await waitFor(() => expect(marked()).toEqual([{ until: list[0]?.createdAt }]));
  expect(await screen.findByRole('link', { name: 'Сповіщення' })).toBeVisible();
  // The user still sees what was new.
  expect(screen.getAllByText('Нове:')).toHaveLength(4);
});

it('leads to the reply in its thread', async () => {
  const about = { videoId: 'v1', videoTitle: 'Похід', commentId: 'r1', threadId: 'c1' };
  server([
    news('2', 'comment_reply', { ...about, commentAuthor: 'Тарас', commentBody: 'Так!' }),
    news('1', 'comment_rejected', about),
  ]);
  openPage('/notifications');
  const text = 'Тарас відповідає на ваш коментар під відео «Похід»';
  for (const name of [text, 'Ваш коментар під відео «Похід» відхилено']) {
    expect(await screen.findByRole('link', { name })).toHaveAttribute(
      'href',
      '/videos/v1?thread=c1&reply=r1',
    );
  }
});

it('leads to the rejected names', async () => {
  server([
    news('3', 'channel_rejected', { reason: 'Реклама' }),
    news('2', 'playlist_rejected', { playlistTitle: 'Гори', reason: 'Образа' }),
    news('1', 'playlist_rejected', { reason: 'Спам' }), // the playlist has another title now
  ]);
  openPage('/notifications');
  expect(
    await screen.findByRole('link', { name: 'Нову назву або опис вашого каналу відхилено' }),
  ).toHaveAttribute('href', '/studio/channel');
  for (const name of [
    'Назву вашого публічного плейлиста «Гори» відхилено',
    'Назву вашого публічного плейлиста відхилено',
  ]) {
    expect(screen.getByRole('link', { name })).toHaveAttribute('href', '/playlists');
  }
  expect(screen.getByText('Образа')).toBeVisible();
  expect(screen.queryByText('Відео недоступне')).not.toBeInTheDocument();
});

it('leads to posts and to comments under them', async () => {
  const about = { postId: 'p1', commentId: 'r1', threadId: 'c1' };
  server([
    news('5', 'new_post', { postId: 'p1', postBody: 'Завтра йдемо', channelTitle: 'Гори' }),
    news('4', 'post_rejected', { postId: 'p2', reason: 'post_text' }),
    news('3', 'new_comment', { ...about, commentAuthor: 'Тарас', commentBody: 'Так!' }),
    news('2', 'appeal_approved', { ...about, appealAbout: 'comment' }),
    news('1', 'new_post', {}), // hidden or deleted
  ]);
  openPage('/notifications');
  for (const [name, href] of [
    ['Новий допис на каналі «Гори»', '/posts/p1'],
    ['Ваш допис відхилено', '/posts/p2'],
    ['Тарас коментує ваш допис', '/posts/p1?thread=c1&reply=r1'],
    ['Апеляцію на коментар під дописом схвалено', '/posts/p1?thread=c1&reply=r1'],
  ] as const) {
    expect(await screen.findByRole('link', { name })).toHaveAttribute('href', href);
  }
  expect(screen.getByText('Завтра йдемо')).toBeVisible();
  expect(screen.getByText('Допис недоступний')).toBeVisible();
});

it('explains automatic reasons in English and keeps the words of a moderator', async () => {
  server([
    news('4', 'video_rejected', { videoId: 'v1', videoTitle: 'Hike', reason: 'video_frames' }),
    news('3', 'channel_rejected', { reason: 'channel_title' }),
    news('2', 'appeal_approved', { appealAbout: 'channel', reason: 'no_violations' }),
    news('1', 'playlist_rejected', { reason: 'Образа' }),
  ]);
  openPage('/notifications', 'en');
  expect(
    await screen.findByText('The video has frames that break the platform rules.'),
  ).toBeVisible();
  expect(screen.getByText(/^The name of the channel breaks the platform rules/)).toBeVisible();
  expect(screen.getByText('No violations found.')).toBeVisible();
  expect(screen.getByText('Образа')).toBeVisible();
});

it('changes the number in the header and adds news to the open list', async () => {
  const list: Notification[] = [];
  const marked = server(list);
  openPage('/notifications');
  expect(await screen.findByText(/Тут з’являться новини/)).toBeVisible();
  await onStream(stream, (source) => source.open());

  list.unshift(news('1', 'video_published', { videoId: 'v1', videoTitle: 'Похід' }));
  await onStream(stream, (source) => source.say('notification'));
  expect(
    await screen.findByRole('link', { name: 'Ваше відео «Похід» опубліковано' }),
  ).toBeVisible();
  await waitFor(() => expect(marked()).toHaveLength(1));
});

it('announces only the growth of the number', async () => {
  const list = [news('1', 'new_video', {})];
  server(list, {
    'GET /history': { status: 200, body: { items: [], nextCursor: null } },
  });
  openPage('/history');
  expect(await screen.findByRole('link', { name: 'Сповіщення, непрочитаних: 1' })).toBeVisible();
  const statuses = () => screen.getAllByRole('status').map((element) => element.textContent);
  expect(statuses()).not.toContain('Сповіщення, непрочитаних: 1');

  list.unshift(news('2', 'new_video', {}));
  await onStream(stream, (source) => source.open());
  await waitFor(() => expect(statuses()).toContain('Сповіщення, непрочитаних: 2'));
});

it('changes the status of a video without a reload', async () => {
  const video: StudioVideo = {
    id: 'v1',
    title: 'Похід',
    description: '',
    categoryId: 7,
    tags: [],
    status: 'moderation',
    reason: null,
    thumbnailUrl: null,
    durationMs: 1000,
    isShort: false,
    viewCount: 0,
    likeCount: 0,
    createdAt: '2026-12-24T09:00:00Z',
    publishedAt: null,
  };
  server([], {
    'GET /me': { status: 200, body: { ...user, channelId: 'c1' } },
    'GET /studio/videos': () => ({
      status: 200,
      body: { items: [{ ...video }], nextCursor: null },
    }),
  });
  openPage('/studio');
  await screen.findByText('На перевірці', { selector: '.status' });
  await onStream(stream, (source) => source.open());
  video.status = 'published';
  await onStream(stream, (source) => source.say('video_status'));
  expect(await screen.findByText('Опубліковано', { selector: '.status' })).toBeVisible();
});

it('closes the stream after the sign-out', async () => {
  server([], {
    'GET /history': { status: 200, body: { items: [], nextCursor: null } },
    'GET /videos': { status: 200, body: { items: [], nextCursor: null } },
    'GET /categories': { status: 200, body: [] },
    'POST /auth/logout': { status: 204 },
  });
  const { actions } = openPage('/history');
  await onStream(stream, (source) => source.open());
  await actions.click(await menuItem('button', 'Вийти'));
  expect(await screen.findByRole('link', { name: 'Увійти' })).toBeVisible();
  expect(FakeEventSource.opened(stream)).toHaveLength(0);
});

it('tells how appeals ended and where to look', async () => {
  server([
    news('3', 'appeal_approved', { videoId: 'v1', videoTitle: 'Похід', appealAbout: 'video' }),
    news('2', 'appeal_rejected', {
      videoId: 'v1',
      videoTitle: 'Похід',
      appealAbout: 'comment',
      reason: 'Образа',
    }),
    news('1', 'appeal_rejected', { playlistTitle: 'Гори', appealAbout: 'playlist' }),
  ]);
  openPage('/notifications');
  const link = (name: string) => screen.findByRole('link', { name });
  expect(await link('Апеляцію на відео «Похід» схвалено')).toHaveAttribute(
    'href',
    '/studio/videos/v1',
  );
  expect(await link('Апеляцію на коментар під відео «Похід» відхилено')).toHaveAttribute(
    'href',
    '/videos/v1',
  );
  expect(screen.getByText('Образа')).toBeVisible();
  expect(await link('Апеляцію на назву плейлиста «Гори» відхилено')).toHaveAttribute(
    'href',
    '/playlists',
  );
});
