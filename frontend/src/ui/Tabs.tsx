import { useEffect } from 'react';
import { NavLink, useLocation, useNavigationType } from 'react-router';
import { useCurrentInView } from './useCurrentInView.ts';

type Tab = {
  to: string;
  text: string;
  /** The address has other tabs under it. */
  end?: boolean;
};

const fromTabs = { fromTabs: true };

/** Links between the pages of one section. */
export function Tabs({ label, tabs }: { label: string; tabs: Tab[] }) {
  const { pathname, state } = useLocation();
  const row = useCurrentInView(pathname);
  // Every page has its own tabs, so the pressed link is gone together with the focus.
  // After a reload or "Back" nobody has pressed it.
  const isPressed = useNavigationType() !== 'POP' && Boolean((state as typeof fromTabs)?.fromTabs);
  useEffect(() => {
    if (!isPressed) return;
    row.current?.querySelector<HTMLElement>('[aria-current]')?.focus({ preventScroll: true });
  }, [isPressed, pathname, row]);

  return (
    <nav ref={row} className="tabs" aria-label={label}>
      {tabs.map(({ to, text, end }) => (
        <NavLink key={to} to={to} end={end} state={fromTabs}>
          {text}
        </NavLink>
      ))}
    </nav>
  );
}
