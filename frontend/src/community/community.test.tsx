import { screen, waitFor, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Channel, Comment, Post } from '../api/client.ts';
import { guest, mockServer, openPage, user } from '../test/app.tsx';
import { mockStreams, removeStreams } from '../test/live.ts';

const channel: Channel = {
  id: 'c1',
  handle: 'karpaty',
  title: 'Карпати щодня',
  description: '',
  subscriberCount: 2,
  isSubscribed: true,
  check: null,
};
const author = { ...user, roles: ['viewer', 'author'], channelId: channel.id };
const signedIn = { 'GET /me': { status: 200, body: user } };
const asAuthor = { 'GET /me': { status: 200, body: author } };

const post: Post = {
  id: 'p1',
  channel: { id: channel.id, handle: channel.handle, title: channel.title },
  body: 'Завтра йдемо на Говерлу',
  images: [],
  video: null,
  poll: null,
  likeCount: 4,
  isLiked: false,
  commentCount: 1,
  isPinned: false,
  isEdited: false,
  publishedAt: '2026-12-30T09:00:00Z',
  createdAt: '2026-12-30T08:59:00Z',
  check: null,
};
const own = (
  change: Partial<Post> = {},
  check: Partial<NonNullable<Post['check']>> = {},
): Post => ({
  ...post,
  check: { status: 'published', reason: null, isVisible: true, ...check },
  ...change,
});
const poll: Post = {
  ...post,
  body: 'Куди далі?',
  poll: {
    options: [
      { text: 'Гори', votes: null },
      { text: 'Море', votes: null },
    ],
    voteCount: 3,
    ownOption: null,
  },
};

const page = (...items: unknown[]) => ({ status: 200, body: { items, nextCursor: null } });
const channelPage = {
  'GET /channels/c1': { status: 200, body: channel },
  'GET /channels/c1/videos': page(),
};
const keys = (calls: { key: string }[], start: RegExp) =>
  calls.map(({ key }) => key).filter((key) => start.test(key));

