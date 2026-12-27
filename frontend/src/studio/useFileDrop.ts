import { useEffect, useState, type RefObject } from 'react';

/**
 * Puts a file dropped anywhere on the page into the file field. Without this the
 * browser opens a file that misses the field, and the form is lost.
 */
export function useFileDrop(page: RefObject<HTMLElement | null>): boolean {
  const [isDropping, setDropping] = useState(false);

  useEffect(() => {
    const listeners = new AbortController();
    const { signal } = listeners;
    const hasFile = (event: DragEvent) => event.dataTransfer?.types.includes('Files') ?? false;

    window.addEventListener(
      'dragover',
      (event) => {
        if (!hasFile(event)) return;
        event.preventDefault();
        setDropping(true);
      },
      { signal },
    );
    window.addEventListener(
      'dragleave',
      // Without a related element the pointer has left the window.
      (event) => {
        if (!event.relatedTarget) setDropping(false);
      },
      { signal },
    );
    window.addEventListener(
      'drop',
      (event) => {
        if (!hasFile(event)) return;
        event.preventDefault();
        setDropping(false);
        const file = event.dataTransfer?.files[0];
        const field = page.current?.querySelector<HTMLInputElement>('input[type=file]');
        if (!file || !field) return;
        const chosen = new DataTransfer();
        chosen.items.add(file);
        field.files = chosen.files;
        field.dispatchEvent(new Event('change', { bubbles: true }));
      },
      { signal },
    );
    return () => listeners.abort();
  }, [page]);

  return isDropping;
}
