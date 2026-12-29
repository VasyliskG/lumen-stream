import { expect, test } from '@playwright/test';
import { makeVideo } from '../stack.ts';
import {
  addStopWord,
  expectStatus,
  signUp,
  signUpAuthor,
  signUpModerator,
  upload,
} from './site.ts';

test('the models let a good video through and stop an insult', async ({ browser }) => {
  // Ordinary words only: the model takes an invented one for an insult.
  const title = 'Прогулянка осіннім лісом';
  const { page: author } = await signUpAuthor(browser, 'Канал про природу');
  await upload(author, makeVideo(6), title, 'ліс');
  await (
    await expectStatus(author, title, 'Опубліковано')
  )
    .getByRole('link', { name: title, exact: true })
    .click();

  const { page: viewer } = await signUp(browser, 'Глядач');
  const address = await author.getByRole('link', { name: 'Дивитися' }).getAttribute('href');
  await viewer.goto(address ?? '');

  async function comment(text: string) {
    await viewer.getByLabel('Ваш коментар').fill(text);
    await viewer.getByRole('button', { name: 'Коментувати' }).click();
    return viewer.getByRole('listitem').filter({ hasText: text });
  }
  const insult = await comment('Ти тупий ідіот, закрий свій брудний рот');
  // The confidence of the model decides between the two, and no rule helps it here.
  await expect(insult.getByText(/^(Відхилено|На перевірці)$/)).toBeVisible();

  const kind = await comment('Дуже гарне відео, дякую автору');
  await expect(kind.getByText('На перевірці')).toBeHidden();
  await expect(kind.getByText('Відхилено')).toBeHidden();
});

test('a forbidden word in the sound calls a moderator and never rejects the video', async ({
  browser,
}) => {
  const { page: moderator } = await signUpModerator(browser);
  // The recording says "ask not what your country can do for you".
  await addStopWord(moderator, 'country', 'reject');

  const { page: author } = await signUpAuthor(browser, 'Канал про історію');
  const title = 'Відома промова';
  await upload(author, makeVideo(8, '640x360', true), title, 'історія');
  await expectStatus(author, title, 'Перевіряє модератор');

  await moderator.goto('/moderation');
  await moderator.getByRole('link', { name: title }).first().click();
  const heard = moderator
    .getByRole('region', { name: title })
    .getByRole('list', { name: 'Сказано у відео' });
  await expect(heard).toContainText('заборонене слово «country»');
  await heard.getByRole('link').first().click();
  await expect(moderator).toHaveURL(/\/videos\/[^?]+\?t=\d+$/);
  await expect(moderator.getByRole('heading', { name: title })).toBeVisible();
});
