import { useEffect, useId, useRef, type ReactNode } from 'react';
import { useLocation } from 'react-router';

type Props = {
  /** The name of the button. */
  label: string;
  /** What the button shows. */
  button: ReactNode;
  children: ReactNode;
};

/** A button of the header with a menu under it. The browser opens and closes the
 * menu, also with Escape and a click outside. */
export function Menu({ label, button, children }: Props) {
  const id = useId();
  const menu = useRef<HTMLDivElement>(null);
  const { key } = useLocation();
  // The header stays when a link of the menu opens another page.
  useEffect(() => menu.current?.hidePopover?.(), [key]);

  return (
    <>
      <button type="button" className="icon-button" popoverTarget={id} aria-label={label}>
        {button}
      </button>
      <div ref={menu} id={id} popover="auto" className="menu">
        {children}
      </div>
    </>
  );
}
