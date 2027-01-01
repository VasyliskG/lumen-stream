import { fireEvent, screen, waitFor, within } from '@testing-library/react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import type { QueueItem } from '../api/client.ts';
import { messages as uk } from '../i18n/uk/index.ts';
import { guest, menuItem, mockServer, openPage, user } from '../test/app.tsx';
import { describeFindings } from './findings.ts';
import { excerptOf, markFindings } from './highlight.ts';

const moderator = { ...user, roles: ['viewer', 'moderator'] };

const videoItem: QueueItem = {
  id: 'k1',
  source: 'check',
  contentVersion: 1,
  contentType: 'video',
  contentId: 'v1',
  postId: null,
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
      speech: null,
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
  note: 'comment_not_checked',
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

/** Pages of the queue. A decided item is not returned again, the next ones take its place. */
function queueServer(pages: QueueItem[][], replies: Record<string, number> = {}) {
  let left = pages.flat();
  const size = pages[0]?.length || 1;
  const decisions = Object.fromEntries(
    pages.flat().map(({ id }) => [
      `POST /moderation/queue/${id}/decision`,
      () => {
        const status = replies[id] ?? 204;
        if (status < 500) left = left.filter((item) => item.id !== id);
        return { status, body: status < 400 ? undefined : { error: 'failed' } };
      },
    ]),
  );
  return mockServer({
    'GET /me': { status: 200, body: moderator },
    'GET /moderation/stats': { status: 200, body: stats },
    'GET /moderation/queue': (_body, query) => {
      const i = Number(query.cursor ?? 0);
      const nextCursor = i + size < left.length ? String(i + size) : null;
      return { status: 200, body: { items: left.slice(i, i + size), nextCursor } };
    },
    ...decisions,
  });
}

const queueRequests = (calls: ReturnType<typeof mockServer>) =>
  calls.filter(({ key }) => key === 'GET /moderation/queue');

const inList = (name: string) => screen.findByRole('link', { name: new RegExp(name) });
const details = (name: string) => screen.findByRole('region', { name });

beforeEach(() => {
  vi.stubGlobal('scrollTo', vi.fn());
  // jsdom has no dialogs.
  HTMLDialogElement.prototype.showModal = function () {
    this.open = true;
  };
  HTMLDialogElement.prototype.close = function () {
    this.open = false;
  };
});
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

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

  const video = await details('Говерла');
  expect(within(video).getByRole('link', { name: 'Говерла' })).toHaveAttribute(
    'href',
    '/videos/v1',
  );
  expect(within(video).getByText('Опис: посилань 1, дозволено 0')).toBeVisible();
  expect(within(video).getByText('Тарас')).toBeVisible();
  expect(within(video).getByText('a.com')).toHaveProperty('tagName', 'MARK');
  const list = within(screen.getByRole('list', { name: 'Черга' }));
  expect(list.getByRole('link', { name: /^Правило ?Говерла/ })).toHaveAttribute(
    'aria-current',
    'true',
  );
  expect(list.getByRole('link', { name: /^Без перевірки ?Купуйте тут/ })).toBeVisible();

  // A broken frame does not get in the way.
  fireEvent.error(within(video).getByRole('button', { name: 'Відкрити кадр 2' }).children[0]!);
  expect(within(video).getByText('Кадр 2 не завантажився')).toBeVisible();

  await actions.click(within(video).getByRole('button', { name: 'Опублікувати відео «Говерла»' }));
  expect(await screen.findByText('Опубліковано: відео «Говерла».')).toBeVisible();
  const comment = await details('Коментар');
  await waitFor(() => expect(comment).toHaveFocus());
  expect(video).not.toBeInTheDocument();
  expect(within(comment).getByText('Купуйте тут')).toBeVisible();
  expect(within(comment).getByText(/не змогла обробити/)).toBeVisible();
  expect(within(comment).getByRole('link', { name: 'До відео' })).toHaveAttribute(
    'href',
    '/videos/v2',
  );
  await waitFor(() => expect(list.getAllByRole('listitem')).toHaveLength(1));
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

  const channel = await details('Говерла');
  expect(within(channel).getByRole('link', { name: 'Говерла' })).toHaveAttribute(
    'href',
    '/channels/c1',
  );
  expect(within(channel).getByText('Канал')).toBeVisible();
  expect(channel).toHaveTextContent('Дивіться a.com');

  await actions.click(
    within(channel).getByRole('button', { name: 'Опублікувати канал «Говерла»' }),
  );
  expect(await screen.findByText('Опубліковано: канал «Говерла».')).toBeVisible();
  const playlist = await details('Купуйте тут');
  expect(within(playlist).getByText('Плейлист')).toBeVisible();
  // Others cannot open it, moderators too.
  expect(within(playlist).queryByRole('link')).not.toBeInTheDocument();
  await actions.click(
    within(playlist).getByRole('button', { name: 'Відхилити плейлист «Купуйте тут»' }),
  );
  expect(screen.getByRole('textbox')).toHaveAccessibleDescription('Цей текст побачить автор');
});

