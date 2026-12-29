import { expect, test, type Page } from '@playwright/test';
import { newAddress } from '../stack.ts';
import { openLetter, readLetter } from './mailbox.ts';
import { password, signUp } from './site.ts';

async function signIn(page: Page, email: string, word: string) {
  await page.goto('/login');
  await page.getByLabel('Електронна пошта').fill(email);
  await page.getByLabel('Пароль', { exact: true }).fill(word);
  await page.getByRole('button', { name: 'Увійти' }).click();
}

test('a forgotten password is replaced through the mailbox and ends all sessions', async ({
  browser,
}) => {
  const { page: old, email } = await signUp(browser, 'Забудько');
  const context = await browser.newContext({
    extraHTTPHeaders: { 'X-Forwarded-For': newAddress() },
  });
  const page = await context.newPage();
  await page.goto('/login');
  await page.getByRole('link', { name: 'Забули пароль?' }).click();
  await expect(page.getByRole('heading', { name: 'Скидання пароля' })).toBeVisible();
  await page.getByLabel('Електронна пошта').fill(email);
  await page.getByRole('button', { name: 'Надіслати посилання' }).click();
  await expect(page.getByRole('heading', { name: 'Перевірте пошту' })).toBeVisible();

  await openLetter(page, email, 'Reset your password');
  // The key must not stay in the address.
  await expect(page).toHaveURL('/reset-password');
  await page.getByLabel('Новий пароль').fill('password123');
  await page.getByRole('button', { name: 'Зберегти пароль' }).click();
  await expect(page.getByText('Цей пароль надто поширений')).toBeVisible();
  const changed = 'another one for the test stack';
  await page.getByLabel('Новий пароль').fill(changed);
  await page.getByRole('button', { name: 'Зберегти пароль' }).click();
  await expect(page.getByRole('heading', { name: 'Пароль змінено' })).toBeVisible();
  await readLetter(email, 'Your password was changed');

  // The browser where the account was created is signed out.
  await old.goto('/settings');
  await expect(old.getByRole('heading', { name: 'Вхід' })).toBeVisible();
  await signIn(old, email, password);
  await expect(old.getByText('Неправильна пошта або пароль.')).toBeVisible();

  await signIn(page, email, changed);
  await expect(page.getByRole('heading', { name: 'Рекомендації' })).toBeVisible();
  await signIn(old, email, changed);
  await expect(old.getByRole('heading', { name: 'Рекомендації' })).toBeVisible();
  await readLetter(email, 'Sign-in from a new device');

  // The owner ends the other session.
  await page.goto('/settings');
  await page.getByRole('button', { name: 'Завершити сеанс: Chrome, Windows' }).click();
  await expect(page.getByText('Сеанс завершено.')).toBeVisible();
  await old.goto('/settings');
  await expect(old.getByRole('heading', { name: 'Вхід' })).toBeVisible();
});
