import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Link, Outlet, ScrollRestoration, useNavigate } from 'react-router';
import { api, unwrap } from '../api/client.ts';
import { meQuery } from '../api/queries.ts';
import { isModerator } from '../auth/guards.ts';
import { SearchForm } from '../catalog/SearchForm.tsx';
import { LanguageButton } from '../i18n/LanguageButton.tsx';
import { useMessages } from '../i18n/context.ts';
import { uploads } from '../studio/uploads.ts';
import { siteName } from './title.ts';

export function Layout() {
  const t = useMessages();
  return (
    <>
      <header className="header">
        <Link to="/" className="logo" aria-label={t.common.toHome}>
          <span className="logo-lamp" aria-hidden="true" />
          {siteName}
        </Link>
        <SearchForm />
        <LanguageButton />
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

  if (isPending) return null;
  if (!user) {
    return (
      <nav className="account" aria-label={t.common.account}>
        <Link to="/login">{t.common.signIn}</Link>
        <Link to="/register" className="button button-light">
          {t.common.createAccount}
        </Link>
      </nav>
    );
  }
  return (
    <div className={`account account-user${isModerator(user) ? ' account-moderator' : ''}`}>
      <Link to="/subscriptions">{t.common.subscriptions}</Link>
      <Link to="/history">{t.common.history}</Link>
      <Link to="/playlists">{t.common.playlists}</Link>
      <Link to="/studio">{t.common.studio}</Link>
      {isModerator(user) && <Link to="/moderation">{t.common.moderation}</Link>}
      <span className="account-name">{user.displayName}</span>
      <button
        type="button"
        className="link-button"
        disabled={logout.isPending}
        onClick={() => logout.mutate()}
      >
        {t.common.signOut}
      </button>
    </div>
  );
}
