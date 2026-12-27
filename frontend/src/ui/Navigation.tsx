import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { NavLink } from 'react-router';
import { meQuery } from '../api/queries.ts';
import { useMessages } from '../i18n/context.ts';
import { Icon, type IconName } from './Icon.tsx';
import { workSections } from './sections.ts';

const storageKey = 'navigation';

function readFolded(): boolean {
  try {
    return localStorage.getItem(storageKey) === 'folded';
  } catch {
    return false; // the browser forbids the storage
  }
}

function saveFolded(isFolded: boolean) {
  try {
    if (isFolded) localStorage.setItem(storageKey, 'folded');
    else localStorage.removeItem(storageKey);
  } catch {
    // The choice works until the page is closed.
  }
}

/** The sections of the site. Guests see the same ones and sign in on the way, so
 * nothing moves when the answer about the user comes. */
export function Navigation() {
  const t = useMessages();
  const { data: user } = useQuery(meQuery);
  const [isFolded, setFolded] = useState(readFolded);

  return (
    <nav className={`nav${isFolded ? ' nav-folded' : ''}`} aria-label={t.common.sections}>
      <Section to="/" icon="home" text={t.common.home} end />
      <Section to="/videos" icon="catalog" text={t.catalog.allVideos} end />
      <Section to="/subscriptions" icon="subscriptions" text={t.common.subscriptions} />
      <Section to="/history" icon="history" text={t.common.history} />
      <Section to="/playlists" icon="playlists" text={t.common.playlists} />
      {user && (
        <div className="nav-more">
          {workSections(user).map((name) => (
            <Section key={name} to={`/${name}`} icon={name} text={t.common.workSections[name]} />
          ))}
        </div>
      )}
      <button
        type="button"
        className="nav-link nav-fold"
        aria-expanded={!isFolded}
        onClick={() => {
          saveFolded(!isFolded);
          setFolded(!isFolded);
        }}
      >
        <span className="nav-icon">
          <Icon name="fold" />
        </span>
        <span className="nav-label">{t.common.foldSections}</span>
      </button>
    </nav>
  );
}

function Section(props: { to: string; icon: IconName; text: string; end?: boolean }) {
  const { to, icon, text, end } = props;
  return (
    <NavLink to={to} end={end} className="nav-link">
      <span className="nav-icon">
        <Icon name={icon} />
      </span>
      <span className="nav-label">{text}</span>
    </NavLink>
  );
}
