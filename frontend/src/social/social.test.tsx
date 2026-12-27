import { screen, waitFor, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Channel, Comment, Video } from '../api/client.ts';
import { mockServer, openPage, user } from '../test/app.tsx';
import { FakeEventSource, mockStreams, onStream, removeStreams } from '../test/live.ts';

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

const channel: Channel = {
  id: 'c1',
  handle: 'karpaty',
  title: 'Карпати щодня',
  description: 'Про гори',
  subscriberCount: 2,
  isSubscribed: false,
  check: null,
};

const video: Video = {
  id: 'b2ef50a8-2fd5-4004-8e08-b3cfb94b2e43',
  title: 'Похід на Говерлу',
  description: 'Маршрут',
  status: 'published',
  channel: { id: channel.id, handle: channel.handle, title: channel.title },
  category: { id: 7, slug: 'travel', name: 'Подорожі', nameEn: 'Travel' },
  tags: [],
  thumbnailUrl: null,
  durationMs: 12_000,
  viewCount: 10,
  likeCount: 4,
  isLiked: false,
  resumeAtMs: null,
  publishedAt: '2026-12-24T09:00:00Z',
};

const videoPath = `/videos/${video.id}`;

const makeComment = (partial: Partial<Comment> & Pick<Comment, 'id' | 'body'>): Comment => ({
  author: { id: 'other-user', displayName: 'Тарас' },
  status: 'published',
  createdAt: '2026-12-24T10:00:00Z',
  updatedAt: '2026-12-24T10:00:00Z',
  ...partial,
});

beforeEach(() => vi.stubGlobal('scrollTo', vi.fn()));
afterEach(() => vi.unstubAllGlobals());

it('sends a guest to sign in and returns to the same video page', async () => {
  let signedIn = false;
  mockServer({
    [`GET ${videoPath}`]: () => ({ status: 200, body: { ...video, isLiked: signedIn } }),
    [`GET ${videoPath}/comments`]: { status: 200, body: { items: [], nextCursor: null } },
    'POST /auth/login': () => {
      signedIn = true;
      return { status: 200, body: user };
    },
    'GET /channels/c1': { status: 200, body: channel },
  });
  const { actions, location } = openPage(videoPath);

  const like = await screen.findByRole('button', { name: 'Подобається · 4' });
  expect(screen.getByRole('button', { name: 'Підписатися' })).toBeInTheDocument();
  expect(screen.getByRole('button', { name: 'Написати коментар' })).toBeInTheDocument();

  await actions.click(like);
  await screen.findByRole('heading', { name: 'Вхід' });
  expect(location()).toBe(`/login?next=${encodeURIComponent(videoPath)}`);

  await actions.type(screen.getByLabelText('Електронна пошта'), user.email);
  await actions.type(screen.getByLabelText('Пароль'), 'long enough password');
  await actions.click(screen.getByRole('button', { name: 'Увійти' }));

  await waitFor(() => expect(location()).toBe(videoPath));
  expect(await screen.findByLabelText('Ваш коментар')).toBeInTheDocument();
  // The page is loaded again for the user, so an earlier like is visible.
  expect(await screen.findByRole('button', { name: /Подобається/, pressed: true })).toBeVisible();
});

it('toggles a like and rolls back when the server fails', async () => {
  let failNext = false;
  const calls = mockServer({
    'GET /me': { status: 200, body: user },
    [`GET ${videoPath}`]: { status: 200, body: video },
    [`GET ${videoPath}/comments`]: { status: 200, body: { items: [], nextCursor: null } },
    'GET /channels/c1': { status: 200, body: channel },
    [`PUT ${videoPath}/like`]: () =>
      failNext ? { status: 500, body: { error: 'boom' } } : { status: 204 },
    [`DELETE ${videoPath}/like`]: () =>
      failNext ? { status: 500, body: { error: 'boom' } } : { status: 204 },
  });
  const { actions } = openPage(videoPath);

  const button = await screen.findByRole('button', { name: 'Подобається · 4' });
  expect(button).toHaveAttribute('aria-pressed', 'false');

  await actions.click(button);
  const liked = await screen.findByRole('button', { name: 'Подобається · 5' });
  expect(liked).toHaveAttribute('aria-pressed', 'true');

  // When the server rejects unliking, the button returns to the liked state.
  failNext = true;
  await actions.click(liked);
  expect(await screen.findByText(/Сервер тимчасово не працює/)).toBeInTheDocument();
  const restored = screen.getByRole('button', { name: 'Подобається · 5' });
  expect(restored).toHaveAttribute('aria-pressed', 'true');

  failNext = false;
  await actions.click(restored);
  expect(await screen.findByRole('button', { name: 'Подобається · 4' })).toHaveAttribute(
    'aria-pressed',
    'false',
  );
  expect(calls.filter((c) => c.key.endsWith('/like')).map((c) => c.key)).toEqual([
    `PUT ${videoPath}/like`,
    `DELETE ${videoPath}/like`,
    `DELETE ${videoPath}/like`,
  ]);
});

