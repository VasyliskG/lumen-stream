import { NavLink } from 'react-router';
import { useMessages } from '../i18n/context.ts';

/** Leads from the feed to the catalog and back. */
export function HomeTabs() {
  const t = useMessages();
  return (
    <nav className="home-tabs" aria-label={t.catalog.sections}>
      <NavLink to="/" end>
        {t.catalog.feed}
      </NavLink>
      <NavLink to="/videos" end>
        {t.catalog.allVideos}
      </NavLink>
    </nav>
  );
}
