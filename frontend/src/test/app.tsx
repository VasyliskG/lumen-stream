import { QueryClientProvider } from '@tanstack/react-query';
import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { createMemoryRouter, createPath, RouterProvider } from 'react-router';
import { vi } from 'vitest';
import { newQueryClient } from '../api/queries.ts';
import type { Language } from '../i18n/languages.ts';
import { LanguageProvider } from '../i18n/LanguageProvider.tsx';
import { messages as en } from '../i18n/en/index.ts';
import { messages as uk } from '../i18n/uk/index.ts';
import { createRoutes } from '../routes.tsx';

type Reply = { status: number; body?: unknown; headers?: Record<string, string> };
type Query = Record<string, string>;
type Handler = Reply | ((body: unknown, query: Query) => Reply);

export const guest: Reply = { status: 401, body: { error: 'session is missing or expired' } };
export const user = {
  id: '7dae1142-bf28-4d4e-b25f-ac81d0ae8df5',
  email: 'olena@example.com',
  displayName: 'Олена',
  roles: ['viewer'],
  channelId: null,
  mustConfirmEmail: false,
};

/** The header, the sign-in page and the lists of videos ask for these on their own. */
const ownRequests = [
  'GET /notifications/unread-count',
  'GET /auth/settings',
  'GET /history',
  'GET /shorts',
];

/** Replaces the server. Keys look like "POST /auth/login". */
export function mockServer(handlers: Record<string, Handler>) {
  const calls: { key: string; body: unknown; query?: Query }[] = [];
  const all: Record<string, Handler> = {
    'GET /me': guest,
    'GET /notifications/unread-count': { status: 200, body: { count: 0 } },
    'GET /auth/settings': { status: 200, body: { canResetPassword: true } },
    'GET /history': { status: 200, body: { items: [], nextCursor: null } },
    'GET /shorts': { status: 200, body: { items: [], nextCursor: null } },
    ...handlers,
  };
  vi.stubGlobal('fetch', async (request: Request) => {
    const url = new URL(request.url);
    const key = `${request.method} ${url.pathname.replace('/api/v1', '')}`;
    const query = Object.fromEntries(url.searchParams);
    const text = await request.text();
    const body: unknown = text ? JSON.parse(text) : undefined;
    if (!ownRequests.includes(key) || handlers[key]) {
      calls.push({ key, body, query: url.search ? query : undefined });
    }
    const handler = all[key];
    if (!handler) throw new Error(`Unexpected request: ${key}`);
    const reply = typeof handler === 'function' ? handler(body, query) : handler;
    return new Response(reply.body === undefined ? null : JSON.stringify(reply.body), {
      status: reply.status,
      headers: { 'Content-Type': 'application/json', ...reply.headers },
    });
  });
  return calls;
}

/** An item of the user menu. jsdom cannot open a popover, so the item is always hidden. */
export async function menuItem(role: 'link' | 'button', name: string) {
  const button = await screen.findByRole('button', { name: /^(Меню|Menu): / });
  const menu = document.getElementById(button.getAttribute('popovertarget') ?? '');
  if (!menu) throw new Error('The button has no menu');
  return within(menu).getByRole(role, { name, hidden: true });
}

export function openPage(path: string, language: Language = 'uk') {
  const queryClient = newQueryClient();
  const router = createMemoryRouter(createRoutes(queryClient), { initialEntries: [path] });
  render(
    <LanguageProvider initial={{ language, messages: { uk, en }[language] }}>
      <QueryClientProvider client={queryClient}>
        <RouterProvider router={router} />
      </QueryClientProvider>
    </LanguageProvider>,
  );
  return {
    actions: userEvent.setup(),
    location: () => router.state.location.pathname + router.state.location.search,
    /** With the part after "#". */
    address: () => createPath(router.state.location),
  };
}
