import { en } from './en.ts';
import { messagesFor } from './messages.ts';
import { uk } from './uk.ts';

const phone = (...codes: (string | null)[]) => codes.map((languageCode) => ({ languageCode }));

test('takes the first known language of the phone, otherwise Ukrainian', () => {
  expect(messagesFor(phone('en', 'uk'))).toBe(en);
  expect(messagesFor(phone('pl', 'en'))).toBe(en);
  expect(messagesFor(phone('pl', null))).toBe(uk);
  expect(messagesFor([])).toBe(uk);
});

test('the texts of the site work here', () => {
  expect(uk.common.views(3)).toBe('3 перегляди');
  expect(en.common.views(1)).toBe('1 view');
});