it('subscribes on the channel page, reverts on error, and lists subscriptions from the header', async () => {
  let failSubscribe = true;
  mockServer({
    'GET /me': { status: 200, body: user },
    'GET /channels/c1': { status: 200, body: channel },
    'GET /channels/c1/videos': { status: 200, body: { items: [], nextCursor: null } },
    'PUT /channels/c1/subscription': () =>
      failSubscribe ? { status: 500, body: { error: 'boom' } } : { status: 204 },
    'DELETE /channels/c1/subscription': { status: 204 },
    'GET /subscriptions': (_body, query) =>
      query.cursor === 'page2'
        ? {
            status: 200,
            body: { items: [{ id: 'c2', handle: 'more', title: 'Море' }], nextCursor: null },
          }
        : {
            status: 200,
            body: {
              items: [{ id: 'c1', handle: 'karpaty', title: 'Карпати щодня' }],
              nextCursor: 'page2',
            },
          },
  });
  const { actions } = openPage('/channels/c1');

  const subButton = await screen.findByRole('button', { name: 'Підписатися' });
  expect(screen.getByText('2 підписники')).toBeInTheDocument();

  // First attempt fails: button and counter roll back.
  await actions.click(subButton);
  expect(await screen.findByText(/Сервер тимчасово не працює/)).toBeInTheDocument();
  expect(screen.getByRole('button', { name: 'Підписатися' })).toHaveAttribute(
    'aria-pressed',
    'false',
  );
  expect(screen.getByText('2 підписники')).toBeInTheDocument();

  // Second attempt succeeds.
  failSubscribe = false;
  await actions.click(screen.getByRole('button', { name: 'Підписатися' }));
  expect(await screen.findByRole('button', { name: 'Підписано' })).toHaveAttribute(
    'aria-pressed',
    'true',
  );
  expect(screen.getByText('3 підписники')).toBeInTheDocument();

  // Navigate to Subscriptions via the link beside the content and load the second page.
  await actions.click(screen.getByRole('link', { name: 'Підписки' }));
  expect(await screen.findByRole('heading', { name: 'Підписки' })).toBeInTheDocument();
  expect(await screen.findByRole('link', { name: 'Карпати щодня' })).toHaveAttribute(
    'href',
    '/channels/c1',
  );
  await actions.click(screen.getByRole('button', { name: 'Показати ще' }));
  expect(await screen.findByRole('link', { name: 'Море' })).toBeInTheDocument();
});

it('hides the subscribe button on the author’s own channel', async () => {
  mockServer({
    'GET /me': { status: 200, body: { ...user, channelId: 'c1' } },
    [`GET ${videoPath}`]: { status: 200, body: video },
    [`GET ${videoPath}/comments`]: { status: 200, body: { items: [], nextCursor: null } },
  });
  openPage(videoPath);
  await screen.findByRole('heading', { name: video.title });
  expect(screen.queryByRole('button', { name: /Підписа/ })).not.toBeInTheDocument();
});

