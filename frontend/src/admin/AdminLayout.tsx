import { useQuery } from '@tanstack/react-query';
import { Outlet } from 'react-router';
import { meQuery } from '../api/queries.ts';
import { isAdmin } from '../auth/guards.ts';
import { NotFoundPage } from '../pages/ErrorPage.tsx';

/** The frame of the panel. It closes as soon as the user is not an administrator. */
export function AdminLayout() {
  const { data: user } = useQuery(meQuery);
  if (!user) return null; // the session has ended, another page is on the way
  if (!isAdmin(user)) return <NotFoundPage />;
  return (
    <main className="page page-wide">
      <Outlet />
    </main>
  );
}
