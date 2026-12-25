import { fireEvent, screen, waitFor, within } from '@testing-library/react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import type { QueueItem } from '../api/client.ts';
import { messages as uk } from '../i18n/uk/index.ts';
import { guest, menuItem, mockServer, openPage, user } from '../test/app.tsx';
import { describeFindings } from './findings.ts';

const moderator = { ...user, roles: ['viewer', 'moderator'] };

const videoItem: QueueItem = {
  id: 'k1',
  source: 'check',
  contentVersion: 1,
  contentType: 'video',
  contentId: 'v1',
  videoId: 'v1',
  author: { id: 'u1', displayName: 'Тарас' },
  texts: [
    { label: 'title', text: 'Говерла' },
    { label: 'description', text: 'Дивіться a.com' },
  ],
  frameUrls: ['http://s3/1', 'http://s3/2'],
  findings: [
    {
      label: 'description',
      analyzer: 'rules',
      category: 'max_links',
      confidence: 1,
      explanation: '1 links, the limit is 0',
    },
  ],
  note: null,
  reports: null,
  appeal: null,
  hasDetails: true,
  canDecide: true,
  createdAt: '2026-12-24T09:00:00Z',
};
const commentItem: QueueItem = {
  ...videoItem,
  id: 'k2',
  contentType: 'comment',
  contentId: 'c1',
  videoId: 'v2',
  texts: [{ label: 'comment', text: 'Купуйте тут' }],
  frameUrls: [],
  findings: [],
  note: 'Автоматична перевірка не змогла обробити цей коментар.',
};
const stats = {
  days: 7,
  allowed: 12,
  rejected: 3,
  escalated: 5,
  confirmed: 1,
  dismissed: 4,
  reports: { confirmed: 6, dismissed: 7 },
  appeals: { approved: 8, rejected: 9 },
  categories: [{ category: 'nudity', checks: 2 }],
};

/** Pages of the queue. A decided item is not returned again. */
function queueServer(pages: QueueItem[][], replies: Record<string, number> = {}) {
  let left = pages;
  const decisions = Object.fromEntries(
    pages.flat().map(({ id }) => [
      `POST /moderation/queue/${id}/decision`,
      () => {
        const status = replies[id] ?? 204;
        if (status < 500) left = left.map((page) => page.filter((item) => item.id !== id));
        return { status, body: status < 400 ? undefined : { error: 'failed' } };
      },
    ]),
  );
  return mockServer({
    'GET /me': { status: 200, body: moderator },
    'GET /moderation/stats': { status: 200, body: stats },
    'GET /moderation/queue': (_body, query) => {
      const i = Number(query.cursor ?? 0);
      const nextCursor = i + 1 < left.length ? String(i + 1) : null;
      return { status: 200, body: { items: left[i], nextCursor } };
    },
    ...decisions,
  });
}

const queueRequests = (calls: ReturnType<typeof mockServer>) =>
  calls.filter(({ key }) => key === 'GET /moderation/queue');

beforeEach(() => vi.stubGlobal('scrollTo', vi.fn()));
afterEach(() => vi.unstubAllGlobals());

it('is hidden from everyone except moderators and administrators', async () => {
  mockServer({ 'GET /me': { status: 200, body: user } });
  openPage('/moderation');
  expect(await screen.findByRole('heading', { name: 'Такої сторінки немає' })).toBeVisible();
  expect(screen.queryByRole('link', { name: 'Модерація' })).not.toBeInTheDocument();
});

it('asks a guest to sign in', async () => {
  mockServer({ 'GET /me': guest });
  const { location } = openPage('/moderation');
  await waitFor(() => expect(location()).toBe('/login?next=%2Fmoderation'));
});

it('opens for an administrator from the header', async () => {
  mockServer({
    'GET /me': { status: 200, body: { ...user, roles: ['viewer', 'admin'] } },
    'GET /history': { status: 200, body: { items: [], nextCursor: null } },
    'GET /moderation/stats': { status: 200, body: stats },
    'GET /moderation/queue': { status: 200, body: { items: [], nextCursor: null } },
  });
  const { actions } = openPage('/history');
  await actions.click(await menuItem('link', 'Модерація'));
  expect(await screen.findByText('Черга порожня: усе перевірено.')).toBeVisible();
});