it('lists, adds, edits and deletes comments safely without rendering HTML', async () => {
  const htmlBody = '<img src=x onerror=alert(1)><b>тег</b>';
  mockServer({
    'GET /me': { status: 200, body: user },
    [`GET ${videoPath}`]: { status: 200, body: video },
    'GET /channels/c1': { status: 200, body: channel },
    [`GET ${videoPath}/comments`]: (_body, query) =>
      query.cursor === 'next'
        ? {
            status: 200,
            body: {
              items: [makeComment({ id: 'cm-old', body: 'Старий коментар' })],
              nextCursor: null,
            },
          }
        : {
            status: 200,
            body: {
              items: [makeComment({ id: 'cm-html', body: htmlBody })],
              nextCursor: 'next',
            },
          },
    [`POST ${videoPath}/comments`]: (body) => ({
      status: 202,
      body: makeComment({
        id: 'cm-mine',
        author: { id: user.id, displayName: user.displayName },
        body: (body as { body: string }).body,
        status: 'moderation',
      }),
    }),
    'PUT /comments/cm-mine': (body) => ({
      status: 202,
      body: makeComment({
        id: 'cm-mine',
        author: { id: user.id, displayName: user.displayName },
        body: (body as { body: string }).body,
        status: 'moderation',
      }),
    }),
    'DELETE /comments/cm-mine': { status: 204 },
  });

  const { actions } = openPage(videoPath);
  const section = await screen.findByRole('region', { name: 'Коментарі' });

  // HTML in comment body stays plain text, and someone else's comment has no edit/delete buttons.
  const renderedHtmlText = await within(section).findByText(htmlBody);
  expect(renderedHtmlText.querySelector('img, b')).toBeNull();
  expect(within(section).queryByRole('button', { name: 'Редагувати' })).not.toBeInTheDocument();

  // Pagination loads older comments.
  await actions.click(within(section).getByRole('button', { name: 'Показати ще' }));
  expect(await within(section).findByText('Старий коментар')).toBeInTheDocument();

  // Client validation rejects empty input.
  await actions.click(within(section).getByRole('button', { name: 'Коментувати' }));
  expect(within(section).getByLabelText('Ваш коментар')).toBeInvalid();

  // Adding a comment shows it with the moderation badge and clears the field.
  await actions.type(within(section).getByLabelText('Ваш коментар'), ' Чудове відео! ');
  await actions.click(within(section).getByRole('button', { name: 'Коментувати' }));

  expect(await within(section).findByText('Чудове відео!')).toBeInTheDocument();
  expect(within(section).getByText('На перевірці')).toBeInTheDocument();
  expect(within(section).getByLabelText('Ваш коментар')).toHaveValue('');

  // Editing own comment updates its text and keeps it on moderation.
  await actions.click(within(section).getByRole('button', { name: 'Редагувати' }));
  const editBox = within(section).getByLabelText('Редагувати коментар');
  await actions.clear(editBox);
  await actions.type(editBox, 'Оновлена думка');
  await actions.click(within(section).getByRole('button', { name: 'Зберегти' }));

  expect(await within(section).findByText('Оновлена думка')).toBeInTheDocument();
  expect(within(section).getByText('На перевірці')).toBeInTheDocument();

  // Deleting own comment removes it from the list.
  await actions.click(within(section).getByRole('button', { name: 'Видалити' }));
  await waitFor(() =>
    expect(within(section).queryByText('Оновлена думка')).not.toBeInTheDocument(),
  );
});

it('offers new comments with a button and updates the label of an own one', async () => {
  mockStreams();
  const own = { author: { id: user.id, displayName: user.displayName } };
  const list = [
    makeComment({ id: 'own', body: 'Моє', status: 'moderation', ...own }),
    makeComment({ id: 'old', body: 'Старе', createdAt: '2026-12-24T09:00:00Z' }),
  ];
  mockServer({
    'GET /me': { status: 200, body: user },
    [`GET ${videoPath}`]: { status: 200, body: video },
    [`GET ${videoPath}/comments`]: () => ({
      status: 200,
      body: { items: [...list], nextCursor: null },
    }),
    'GET /channels/c1': { status: 200, body: channel },
  });
  const { actions } = openPage(videoPath);
  const stream = `${videoPath}/comments/stream`;
  await screen.findByText('Старе');
  await actions.type(screen.getByLabelText('Ваш коментар'), 'Чернетка');
  await onStream(stream, (source) => source.open());

  list[0] = makeComment({ id: 'own', body: 'Моє', ...own });
  list.unshift(makeComment({ id: 'new', body: 'Нове', createdAt: '2026-12-24T11:00:00Z' }));
  await onStream(stream, (source) => source.say('comment'));
  const button = await screen.findByRole('button', { name: 'Показати 1 новий коментар' });
  expect(screen.queryByText('Нове')).toBeNull();
  expect(screen.queryByText('На перевірці')).toBeNull();

  await actions.click(button);
  expect(await screen.findByText('Нове')).toBeVisible();
  await waitFor(() => expect(screen.queryByRole('button', { name: /Показати/ })).toBeNull());
  expect(screen.getByLabelText('Ваш коментар')).toHaveValue('Чернетка');

  // A hidden tab gives the connection back.
  const visibility = vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('hidden');
  document.dispatchEvent(new Event('visibilitychange'));
  await waitFor(() => expect(FakeEventSource.opened(stream)).toHaveLength(0));
  visibility.mockRestore();
  removeStreams();
});

