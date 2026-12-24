import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Link, Outlet, ScrollRestoration, useNavigate } from 'react-router';
import { api, unwrap } from '../api/client.ts';
import { meQuery } from '../api/queries.ts';
import { isModerator } from '../auth/guards.ts';
import { SearchForm } from '../catalog/SearchForm.tsx';
import { uploads } from '../studio/uploads.ts';

export function Layout() {
  return (
    <>
      <header className="header">
        <Link to="/" className="logo" aria-label="lumen-stream, на головну">
          <span className="logo-lamp" aria-hidden="true" />
          lumen-stream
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
      <nav className="account" aria-label="Акаунт">
        <Link to="/login">Увійти</Link>
        <Link to="/register" className="button button-light">
          Створити акаунт
        </Link>
      </nav>
    );
  }
  return (
    <div className={`account account-user${isModerator(user) ? ' account-moderator' : ''}`}>
      <Link to="/subscriptions">Підписки</Link>
      <Link to="/history">Історія</Link>
      <Link to="/playlists">Плейлисти</Link>
      <Link to="/studio">Студія</Link>
      {isModerator(user) && <Link to="/moderation">Модерація</Link>}
      <span className="account-name">{user.displayName}</span>
      <button
        type="button"
        className="link-button"
        disabled={logout.isPending}
        onClick={() => logout.mutate()}
      >
        Вийти
      </button>
    </div>
  );
}