/** Stands for the storage. */
class FakeRequest {
  static sent: { url: string; type: string }[] = [];
  static status = 200;
  upload: { onprogress?: (event: { loaded: number }) => void } = {};
  status = 0;
  onload?: () => void;
  onerror?: () => void;
  onabort?: () => void;
  #url = '';
  #type = '';
  open(_method: string, url: string) {
    this.#url = url;
  }
  setRequestHeader(_name: string, value: string) {
    this.#type = value;
  }
  send() {
    FakeRequest.sent.push({ url: this.#url, type: this.#type });
    this.status = FakeRequest.status;
    setTimeout(() => this.onload?.());
  }
  abort() {
    this.onabort?.();
  }
}

beforeEach(() => {
  vi.stubGlobal('scrollTo', vi.fn());
  vi.stubGlobal('XMLHttpRequest', FakeRequest);
  FakeRequest.sent = [];
  FakeRequest.status = 200;
  mockStreams();
});
afterEach(() => {
  vi.unstubAllGlobals();
  removeStreams();
});

describe('posts for viewers', () => {
  it('shows posts of the followed channels', async () => {
    const withAll: Post = {
      ...post,
      isEdited: true,
      images: [{ id: 'i1', url: 'http://s3/i1', width: 800, height: 600 }],
      video: { id: 'v1', title: 'Похід', thumbnailUrl: null, durationMs: 60_000 },
    };
    mockServer({ ...signedIn, 'GET /subscriptions/posts': page(withAll) });
    const { actions } = openPage('/community');

    const card = within(await screen.findByRole('article', { name: channel.title }));
    expect(card.getByText(post.body)).toBeVisible();
    expect(card.getByText('змінено')).toBeVisible();
    expect(card.getByRole('link', { name: 'Похід' })).toHaveAttribute('href', '/videos/v1');
    expect(card.getByRole('link', { name: 'Коментарі · 1' })).toHaveAttribute('href', '/posts/p1');
    expect(card.queryByRole('button', { name: 'Видалити' })).toBeNull();

    await actions.click(card.getByRole('button', { name: 'Відкрити зображення 1 з 1' }));
    expect(card.getByRole('img', { name: 'Зображення 1 з 1' })).toHaveAttribute(
      'src',
      'http://s3/i1',
    );
  });

  it('sends a guest to the sign-in page', async () => {
    mockServer({});
    const { location } = openPage('/community');
    await screen.findByLabelText('Пароль');
    expect(location()).toBe('/login?next=%2Fcommunity');
  });

  it('likes a post and takes the like back after a failure', async () => {
    let status = 204;
    mockServer({
      ...signedIn,
      'GET /subscriptions/posts': page(post),
      'PUT /posts/p1/like': () => ({ status }),
      'DELETE /posts/p1/like': () => ({ status }),
    });
    const { actions } = openPage('/community');
    await actions.click(await screen.findByRole('button', { name: 'Подобається · 4' }));
    const liked = await screen.findByRole('button', { name: 'Подобається · 5' });
    expect(liked).toHaveAttribute('aria-pressed', 'true');

    status = 500;
    await actions.click(liked);
    expect(await screen.findByText(/Сервер тимчасово не працює/)).toBeVisible();
    expect(screen.getByRole('button', { name: 'Подобається · 5' })).toBeVisible();
  });

  it('shows the results of a poll only after the vote', async () => {
    const calls = mockServer({
      ...signedIn,
      'GET /subscriptions/posts': page(poll),
      'PUT /posts/p1/vote': {
        status: 200,
        body: {
          options: [
            { text: 'Гори', votes: 1 },
            { text: 'Море', votes: 3 },
          ],
          voteCount: 4,
          ownOption: 1,
        },
      },
    });
    const { actions } = openPage('/community');
    const option = await screen.findByRole('button', { name: 'Море' });
    expect(screen.getByText('3 голоси')).toBeVisible();
    expect(screen.queryByRole('meter')).toBeNull();

    await actions.click(option);
    const results = within(await screen.findByRole('list', { name: 'Опитування' }));
    expect(await results.findByText('75%')).toBeVisible();
    expect(results.getByText('(ваш голос)', { exact: false })).toBeInTheDocument();
    expect(results.queryByRole('button')).toBeNull();
    expect(screen.getByRole('list', { name: 'Опитування' })).toHaveFocus();
    expect(calls.find(({ key }) => key === 'PUT /posts/p1/vote')?.body).toEqual({ option: 1 });
  });

  it('reads the poll again when the user has voted in another tab', async () => {
    let current = poll;
    mockServer({
      ...signedIn,
      'GET /subscriptions/posts': () => page(current),
      'PUT /posts/p1/vote': () => {
        const options = [
          { text: 'Гори', votes: 1 },
          { text: 'Море', votes: 0 },
        ];
        current = { ...poll, poll: { options, voteCount: 1, ownOption: 0 } };
        return { status: 409, body: { error: 'voted' } };
      },
    });
    const { actions } = openPage('/community');
    await actions.click(await screen.findByRole('button', { name: 'Море' }));
    expect(await screen.findByText('100%')).toBeVisible();
  });
});

describe('the page of a post', () => {
  const comment: Comment = {
    id: 'k1',
    body: 'Візьміть воду',
    threadId: null,
    isDeleted: false,
    replyToName: null,
    replyCount: 0,
    hasOwnHiddenReplies: false,
    author: { id: 'other-user', displayName: 'Тарас' },
    status: 'published',
    createdAt: '2026-12-30T10:00:00Z',
    updatedAt: '2026-12-30T10:00:00Z',
  };

  it('has the same comments as a video', async () => {
    const calls = mockServer({
      ...signedIn,
      'GET /posts/p1': { status: 200, body: post },
      'GET /posts/p1/comments': page(comment),
      'GET /posts/p1/comments/k1': { status: 200, body: { ...comment, replyCount: 1 } },
      'GET /posts/p1/comments/k1/replies': page({
        ...comment,
        id: 'k2',
        threadId: 'k1',
        body: 'Так',
      }),
      'POST /posts/p1/comments': (body) => ({
        status: 201,
        body: { ...comment, ...(body as object), id: 'k2', threadId: 'k1' },
      }),
    });
    const { actions } = openPage('/posts/p1');
    await actions.click(
      await screen.findByRole('button', { name: 'Відповісти на коментар, автор Тарас' }),
    );
    await actions.type(screen.getByLabelText('Ваша відповідь. Кому: Тарас'), 'Так');
    await actions.click(screen.getByRole('button', { name: 'Надіслати відповідь' }));
    expect(await screen.findByText('Так')).toBeVisible();
    expect(calls.find(({ key }) => key === 'POST /posts/p1/comments')?.body).toEqual({
      body: 'Так',
      replyToId: 'k1',
    });
    expect(keys(calls, /\/videos\//)).toEqual([]);
  });

  it('looks like a missing page when the post is hidden', async () => {
    mockServer({ 'GET /posts/p1': { status: 404, body: { error: 'not found' } } });
    openPage('/posts/p1');
    expect(await screen.findByText('Такої сторінки немає')).toBeVisible();
  });

  it('lets the author appeal and has no comments while nobody sees the post', async () => {
    const rejected = own({ publishedAt: null }, { status: 'rejected', isVisible: false });
    const calls = mockServer({
      ...asAuthor,
      'GET /posts/p1': { status: 200, body: rejected },
      'GET /rejections/post/p1': {
        status: 200,
        body: { reason: 'post_images', appeal: null },
      },
    });
    openPage('/posts/p1');
    expect(await screen.findByText(/Зображення порушує правила платформи/)).toBeVisible();
    expect(screen.getByRole('button', { name: 'Оскаржити рішення' })).toBeVisible();
    expect(screen.queryByRole('heading', { name: 'Коментарі' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Закріпити' })).toBeNull();
    expect(keys(calls, /comments/)).toEqual([]);
  });
});

describe('posts for the author', () => {
  it('sends a post with an image and shows that it is checked', async () => {
    let posts: Post[] = [];
    const calls = mockServer({
      ...asAuthor,
      ...channelPage,
      'GET /channels/c1/posts': () => page(...posts),
      'POST /studio/post-images': {
        status: 201,
        body: { id: 'i1', url: 'http://s3/put', expiresAt: '2026-12-30T12:00:00Z' },
      },
      'POST /studio/posts': (body) => {
        const { body: text } = body as { body: string };
        posts = [
          own(
            { id: 'p2', body: text, publishedAt: null },
            { status: 'processing', isVisible: false },
          ),
        ];
        return { status: 202, body: posts[0] };
      },
    });
    const { actions } = openPage('/channels/c1/community');
    await actions.type(await screen.findByLabelText('Текст допису'), 'Фото з вершини');
    const files = screen.getByLabelText('Додати зображення', { selector: 'input' });
    await actions.upload(files, new File(['png'], 'a.png', { type: 'image/png' }));
    await actions.click(screen.getByRole('button', { name: 'Опублікувати' }));

    expect(await screen.findByText('Обробляємо зображення')).toBeVisible();
    expect(FakeRequest.sent).toEqual([{ url: 'http://s3/put', type: 'image/png' }]);
    expect(calls.find(({ key }) => key === 'POST /studio/posts')?.body).toEqual({
      body: 'Фото з вершини',
      imageIds: ['i1'],
      videoId: null,
      options: [],
    });
    expect(screen.getByLabelText('Текст допису')).toHaveValue('');
  });

  it('does not send a post without one of its images', async () => {
    FakeRequest.status = 403;
    const calls = mockServer({
      ...asAuthor,
      ...channelPage,
      'GET /channels/c1/posts': page(),
      'POST /studio/post-images': {
        status: 201,
        body: { id: 'i1', url: 'http://s3/put', expiresAt: '2026-12-30T12:00:00Z' },
      },
    });
    const { actions } = openPage('/channels/c1/community');
    await actions.type(await screen.findByLabelText('Текст допису'), 'Фото');
    const files = screen.getByLabelText('Додати зображення', { selector: 'input' });
    await actions.upload(files, new File(['png'], 'a.png', { type: 'image/png' }));
    expect(await screen.findByText(/Сховище не прийняло файл/)).toBeVisible();
    await actions.click(screen.getByRole('button', { name: 'Опублікувати' }));
    expect(await screen.findByText(/Не всі зображення надіслано/)).toBeVisible();
    expect(keys(calls, /^POST \/studio\/posts$/)).toEqual([]);
  });

  it('checks the answers of a poll and tells about the limit of the day', async () => {
    const calls = mockServer({
      ...asAuthor,
      ...channelPage,
      'GET /channels/c1/posts': page(),
      'POST /studio/posts': {
        status: 429,
        body: { error: 'too many' },
        headers: { 'Retry-After': '7200' },
      },
    });
    const { actions } = openPage('/channels/c1/community');
    await actions.click(await screen.findByRole('button', { name: 'Створити опитування' }));
    await actions.type(screen.getByLabelText('Запитання'), 'Куди?');
    await actions.type(screen.getByLabelText('Варіант 1'), 'Гори');
    await actions.click(screen.getByRole('button', { name: 'Опублікувати' }));
    expect(screen.getByText('Заповніть щонайменше 2 варіанти')).toBeVisible();
    expect(screen.getByLabelText('Варіант 1')).toHaveFocus();

    await actions.type(screen.getByLabelText('Варіант 2'), 'Гори');
    await actions.click(screen.getByRole('button', { name: 'Опублікувати' }));
    expect(screen.getByText('Варіанти мають відрізнятися')).toBeVisible();

    await actions.type(screen.getByLabelText('Варіант 2'), ' й озера');
    await actions.click(screen.getByRole('button', { name: 'Опублікувати' }));
    expect(await screen.findByText(/до 10 дописів. Спробуйте через 2 години/)).toBeVisible();
    expect(calls.find(({ key }) => key === 'POST /studio/posts')?.body).toEqual({
      body: 'Куди?',
      imageIds: [],
      videoId: null,
      options: ['Гори', 'Гори й озера'],
    });
  });

  it('keeps the answers when a published poll is edited', async () => {
    const mine = own({ body: poll.body, poll: poll.poll });
    const calls = mockServer({
      ...asAuthor,
      ...channelPage,
      'GET /channels/c1/posts': page(mine),
      'PUT /studio/posts/p1': {
        status: 202,
        body: own({ body: 'Куди?', poll: poll.poll }, { status: 'moderation' }),
      },
    });
    const { actions } = openPage('/channels/c1/community');
    await actions.click(await screen.findByRole('button', { name: 'Редагувати' }));
    const card = within(screen.getByRole('article'));
    expect(card.queryByLabelText('Варіант 1')).toBeNull();
    const question = card.getByLabelText('Запитання');
    await actions.clear(question);
    await actions.type(question, 'Куди?');
    await actions.click(card.getByRole('button', { name: 'Зберегти зміни' }));

    expect(await card.findByText('Поки що глядачі бачать попередню версію.')).toBeVisible();
    expect(calls.find(({ key }) => key === 'PUT /studio/posts/p1')?.body).toMatchObject({
      body: 'Куди?',
      options: ['Гори', 'Море'],
    });
    expect(screen.getByRole('article')).toHaveFocus();
  });

  it('pins and deletes a post', async () => {
    let posts = [own()];
    mockServer({
      ...asAuthor,
      ...channelPage,
      'GET /channels/c1/posts': () => page(...posts),
      'PUT /studio/posts/p1/pin': () => {
        posts = [own({ isPinned: true })];
        return { status: 204 };
      },
      'DELETE /studio/posts/p1': () => {
        posts = [];
        return { status: 204 };
      },
    });
    const { actions } = openPage('/channels/c1/community');
    await actions.click(await screen.findByRole('button', { name: 'Закріпити' }));
    expect(await screen.findByText('Закріплено')).toBeVisible();
    expect(screen.getByRole('button', { name: 'Відкріпити' })).toBeVisible();

    await actions.click(screen.getByRole('button', { name: 'Видалити' }));
    const dialog = within(screen.getByRole('dialog', { name: 'Видалити допис?' }));
    await actions.click(dialog.getByRole('button', { name: 'Видалити' }));
    await waitFor(() => expect(screen.queryByText(post.body)).toBeNull());
  });

  it('has no form on the channel of another person', async () => {
    mockServer({ 'GET /me': guest, ...channelPage, 'GET /channels/c1/posts': page(post) });
    openPage('/channels/c1/community', 'en');
    expect(await screen.findByText(post.body)).toBeVisible();
    expect(screen.queryByLabelText('Text of the post')).toBeNull();
    const tabs = within(screen.getByRole('navigation', { name: 'Sections of the channel' }));
    expect(tabs.getByRole('link', { name: 'Community' })).toHaveAttribute('aria-current', 'page');
  });
});

it('turns the news about posts off', async () => {
  const calls = mockServer({
    ...signedIn,
    'GET /me/sessions': { status: 200, body: [] },
    'GET /notifications/settings': { status: 200, body: { newPosts: true } },
    'PUT /notifications/settings': { status: 204 },
  });
  const { actions } = openPage('/settings');
  const mark = await screen.findByRole('checkbox', { name: /нові дописи/ });
  await waitFor(() => expect(mark).toBeChecked());
  await actions.click(mark);
  await waitFor(() => expect(mark).not.toBeChecked());
  expect(calls.find(({ key }) => key === 'PUT /notifications/settings')?.body).toEqual({
    newPosts: false,
  });
});
