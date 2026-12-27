import type { ComponentType } from 'react';

const storageKey = 'reloaded';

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
      let page;
      try {
        page = await load();
      } catch (cause) {
        throw new PageNotLoaded(name, { cause });
      }
      rememberReload(false); // the next update may come while the tab is still open
      return page[name];
    },
  };
}

/** False after a reload that has not helped, and when the browser forbids the storage. */
export function mayReload(): boolean {
  try {
    return sessionStorage.getItem(storageKey) === null;
  } catch {
    return false;
  }
}

function rememberReload(isDone: boolean) {
  try {
    if (isDone) sessionStorage.setItem(storageKey, 'yes');
    else sessionStorage.removeItem(storageKey);
  } catch {
    // Without the storage the page is never reloaded, see mayReload.
  }
}

/** Without a connection the browser would show its own error in place of the site. */
export async function reloadOnce(): Promise<boolean> {
  const answer = await fetch('/', { cache: 'no-store' }).catch(() => undefined);
  if (!answer?.ok) return false;
  rememberReload(true);
  window.location.reload();
  return true;
}
