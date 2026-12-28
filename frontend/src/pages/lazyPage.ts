import type { ComponentType } from 'react';

const storageKey = 'reloadedAt';
/** The next update may come while the tab is still open. A page that has opened proves
 * nothing: the frame of a section may load while the page inside it never does. */
const pause = 60_000;

/** The code of a page did not come. */
export class PageNotLoaded extends Error {}

/**
 * Loads the code of a page when the page is opened. After an update of the site an open
 * tab asks for files that are not on the server any more, and ErrorPage reloads it.
 */
export function lazyPage<Name extends string>(
  load: () => Promise<Record<Name, ComponentType>>,
  name: Name,
) {
  return {
    Component: async () => {
      try {
        return (await load())[name];
      } catch (cause) {
        throw new PageNotLoaded(name, { cause });
      }
    },
  };
}

/** False right after a reload that has not helped, and when the browser forbids the storage. */
export function mayReload(): boolean {
  try {
    return Date.now() - Number(sessionStorage.getItem(storageKey)) > pause;
  } catch {
    return false;
  }
}

/** Without a connection the browser would show its own error in place of the site. */
export async function reloadOnce(): Promise<boolean> {
  const answer = await fetch('/', { cache: 'no-store' }).catch(() => undefined);
  if (!answer?.ok) return false;
  sessionStorage.setItem(storageKey, String(Date.now()));
  window.location.reload();
  return true;
}
