export type Command =
  | { kind: 'play' | 'mute' | 'fullscreen' | 'subtitles' }
  | { kind: 'seekBy'; seconds: number }
  /** To a part of the video, from 0 to 1. */
  | { kind: 'seekTo'; share: number }
  | { kind: 'volumeBy'; change: number };

export const arrowStep = 5;
export const jumpStep = 10;

const letters: Record<string, Command> = {
  k: { kind: 'play' },
  j: { kind: 'seekBy', seconds: -jumpStep },
  l: { kind: 'seekBy', seconds: jumpStep },
  m: { kind: 'mute' },
  f: { kind: 'fullscreen' },
  c: { kind: 'subtitles' },
};

/** Here letters are typed or choose an option, or another window is open. */
export const typing =
  'dialog, [popover], textarea, select, [contenteditable], input:not([type="range"], [type="checkbox"], [type="radio"])';
/** These do their own work when the space bar is pressed. */
export const pressable = 'button, a, summary, input:not([type="range"])';

/** With the Ukrainian layout the key K gives another letter, so its place counts. */
export function letterOf({ key, code }: KeyboardEvent): string | undefined {
  return (/^[a-z]$/i.test(key) ? key : /^Key([A-Z])$/.exec(code)?.[1])?.toLowerCase();
}

/** What a pressed key asks the player to do. The keys work on the whole page. */
export function commandOf(event: KeyboardEvent, player: Element): Command | undefined {
  const { key, code, target } = event;
  if (event.defaultPrevented || event.ctrlKey || event.metaKey || event.altKey || event.shiftKey) {
    return undefined;
  }
  const element = target instanceof Element ? target : document.body;
  if (element.closest(typing)) return undefined;

  if (key === ' ') return element.closest(pressable) ? undefined : { kind: 'play' };
  // A slider moves by itself.
  const isSlider = element.matches('input');
  if (key === 'ArrowLeft' || key === 'ArrowRight') {
    if (isSlider) return undefined;
    return { kind: 'seekBy', seconds: key === 'ArrowLeft' ? -arrowStep : arrowStep };
  }
  if (key === 'ArrowUp' || key === 'ArrowDown') {
    // Outside the player these keys scroll the page.
    if (isSlider || !(player.contains(element) || document.fullscreenElement)) return undefined;
    return { kind: 'volumeBy', change: key === 'ArrowUp' ? 0.05 : -0.05 };
  }

  const letter = letterOf(event);
  if (letter) return letters[letter];
  const digit = /^\d$/.test(key) ? key : /^Digit(\d)$/.exec(code)?.[1];
  return digit === undefined ? undefined : { kind: 'seekTo', share: Number(digit) / 10 };
}
