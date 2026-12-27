import { useEffect, useEffectEvent } from 'react';

type Keys = Partial<Record<string, () => void>>;

/**
 * One-letter keys for the queue. They work while the focus is inside the element with
 * `data-queue`, so a stray key elsewhere decides nothing. With `isEverywhere` they also work while nothing on the
 * page has the focus.
 */
export function useQueueKeys(keys: Keys, isEverywhere = false) {
  const press = useEffectEvent((event: KeyboardEvent) => {
    // A key that is held down must not decide on item after item.
    if (event.repeat || event.ctrlKey || event.metaKey || event.altKey) return;
    if (!(event.target instanceof Element)) return;
    if (event.target.closest('input, textarea, select, dialog, [popover]')) return;
    const isInside = event.target.closest('[data-queue]') !== null;
    if (!isInside && !(isEverywhere && event.target === document.body)) return;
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
