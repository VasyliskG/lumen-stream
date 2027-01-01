import { useState } from 'react';
import { useLocation } from 'react-router';
import type { ViewSource } from '../api/client.ts';

/** From where the viewer has come to a video. */
export type Origin = { source: ViewSource; searchQuery?: string };

/**
 * The state of a link to a video. It is not a part of the address, because people share
 * addresses, and a friend with the link comes from another place.
 */
export const from = (source: ViewSource, searchQuery?: string) => ({
  origin: { source, ...(searchQuery && { searchQuery }) } satisfies Origin,
});

type Place = { key: string; state: unknown; search: string };

export function originOf({ key, state, search }: Place, referrer: string): Origin {
  const origin = (state as { origin?: Origin } | null)?.origin;
  if (origin) return origin;
  // Only the first page of a tab has this key: the viewer did not follow a link of the site here.
  if (key !== 'default') return { source: 'other' };
  const isInside = referrer.startsWith(`${window.location.origin}/`);
  return isInside ? originOfPage(new URL(referrer), search) : { source: 'external' };
}

/** A link opened in a new tab loses its state, but the browser tells the page with the link. */
function originOfPage({ pathname, searchParams }: URL, search: string): Origin {
  const query = searchParams.get('q')?.trim().slice(0, 200);
  if (pathname === '/') return { source: 'home' };
  if (pathname === '/videos' && query) return { source: 'search', searchQuery: query };
  if (new URLSearchParams(search).has('list')) return { source: 'playlist' };
  if (pathname.startsWith('/videos/')) return { source: 'similar' };
  if (pathname.startsWith('/channels/')) return { source: 'channel' };
  return { source: 'other' };
}

/** Stays the same while the page shows one video, whatever happens to the address. */
export function useOrigin(): Origin {
  const location = useLocation();
  const [origin] = useState(() => originOf(location, document.referrer));
  return origin;
}
