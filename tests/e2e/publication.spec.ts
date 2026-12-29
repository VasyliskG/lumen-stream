import { expect, test } from '@playwright/test';
import { makeVideo, newWord } from '../stack.ts';
import { expectStatus, search, signUp, signUpAuthor, upload } from './site.ts';

test('a viewer finds a new video, watches it, likes it and gets a similar one', async ({
  browser,
}) => {
  const topic = newWord();
  const watched = `Перше відео ${topic}`;
  const similar = `Друге відео ${topic}`;

  const { page: author } = await signUpAuthor(browser, `Канал ${topic}`);
  const file = makeVideo(6);
  await upload(author, file, watched, topic);
  await expectStatus(author, watched, 'Опубліковано');
  await upload(author, file, similar, topic);
  await expectStatus(author, similar, 'Опубліковано');

  const { page: viewer } = await signUp(browser, 'Глядач');
  await search(viewer, topic);
  await viewer.getByRole('link', { name: watched }).click();
  await expect(viewer.getByRole('heading', { name: watched })).toBeVisible();

  const player = viewer.locator('video');
  const finished = viewer.waitForResponse(
    (r) => r.url().endsWith('/watch-events') && r.request().postDataJSON().kind === 'finish',
  );
  await player.evaluate((video: HTMLVideoElement) => video.play());
  expect((await finished).ok()).toBe(true);
  expect(
    await player.evaluate(
      (video: HTMLVideoElement) => video.getVideoPlaybackQuality().totalVideoFrames,
    ),
  ).toBeGreaterThan(0);

  const liked = viewer.waitForResponse(
    (r) => r.url().endsWith('/like') && r.request().method() === 'PUT',
  );
  await viewer.getByRole('button', { name: 'Подобається · 0' }).click();
  expect((await liked).ok()).toBe(true);
  await expect(viewer.getByRole('button', { name: 'Подобається · 1' })).toHaveAttribute(
    'aria-pressed',
    'true',
  );

  await expect(
    viewer.getByRole('region', { name: 'Схожі відео' }).getByRole('link', { name: similar }),
  ).toBeVisible();

  // The API reads the list of videos once a minute, and new ones appear after that.
  await expect(async () => {
    await viewer.goto('/');
    const card = viewer.getByRole('listitem').filter({ hasText: similar });
    // The note names the video from the history; a guest would see "Нове відео".
    await expect(card.getByText(`Схоже на «${watched}»`)).toBeVisible({ timeout: 3_000 });
  }).toPass({ timeout: 90_000 });
  await expect(viewer.getByRole('link', { name: watched })).toHaveCount(0);
});
