import { useMessages } from '../i18n/context.ts';
import { Tabs } from '../ui/Tabs.tsx';

/** Links between the pages of administrators. */
export function AdminTabs() {
  const t = useMessages();
  return (
    <Tabs
      label={t.admin.sections}
      tabs={[
        { to: '/admin/users', text: t.admin.users },
        { to: '/admin/categories', text: t.admin.categories },
        { to: '/admin/clients', text: t.admin.clients },
        { to: '/admin/audit', text: t.admin.audit },
      ]}
    />
  );
}
