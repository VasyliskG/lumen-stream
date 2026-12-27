import { expect, test } from '@playwright/test';
import { makeVideo, newWord } from '../stack.ts';
import {
  addStopWord,
  expectStatus,
  search,
  signUp,
  signUpAuthor,
  signUpModerator,
  upload,
} from './site.ts';

test('a video with a violation in the title is rejected and the author sees why', async ({
  browser,
}) => {
  const forbidden = newWord();
  const { page: moderator } = await signUpModerator(browser);
  await addStopWord(moderator, forbidden, 'reject');

  const { page: author } = await signUpAuthor(browser, 'Канал із порушенням');
  const title = `Відео ${forbidden}`;
  await upload(author, makeVideo(2), title, 'тест');
  const row = await expectStatus(author, title, 'Відхилено');
  await expect(row).toContainText('Назва порушує правила платформи.');

  const { page: viewer } = await signUp(browser, 'Глядач');
  await search(viewer, forbidden);
  await expect(viewer.getByText('Нічого не знайдено.')).toBeVisible();
});

test('a doubtful video appears on the site after the decision of a moderator', async ({
  browser,
}) => {
  const doubtful = newWord();
  const { page: moderator } = await signUpModerator(browser);
  await addStopWord(moderator, doubtful, 'review');

  const { page: author } = await signUpAuthor(browser, 'Канал для перевірки');
  const title = `Відео ${doubtful}`;
  await upload(author, makeVideo(2), title, 'тест');
  await expectStatus(author, title, 'Перевіряє модератор');

  const { page: viewer } = await signUp(browser, 'Глядач');
  await search(viewer, doubtful);
  await expect(viewer.getByText('Нічого не знайдено.')).toBeVisible();

  await moderator.goto('/moderation');
  await moderator.getByRole('link', { name: title }).first().click();
  const card = moderator.getByRole('region', { name: title });
  await expect(card).toContainText(`заборонене слово «${doubtful}»`);
  await card.getByRole('button', { name: `Опублікувати відео «${title}»` }).click();
  await expect(moderator.getByText(`Опубліковано: відео «${title}».`)).toBeVisible();

  await expectStatus(author, title, 'Опубліковано');
  await viewer.reload();
  await viewer.getByRole('link', { name: title }).click();
  await expect(viewer.getByRole('heading', { name: title })).toBeVisible();
});
