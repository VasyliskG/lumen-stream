import { useEffect, useRef } from 'react';

/** For a row of links that scrolls to the sides: the link of the open page may be
 * outside its visible part. `current` tells when to look for it again. */
export function useCurrentInView(current: unknown) {
  const row = useRef<HTMLElement>(null);
  useEffect(() => {
    function show() {
      const link = row.current?.querySelector<HTMLElement>('[aria-current]');
      if (!row.current || !link) return;
      row.current.scrollLeft = link.offsetLeft - (row.current.clientWidth - link.offsetWidth) / 2;
    }
    show();
    // The font of the site changes the widths. jsdom has no fonts.
    void document.fonts?.ready.then(show);
  }, [current]);
  return row;
}
