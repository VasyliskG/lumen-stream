import { useQuery, useQueryClient, type InfiniteData } from '@tanstack/react-query';
import { useNavigate } from 'react-router';
import { api, ApiError, unwrap, type AdminUser, type Role } from '../api/client.ts';
import { adminKey, adminUsersKey, meQuery } from '../api/queries.ts';
import { isAdmin } from '../auth/guards.ts';
import type { Text } from '../i18n/messages.ts';
import { uploads } from '../studio/uploads.ts';
import { errorMessage } from '../ui/errorMessage.ts';

/** The roles are not the ones that the administrator sees. */
export class RolesChanged extends Error {
  readonly current: AdminUser;

  constructor(current: AdminUser) {
    super('the roles have changed');
    this.name = 'RolesChanged';
    this.current = current;
  }
}

type UserPages = InfiniteData<{ items: AdminUser[]; nextCursor: string | null }>;

export function useUsers() {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const { data: me } = useQuery(meQuery);

  async function put(user: AdminUser) {
    // A list that is still loading does not have the change yet.
    await queryClient.cancelQueries({ queryKey: adminUsersKey });
    queryClient.setQueriesData<UserPages>(
      { queryKey: adminUsersKey },
      (old) =>
        old && {
          ...old,
          pages: old.pages.map((page) => ({
            ...page,
            items: page.items.map((other) => (other.id === user.id ? user : other)),
          })),
        },
    );
  }

  /** Administrators may change themselves and lose the panel or the whole session. */
  async function followSelf(updated: AdminUser) {
    if (!me || updated.id !== me.id) return;
    if (!updated.isBlocked && isAdmin(updated)) {
      queryClient.setQueryData(meQuery.queryKey, { ...me, roles: updated.roles });
      return;
    }
    await navigate('/');
    if (updated.isBlocked) {
      uploads.cancelAll();
      queryClient.clear();
      queryClient.setQueryData(meQuery.queryKey, null);
    } else {
      queryClient.setQueryData(meQuery.queryKey, { ...me, roles: updated.roles });
      queryClient.removeQueries({ queryKey: adminKey });
    }
  }

  async function update(user: AdminUser, body: { roles?: Role[]; isBlocked?: boolean }) {
    const updated = await unwrap(
      api.PATCH('/admin/users/{userId}', { params: { path: { userId: user.id } }, body }),
    );
    await put(updated);
    await followSelf(updated);
  }

  return {
    me,
    setBlocked: (user: AdminUser, isBlocked: boolean) => update(user, { isBlocked }),

    /**
     * Replaces all roles, so it first checks that they are still the ones on the
     * screen: a user becomes an author without administrators. Otherwise throws
     * RolesChanged.
     */
    async setRoles(seen: AdminUser, roles: Role[]) {
      const query = { q: seen.email.slice(0, maxSearch), limit: 100 };
      const { items } = await unwrap(api.GET('/admin/users', { params: { query } }));
      const current = items.find(({ id }) => id === seen.id);
      if (current && current.roles.join() !== seen.roles.join()) {
        await put(current);
        throw new RolesChanged(current);
      }
      await update(seen, { roles });
    },
  };
}

/** The limit of the server for a search. */
export const maxSearch = 200;

export function userError(error: unknown): Text {
  if (error instanceof ApiError) {
    if (error.status === 409) return (t) => t.admin.lastAdmin;
    if (error.status === 404) return (t) => t.admin.userGone;
  }
  return errorMessage(error);
}
