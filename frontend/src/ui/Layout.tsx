import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useRef } from 'react';
import { Link, Outlet, ScrollRestoration, useLocation, useNavigate } from 'react-router';
import { api, unwrap } from '../api/client.ts';
import { meQuery } from '../api/queries.ts';
import { SearchForm } from '../catalog/SearchForm.tsx';
import { LanguageButton } from '../i18n/LanguageButton.tsx';
import { useMessages } from '../i18n/context.ts';
import { useLiveUpdates } from '../live/useLive.ts';
import { NotificationsLink } from '../notifications/NotificationsLink.tsx';
import { uploads } from '../studio/uploads.ts';
import { Avatar } from './Avatar.tsx';
import { errorMessage } from './errorMessage.ts';
import { Icon } from './Icon.tsx';
import { Menu } from './Menu.tsx';
import { Navigation } from './Navigation.tsx';
import { workSections } from './sections.ts';
import { ThemeChoice } from './ThemeChoice.tsx';
import { siteName } from './title.ts';
import { Toast } from './Toast.tsx';
import { showToast } from './showToast.ts';

export function Layout() {
  const t = useMessages();
  // After signing out the cache has a new query for the user. The header and the
  // sections find it when they render again, and that happens at every navigation.
  useLocation();
  const content = useRef<HTMLDivElement>(null);
  return (
    <div className="app">
      {/* Not a link: the address of the page must stay the same. */}
      <button type="button" className="button skip-link" onClick={() => content.current?.focus()}>
        {t.common.toContent}
      </button>
      <header className="header">
        <Link to="/" className="logo" aria-label={t.common.toHome}>
          <span className="logo-lamp" aria-hidden="true" />
          <span className="logo-name">{siteName}</span>
        </Link>
        <SearchForm />
        <Account />
      </header>
      <Navigation />
      <div ref={content} className="content" tabIndex={-1}>
        <Outlet />
      </div>
      <Toast />
      <ScrollRestoration />
    </div>
  );
}

function Account() {
  const t = useMessages();
  const { data: user, isPending } = useQuery(meQuery);
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const logout = useMutation({
    mutationFn: () => unwrap(api.POST('/auth/logout')),
    onSettled: async (_data, error) => {
      // Ask the server again after a failure: the session may still be active.
      if (error) {
        showToast(errorMessage(error));
        return queryClient.invalidateQueries(meQuery);
      }
      uploads.cancelAll();
      queryClient.clear();
      queryClient.setQueryData(meQuery.queryKey, null);
      await navigate('/');
    },
  });

  useLiveUpdates(user?.id);

  if (isPending) return null;
  if (!user) {
    return (
      <nav className="account" aria-label={t.common.account}>
        <Menu label={t.common.settings} button={<Icon name="settings" />}>
          <div className="menu-settings">
            <ThemeChoice />
            <LanguageButton />
          </div>
        </Menu>
        <Link to="/login">{t.common.signIn}</Link>
        <Link to="/register" className="button">
          {t.common.createAccount}
        </Link>
      </nav>
    );
  }
  return (
    <div className="account">
      {user.channelId && (
        <Link to="/studio/new" className="button button-quiet">
          <Icon name="add" />
          {t.studio.addVideo}
        </Link>
      )}
      <NotificationsLink />
      <Menu label={t.common.menu(user.displayName)} button={<Avatar name={user.displayName} />}>
        <p className="menu-title">{user.displayName}</p>
        <nav className="menu-sections" aria-label={t.common.account}>
          {user.channelId && (
            <Link to="/studio/new" className="menu-item">
              <Icon name="add" />
              {t.studio.addVideo}
            </Link>
          )}
          <Link to="/community" className="menu-item">
            <Icon name="community" />
            {t.community.title}
          </Link>
          <Link to="/playlists" className="menu-item">
            <Icon name="playlists" />
            {t.common.playlists}
          </Link>
          {workSections(user).map((name) => (
            <Link key={name} to={`/${name}`} className="menu-item">
              <Icon name={name} />
              {t.common.workSections[name]}
            </Link>
          ))}
        </nav>
        <Link to="/interests" className="menu-item">
          <Icon name="lamp" />
          {t.interests.title}
        </Link>
        <Link to="/settings" className="menu-item">
          <Icon name="settings" />
          {t.account.title}
        </Link>
        <div className="menu-settings">
          <ThemeChoice />
          <LanguageButton />
        </div>
        <button
          type="button"
          className="menu-item"
          disabled={logout.isPending}
          onClick={() => logout.mutate()}
        >
          <Icon name="signOut" />
          {t.common.signOut}
        </button>
      </Menu>
    </div>
  );
}
