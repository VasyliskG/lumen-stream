import {
  useEffect,
  useRef,
  useState,
  type CSSProperties,
  type PointerEvent as ReactPointerEvent,
} from 'react';

/** The row `from` would stand at `to` if it was dropped now. */
type Drag = { from: number; to: number; offset: number; height: number };

const edge = 120; // near the top and the bottom of the window the page scrolls by itself
const scrollStep = 10;

/**
 * Moves the rows of a list with a mouse or a finger. The drag-and-drop of browsers does
 * not work on touch screens. The keyboard has its own buttons in every row.
 */
export function useDragOrder(onMove: (from: number, to: number) => void) {
  const list = useRef<HTMLOListElement>(null);
  const cancel = useRef<AbortController>(undefined);
  const [drag, setDrag] = useState<Drag>();
  useEffect(() => () => cancel.current?.abort(), []);

  function start(event: ReactPointerEvent, from: number) {
    const rows = [...(list.current?.children ?? [])].map((row) => row.getBoundingClientRect());
    const row = rows[from];
    const [first, last] = [rows[0], rows.at(-1)];
    if (event.button !== 0 || !row || !first || !last) return;
    event.preventDefault(); // no selection of the text
    cancel.current?.abort();
    const listeners = new AbortController();
    cancel.current = listeners;
    const { signal } = listeners;

    // Places on the page and not in the window, because it scrolls.
    const { scrollY } = window;
    const middles = rows.map(({ top, height }) => top + height / 2 + scrollY);
    const [highest, lowest] = [first.top + scrollY, last.bottom + scrollY];
    const startY = event.clientY + scrollY;
    let pointer = event.clientY;
    let to = from;

    function follow() {
      if (signal.aborted) return;
      if (pointer < edge) window.scrollBy(0, -scrollStep);
      else if (pointer > window.innerHeight - edge) window.scrollBy(0, scrollStep);
      const y = Math.min(lowest, Math.max(highest, pointer + window.scrollY));
      to = middles.filter((middle, i) => i !== from && middle < y).length;
      const next = { from, to, offset: y - startY, height: row?.height ?? 0 };
      setDrag((old) => (old?.offset === next.offset && old.to === to ? old : next));
      requestAnimationFrame(follow);
    }

    function stop() {
      listeners.abort();
      setDrag(undefined);
    }

    window.addEventListener(
      'pointermove',
      ({ clientY }) => {
        pointer = clientY;
      },
      { signal },
    );
    window.addEventListener(
      'pointerup',
      () => {
        stop();
        if (to !== from) onMove(from, to);
      },
      { signal },
    );
    window.addEventListener('pointercancel', stop, { signal });
    window.addEventListener('keydown', ({ key }) => key === 'Escape' && stop(), { signal });
    follow();
  }

  /** The dragged row follows the pointer, and the others make room for it. */
  function styleOf(i: number): CSSProperties | undefined {
    if (!drag) return undefined;
    const { from, to, offset, height } = drag;
    if (i === from) return { transform: `translateY(${offset}px)` };
    if (i > from && i <= to) return { transform: `translateY(${-height}px)` };
    if (i < from && i >= to) return { transform: `translateY(${height}px)` };
    return undefined;
  }

  return { list, start, styleOf, dragged: drag?.from };
}