describe('reports and appeals', () => {
  beforeEach(() => {
    // jsdom has no dialogs.
    HTMLDialogElement.prototype.showModal = vi.fn(function (this: HTMLDialogElement) {
      this.open = true;
    });
    HTMLDialogElement.prototype.close = vi.fn(function (this: HTMLDialogElement) {
      this.open = false;
      this.dispatchEvent(new Event('close'));
    });
  });

  const page = (comments: Comment[], extra: Parameters<typeof mockServer>[0] = {}) =>
    mockServer({
      'GET /me': { status: 200, body: user },
      [`GET ${videoPath}`]: { status: 200, body: video },
      [`GET ${videoPath}/similar`]: { status: 200, body: [] },
      [`GET ${videoPath}/comments`]: { status: 200, body: { items: comments, nextCursor: null } },
      ...extra,
    });

  it('sends a report with a reason', async () => {
    const calls = page([], {
      [`POST /reports/video/${video.id}`]: { status: 200, body: { isNew: true } },
    });
    const { actions } = openPage(videoPath);
    await actions.click(await screen.findByRole('button', { name: 'Поскаржитися' }));
    const dialog = screen.getByRole('dialog', { name: 'Поскаржитися на відео' });
    await actions.click(within(dialog).getByRole('button', { name: 'Надіслати скаргу' }));
    const reason = within(dialog).getByRole('combobox', { name: 'Що порушено' });
    expect(reason).toHaveFocus();
    expect(within(dialog).getByText('Виберіть, що порушено')).toBeVisible();
    await actions.selectOptions(reason, 'Насильство');
    await actions.type(within(dialog).getByRole('textbox'), 'Бійка');
    await actions.click(within(dialog).getByRole('button', { name: 'Надіслати скаргу' }));
    expect(await within(dialog).findByText(/Скаргу надіслано/)).toBeVisible();
    expect(calls).toContainEqual(
      expect.objectContaining({ body: { reason: 'violence', details: 'Бійка' } }),
    );
  });

  it('offers a report only for published comments of others', async () => {
    page([
      makeComment({ id: 'c1', body: 'Чужий' }),
      makeComment({ id: 'c2', body: 'Мій', author: { id: user.id, displayName: 'Олена' } }),
    ]);
    openPage(videoPath);
    expect(
      await screen.findByRole('button', { name: 'Поскаржитися на коментар, автор Тарас' }),
    ).toBeVisible();
    expect(screen.queryByRole('button', { name: /автор Олена/ })).not.toBeInTheDocument();
  });

  it('appeals once against the rejection of a comment', async () => {
    const own = { id: user.id, displayName: 'Олена' };
    const calls = page([makeComment({ id: 'c2', body: 'Мій', author: own, status: 'rejected' })], {
      'GET /rejections/comment/c2': { status: 200, body: { reason: 'Токсичність', appeal: null } },
      'POST /rejections/comment/c2/appeal': (body) => ({
        status: 201,
        body: {
          reason: 'Токсичність',
          appeal: {
            ...(body as { text: string }),
            status: 'open',
            answer: null,
            createdAt: '2026-12-25T10:00:00Z',
            decidedAt: null,
          },
        },
      }),
    });
    const { actions } = openPage(videoPath);
    expect(await screen.findByText('Причина: Токсичність')).toBeVisible();
    await actions.click(screen.getByRole('button', { name: 'Оскаржити рішення' }));
    await actions.click(screen.getByRole('button', { name: 'Подати апеляцію' }));
    expect(screen.getByText('Поясніть, чому рішення помилкове')).toBeVisible();
    await actions.type(screen.getByRole('textbox', { name: 'Чому ви не згодні' }), 'Це цитата');
    await actions.click(screen.getByRole('button', { name: 'Подати апеляцію' }));
    expect(await screen.findByText('Апеляція чекає на модератора.')).toBeVisible();
    expect(screen.getByText('Ви написали: Це цитата')).toBeVisible();
    expect(screen.queryByRole('button', { name: 'Оскаржити рішення' })).not.toBeInTheDocument();
    expect(calls).toContainEqual(expect.objectContaining({ body: { text: 'Це цитата' } }));
  });

  it('shows the automatic reason and the answer in English', async () => {
    const own = { id: user.id, displayName: 'Олена' };
    page([makeComment({ id: 'c2', body: 'Мій', author: own, status: 'rejected' })], {
      'GET /rejections/comment/c2': {
        status: 200,
        body: {
          reason: 'comment_violation',
          appeal: {
            text: 'Quote',
            status: 'rejected',
            answer: 'Це образа',
            createdAt: '2026-12-25T10:00:00Z',
            decidedAt: '2026-12-25T11:00:00Z',
          },
        },
      },
    });
    openPage(videoPath, 'en');
    expect(await screen.findByText(/^Reason: The comment breaks the platform rules/)).toBeVisible();
    expect(screen.getByText(/Це образа$/)).toBeVisible();
    expect(screen.getByRole('link', { name: 'Travel' })).toBeVisible();
  });
});