it('explains why the content waits and publishes it', async () => {
  const calls = queueServer([[videoItem, commentItem]]);
  const { actions } = openPage('/moderation');

  const video = await screen.findByRole('listitem', { name: 'Говерла' });
  expect(within(video).getByRole('link', { name: 'Говерла' })).toHaveAttribute(
    'href',
    '/videos/v1',
  );
  expect(within(video).getByText('Опис: посилань 1, дозволено 0')).toBeVisible();
  expect(within(video).getByText('Тарас')).toBeVisible();
  const comment = screen.getByRole('listitem', { name: 'Коментар' });
  expect(within(comment).getByText('Купуйте тут')).toBeVisible();
  expect(within(comment).getByText(/не змогла обробити/)).toBeVisible();
  expect(within(comment).getByRole('link', { name: 'До відео' })).toHaveAttribute(
    'href',
    '/videos/v2',
  );

  // A broken frame does not get in the way.
  fireEvent.error(within(video).getByRole('img', { name: 'Кадр 2' }));
  expect(within(video).getByText('Кадр 2 не завантажився')).toBeVisible();

  await actions.click(within(video).getByRole('button', { name: 'Опублікувати відео «Говерла»' }));
  expect(await screen.findByText('Опубліковано: відео «Говерла».')).toBeVisible();
  await waitFor(() => expect(video).not.toBeInTheDocument());
  expect(comment).toHaveFocus();
  expect(calls).toContainEqual(
    expect.objectContaining({
      key: 'POST /moderation/queue/k1/decision',
      body: { outcome: 'allow', contentVersion: 1 },
    }),
  );
  expect(queueRequests(calls)).toHaveLength(1);
});

it('decides on names of channels and playlists', async () => {
  const channelItem: QueueItem = {
    ...videoItem,
    id: 'k3',
    contentType: 'channel',
    contentId: 'c1',
    videoId: null,
    frameUrls: [],
  };
  const playlistItem: QueueItem = {
    ...channelItem,
    id: 'k4',
    contentType: 'playlist',
    contentId: 'p1',
    texts: [{ label: 'title', text: 'Купуйте тут' }],
  };
  queueServer([[channelItem, playlistItem]]);
  const { actions } = openPage('/moderation');

  const channel = await screen.findByRole('listitem', { name: 'Говерла' });
  expect(within(channel).getByRole('link', { name: 'Говерла' })).toHaveAttribute(
    'href',
    '/channels/c1',
  );
  expect(within(channel).getByText('Канал')).toBeVisible();
  expect(within(channel).getByText('Дивіться a.com')).toBeVisible();
  const playlist = screen.getByRole('listitem', { name: 'Купуйте тут' });
  expect(within(playlist).getByText('Плейлист')).toBeVisible();
  // Others cannot open it, moderators too.
  expect(within(playlist).queryByRole('link')).not.toBeInTheDocument();

  await actions.click(
    within(channel).getByRole('button', { name: 'Опублікувати канал «Говерла»' }),
  );
  expect(await screen.findByText('Опубліковано: канал «Говерла».')).toBeVisible();
  await actions.click(
    within(playlist).getByRole('button', { name: 'Відхилити плейлист «Купуйте тут»' }),
  );
  expect(screen.getByRole('textbox')).toHaveAccessibleDescription('Цей текст побачить автор');
});

it('rejects only with a reason', async () => {
  const calls = queueServer([[videoItem]]);
  const { actions } = openPage('/moderation');
  await actions.click(await screen.findByRole('button', { name: 'Відхилити відео «Говерла»' }));
  const reason = screen.getByRole('textbox', { name: 'Причина відхилення' });
  expect(reason).toHaveFocus();
  await actions.click(screen.getByRole('button', { name: 'Відхилити' }));
  expect(screen.getByText('Напишіть, що порушено')).toBeVisible();
  expect(calls.some(({ key }) => key.startsWith('POST'))).toBe(false);

  await actions.type(reason, '  Реклама ');
  await actions.click(screen.getByRole('button', { name: 'Відхилити' }));
  expect(await screen.findByText('Відхилено: відео «Говерла».')).toHaveFocus();
  expect(await screen.findByText('Черга порожня: усе перевірено.')).toBeVisible();
  expect(calls).toContainEqual(
    expect.objectContaining({ body: { outcome: 'reject', reason: 'Реклама', contentVersion: 1 } }),
  );
});