it('decides on corrected subtitles', async () => {
  const item: QueueItem = {
    ...videoItem,
    contentType: 'subtitles',
    contentId: 'v1',
    videoId: 'v1',
    frameUrls: [],
    texts: [{ label: 'subtitles', text: 'Дивіться казино' }],
  };
  queueServer([[item]]);
  openPage('/moderation');
  const subtitles = await details('Субтитри');
  expect(subtitles).toHaveTextContent('Дивіться казино');
  expect(within(subtitles).getByRole('link', { name: 'До відео' })).toHaveAttribute(
    'href',
    '/videos/v1',
  );
  expect(
    within(subtitles).getByRole('button', { name: /^Опублікувати субтитри, автор / }),
  ).toBeVisible();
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
  await waitFor(() => expect(screen.getByRole('region', { name: 'Коментар' })).toHaveFocus());
  await waitFor(() =>
    expect(screen.queryByRole('link', { name: /Говерла/ })).not.toBeInTheDocument(),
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
  await inList('Купуйте тут');
  await actions.click(screen.getByRole('button', { name: 'Опублікувати відео «Говерла»' }));
  const comment = await details('Коментар');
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
  const base = {
    label: 'frame',
    analyzer: 'rules',
    category: 'x',
    confidence: 1,
    explanation: '',
    speech: null,
  };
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

it('shows what was said and opens the video at that moment', async () => {
  const base = { label: 'audio', analyzer: 'rules', category: 'stop_word', confidence: 1 };
  queueServer([
    [
      {
        ...videoItem,
        findings: [
          {
            ...base,
            explanation: 'sounds like the stop word "казино"',
            speech: {
              phrase: 'найкраще козино міста',
              startMs: 65_900,
              endMs: 67_000,
              isExact: false,
            },
          },
          {
            ...base,
            explanation: 'contains the stop word "казино"',
            speech: { phrase: 'наше казино', startMs: 5_000, endMs: 6_000, isExact: true },
          },
        ],
      },
    ],
  ]);
  openPage('/moderation');
  const heard = await screen.findByRole('list', { name: 'Сказано у відео' });
  expect(
    within(heard)
      .getAllByRole('listitem')
      .map((line) => line.textContent),
  ).toEqual([
    '0:05 «наше казино»: заборонене слово «казино»',
    '1:05 «найкраще козино міста»: схоже на заборонене слово «казино»',
  ]);
  expect(screen.getByRole('link', { name: 'Дивитися відео з 1:05' })).toHaveAttribute(
    'href',
    '/videos/v1?t=65',
  );
  expect(screen.getByText(/розпізнано автоматично/)).toBeVisible();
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
  appeal: { text: 'Це цитата', rejectionReason: 'comment_violation', isRejectedByPerson: false },
};

it('shows reports and tells which version was decided on', async () => {
  const calls = queueServer([[reportItem]]);
  const { actions } = openPage('/moderation');
  const card = await details('Говерла');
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
  const card = await details('Коментар');
  expect(within(card).getByText('Це цитата')).toBeVisible();
  expect(within(card).getByText(/^Коментар порушує правила платформи/)).toBeVisible();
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

/** The guard against a double press looks at the clock. */
const waitToSee = () => vi.setSystemTime(Date.now() + 1000);

it('takes ten decisions with the keyboard only', async () => {
  vi.useFakeTimers({ toFake: ['Date'] });
  const items = Array.from({ length: 10 }, (_, i) => ({
    ...commentItem,
    id: `n${i}`,
    texts: [{ label: 'comment', text: `Коментар номер ${i}` }],
  }));
  const calls = queueServer([items.slice(0, 6), items.slice(6)]);
  const { actions } = openPage('/moderation');
  await inList('Коментар номер 0');
  await actions.keyboard('a');
  expect(calls.some(({ key }) => key.startsWith('POST'))).toBe(false); // not in the queue yet
  await actions.keyboard('j');

  for (const [i] of items.entries()) {
    const panel = await details('Коментар');
    await within(panel).findByText(`Коментар номер ${i}`);
    await waitFor(() => expect(panel).toHaveFocus());
    waitToSee();
    if (i % 2) {
      await actions.keyboard('r');
      expect(screen.getByRole('textbox', { name: 'Причина відхилення' })).toHaveFocus();
      await actions.keyboard('Реклама{Control>}{Enter}{/Control}');
    } else await actions.keyboard('a');
  }
  expect(await screen.findByText('Черга порожня: усе перевірено.')).toBeVisible();
  const decisions = calls.filter(({ key }) => key.startsWith('POST'));
  expect(decisions.map(({ key }) => key)).toEqual(
    items.map(({ id }) => `POST /moderation/queue/${id}/decision`),
  );
  expect(decisions[1]?.body).toEqual({ outcome: 'reject', reason: 'Реклама', contentVersion: 1 });
});

it('does not decide after a stray key', async () => {
  vi.useFakeTimers({ toFake: ['Date'] });
  const calls = queueServer([[commentItem, { ...commentItem, id: 'k3' }]]);
  const { actions } = openPage('/moderation');
  await details('Коментар');
  await actions.keyboard('j');
  waitToSee();
  await actions.keyboard('r{Escape}');
  expect(screen.queryByRole('textbox', { name: 'Причина відхилення' })).not.toBeInTheDocument();
  await actions.keyboard('{Control>}a{/Control}');
  await actions.click(screen.getByRole('combobox', { name: 'Звідки' }));
  await actions.keyboard('a');
  // On a narrow screen the list is alone, and the item is out of sight.
  document.getElementById('queue-k3')?.focus();
  expect(document.getElementById('queue-k3')).toHaveFocus();
  await actions.keyboard('a');
  const decisions = () => calls.filter(({ key }) => key.startsWith('POST'));
  expect(decisions()).toHaveLength(0);

  await waitFor(() => expect(screen.getByRole('region')).toBeVisible());
  screen.getByRole('region').focus();
  await actions.keyboard('a');
  await screen.findByText(/^Опубліковано/);
  await waitFor(() => expect(screen.getByRole('region')).toHaveFocus());
  // The second press of a double one: nobody has seen this item yet.
  await actions.keyboard('a');
  expect(decisions()).toHaveLength(1);
});

it('understands the keys with the Ukrainian layout', async () => {
  queueServer([[videoItem, commentItem]]);
  openPage('/moderation');
  await details('Говерла');
  fireEvent.keyDown(document.body, { key: 'о', code: 'KeyJ' });
  await waitFor(() => expect(screen.getByRole('region', { name: 'Говерла' })).toHaveFocus());
  fireEvent.keyDown(document.activeElement!, { key: 'о', code: 'KeyJ' });
  await waitFor(() => expect(screen.getByRole('region', { name: 'Коментар' })).toHaveFocus());
  fireEvent.keyDown(document.activeElement!, { key: 'л', code: 'KeyK' });
  await waitFor(() => expect(screen.getByRole('region', { name: 'Говерла' })).toHaveFocus());
});

it('blurs suspicious frames until the moderator opens them', async () => {
  const model = {
    label: 'frame',
    analyzer: 'nsfw',
    category: 'nsfw',
    explanation: '',
    speech: null,
  };
  const calls = queueServer([
    [
      {
        ...videoItem,
        findings: [
          { ...model, confidence: 0.55 },
          { ...model, confidence: 0.71 },
        ],
      },
    ],
  ]);
  const { actions } = openPage('/moderation');
  const card = within(await details('Говерла'));
  const frame = card.getByRole('button', { name: 'Відкрити кадр 1' });
  await actions.click(frame);
  expect(screen.queryByRole('dialog')).not.toBeInTheDocument();

  await actions.click(card.getByRole('button', { name: 'Показати кадри' }));
  await actions.click(frame);
  await actions.click(screen.getByRole('button', { name: 'Наступний кадр' }));
  expect(screen.getByRole('img', { name: 'Кадр 2' })).toHaveAttribute('src', 'http://s3/2');
  await actions.click(screen.getByRole('button', { name: 'Наступний кадр' }));
  expect(screen.getByRole('img', { name: 'Кадр 1' })).toBeVisible();

  // The worst frame counts. The thresholds of the test server do not load.
  expect(card.getByText('Кадри: Відверте зображення')).toBeVisible();
  expect(card.getByText('71%')).toBeVisible();
  expect(calls.some(({ key }) => key === 'GET /moderation/thresholds')).toBe(true);
});

it('shows the frames at once when nobody suspects them', async () => {
  queueServer([[videoItem]]);
  openPage('/moderation');
  await details('Говерла');
  expect(screen.queryByRole('button', { name: 'Показати кадри' })).not.toBeInTheDocument();
});

it('opens an item by its address and goes back to the list', async () => {
  queueServer([[videoItem, commentItem]]);
  const { actions, location } = openPage('/moderation?item=k2');
  await details('Коментар');
  await actions.click(screen.getByRole('link', { name: 'До черги' }));
  expect(location()).toBe('/moderation');
  await waitFor(() => expect(screen.getByRole('link', { name: /Купуйте тут/ })).toHaveFocus());
});

it.each([
  ['stop word', 'Грай у КАЗИНО!', 'contains the stop word "казино"', ['КАЗИНО']],
  [
    'Latin letters and repeats',
    'ka3 kaзzz кaaaзинo',
    'contains the stop word "казино"',
    ['кaaaзинo'],
  ],
  ['another form of the word', 'казиношний', 'contains the stop word "казино"', []],
  ['accents and apostrophes', 'п’я́ний тут', 'contains the stop word "пʼяний"', ['п’я́ний']],
  ['phrase', 'це ставки, на спорт', 'contains the stop word "ставки на"', ['ставки, на']],
  ['digits', '100 10', 'contains the stop word "10"', ['10']],
  ['links', 'a.com і www.b.ua/x, c', '2 links, the limit is 0', ['a.com', 'www.b.ua/x']],
  ['length', '😀😀абв', '5 characters, the limit is 3', ['бв']],
  ['nothing', 'текст', '', []],
])('marks what a rule has found: %s', (_, text, explanation, marked) => {
  const finding = {
    label: 'title',
    analyzer: 'rules',
    category: 'x',
    confidence: 1,
    explanation,
    speech: null,
  };
  const pieces = markFindings(text, [finding]);
  expect(pieces.map((piece) => piece.text).join('')).toBe(text);
  expect(pieces.filter((piece) => piece.isMarked).map((piece) => piece.text)).toEqual(marked);
});

it('shows the found place of a long text apart', () => {
  const finding = {
    label: 'description',
    analyzer: 'rules',
    category: 'stop_word',
    confidence: 1,
    explanation: 'contains the stop word "казино"',
    speech: null,
  };
  const excerpt = (text: string) =>
    excerptOf(markFindings(text, [finding]))
      ?.map((piece) => piece.text)
      .join('');
  const long = 'гори '.repeat(100);
  expect(excerpt(`${long}казино ${long}`)).toMatch(/^….{60}казино.{60}…$/);
  expect(excerpt(`казино ${long}`)).toMatch(/^казино.{60}…$/);
  expect(excerpt('Наше казино')).toBeUndefined();
  expect(excerpt(long)).toBeUndefined();
});

it('shows the text, the answers and the images of a post', async () => {
  const postItem: QueueItem = {
    ...videoItem,
    contentType: 'post',
    contentId: 'p1',
    postId: 'p1',
    videoId: null,
    texts: [
      { label: 'post', text: 'Куди їдемо?' },
      { label: 'option', text: 'Гори' },
    ],
    findings: [
      {
        label: 'image',
        analyzer: 'nsfw',
        category: 'nsfw',
        confidence: 0.7,
        explanation: '',
        speech: null,
      },
    ],
  };
  mockServer({
    'GET /me': { status: 200, body: moderator },
    'GET /moderation/queue': {
      status: 200,
      body: { items: [postItem], nextCursor: null, hasDetails: true },
    },
    'GET /moderation/stats': { status: 500 },
    'GET /moderation/thresholds': { status: 200, body: [] },
  });
  openPage('/moderation');
  const details = within(await screen.findByRole('region', { name: 'Допис' }));
  expect(details.getByRole('link', { name: 'Допис' })).toHaveAttribute('href', '/posts/p1');
  expect(details.getByText('Куди їдемо?')).toBeVisible();
  expect(details.getByText('Варіант відповіді')).toBeVisible();
  // The model is not sure about the image, so it is blurred first.
  expect(details.getByRole('button', { name: /^Показати/ })).toBeVisible();
  expect(details.getAllByRole('button', { name: /^Відкрити/ })).toHaveLength(2);
});
