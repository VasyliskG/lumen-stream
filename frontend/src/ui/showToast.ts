import { useSyncExternalStore } from 'react';
import type { Text } from '../i18n/messages.ts';

const shownFor = 10_000;

let current: Text | undefined;
let timer: ReturnType<typeof setTimeout> | undefined;
const listeners = new Set<() => void>();

/** Shows a short message over any page. A new one replaces the previous. */
export function showToast(text?: Text) {
  current = text;
  clearTimeout(timer);
  if (text) timer = setTimeout(showToast, shownFor);
  listeners.forEach((listener) => listener());
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

export const useToast = () => useSyncExternalStore(subscribe, () => current);
