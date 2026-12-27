import { useInfiniteQuery } from '@tanstack/react-query';
import { useSearchParams } from 'react-router';
import { adminUsersQuery } from '../api/queries.ts';
import { useMessages, useText } from '../i18n/context.ts';
import { DataTable } from '../ui/DataTable.tsx';
import { PageHead } from '../ui/PageHead.tsx';
import { pageTitle } from '../ui/title.ts';
import { AdminTabs } from './AdminTabs.tsx';
import { LoadError } from './LoadError.tsx';
import { UserRow } from './UserRow.tsx';
import { maxSearch } from './useUsers.ts';

export function UsersPage() {
  const t = useMessages();
  const [params, setParams] = useSearchParams();
  const search = params.get('q') ?? '';
  const users = useInfiniteQuery(adminUsersQuery(search));
  const [message, setMessage] = useText();
  const items = users.data?.pages.flatMap((page) => page.items) ?? [];

  return (
    <>
      <title>{pageTitle(t.admin.users)}</title>
      <PageHead title={t.admin.users} tabs={<AdminTabs />} />
      <form
        role="search"
        aria-label={t.admin.findUser}
        className="admin-search field"
        action={(data) => {
          const q = String(data.get('q') ?? '').trim();
          setMessage();
          setParams(q ? { q } : {});
        }}
      >
        <label htmlFor="user-search">{t.admin.search}</label>
        <input
          // The address may change without the form, for example with "Back".
          key={search}
          id="user-search"
          type="search"
          name="q"
          maxLength={maxSearch}
          defaultValue={search}
        />
        <button type="submit" className="button" aria-label={t.admin.findUser}>
          {t.admin.find}
        </button>
      </form>
      <p role="status" className="queue-notice">
        {message}
      </p>
      {users.isPending && <p role="status">{t.admin.loadingUsers}</p>}
      <LoadError error={users.error} />
      {users.data && items.length === 0 && <p className="lead">{t.admin.noUsers}</p>}
      {items.length > 0 && (
        <DataTable
          label={t.admin.users}
          columns={[
            t.admin.user,
            t.admin.fields.roles,
            t.admin.state,
            t.admin.registered,
            t.common.actions,
          ]}
          isBusy={users.isPlaceholderData}
        >
          {items.map((user) => (
            <UserRow key={user.id} user={user} onDone={setMessage} />
          ))}
        </DataTable>
      )}
      {users.hasNextPage && (
        <button
          type="button"
          className="button admin-more"
          disabled={users.isFetchingNextPage}
          onClick={() => void users.fetchNextPage()}
        >
          {t.common.showMore}
        </button>
      )}
    </>
  );
}
