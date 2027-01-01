import { screen, waitFor, within } from '@testing-library/react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { menuItem, mockServer, openPage, user } from '../test/app.tsx';

const nothing = { status: 200, body: { items: [], nextCursor: null } };
const server = { 'GET /feed': nothing, 'GET /categories': { status: 200, body: [] } };
const author = { ...user, channelId: 'c1' };
const root = document.documentElement;

beforeEach(() => vi.stubGlobal('scrollTo', vi.fn()));
afterEach(() => {
  localStorage.clear();
  delete root.dataset.theme;
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

/** Runs the script of the page again, as a reload does. */
async function reload() {
  delete root.dataset.theme;
  vi.resetModules();
  // @ts-expect-error A plain script without types.
  await import('../../public/theme.js');
}

it('keeps the chosen theme after a reload and forgets it for the one of the system', async () => {
  mockServer(server);
  const { actions } = openPage('/');
  const theme = (name: string) => screen.findByRole('radio', { name, hidden: true });
  expect(await theme('Як у системі')).toBeChecked();

  await actions.click(await theme('Темна'));
  expect(root).toHaveAttribute('data-theme', 'dark');
  await reload();
  expect(root).toHaveAttribute('data-theme', 'dark');

  await actions.click(await theme('Як у системі'));
  expect(root).not.toHaveAttribute('data-theme');
  await reload();
  expect(root).not.toHaveAttribute('data-theme');
});

it('ignores an unknown theme and a forbidden storage', async () => {
  localStorage.setItem('theme', 'pink');
  await reload();
  expect(root).not.toHaveAttribute('data-theme');
  vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
    throw new DOMException('denied', 'SecurityError');
  });
  await expect(reload()).resolves.toBeUndefined();
});

it('shows the sections, and those for work only to whom they belong', async () => {
  mockServer({ ...server, 'GET /me': { status: 200, body: { ...user, roles: ['moderator'] } } });
  openPage('/');
  const sections = within(await screen.findByRole('navigation', { name: 'Розділи сайту' }));
  expect(await sections.findByRole('link', { name: 'Модерація' })).toHaveAttribute(
    'href',
    '/moderation',
  );
  expect(sections.getAllByRole('link').map((link) => link.textContent)).toEqual([
    'Головна',
    'Короткі',
    'Каталог',
    'Підписки',
    'Спільнота',
    'Історія',
    'Плейлисти',
    'Студія',
    'Модерація',
  ]);
  expect(sections.getByRole('link', { name: 'Головна' })).toHaveAttribute('aria-current', 'page');
  // Without a channel there is nowhere to add a video.
  expect(screen.queryByRole('link', { name: 'Додати відео' })).not.toBeInTheDocument();
});

it('remembers that the sections are folded', async () => {
  mockServer(server);
  const { actions } = openPage('/');
  const button = await screen.findByRole('button', { name: 'Згорнути' });
  expect(button).toHaveAttribute('aria-expanded', 'true');
  await actions.click(button);
  expect(button).toHaveAttribute('aria-expanded', 'false');
  expect(localStorage.getItem('navigation')).toBe('folded');
});

it('tells an author without recommendations what to do', async () => {
  mockServer({ ...server, 'GET /me': { status: 200, body: author } });
  openPage('/');
  expect(await screen.findByText(/Тут з’являються відео інших авторів/)).toBeVisible();
  const main = within(screen.getByRole('main'));
  expect(main.getByRole('link', { name: 'Додати відео' })).toHaveAttribute('href', '/studio/new');
  expect(main.getByRole('link', { name: 'Мій канал' })).toHaveAttribute('href', '/channels/c1');
});

it('shows a guest after signing out', async () => {
  mockServer({
    ...server,
    'GET /me': { status: 200, body: author },
    'POST /auth/logout': { status: 204 },
  });
  const { actions } = openPage('/');
  await actions.click(await menuItem('button', 'Вийти'));
  expect(await screen.findByRole('link', { name: 'Увійти' })).toBeVisible();
  // The navigation follows the account only with the change of the page.
  await waitFor(() =>
    expect(screen.queryByRole('link', { name: 'Студія', hidden: true })).not.toBeInTheDocument(),
  );
});

it('says that signing out has failed, until the message is closed', async () => {
  mockServer({
    ...server,
    'GET /me': { status: 200, body: author },
    'POST /auth/logout': { status: 500 },
  });
  const { actions } = openPage('/');
  await actions.click(await menuItem('button', 'Вийти'));
  expect(await screen.findByText(/Сервер тимчасово не працює/)).toBeVisible();
  await actions.click(screen.getByRole('button', { name: 'Закрити' }));
  await waitFor(() =>
    expect(screen.queryByText(/Сервер тимчасово не працює/)).not.toBeInTheDocument(),
  );
});
