import { expect, test, type Page } from '@playwright/test';
import { makeVideo, newWord } from '../stack.ts';
import { expectStatus, signUp, signUpAuthor, upload } from './site.ts';

/** The video on the screen, when it really plays. */
async function playing(page: Page): Promise<string> {
  const title = page.locator('.short:not([inert]) .short-text h2');
  await expect(title).toBeVisible();
  const name = (await title.textContent()) ?? '';
  const video = page.locator(`video[aria-label="${name}"]`);
  await expect
    .poll(() => video.evaluate((v: HTMLVideoElement) => !v.paused && v.currentTime > 0))
    .toBe(true);
  // It stands exactly in its place, not between two videos.
  await expect
    .poll(() =>
      page.locator('.shorts-scroll').evaluate((box) => box.scrollTop % box.clientHeight),
    )
    .toBe(0);
  return name;
}

test('a viewer goes through short videos, likes one, comments and goes back', async ({
  browser,
}) => {
  const topic = newWord();
  const titles = [1, 2, 3, 4].map((n) => `Коротке ${n} ${topic}`);
  const { page: author } = await signUpAuthor(browser, `Канал ${topic}`);
  const file = makeVideo(6, '360x640');
  for (const title of titles) await upload(author, file, title, topic);
  for (const title of titles) {
    const row = await expectStatus(author, title, 'Опубліковано');
    await expect(row.getByText('Коротке', { exact: true })).toBeVisible();
  }

  const { page } = await signUp(browser, 'Глядач');
  // The API reads the list of videos once a minute.
  await expect
    .poll(
      async () => {
        const answer = await page.request.get('/api/v1/shorts');
        return ((await answer.json()) as { items: unknown[] }).items.length;
      },
      { timeout: 90_000, intervals: [2_000] },
    )
    .toBeGreaterThanOrEqual(titles.length);

  const sections = page.getByRole('navigation', { name: 'Розділи сайту' });
  await sections.getByRole('link', { name: 'Історія' }).click();
  await sections.getByRole('link', { name: 'Короткі' }).click();
  const seen = [await playing(page)];
  const addresses = [page.url()];

  const skipped = page.waitForResponse(
    (r) => r.url().endsWith('/watch-events') && r.request().postDataJSON().kind === 'skip',
  );
  for (const next of [
    () => page.keyboard.press('ArrowDown'),
    () => page.getByRole('button', { name: 'Наступне відео' }).click(),
    async () => {
      await page.locator('.shorts-scroll').hover();
      await page.mouse.wheel(0, 120);
    },
  ]) {
    await next();
    await expect(page).not.toHaveURL(addresses.at(-1) ?? '');
    seen.push(await playing(page));
    addresses.push(page.url());
  }
  expect(new Set(seen).size).toBe(4);
  expect(new Set(addresses).size).toBe(4);
  expect((await skipped).ok()).toBe(true);
  await expect(page.locator('video')).toHaveCount(3);

  const liked = page.waitForResponse(
    (r) => r.url().endsWith('/like') && r.request().method() === 'PUT',
  );
  const shown = page.locator('.short:not([inert])');
  const like = shown.getByRole('button', { name: /^Подобається/ });
  const likes = Number(await like.textContent());
  await like.click();
  expect((await liked).ok()).toBe(true);
  await expect(like).toHaveAttribute('aria-pressed', 'true');
  await expect(like).toHaveText(String(likes + 1));

  const opener = shown.getByRole('button', { name: /^Коментарі/ });
  const comments = Number(await opener.textContent());
  await opener.click();
  // The letter turns the sound on and off, but not in a text.
  await page.getByLabel('Ваш коментар').pressSequentially('Гарно, m');
  await page.getByRole('button', { name: 'Коментувати' }).click();
  await expect(page.getByRole('listitem').getByText('Гарно, m')).toBeVisible();
  await expect(opener).toHaveText(String(comments + 1));
  expect(await playing(page)).toBe(seen.at(-1));

  await page.goBack();
  await expect(page).toHaveURL('/history');
});
