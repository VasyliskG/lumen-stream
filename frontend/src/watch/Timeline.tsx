import { useEffect, useRef, type CSSProperties } from 'react';
import { useMessages } from '../i18n/context.ts';
import { arrowStep } from './keys.ts';

type Props = {
  time: number;
  duration: number;
  buffered: number;
  /** The place under the finger or the pointer while it drags, or null. */
  onDrag: (time: number | null) => void;
  onSeek: (time: number) => void;
};

const keySteps: Record<string, number> = {
  ArrowLeft: -arrowStep,
  ArrowDown: -arrowStep,
  ArrowRight: arrowStep,
  ArrowUp: arrowStep,
};

export function Timeline({ time, duration, buffered, onDrag, onSeek }: Props) {
  const t = useMessages();
  const stopDrag = useRef<() => void>(undefined);
  const dragged = useRef<number>(null);
  useEffect(() => () => stopDrag.current?.(), []);

  function startDrag() {
    stopDrag.current?.();
    // The pointer may be released anywhere on the page.
    const drag = new AbortController();
    const { signal } = drag;
    const finish = () => {
      drag.abort();
      stopDrag.current = undefined;
      if (dragged.current !== null) onSeek(dragged.current);
      dragged.current = null;
      onDrag(null);
    };
    window.addEventListener('pointerup', finish, { signal });
    window.addEventListener('pointercancel', finish, { signal });
    stopDrag.current = () => drag.abort();
  }

  const share = (seconds: number) => `${duration ? Math.min(100, (seconds / duration) * 100) : 0}%`;
  return (
    <input
      type="range"
      className="player-range player-timeline"
      aria-label={t.watch.position}
      aria-valuetext={t.watch.positionOf(Math.floor(time), Math.floor(duration))}
      min={0}
      max={duration}
      step={0.1}
      value={Math.min(time, duration)}
      style={{ '--played': share(time), '--buffered': share(buffered) } as CSSProperties}
      onPointerDown={startDrag}
      onChange={({ target }) => {
        const wanted = Number(target.value);
        if (!stopDrag.current) return onSeek(wanted);
        // A request for every pixel would load many segments that nobody sees.
        dragged.current = wanted;
        onDrag(wanted);
      }}
      onKeyDown={(event) => {
        const step = keySteps[event.key];
        if (step === undefined || event.altKey || event.ctrlKey || event.metaKey) return;
        event.preventDefault();
        onSeek(time + step);
      }}
    />
  );
}
