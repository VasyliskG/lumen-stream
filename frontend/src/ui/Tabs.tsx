import { NavLink, useLocation } from 'react-router';
import { useCurrentInView } from './useCurrentInView.ts';

type Tab = {
  to: string;
  text: string;
  /** The address has other tabs under it. */
  end?: boolean;
};

/** Links between the pages of one section. */
export function Tabs({ label, tabs }: { label: string; tabs: Tab[] }) {
  const row = useCurrentInView(useLocation().pathname);
  return (
    <nav ref={row} className="tabs" aria-label={label}>
      {tabs.map(({ to, text, end }) => (
        <NavLink key={to} to={to} end={end}>
          {text}
        </NavLink>
      ))}
    </nav>
  );
}