it('tells that another moderator was faster', async () => {
  queueServer([[videoItem, commentItem]], { k1: 409 });
  const { actions } = openPage('/moderation');
  await actions.click(await screen.findByRole('button', { name: 'Опублікувати відео «Говерла»' }));
  expect(await screen.findByText(/Рішення вже ухвалив інший модератор/)).toBeVisible();
  await waitFor(() =>
    expect(screen.queryByRole('listitem', { name: 'Говерла' })).not.toBeInTheDocument(),
  );
});

it('keeps the item and the reason when the service does not answer', async () => {
  queueServer([[videoItem]], { k1: 502 });
  const { actions } = openPage('/moderation');
  await actions.click(await screen.findByRole('button', { name: 'Опублікувати відео «Говерла»' }));
  expect(await screen.findByText(/рішення не застосовано/)).toBeVisible();

  await actions.click(screen.getByRole('button', { name: 'Відхилити відео «Говерла»' }));
  await actions.type(screen.getByRole('textbox', { name: 'Причина відхилення' }), 'Реклама');
  await actions.click(screen.getByRole('button', { name: 'Відхилити' }));
  expect(await screen.findByText(/рішення не застосовано/)).toBeVisible();
  expect(screen.getByRole('textbox', { name: 'Причина відхилення' })).toHaveValue('Реклама');
});

it('loads more and asks for a new list only when nothing is left', async () => {
  const calls = queueServer([[videoItem], [commentItem]]);
  const { actions } = openPage('/moderation');
  await actions.click(await screen.findByRole('button', { name: 'Показати ще' }));
  const comment = await screen.findByRole('listitem', { name: 'Коментар' });
  await actions.click(screen.getByRole('button', { name: 'Опублікувати відео «Говерла»' }));
  await waitFor(() =>
    expect(screen.queryByRole('listitem', { name: 'Говерла' })).not.toBeInTheDocument(),
  );
  expect(queueRequests(calls)).toHaveLength(2);
  await actions.click(within(comment).getByRole('button', { name: /Опублікувати коментар/ }));
  expect(await screen.findByText('Черга порожня: усе перевірено.')).toBeVisible();
  expect(queueRequests(calls).length).toBeGreaterThan(2);
});

it('filters by the reason, also by one that only the statistics know', async () => {
  const calls = queueServer([[]]);
  const { actions, location } = openPage('/moderation');
  await screen.findByRole('option', { name: 'nudity' });
  await actions.selectOptions(screen.getByRole('combobox', { name: 'Причина' }), 'nudity');
  expect(await screen.findByText('За цим фільтром нічого не чекає.')).toBeVisible();
  expect(location()).toBe('/moderation?category=nudity');
  expect(queueRequests(calls).at(-1)?.query).toEqual({ category: 'nudity', limit: '20' });
});

it('shows the statistics of both periods', async () => {
  const calls = queueServer([[]]);
  const { actions } = openPage('/moderation');
  await actions.click(await screen.findByText('Статистика'));
  expect(await screen.findByRole('row', { name: 'Передано модератору 5' })).toBeVisible();
  expect(screen.getByRole('row', { name: 'Підозра підтвердилася, відхилено 1' })).toBeVisible();
  await actions.selectOptions(screen.getByRole('combobox', { name: 'Період' }), '30');
  await waitFor(() =>
    expect(calls).toContainEqual(
      expect.objectContaining({ key: 'GET /moderation/stats', query: { days: '30' } }),
    ),
  );
});

it('describes findings in the language of the interface', () => {
  const base = { label: 'frame', analyzer: 'rules', category: 'x', confidence: 1, explanation: '' };
  expect(
    describeFindings(uk, [
      { ...base, label: 'title', explanation: 'contains the stop word "казино"' },
      { ...base, label: 'comment', explanation: '300 characters, the limit is 200' },
      { ...base, analyzer: 'dispatcher', category: 'unchecked', confidence: 0 },
      { ...base, analyzer: 'dispatcher', category: 'unchecked', confidence: 0 },
      { ...base, analyzer: 'model', category: 'nudity', confidence: 0.874 },
      { ...base, analyzer: 'model', label: 'comment', category: 'toxicity', confidence: 0.91 },
    ]),
  ).toEqual([
    'Назва: заборонене слово «казино»',
    'Коментар: символів 300, дозволено 200',
    'Кадри: не перевірено автоматично',
    'Кадри: nudity, впевненість 87%',
    'Коментар: токсичність, впевненість 91%',
  ]);
});

