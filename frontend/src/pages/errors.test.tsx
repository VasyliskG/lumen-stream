import { render, screen, waitFor } from '@testing-library/react';
import { createMemoryRouter, RouterProvider } from 'react-router';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { LanguageProvider } from '../i18n/LanguageProvider.tsx';
import { messages as uk } from '../i18n/uk/index.ts';
import { ErrorPage } from './ErrorPage.tsx';
import { lazyPage } from './lazyPage.ts';

const reload = vi.fn();
const heading = 'Сторінка не відкрилася';

/** Opens a page whose code is (not) on the server. */
function open(load: () => Promise<{ Page: () => string }>) {
  const router = createMemoryRouter([
    { path: '/', lazy: lazyPage(load, 'Page'), errorElement: <ErrorPage />, HydrateFallback: null },
  ]);
  render(
    <LanguageProvider initial={{ language: 'uk', messages: uk }}>
      <RouterProvider router={router} />
    </LanguageProvider>,
  );
}
const missing = () => Promise.reject(new TypeError('Failed to fetch dynamically imported module'));

beforeEach(() => {
  sessionStorage.clear();
  reload.mockClear();
  vi.spyOn(console, 'error').mockImplementation(() => {});
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response('')));
  vi.stubGlobal('location', { ...window.location, reload });
});
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

it('reloads an old tab once and then shows the error', async () => {
  open(missing);
  await waitFor(() => expect(reload).toHaveBeenCalledTimes(1));
  expect(screen.queryByRole('heading')).not.toBeInTheDocument();

  // The same tab after the reload.
  open(missing);
  expect(await screen.findByRole('heading', { name: heading })).toBeInTheDocument();
  expect(reload).toHaveBeenCalledTimes(1);
});

it('does not reload again and again when only the frame of the page opens', async () => {
  open(missing);
  await waitFor(() => expect(reload).toHaveBeenCalledTimes(1));
  open(() => Promise.resolve({ Page: () => 'Адміністрування' }));
  await screen.findByText('Адміністрування');
  open(missing);
  expect(await screen.findByRole('heading', { name: heading })).toBeInTheDocument();
  expect(reload).toHaveBeenCalledTimes(1);
});

it('may reload again after the next update', async () => {
  vi.useFakeTimers({ toFake: ['Date'] });
  open(missing);
  await waitFor(() => expect(reload).toHaveBeenCalledTimes(1));
  vi.setSystemTime(Date.now() + 61_000);
  open(missing);
  await waitFor(() => expect(reload).toHaveBeenCalledTimes(2));
});

it('does not reload without a connection', async () => {
  vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('Failed to fetch')));
  open(missing);
  expect(await screen.findByRole('heading', { name: heading })).toBeInTheDocument();
  expect(reload).not.toHaveBeenCalled();
});
