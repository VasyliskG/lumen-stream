import { useEffect, useId, useRef, useState } from 'react';
import { useMessages } from '../i18n/context.ts';

/** Shows the first lines. The button appears only when something is hidden. */
export function Description({ text }: { text: string }) {
  const t = useMessages();
  const box = useRef<HTMLParagraphElement>(null);
  const [isOpen, setOpen] = useState(false);
  const [isCut, setCut] = useState(false);
  const id = useId();

  useEffect(() => {
    if (!box.current || isOpen) return undefined;
    // Another width of the page gives another number of lines.
    const observer = new ResizeObserver(([entry]) => {
      if (entry) setCut(entry.target.scrollHeight > entry.target.clientHeight + 1);
    });
    observer.observe(box.current);
    return () => observer.disconnect();
  }, [isOpen, text]);

  return (
    <div>
      <p ref={box} id={id} className="watch-description" data-folded={!isOpen || undefined}>
        {text}
      </p>
      {isCut && (
        <button
          type="button"
          className="link-button"
          aria-expanded={isOpen}
          aria-controls={id}
          onClick={() => setOpen(!isOpen)}
        >
          {isOpen ? t.watch.hideDescription : t.watch.showDescription}
        </button>
      )}
    </div>
  );
}
