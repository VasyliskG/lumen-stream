import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useEffect, useRef } from 'react';
import { Link, Outlet, ScrollRestoration, useLocation, useNavigate } from 'react-router';
import { api, unwrap } from '../api/client.ts';
import { meQuery } from '../api/queries.ts';
import { isAdmin, isModerator } from '../auth/guards.ts';
import { SearchForm } from '../catalog/SearchForm.tsx';
import { LanguageButton } from '../i18n/LanguageButton.tsx';
import { useMessages } from '../i18n/context.ts';
import { useLiveUpdates } from '../live/useLive.ts';
import { NotificationsLink } from '../notifications/NotificationsLink.tsx';
import { uploads } from '../studio/uploads.ts';
import { siteName } from './title.ts';

export function Layout() {
  const t = useMessages();
  return (
    <>
      <header className="header">
        <Link to="/" className="logo" aria-label={t.common.toHome}>
          <span className="logo-lamp" aria-hidden="true" />
          <span className="logo-name">{siteName}</span>
        </Link>
        <SearchForm />
        <Account />
      </header>
      <Outlet />
      <ScrollRestoration />
    </>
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
      if (error) return queryClient.invalidateQueries(meQuery);
      uploads.cancelAll();
      queryClient.clear();
      queryClient.setQueryData(meQuery.queryKey, null);
      await navigate('/');
    },
  });

  useLiveUpdates(user?.id);
  const menu = useRef<HTMLElement>(null);
  const { key } = useLocation();
  // The header stays when a link of the menu opens another page.
  useEffect(() => menu.current?.hidePopover?.(), [key]);

  if (isPending) return null;
  if (!user) {
    return (
      <nav className="account" aria-label={t.common.account}>
        <LanguageButton />
        <Link to="/login">{t.common.signIn}</Link>
        <Link to="/register" className="button button-light">
          {t.common.createAccount}
        </Link>
      </nav>
    );
  }
  return (
    <div className="account">
      <NotificationsLink />
      {/* The browser opens and closes the menu, also with Escape and a click outside. */}
      <button
        type="button"
        className="header-item"
        popoverTarget="user-menu"
        aria-label={t.common.menu(user.displayName)}
      >
        <span className="header-label account-name">{user.displayName}</span>
        <svg className="icon" viewBox="0 0 24 24" aria-hidden="true">
          <path d="M4 7h16M4 12h16M4 17h16" />
        </svg>
      </button>
      <nav ref={menu} id="user-menu" popover="auto" className="menu" aria-label={t.common.account}>
        <Link to="/subscriptions">{t.common.subscriptions}</Link>
        <Link to="/history">{t.common.history}</Link>
        <Link to="/playlists">{t.common.playlists}</Link>
        <Link to="/studio">{t.common.studio}</Link>
        {isModerator(user) && <Link to="/moderation">{t.common.moderation}</Link>}
        {isAdmin(user) && <Link to="/admin">{t.common.admin}</Link>}
        <LanguageButton />
        <button
          type="button"
          className="link-button"
          disabled={logout.isPending}
          onClick={() => logout.mutate()}
        >
          {t.common.signOut}
        </button>
      </nav>
    </div>
  );
}
