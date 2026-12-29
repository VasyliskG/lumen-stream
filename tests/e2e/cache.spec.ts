import { expect, test, type Page } from '@playwright/test';
import { makeVideo, newWord } from '../stack.ts';
import { expectStatus, signUp, signUpAuthor, upload } from './site.ts';

/** Thumbnails of the page that are loaded, with the bytes that came from the network. */
async function thumbnails(page: Page): Promise<Map<string, number>> {
  await page.goto('/');
  await expect(async () => {
    const loaded = await page
      .locator('img[src*="/thumbnails/"]')
      .evaluateAll((all) => all.length > 0 && all.every((i) => (i as HTMLImageElement).complete));
    expect(loaded).toBe(true);
  }).toPass();
  const entries = await page.evaluate(() =>
    performance
      .getEntriesByType('resource')
      .filter((entry) => entry.name.includes('/thumbnails/'))
      .map((entry) => [entry.name, (entry as PerformanceResourceTiming).transferSize] as const),
  );
  return new Map(entries);
}

test('the main page does not load thumbnails again', async ({ browser }) => {
  const topic = newWord();
  const title = `Відео для кешу ${topic}`;
  const { page: author } = await signUpAuthor(browser, `Канал ${topic}`);
  await upload(author, makeVideo(2), title, topic);
  await expectStatus(author, title, 'Опубліковано');

  const { page: viewer } = await signUp(browser, 'Глядач');
  // The API reads the list of videos once a minute, and new ones appear after that.
  await expect(async () => {
    await viewer.goto('/');
    await expect(viewer.locator('img[src*="/thumbnails/"]').first()).toBeVisible({ timeout: 3_000 });
  }).toPass({ timeout: 90_000 });

  const first = await thumbnails(viewer);
  const second = await thumbnails(viewer);
  // The link of a file changes once an hour, and this can happen between the visits.
  const repeated = [...second].filter(([link]) => first.has(link));
  expect(repeated.length).toBeGreaterThan(0);
  expect(repeated.filter(([, bytes]) => bytes > 0)).toEqual([]);

  // Another person gets the same link, so the gateway does not ask home again.
  const { page: other } = await signUp(browser, 'Інший глядач');
  const [link = ''] = [...(await thumbnails(other)).keys()].filter((l) => second.has(l));
  expect(link).not.toBe('');
  const answer = await other.request.get(link);
  expect(answer.headers()['cache-control']).toMatch(/^public, (max-age=\d+, )?immutable$/);
  expect(answer.headers()['x-cache']).toBe(process.env.EDGE ? 'HIT' : undefined);
});