const reportItem: QueueItem = {
  ...videoItem,
  id: 'r1',
  source: 'report',
  contentVersion: 3,
  findings: [],
  reports: {
    people: 2,
    reasons: [
      { reason: 'violence', people: 1 },
      { reason: 'spam', people: 1 },
    ],
    details: ['Бійка на другій хвилині'],
    isOutdated: true,
  },
};
const appealItem: QueueItem = {
  ...commentItem,
  id: 'a1',
  source: 'appeal',
  note: null,
  appeal: { text: 'Це цитата', rejectionReason: 'Токсичність', isRejectedByPerson: false },
};

it('shows reports and tells which version was decided on', async () => {
  const calls = queueServer([[reportItem]]);
  const { actions } = openPage('/moderation');
  const card = await screen.findByRole('listitem', { name: 'Говерла' });
  expect(within(card).getByText('Скарга')).toBeVisible();
  expect(within(card).getByText('Скарги від 2 людей')).toBeVisible();
  expect(within(card).getByText('Насильство: 1')).toBeVisible();
  expect(within(card).getByText('Бійка на другій хвилині')).toBeVisible();
  expect(within(card).getByText(/автор змінив матеріал/)).toBeVisible();
  await actions.click(within(card).getByRole('button', { name: /^Порушень немає/ }));
  expect(await screen.findByText(/Скарги закрито, порушень немає/)).toBeVisible();
  expect(calls).toContainEqual(
    expect.objectContaining({ body: { outcome: 'allow', contentVersion: 3 } }),
  );
});

it('explains that reported content has changed', async () => {
  queueServer([[reportItem]], { r1: 409 });
  const { actions } = openPage('/moderation');
  await actions.click(await screen.findByRole('button', { name: /^Порушень немає/ }));
  expect(await screen.findByText(/Оновіть чергу, щоб побачити нову версію/)).toBeVisible();
});

it('answers an appeal', async () => {
  const calls = queueServer([[appealItem]]);
  const { actions } = openPage('/moderation');
  const card = await screen.findByRole('listitem', { name: 'Коментар' });
  expect(within(card).getByText('Це цитата')).toBeVisible();
  expect(within(card).getByText('Токсичність')).toBeVisible();
  expect(within(card).getByText('Відхилила автоматична перевірка, причина')).toBeVisible();
  await actions.click(within(card).getByRole('button', { name: /^Залишити відхиленим/ }));
  await actions.type(screen.getByRole('textbox', { name: 'Відповідь автору' }), 'Це образа');
  await actions.click(screen.getByRole('button', { name: 'Залишити відхиленим' }));
  expect(await screen.findByText(/Апеляцію відхилено: /)).toBeVisible();
  expect(calls).toContainEqual(
    expect.objectContaining({
      body: { outcome: 'reject', reason: 'Це образа', contentVersion: 1 },
    }),
  );
});

it('leaves an appeal to another moderator', async () => {
  queueServer([[{ ...appealItem, canDecide: false }]]);
  openPage('/moderation');
  expect(await screen.findByText(/Рішення має ухвалити інший модератор/)).toBeVisible();
  expect(screen.queryByRole('button', { name: /Опублікувати/ })).not.toBeInTheDocument();
});

it('filters by the source and keeps the other filter', async () => {
  const calls = queueServer([[{ ...videoItem, hasDetails: false }]]);
  const { actions, location } = openPage('/moderation?category=nudity');
  expect(await screen.findByText(/Скарги та апеляції можна вирішувати/)).toBeVisible();
  await actions.selectOptions(screen.getByRole('combobox', { name: 'Звідки' }), 'appeal');
  expect(location()).toBe('/moderation?category=nudity&source=appeal');
  await waitFor(() =>
    expect(queueRequests(calls).at(-1)?.query).toEqual({
      category: 'nudity',
      source: 'appeal',
      limit: '20',
    }),
  );
});
