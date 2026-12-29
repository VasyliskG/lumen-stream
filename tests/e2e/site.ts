import { expect, type Browser, type Page } from '@playwright/test';
import { openLetter } from './mailbox.ts';
import { giveRole, newAddress } from '../stack.ts';

export const password = 'only for the test stack';

export type Person = { page: Page; email: string };

/** Opens a browser of a new person and creates the account through the page. */
export async function signUp(browser: Browser, name: string): Promise<Person> {
  const context = await browser.newContext({
    extraHTTPHeaders: { 'X-Forwarded-For': newAddress() },
  });
  const page = await context.newPage();
  const email = `${crypto.randomUUID()}@example.com`;
  await page.goto('/register');
  await page.getByLabel('Ім’я').fill(name);
  await page.getByLabel('Електронна пошта').fill(email);
  await page.getByLabel('Пароль', { exact: true }).fill(password);
  await page.getByRole('button', { name: 'Створити акаунт' }).click();
  await page.getByRole('link', { name: 'Пропустити' }).click();
  await expect(page.getByRole('heading', { name: 'Рекомендації' })).toBeVisible();
  // Only a stack with a mailbox asks for it.
  const me = (await (await page.request.get('/api/v1/me')).json()) as { mustConfirmEmail: boolean };
  if (me.mustConfirmEmail) {
    await openLetter(page, email, 'Confirm your email');
    await page.getByRole('button', { name: 'Підтвердити пошту' }).click();
    await expect(page.getByRole('heading', { name: 'Пошту підтверджено' })).toBeVisible();
    await page.getByRole('link', { name: 'На головну', exact: true }).click();
    await expect(page.getByRole('heading', { name: 'Рекомендації' })).toBeVisible();
  }
  return { page, email };
}

export async function signUpAuthor(browser: Browser, channel: string): Promise<Person> {
  const author = await signUp(browser, 'Автор');
  const { page } = author;
  await page.goto('/studio');
  await page.getByLabel('Назва каналу').fill(channel);
  await page.getByLabel('Адреса каналу').fill(`t-${crypto.randomUUID().slice(0, 8)}`);
  await page.getByRole('button', { name: 'Створити канал' }).click();
  await expect(page.getByRole('heading', { name: 'Мої відео' })).toBeVisible();
  return author;
}

export async function signUpModerator(browser: Browser): Promise<Person> {
  const moderator = await signUp(browser, 'Модератор');
  giveRole(moderator.email, 'moderator');
  return moderator;
}

export async function upload(page: Page, file: Buffer, title: string, tag: string) {
  await page.goto('/studio/new');
  await page
    .getByLabel('Файл', { exact: true })
    .setInputFiles({ name: 'video.mp4', mimeType: 'video/mp4', buffer: file });
  await page.getByLabel('Назва').fill(title);
  await page.getByLabel('Категорія').selectOption({ index: 1 });
  await page.getByLabel('Теги').fill(tag);
  await page.getByRole('checkbox').check();
  await page.getByRole('button', { name: 'Надіслати на обробку' }).click();
  await expect(page.getByRole('heading', { name: 'Мої відео' })).toBeVisible();
}

/** Waits on the page of the studio, which learns the new status by itself. */
export async function expectStatus(page: Page, title: string, status: string) {
  const row = page.getByRole('listitem').filter({ hasText: title });
  await expect(row.getByText(status, { exact: true })).toBeVisible({ timeout: 180_000 });
  return row;
}

export async function search(page: Page, text: string) {
  await page.getByRole('searchbox', { name: 'Пошук відео' }).fill(text);
  await page.getByRole('button', { name: 'Знайти' }).click();
  await expect(page.getByRole('heading', { name: `Пошук: ${text}` })).toBeVisible();
}

/** Makes texts with the word go to a moderator or be rejected. */
export async function addStopWord(page: Page, value: string, action: 'review' | 'reject') {
  const answer = await page.request.post('/api/v1/moderation/rules', {
    data: { kind: 'stop_word', value, action, isEnabled: true },
  });
  expect(answer.ok(), await answer.text()).toBe(true);
}
