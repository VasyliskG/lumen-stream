import { useQuery } from '@tanstack/react-query';
import { NavLink, Outlet } from 'react-router';
import { meQuery } from '../api/queries.ts';
import { isAdmin } from '../auth/guards.ts';
import { useMessages } from '../i18n/context.ts';
import { NotFoundPage } from '../pages/ErrorPage.tsx';

/** The frame of the panel. It closes as soon as the user is not an administrator. */
export function AdminLayout() {
  const t = useMessages();
  const { data: user } = useQuery(meQuery);
  if (!user) return null; // the session has ended, another page is on the way
  if (!isAdmin(user)) return <NotFoundPage />;
  return (
    <main className="page page-wide">
      <p className="admin-title">{t.common.admin}</p>
      <nav className="categories" aria-label={t.admin.sections}>
        <NavLink to="/admin/users">{t.admin.users}</NavLink>
        <NavLink to="/admin/categories">{t.admin.categories}</NavLink>
        <NavLink to="/admin/clients">{t.admin.clients}</NavLink>
        <NavLink to="/admin/audit">{t.admin.audit}</NavLink>
      </nav>
      <Outlet />
    </main>
  );
}
