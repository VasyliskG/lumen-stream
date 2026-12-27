import { screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { mockServer, openPage, user } from '../test/app.tsx';
import { count as countEn, format as formatEn } from './en/format.ts';
import { messages as en } from './en/index.ts';
import { loadLanguage, preferredLanguage } from './languages.ts';
import { format as formatUk } from './uk/format.ts';
import { messages as uk } from './uk/index.ts';

beforeEach(() => {
  vi.spyOn(window, 'scrollTo').mockImplementation(() => undefined);
});

afterEach(() => {
  localStorage.clear();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

describe('preferredLanguage', () => {
  it.each([
    [['en-US', 'uk'], 'en'],
    [['uk-UA', 'en'], 'uk'],
    [['de-DE', 'EN-gb', 'uk'], 'en'],
    [['pl', 'de'], 'uk'],
    [[], 'uk'],
  ])('with the browser languages %j is %s', (languages, want) => {
    vi.spyOn(navigator, 'languages', 'get').mockReturnValue(languages);
    expect(preferredLanguage()).toBe(want);
  });

  it('puts the saved choice first and ignores an unknown one', () => {
    vi.spyOn(navigator, 'languages', 'get').mockReturnValue(['en']);
    localStorage.setItem('language', 'uk');
    expect(preferredLanguage()).toBe('uk');
    localStorage.setItem('language', 'toString');
    expect(preferredLanguage()).toBe('en');
  });

  it('works when the browser forbids the storage', () => {
    vi.spyOn(navigator, 'languages', 'get').mockReturnValue(['en']);
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new DOMException('denied', 'SecurityError');
    });
    expect(preferredLanguage()).toBe('en');
  });
});

describe('forms of words', () => {
  it.each([
    [1, '1 хвилину'],
    [2, '2 хвилини'],
    [5, '5 хвилин'],
    [11, '11 хвилин'],
    [12, '12 хвилин'],
    [21, '21 хвилину'],
    [22, '22 хвилини'],
    [111, '111 хвилин'],
  ])('%d in Ukrainian', (n, want) => {
    expect(uk.common.tooManyAttempts(n)).toBe(`Забагато спроб. Спробуйте через ${want}.`);
  });

  it.each([
    [0, '0 views'],
    [1, '1 view'],
    [2, '2 views'],
    [21, '21 views'],
    [1234, '1,234 views'],
  ])('%d in English', (n, want) => {
    expect(countEn(n, { one: 'view', other: 'views' })).toBe(want);
  });
});

it('formats dates and numbers for the language', () => {
  const texts = (format: typeof formatUk) =>
    [
      format.date('2026-12-24T12:00:00Z'),
      format.number(1234.5),
      format.percent(0.874),
      format.megabytes(1.5 * (1 << 20)),
      format.duration(3_605_000),
    ].map((text) => text.replace(/\s/g, ' '));
  expect(texts(formatUk)).toEqual(['24 груд. 2026 р.', '1 234,5', '87%', '1,5 МБ', '1:00:05']);
  expect(texts(formatEn)).toEqual(['Dec 24, 2026', '1,234.5', '87%', '1.5 MB', '1:00:05']);
});

it.each([
  [0, '1 хвилину тому', '1 minute ago'],
  [59, '59 хвилин тому', '59 minutes ago'],
  [60, '1 годину тому', '1 hour ago'],
  [3 * 1440, '3 дні тому', '3 days ago'],
  [13 * 1440, '1 тиждень тому', '1 week ago'],
  [60 * 1440, '2 місяці тому', '2 months ago'],
  [800 * 1440, '2 роки тому', '2 years ago'],
  // The clock of the user may be behind the server.
  [-5, '1 хвилину тому', '1 minute ago'],
])('tells how long ago %d minutes were', (minutes, inUkrainian, inEnglish) => {
  const iso = new Date(Date.now() - minutes * 60_000).toISOString();
  expect([formatUk.ago(iso), formatEn.ago(iso)]).toEqual([inUkrainian, inEnglish]);
});

/** TypeScript does not notice a translation that forgets a value of the text. */
it('uses the same values in both languages', () => {
  function values(messages: object, path = ''): [string, number][] {
    return Object.entries(messages).flatMap(([key, message]: [string, unknown]) => {
      if (typeof message === 'function') return [[path + key, message.length]];
      return typeof message === 'object' && message ? values(message, `${path}${key}.`) : [];
    });
  }
  expect(values(en)).toEqual(values(uk));
});

it('loads every language', async () => {
  expect(await loadLanguage('en')).toEqual({ language: 'en', messages: en });
  expect(await loadLanguage('uk')).toEqual({ language: 'uk', messages: uk });
});

describe('the button in the header', () => {
  it('translates the page of a guest and keeps the form', async () => {
    mockServer({});
    const { actions } = openPage('/register');
    const email = await screen.findByLabelText('Електронна пошта');
    await actions.type(email, 'olena@example.com');
    await actions.type(screen.getByLabelText('Пароль'), 'short');
    await actions.click(screen.getByRole('button', { name: 'Створити акаунт' }));
    expect(screen.getByText(/Пароль закороткий/)).toBeVisible();
    expect(document.documentElement.lang).toBe('uk');

    const button = screen.getByRole('button', { name: 'EN, English', hidden: true });
    await actions.click(button);

    expect(await screen.findByRole('heading', { name: 'New account' })).toBeVisible();
    expect(document.documentElement.lang).toBe('en');
    expect(document.title).toBe('New account — lumen-stream');
    // The same elements, so nothing that was typed in is lost.
    expect(screen.getByLabelText('Email')).toBe(email);
    expect(email).toHaveValue('olena@example.com');
    expect(screen.getByLabelText('Password')).toHaveValue('short');
    expect(screen.getByText(/The password is too short: use at least 10/)).toBeVisible();
    expect(screen.getByRole('main').textContent).not.toMatch(/\p{Script=Cyrillic}/u);
    expect(localStorage.getItem('language')).toBe('en');

    const back = screen.getByRole('button', { name: 'УК, Українська', hidden: true });
    expect(back).toBe(button); // so it does not lose the focus
    await actions.click(back);
    expect(await screen.findByRole('heading', { name: 'Новий акаунт' })).toBeVisible();
    expect(localStorage.getItem('language')).toBe('uk');
  });

  it('works when the choice cannot be saved', async () => {
    mockServer({});
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new DOMException('denied', 'SecurityError');
    });
    const { actions } = openPage('/login');
    await actions.click(await screen.findByRole('button', { name: 'EN, English', hidden: true }));
    expect(await screen.findByRole('heading', { name: 'Sign in' })).toBeVisible();
  });
});

it('does not show the English text of the server in any language', async () => {
  mockServer({
    'POST /auth/login': { status: 400, body: { error: 'raw server text' } },
  });
  const { actions } = openPage('/login', 'en');
  await actions.type(await screen.findByLabelText('Email'), user.email);
  await actions.type(screen.getByLabelText('Password'), 'long enough password');
  await actions.click(screen.getByRole('button', { name: 'Sign in' }));
  expect(await screen.findByRole('alert')).toHaveTextContent(en.common.actionFailed);
});
