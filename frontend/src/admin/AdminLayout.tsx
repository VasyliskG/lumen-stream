import { useQuery } from '@tanstack/react-query';
import { Outlet } from 'react-router';
import { meQuery } from '../api/queries.ts';
import { isAdmin } from '../auth/guards.ts';
import { useMessages } from '../i18n/context.ts';
import { NotFoundPage } from '../pages/ErrorPage.tsx';
import { Tabs } from '../ui/Tabs.tsx';

/** The frame of the panel. It closes as soon as the user is not an administrator. */
export function AdminLayout() {
  const t = useMessages();
  const { data: user } = useQuery(meQuery);
  if (!user) return null; // the session has ended, another page is on the way
  if (!isAdmin(user)) return <NotFoundPage />;
  return (
    <main className="page page-wide">
      <p className="admin-title">{t.common.workSections.admin}</p>
      <Tabs
        label={t.admin.sections}
        tabs={[
          { to: '/admin/users', text: t.admin.users },
          { to: '/admin/categories', text: t.admin.categories },
          { to: '/admin/clients', text: t.admin.clients },
          { to: '/admin/audit', text: t.admin.audit },
        ]}
      />
      <Outlet />
    </main>
  );
}
