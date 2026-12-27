import { useEffect, useEffectEvent } from 'react';

type Keys = Partial<Record<string, () => void>>;

/**
 * One-letter keys for the queue, so a stray key elsewhere does nothing. Those of an
 * item work while the focus is inside it: on a narrow screen the list hides the item, and
 * a key must not decide on something that is out of sight. Those of the page work in the
 * whole queue and while nothing on the page has the focus.
 */
export function useQueueKeys(keys: Keys, scope: 'item' | 'page' = 'item') {
  const press = useEffectEvent((event: KeyboardEvent) => {
    // A key that is held down must not decide on item after item.
    if (event.repeat || event.ctrlKey || event.metaKey || event.altKey) return;
    if (!(event.target instanceof Element)) return;
    if (event.target.closest('input, textarea, select, dialog, [popover]')) return;
    const isPage = scope === 'page';
    const isInside = event.target.closest(isPage ? '.queue-panes' : '.queue-item') !== null;
    if (!isInside && !(isPage && event.target === document.body)) return;
    // With the Ukrainian layout the place of the key counts, not its letter.
    const letter = /^[a-z]$/i.test(event.key) ? event.key : event.code.replace(/^Key/, '');
    const act = keys[letter.toLowerCase()];
    if (!act) return;
    event.preventDefault();
    act();
  });

  useEffect(() => {
    document.addEventListener('keydown', press);
    return () => document.removeEventListener('keydown', press);
  }, []);
}
