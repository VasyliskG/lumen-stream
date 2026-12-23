import type { QueryClient } from '@tanstack/react-query';
import { redirect, type LoaderFunctionArgs } from 'react-router';
import { meQuery } from '../api/queries.ts';

const signInPages = ['/login', '/register'];

/**
 * Returns the `next` parameter if it is a page of this site, otherwise the home page.
 * The sign-in pages are excluded: they redirect signed-in users, which would loop.
 */
export function nextPath(requestUrl: string): string {
  const url = new URL(requestUrl, window.location.origin);
  const next = url.searchParams.get('next');
  if (!next) return '/';
  try {
    const target = new URL(next, url.origin);
    if (target.origin !== url.origin || signInPages.includes(target.pathname)) return '/';
    return target.pathname + target.search + target.hash;
  } catch {
    return '/';
  }
}

/** Route loader: guests go to the sign-in page and return after it. */
export function requireUser(queryClient: QueryClient) {
  return async ({ request }: LoaderFunctionArgs) => {
    const user = await queryClient.ensureQueryData(meQuery);
    if (!user) {
      const { pathname, search } = new URL(request.url);
      throw redirect(`/login?${new URLSearchParams({ next: pathname + search })}`);
    }
    return null;
  };
}

/** Route loader: signed-in users have nothing to do on the sign-in pages. */
export function requireGuest(queryClient: QueryClient) {
  return async ({ request }: LoaderFunctionArgs) => {
    if (await queryClient.ensureQueryData(meQuery)) throw redirect(nextPath(request.url));
    return null;
  };
}
