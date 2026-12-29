import type { QueryClient } from '@tanstack/react-query';
import { redirect, type LoaderFunctionArgs } from 'react-router';
import type { User } from '../api/client.ts';
import { meQuery } from '../api/queries.ts';

const signInPages = ['/login', '/register', '/forgot-password'];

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

/** Route loader: the studio needs a channel, so new authors create one first. */
export function requireChannel(queryClient: QueryClient) {
  const signedIn = requireUser(queryClient);
  return async (args: LoaderFunctionArgs) => {
    await signedIn(args);
    const user = await queryClient.ensureQueryData(meQuery);
    if (!user?.channelId) throw redirect('/studio/channel');
    return null;
  };
}

export function isModerator(user: User): boolean {
  return user.roles.includes('moderator') || user.roles.includes('admin');
}

/** Route loader: for other users the page of moderators does not exist. */
export function requireModerator(queryClient: QueryClient) {
  const signedIn = requireUser(queryClient);
  return async (args: LoaderFunctionArgs) => {
    await signedIn(args);
    const user = await queryClient.ensureQueryData(meQuery);
    if (!user || !isModerator(user)) throw new Response(null, { status: 404 });
    return null;
  };
}

export function isAdmin(user: User): boolean {
  return user.roles.includes('admin');
}

/** Route loader: for other users the administrator's panel does not exist. */
export function requireAdmin(queryClient: QueryClient) {
  const signedIn = requireUser(queryClient);
  return async (args: LoaderFunctionArgs) => {
    await signedIn(args);
    const user = await queryClient.ensureQueryData(meQuery);
    if (!user || !isAdmin(user)) throw new Response(null, { status: 404 });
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
