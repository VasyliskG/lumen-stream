import { useQueryClient } from '@tanstack/react-query';
import { api, ApiError, unwrap, type Client, type ClientInput } from '../api/client.ts';
import { clientKeysQuery, clientsQuery } from '../api/queries.ts';
import type { Text } from '../i18n/messages.ts';
import { errorMessage } from '../ui/errorMessage.ts';
import type { FieldErrors, FormFailure } from '../ui/Form.tsx';
import { characters, onlyErrors } from '../ui/validate.ts';

const maxName = 100;
const limits = { min: 1, max: 10000 };
/** The server does not let the platform have less. */
const ownMinimum = 60;

/** Tells what to do when the moderation service cannot be managed. */
export function clientError(error: unknown): Text {
  if (error instanceof ApiError) {
    switch (error.code) {
      case 'not_connected':
        return (t) => t.admin.notConnected;
      case 'wrong_key':
        return (t) => t.admin.wrongKey;
      case 'no_admin_scope':
        return (t) => t.admin.noAdminScope;
      case 'own_key':
        return (t) => t.admin.ownKeyRefused;
      case 'own_limit':
        return (t) => t.admin.ownLimitRefused(ownMinimum);
    }
    if (error.status === 404) return (t) => t.admin.clientGone;
  }
  return errorMessage(error, (t) => t.admin.serviceDown);
}

export type ClientFields = { name: string; requestsPerMinute: string };

export const readClient = (data: FormData): ClientFields => ({
  name: String(data.get('name') ?? '').trim(),
  requestsPerMinute: String(data.get('requestsPerMinute') ?? '').trim(),
});

export function validateClient(fields: ClientFields): FieldErrors<ClientFields> {
  const limit = Number(fields.requestsPerMinute);
  const isRight =
    /^\d+$/.test(fields.requestsPerMinute) && limit >= limits.min && limit <= limits.max;
  return onlyErrors({
    name:
      !fields.name || characters(fields.name) > maxName
        ? (t) => t.admin.nameLength(maxName)
        : undefined,
    requestsPerMinute: isRight ? undefined : (t) => t.admin.limitWrong(limits.min, limits.max),
  });
}

export function clientFailure(error: unknown): FormFailure<ClientFields> {
  if (error instanceof ApiError) {
    const { name, requestsPerMinute } = error.fields;
    if (error.status === 409 && name) return { fields: { name: (t) => t.admin.clientNameTaken } };
    if (error.status === 400 && (name || requestsPerMinute)) {
      return {
        fields: onlyErrors({
          name: name ? (t) => t.admin.nameRefused : undefined,
          requestsPerMinute: requestsPerMinute
            ? (t) => t.admin.limitWrong(limits.min, limits.max)
            : undefined,
        }),
      };
    }
  }
  return { message: clientError(error) };
}

/** The client is not the one that the administrator sees. */
export class ClientChanged extends Error {
  readonly current: Client;

  constructor(current: Client) {
    super('the client has changed');
    this.name = 'ClientChanged';
    this.current = current;
  }
}

const sameClient = (a: Client, b: Client) =>
  a.name === b.name && a.requestsPerMinute === b.requestsPerMinute && a.isActive === b.isActive;

/** Changes of clients. The answers go to the loaded lists: every request for a new
 * one would spend the limit of the platform in the moderation service. */
export function useClients() {
  const queryClient = useQueryClient();

  async function apply(change: (clients: Client[]) => Client[]) {
    await queryClient.cancelQueries({ ...clientsQuery, exact: true });
    queryClient.setQueryData(clientsQuery.queryKey, (old) => old && change(old));
  }

  return {
    async create(body: ClientInput) {
      const created = await unwrap(api.POST('/admin/moderation-clients', { body }));
      await apply((clients) => [...clients, created]);
      if (!queryClient.getQueryData(clientsQuery.queryKey)) {
        await queryClient.invalidateQueries({ ...clientsQuery, exact: true });
      }
    },

    /** Throws ClientChanged instead of replacing what somebody else has saved. */
    async update(seen: Client, changes: Partial<ClientInput>) {
      const clients = await queryClient.fetchQuery({ ...clientsQuery, staleTime: 0 });
      const current = clients.find(({ id }) => id === seen.id);
      if (current && !sameClient(current, seen)) throw new ClientChanged(current);
      const { name, requestsPerMinute, isActive } = seen;
      const updated = await unwrap(
        api.PUT('/admin/moderation-clients/{clientId}', {
          params: { path: { clientId: seen.id } },
          body: { name, requestsPerMinute, isActive, ...changes },
        }),
      );
      await apply((old) => old.map((other) => (other.id === seen.id ? updated : other)));
      return updated;
    },

    async revokeKey(clientId: string, keyId: string) {
      const params = { path: { clientId, keyId } };
      await unwrap(api.DELETE('/admin/moderation-clients/{clientId}/keys/{keyId}', { params }));
      await queryClient.invalidateQueries(clientKeysQuery(clientId));
    },
  };
}
