import { expect, test } from '@playwright/test';
import { makeVideo } from '../stack.ts';
import { expectStatus, signUp, signUpAuthor, upload } from './site.ts';

test('the models let a good video through and stop an insult', async ({ browser }) => {
  // Ordinary words only: the model takes an invented one for an insult.
  const title = 'Прогулянка осіннім лісом';
  const { page: author } = await signUpAuthor(browser, 'Канал про природу');
  await upload(author, makeVideo(6), title, 'ліс');
  await (
    await expectStatus(author, title, 'Опубліковано')
  )
    .getByRole('link', { name: title })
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
