import { writeFileSync } from 'node:fs';
import { expect, test as setup, type BrowserContext, type Page } from '@playwright/test';
import { giveRole, makeVideo, newWord } from '../stack.ts';
import { addStopWord, expectStatus, signUpAuthor, upload } from '../e2e/site.ts';

export type Pages = {
  /** Has all the roles, so one account opens every page. */
  state: Awaited<ReturnType<BrowserContext['storageState']>>;
  guest: string[];
  user: string[];
};

/** Fills the site so that no page is empty and saves the addresses of all pages. */
setup('the site has something on every page', async ({ browser }) => {
  const { page, email } = await signUpAuthor(browser, 'Канал для перевірки сторінок');
  giveRole(email, 'moderator');
  giveRole(email, 'admin');
  const [title, word] = [newWord(), newWord()];
  await upload(page, makeVideo(6), title, newWord());
  const row = await expectStatus(page, title, 'Опубліковано');
  const link = await row.getByRole('link', { name: 'Дивитися' }).getAttribute('href');
  const videoId = link?.split('/').at(-1) ?? '';
  const short = newWord();
  await upload(page, makeVideo(6, '360x640'), short, newWord());
  const shortRow = await expectStatus(page, short, 'Опубліковано');
  const shortPage = await shortRow.getByRole('link', { name: 'Дивитися' }).getAttribute('href');
  if (!shortPage?.startsWith('/shorts/')) throw new Error(`Not a short video: ${shortPage}`);
  const { channel } = await call<{ channel: { id: string } }>(page, 'get', `/videos/${videoId}`);

  const playlist = await call<{ id: string }>(page, 'post', '/playlists', {
    title: newWord(),
    isPublic: false,
  });
  await call(page, 'put', `/playlists/${playlist.id}/videos/${videoId}`);
  // Nobody can follow the own channel.
  const other = await signUpAuthor(browser, 'Інший канал');
  const { channelId } = await call<{ channelId: string }>(other.page, 'get', '/me');
  await other.page.context().close();
  await call(page, 'put', `/channels/${channelId}/subscription`);
  await call(page, 'post', '/studio/videos', {
    title: 'Чернетка без файлу',
    description: '',
    categoryId: 1,
    tags: [],
  });
  // One comment stays on the page of the video, the other one waits for a moderator.
  await addStopWord(page, word, 'review');
  await call(page, 'post', `/videos/${videoId}/comments`, { body: 'Гарне відео' });
  await call(page, 'post', `/videos/${videoId}/comments`, { body: `Слово ${word}` });
  await page.goto(`/videos/${videoId}`);
  await page.getByRole('button', { name: 'Пуск' }).first().click();
  await expect
    .poll(async () => (await call<{ items: unknown[] }>(page, 'get', '/history')).items.length, {
      timeout: 60_000,
    })
    .toBeGreaterThan(0);
  await expect
    .poll(
      async () => (await call<{ items: unknown[] }>(page, 'get', '/moderation/queue')).items.length,
      { timeout: 60_000 },
    )
    .toBeGreaterThan(0);
  const [client] = await call<{ id: string }[]>(page, 'get', '/admin/moderation-clients');

  const state = await page.context().storageState();
  await page.context().close();
  const pages: Pages = {
    state,
    guest: [
      '/',
      '/login',
      '/register',
      '/forgot-password',
      '/reset-password#key',
      '/confirm-email#key',
      '/videos',
      `/videos/${videoId}`,
      shortPage,
      '/no-such-page',
    ],
    user: [
      '/',
      '/welcome',
      '/videos?q=відео',
      `/videos/${videoId}`,
      `/channels/${channel.id}`,
      `/channels/${channel.id}/shorts`,
      shortPage,
      '/subscriptions',
      '/history',
      '/playlists',
      `/playlists/${playlist.id}`,
      '/notifications',
      '/settings',
      '/studio',
      '/studio/new',
      `/studio/videos/${videoId}`,
      `/studio/videos/${videoId}/stats`,
      '/studio/stats',
      '/studio/channel',
      '/moderation',
      '/moderation/rules',
      '/admin/users',
      '/admin/categories',
      '/admin/clients',
      `/admin/clients/${client?.id}`,
      '/admin/audit',
    ],
  };
  writeFileSync('test-results/pages.json', JSON.stringify(pages));
});

async function call<T>(page: Page, method: 'get' | 'post' | 'put', path: string, data?: object) {
  const answer = await page.request[method](`/api/v1${path}`, { data });
  expect(answer.ok(), `${method} ${path}: ${answer.status()}`).toBe(true);
  return (answer.status() === 204 ? undefined : await answer.json()) as T;
}
