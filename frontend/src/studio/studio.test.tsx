import { fireEvent, screen, waitFor, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { NameCheck, StudioVideo } from '../api/client.ts';
import { format } from '../i18n/uk/format.ts';
import { mockServer, openPage, user } from '../test/app.tsx';
import { uploads } from './uploads.ts';
import { parseTags } from './validation.ts';

const author = {
  ...user,
  roles: ['author', 'viewer'],
  channelId: 'b1c0f17d-6f15-4d99-8f96-6b5ef2133b15',
};
const videoId = 'b2ef50a8-2fd5-4004-8e08-b3cfb94b2e43';
const video: StudioVideo = {
  id: videoId,
  title: 'Похід на Говерлу',
  description: 'Два дні в горах',
  categoryId: 7,
  tags: ['гори'],
  status: 'awaiting_upload',
  reason: null,
  thumbnailUrl: null,
  durationMs: null,
  isShort: false,
  viewCount: 0,
  likeCount: 0,
  createdAt: '2026-12-24T09:00:00Z',
  publishedAt: null,
};
const categories = [
  { id: 1, slug: 'education', name: 'Освіта', nameEn: 'Education' },
  { id: 7, slug: 'travel', name: 'Подорожі', nameEn: 'Travel' },
];

const me = { 'GET /me': { status: 200, body: author } };
const list = (...items: StudioVideo[]) => ({ status: 200, body: { items, nextCursor: null } });

/** Stands for the storage: tests decide when and how the upload ends. */
class FakeRequest {
  static last: FakeRequest;
  status = 0;
  url = '';
  type = '';
  body: File | null = null;
  upload: { onprogress?: (event: { loaded: number }) => void } = {};
  onload?: () => void;
  onerror?: () => void;
  onabort?: () => void;
  open(_method: string, url: string) {
    this.url = url;
  }
  setRequestHeader(_name: string, value: string) {
    this.type = value;
  }
  send(body: File) {
    this.body = body;
    FakeRequest.last = this;
  }
  abort() {
    this.onabort?.();
  }
  finish(status: number) {
    this.status = status;
    this.onload?.();
  }
}

const file = () => new File(['x'.repeat(2 << 20)], 'goverla_2026.mp4', { type: 'video/mp4' });

beforeEach(() => {
  vi.stubGlobal('scrollTo', vi.fn());
  vi.stubGlobal('XMLHttpRequest', FakeRequest);
});
afterEach(() => {
  uploads.cancelAll();
  vi.unstubAllGlobals();
});

describe('channel', () => {
  it('is created before the first video', async () => {
    let channelId: string | null = null;
    const calls = mockServer({
      'GET /me': () => ({ status: 200, body: { ...user, channelId } }),
      'POST /channels': (body) => {
        channelId = author.channelId;
        return {
          status: 201,
          body: {
            ...(body as object),
            id: channelId,
            subscriberCount: 0,
            isSubscribed: false,
            check: null,
          },
        };
      },
      'GET /studio/videos': list(),
    });
    const { actions, location } = openPage('/studio');
    await screen.findByRole('heading', { name: 'Створіть канал' });
    expect(location()).toBe('/studio/channel');

    await actions.type(screen.getByLabelText('Назва каналу'), 'Карпати');
    await actions.type(screen.getByLabelText('Адреса каналу'), 'Гори');
    await actions.click(screen.getByRole('button', { name: 'Створити канал' }));
    expect(screen.getByLabelText('Адреса каналу')).toBeInvalid();
    expect(screen.getByLabelText('Адреса каналу')).toHaveFocus();

    await actions.clear(screen.getByLabelText('Адреса каналу'));
    await actions.type(screen.getByLabelText('Адреса каналу'), 'Karpaty-UA');
    await actions.click(screen.getByRole('button', { name: 'Створити канал' }));

    await screen.findByRole('heading', { name: 'Мої відео' });
    expect(calls).toContainEqual({
      key: 'POST /channels',
      body: { title: 'Карпати', handle: 'karpaty-ua', description: '' },
    });
  });
});

describe('name of the channel', () => {
  const channel = {
    id: author.channelId,
    handle: 'karpaty',
    title: 'Карпати',
    description: '',
    subscriberCount: 0,
    isSubscribed: false,
  };

  it('is marked until it is approved', async () => {
    let check: NameCheck = { status: 'rejected', reason: 'Реклама в назві' };
    mockServer({
      'GET /me': { status: 200, body: author },
      [`GET /channels/${channel.id}`]: () => ({ status: 200, body: { ...channel, check } }),
      [`PUT /channels/${channel.id}`]: (body) => {
        check = { status: 'moderation', reason: null };
        return { status: 200, body: { ...channel, ...(body as object), check } };
      },
    });
    const { actions } = openPage('/studio/channel');
    expect(await screen.findByText('Відхилено')).toBeVisible();
    expect(screen.getByText('Реклама в назві')).toBeVisible();

    const title = screen.getByLabelText('Назва каналу');
    await actions.clear(title);
    await actions.type(title, 'Гори');
    await actions.click(screen.getByRole('button', { name: 'Зберегти зміни' }));
    expect(await screen.findByText('На перевірці')).toBeVisible();
    expect(screen.queryByText('Реклама в назві')).not.toBeInTheDocument();
    expect(screen.getByText(/інші бачать попередні/)).toBeVisible();

    // The page asks again by itself and keeps what the author types meanwhile.
    await actions.type(title, ' і море');
    check = { status: 'published', reason: null };
    await waitFor(() => expect(screen.queryByText('На перевірці')).not.toBeInTheDocument(), {
      timeout: 4500,
    });
    expect(title).toHaveValue('Гори і море');
  });
});

describe('new video', () => {
  async function fill(actions: ReturnType<typeof openPage>['actions'], withFile = true) {
    if (withFile) await actions.upload(await screen.findByLabelText('Файл'), file());
    await screen.findByRole('option', { name: 'Подорожі' });
    await actions.selectOptions(screen.getByLabelText('Категорія'), 'Подорожі');
    await actions.type(screen.getByLabelText('Теги'), 'Гори, гори, Карпати,');
    await actions.click(screen.getByRole('checkbox', { name: /маю права/ }));
    await actions.click(screen.getByRole('button', { name: 'Надіслати на обробку' }));
  }

  const draft = {
    ...me,
    'GET /categories': { status: 200, body: categories },
    'POST /studio/videos': { status: 201, body: video },
    [`POST /studio/videos/${videoId}/upload`]: {
      status: 200,
      body: { url: 'http://site/media/signed', expiresAt: '2026-12-24T10:00:00Z' },
    },
  };
  const complete = `POST /studio/videos/${videoId}/upload/complete`;

  it('is sent while the author writes and processed after the form', async () => {
    let status: StudioVideo['status'] = 'awaiting_upload';
    const calls = mockServer({
      ...draft,
      'GET /studio/videos': () => list({ ...video, status }),
      [`PUT /studio/videos/${videoId}`]: { status: 200, body: video },
      [complete]: () => {
        status = 'uploaded';
        return { status: 202, body: { ...video, status } };
      },
    });
    const { actions, location } = openPage('/studio/new');
    await actions.upload(await screen.findByLabelText('Файл'), file());

    const progress = await screen.findByRole('progressbar');
    await waitFor(() => expect(FakeRequest.last?.url).toBe('http://site/media/signed'));
    expect(FakeRequest.last.type).toBe('video/mp4');
    FakeRequest.last.upload.onprogress?.({ loaded: 1 << 20 });
    await waitFor(() => expect(progress).toHaveValue(0.5));
    expect(screen.getByText('1 МБ із 2 МБ')).toBeInTheDocument();
    FakeRequest.last.finish(200);
    expect(await screen.findByText('Файл завантажено')).toBeInTheDocument();
    // Without the words of the author the video must not get to the site.
    expect(calls.some((call) => call.key === complete)).toBe(false);

    await fill(actions, false);
    await waitFor(() => expect(location()).toBe('/studio'));
    expect(calls).toContainEqual({
      key: `PUT /studio/videos/${videoId}`,
      body: { title: 'goverla 2026', description: '', categoryId: 7, tags: ['гори', 'карпати'] },
    });
    await screen.findByRole('heading', { name: 'Мої відео' });
    const videos = within(screen.getByRole('list'));
    expect(await videos.findByText('У черзі на обробку')).toBeInTheDocument();
    expect(screen.queryByRole('progressbar')).not.toBeInTheDocument();
    expect(calls.filter((call) => call.key === 'POST /studio/videos')).toHaveLength(1);
    expect(calls.some((call) => call.key.startsWith('DELETE'))).toBe(false);
  });

  it('is deleted when the author leaves the form', async () => {
    const calls = mockServer({
      ...draft,
      'GET /studio/videos': list(),
      [`DELETE /studio/videos/${videoId}`]: { status: 204 },
    });
    const { actions } = openPage('/studio/new');
    await actions.upload(await screen.findByLabelText('Файл'), file());
    await screen.findByRole('progressbar');
    await actions.click(screen.getByRole('link', { name: 'Скасувати' }));
    await waitFor(() =>
      expect(calls.map((call) => call.key)).toContain(`DELETE /studio/videos/${videoId}`),
    );
    expect(uploads.get(videoId)).toBeUndefined();
  });

  it('is created with the form when it could not be created earlier', async () => {
    let attempts = 0;
    const calls = mockServer({
      ...draft,
      'GET /studio/videos': list(video),
      'POST /studio/videos': () =>
        ++attempts === 1
          ? { status: 500, body: { error: 'internal error' } }
          : { status: 201, body: video },
      [complete]: { status: 202, body: video },
    });
    const { actions, location } = openPage('/studio/new');
    await fill(actions);
    await waitFor(() => expect(location()).toBe('/studio'));
    expect(calls).toContainEqual({
      key: 'POST /studio/videos',
      body: { title: 'goverla 2026', description: '', categoryId: 7, tags: ['гори', 'карпати'] },
    });
    await waitFor(() => expect(uploads.get(videoId)).toBeDefined());
  });

  it('is not created without a file, a category and the rights', async () => {
    const calls = mockServer({ ...me, 'GET /categories': { status: 200, body: categories } });
    const { actions } = openPage('/studio/new');
    await actions.click(await screen.findByRole('button', { name: 'Надіслати на обробку' }));

    expect(screen.getByLabelText('Файл')).toHaveAccessibleDescription('Виберіть файл із відео');
    expect(screen.getByLabelText('Категорія')).toBeInvalid();
    expect(screen.getByRole('checkbox')).toBeInvalid();

    // The file dialog can be told to show all files, so the type is checked again.
    fireEvent.change(screen.getByLabelText('Файл'), {
      target: { files: [new File(['x'], 'notes.txt')] },
    });
    await actions.click(screen.getByRole('button', { name: 'Надіслати на обробку' }));
    expect(calls.every((call) => call.key.startsWith('GET'))).toBe(true);
  });
});

describe('draft of a closed tab', () => {
  const upload = {
    status: 200,
    body: { url: 'http://site/media/signed', expiresAt: '2026-12-24T10:00:00Z' },
  };
  const server = (saved: StudioVideo) => {
    let items = [saved];
    return mockServer({
      ...me,
      'GET /categories': { status: 200, body: categories },
      'GET /studio/videos': () => list(...items),
      [`GET /studio/videos/${videoId}`]: { status: 200, body: saved },
      [`PUT /studio/videos/${videoId}`]: { status: 200, body: saved },
      [`DELETE /studio/videos/${videoId}`]: () => {
        items = [];
        return { status: 204 };
      },
      [`POST /studio/videos/${videoId}/upload`]: upload,
      [`POST /studio/videos/${videoId}/upload/complete`]: { status: 202, body: saved },
    });
  };
  const goOn = { name: `Продовжити «${video.title}»` };

  it('is continued from the list with a new file', async () => {
    const calls = server(video);
    const { actions, location } = openPage('/studio');
    await actions.click(await screen.findByRole('link', goOn));

    expect(await screen.findByLabelText('Назва')).toHaveValue(video.title);
    expect(screen.getByLabelText('Опис')).toHaveValue(video.description);
    await waitFor(() => expect(screen.getByLabelText('Категорія')).toHaveValue('7'));
    await actions.upload(screen.getByLabelText('Файл'), file());
    await actions.click(screen.getByRole('checkbox', { name: /маю права/ }));
    await actions.click(screen.getByRole('button', { name: 'Надіслати на обробку' }));
    await waitFor(() => expect(location()).toBe('/studio'));
    const keys = calls.map(({ key }) => key);
    expect(keys).toContain(`PUT /studio/videos/${videoId}`);
    expect(keys).not.toContain('POST /studio/videos');
  });

  it('stays in the list when the author leaves the form again', async () => {
    const calls = server(video);
    const { actions } = openPage(`/studio/new?draft=${videoId}`);
    await actions.upload(await screen.findByLabelText('Файл'), file());
    await screen.findByRole('progressbar');
    await actions.click(screen.getByRole('link', { name: 'Скасувати' }));
    expect(await screen.findByRole('link', goOn)).toBeInTheDocument();
    expect(uploads.get(videoId)).toBeUndefined();
    expect(calls.some(({ key }) => key.startsWith('DELETE'))).toBe(false);
  });

  it('asks for a category that the author has not chosen', async () => {
    server({ ...video, description: '', tags: [], categoryId: 1 });
    openPage(`/studio/new?draft=${videoId}`);
    await screen.findByRole('option', { name: 'Освіта' });
    expect(screen.getByLabelText('Категорія')).toHaveValue('');
  });

  it('is deleted from the list', async () => {
    server(video);
    const { actions } = openPage('/studio');
    await actions.click(await screen.findByRole('button', { name: `Видалити «${video.title}»` }));
    await actions.click(
      within(screen.getByRole('dialog')).getByRole('button', { name: 'Видалити' }),
    );
    await waitFor(() => expect(screen.queryByRole('link', goOn)).not.toBeInTheDocument());
    expect(screen.getByRole('heading', { name: 'Мої відео' })).toHaveFocus();
  });

  it('opens as a usual video when it already has a file', async () => {
    server({ ...video, status: 'published' });
    const { location } = openPage(`/studio/new?draft=${videoId}`);
    await screen.findByRole('heading', { name: video.title });
    expect(location()).toBe(`/studio/videos/${videoId}`);
  });
});

describe('interrupted upload', () => {
  function open() {
    mockServer({
      ...me,
      'GET /studio/videos': list(video),
      [`POST /studio/videos/${videoId}/upload`]: {
        status: 200,
        body: { url: 'http://site/media/signed', expiresAt: '2026-12-24T10:00:00Z' },
      },
      [`POST /studio/videos/${videoId}/upload/complete`]: { status: 202, body: video },
    });
    return openPage('/studio');
  }

  it('can be repeated without choosing the file again', async () => {
    const { actions } = open();
    await screen.findByRole('heading', { name: video.title });
    void uploads.start(videoId, file(), () => {});
    await waitFor(() => expect(FakeRequest.last?.body).toBeTruthy());
    const first = FakeRequest.last;
    first.onerror?.();

    expect(await screen.findByText(/Немає зв’язку із сервером/)).toBeInTheDocument();
    await actions.click(screen.getByRole('button', { name: 'Спробувати ще раз' }));
    await waitFor(() => expect(FakeRequest.last).not.toBe(first));
    FakeRequest.last.finish(200);
    await waitFor(() => expect(uploads.get(videoId)).toBeUndefined());
  });

  it('is cancelled by the author', async () => {
    const { actions } = open();
    await screen.findByRole('heading', { name: video.title });
    void uploads.start(videoId, file(), () => {});
    await actions.click(await screen.findByRole('button', { name: 'Скасувати' }));

    expect(screen.queryByRole('progressbar')).not.toBeInTheDocument();
    expect(screen.getAllByText('Файл не завантажено').length).toBeGreaterThan(1);
  });
});

describe('own video', () => {
  const path = `/studio/videos/${videoId}`;

  it.each([
    [{ status: 'failed', reason: 'too_long' }, /довше за 15 хвилин/, true],
    [{ status: 'rejected', reason: 'Реклама казино' }, /Реклама казино/, false],
    [{ status: 'rejected', reason: 'video_title' }, /^Назва порушує правила платформи/, false],
  ] as const)('explains %o', async (state, message, hasFileField) => {
    mockServer({
      ...me,
      'GET /categories': { status: 200, body: categories },
      [`GET ${path}`]: { status: 200, body: { ...video, ...state } },
    });
    openPage(path);
    expect(await screen.findByText(message)).toBeInTheDocument();
    expect(Boolean(screen.queryByLabelText('Інший файл'))).toBe(hasFileField);
  });

  it('is changed', async () => {
    const published: StudioVideo = { ...video, status: 'published' };
    const calls = mockServer({
      ...me,
      'GET /categories': { status: 200, body: categories },
      [`GET ${path}`]: { status: 200, body: published },
      [`PUT ${path}`]: (body) => ({
        status: 200,
        body: { ...published, ...(body as object), status: 'moderation' },
      }),
    });
    const { actions } = openPage(path);
    const title = await screen.findByLabelText('Назва');
    await waitFor(() => expect(screen.getByLabelText('Категорія')).toHaveValue('7'));
    await actions.clear(title);
    await actions.type(title, 'Говерла взимку');
    await actions.click(screen.getByRole('button', { name: 'Зберегти зміни' }));

    expect(await screen.findByText('Збережено')).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Говерла взимку' })).toBeInTheDocument();
    const preview = within(screen.getByRole('complementary', { name: 'Як це побачать інші' }));
    expect(preview.getByText('Говерла взимку')).toBeInTheDocument();
    expect(preview.getByText('#гори')).toBeInTheDocument();
    expect(screen.getByText('На перевірці')).toBeInTheDocument();
    expect(calls).toContainEqual({
      key: `PUT ${path}`,
      body: {
        title: 'Говерла взимку',
        description: video.description,
        categoryId: 7,
        tags: ['гори'],
      },
    });
  });

  it('is deleted after a confirmation', async () => {
    const calls = mockServer({
      ...me,
      'GET /categories': { status: 200, body: categories },
      'GET /studio/videos': list(),
      [`GET ${path}`]: { status: 200, body: video },
      [`DELETE ${path}`]: { status: 204 },
    });
    const { actions, location } = openPage(path);
    await actions.click(await screen.findByRole('button', { name: 'Видалити відео' }));
    expect(calls.some((call) => call.key.startsWith('DELETE'))).toBe(false);
    await actions.click(
      within(screen.getByRole('dialog')).getByRole('button', { name: 'Видалити' }),
    );
    await waitFor(() => expect(location()).toBe('/studio'));
  });

  it('of another author is not found', async () => {
    mockServer({ ...me, [`GET ${path}`]: { status: 404, body: { error: 'video not found' } } });
    openPage(path);
    expect(
      await screen.findByRole('heading', { name: 'Такої сторінки немає' }),
    ).toBeInTheDocument();
  });
});

it('filters the list by status', async () => {
  mockServer({ ...me, 'GET /studio/videos': list(video) });
  const { actions, location } = openPage('/studio');
  await actions.selectOptions(await screen.findByLabelText('Стан'), 'Опубліковано');
  expect(location()).toBe('/studio?status=published');
});

it('offers an appeal beside the reason in the list', async () => {
  mockServer({
    ...me,
    'GET /studio/videos': list({ ...video, status: 'rejected', reason: 'Реклама казино' }),
    [`GET /rejections/video/${videoId}`]: {
      status: 200,
      body: { reason: 'Реклама казино', appeal: null },
    },
  });
  openPage('/studio');
  const row = within(await screen.findByRole('listitem'));
  expect(row.getByText('Відхилено')).toBeVisible();
  expect(row.getByText('Реклама казино')).toBeVisible();
  expect(await row.findByRole('button', { name: 'Оскаржити рішення' })).toBeVisible();
});

it('formats and parses', () => {
  expect(format.duration(65_400)).toBe('1:05');
  expect(format.duration(3_601_000)).toBe('1:00:01');
  expect(parseTags(' Go, веб ,go,, ')).toEqual(['go', 'веб']);
});
