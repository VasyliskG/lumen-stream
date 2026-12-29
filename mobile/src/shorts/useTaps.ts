import { useEffect, useRef } from 'react';

/** The longest time between two touches that belong together. */
const doubleTapMs = 250;

/** Tells one touch from two, so the first one waits a little for the second. */
export function useTaps(onTap: () => void, onDoubleTap: () => void) {
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  useEffect(
    () => () => {
      if (timer.current) clearTimeout(timer.current);
    },
    [],
  );
  return () => {
    if (timer.current) {
      clearTimeout(timer.current);
      timer.current = null;
      onDoubleTap();
    } else {
      timer.current = setTimeout(() => {
        timer.current = null;
        onTap();
      }, doubleTapMs);
    }
  };
}
