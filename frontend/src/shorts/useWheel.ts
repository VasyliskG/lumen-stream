import { useEffect, useEffectEvent, useRef, type RefObject } from 'react';

/** Milliseconds. A touchpad goes on sending events after the fingers have left it. */
const quietFor = 150;

/**
 * One movement of the wheel is one video. By itself the browser returns to the same video
 * after a short movement and passes several after a long one.
 */
export function useWheel(
  box: RefObject<HTMLElement | null>,
  isReady: boolean,
  onStep: (step: 1 | -1) => void,
) {
  const lastAt = useRef(-Infinity);

  const onWheel = useEffectEvent((event: WheelEvent) => {
    if (event.ctrlKey || Math.abs(event.deltaY) <= Math.abs(event.deltaX)) return;
    const text = event.target instanceof Element && event.target.closest('dialog, .short-text');
    // A long description and the window of a report scroll by themselves.
    if (text && (text.matches('dialog') || text.scrollHeight > text.clientHeight)) return;
    event.preventDefault();
    const isNew = event.timeStamp - lastAt.current > quietFor;
    lastAt.current = event.timeStamp;
    if (isNew) onStep(event.deltaY > 0 ? 1 : -1);
  });

  useEffect(() => {
    const element = box.current;
    if (!element || !isReady) return undefined;
    const listener = (event: WheelEvent) => onWheel(event);
    element.addEventListener('wheel', listener, { passive: false });
    return () => element.removeEventListener('wheel', listener);
  }, [box, isReady]);
}
