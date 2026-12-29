import { letterOf, pressable, typing } from '../watch/keys.ts';

export type ShortCommand = 'next' | 'previous' | 'pause' | 'sound' | 'close';

/** What a pressed key asks the feed to do. Inside the comments the keys do their usual work. */
export function shortCommandOf(event: KeyboardEvent): ShortCommand | undefined {
  const { key, target } = event;
  if (event.defaultPrevented || event.ctrlKey || event.metaKey || event.altKey || event.shiftKey) {
    return undefined;
  }
  const element = target instanceof Element ? target : document.body;
  const isInComments = element.closest('.shorts-comments') !== null;
  if (key === 'Escape') {
    // The text that somebody has begun to write must not disappear.
    const isWriting = element instanceof HTMLTextAreaElement && element.value !== '';
    return isWriting || element.closest('dialog, [popover]') ? undefined : 'close';
  }
  // In an open menu the keys must not take the video away.
  if (isInComments || element.closest('[popover]') || element.closest(typing)) return undefined;
  if (key === 'ArrowDown') return 'next';
  if (key === 'ArrowUp') return 'previous';
  if (key === ' ') return element.closest(pressable) ? undefined : 'pause';
  return letterOf(event) === 'm' ? 'sound' : undefined;
}
