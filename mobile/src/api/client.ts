import createClient, { type Middleware } from 'openapi-fetch';
import { closeSession, getSession, subscribe } from '../session/session.ts';
import type { components, paths } from './platform.ts';

export type Comment = components['schemas']['Comment'];
export type Credentials = components['schemas']['Credentials'];
export type Registration = components['schemas']['Registration'];
export type Short = components['schemas']['Short'];
export type Video = components['schemas']['Video'];
export type VideoCard = components['schemas']['VideoCard'];
export type VideoFilter = NonNullable<paths['/videos']['get']['parameters']['query']>;
export type WatchEvent = components['schemas']['WatchEventInput'];
type ErrorBody = components['schemas']['Error'];

const authorization = (token: string) => `Bearer ${token}`;

/** The key of the session, if it belongs to this server. A new address is asked before it
 * is saved, and it must not get the key of the present one. */
function keyFor(server: string | null): string | null {
  const session = getSession();
  return server !== null && session.server === server ? session.token : null;
}

const withSession = (server: string | null): Middleware => ({
  onRequest({ request }) {
    const token = keyFor(server);
    if (token) request.headers.set('Authorization', authorization(token));
    return request;
  },
  onResponse({ request, response }) {
    const token = keyFor(server);
    // An answer to an older key says nothing about the present one.
    const isCurrent = token && request.headers.get('Authorization') === authorization(token);
    if (response.status === 401 && isCurrent) closeSession({ hasEnded: true });
  },
});

export const apiUrl = (server: string) => `${server}/api/v1`;

export function newApi(server: string | null) {
  const client = createClient<paths>({
    baseUrl: apiUrl(server ?? ''),
    // The registration answers with a cookie. The phone would keep it and send it after
    // the user signs out, so cookies are off and only the key counts.
    credentials: 'omit',
    // Looked up on every call, so tests can replace it.
    fetch: (request) => globalThis.fetch(request, { credentials: 'omit' }),
  });
  client.use(withSession(server));
  return client;
}

/** The API of the chosen server. */
export let api = newApi(getSession().server);
let apiServer = getSession().server;
subscribe(() => {
  const { server } = getSession();
  if (server === apiServer) return;
  apiServer = server;
  api = newApi(server);
});

/** A response with an error status. `status` tells the reason. */
export class ApiError extends Error {
  readonly status: number;
  readonly fields: Record<string, string>;
  readonly retryAfterSeconds: number | null;

  constructor(response: Response, body: ErrorBody | undefined) {
    super(body?.error ?? `HTTP ${response.status}`);
    this.name = 'ApiError';
    this.status = response.status;
    this.fields = body?.fields ?? {};
    const retryAfter = Number(response.headers.get('Retry-After'));
    this.retryAfterSeconds = retryAfter > 0 ? retryAfter : null;
  }
}

/** A phone may lose the network without an error, and then an answer never comes. */
const longestWait = 20_000;

type Result<T> = { data?: T; error?: unknown; response: Response };

/** Returns the data or throws: ApiError after a refusal, another error without an answer. */
export async function unwrap<T>(request: Promise<Result<T>>): Promise<T> {
  let timer: ReturnType<typeof setTimeout> | undefined;
  const timeout = new Promise<never>((_resolve, reject) => {
    timer = setTimeout(() => reject(new Error('No answer from the server')), longestWait);
  });
  try {
    const { data, error, response } = await Promise.race([request, timeout]);
    if (!response.ok) throw new ApiError(response, isErrorBody(error) ? error : undefined);
    return data as T;
  } finally {
    clearTimeout(timer);
  }
}

function isErrorBody(value: unknown): value is ErrorBody {
  return typeof value === 'object' && value !== null && 'error' in value;
}

export const hasStatus = (error: unknown, status: number) =>
  error instanceof ApiError && error.status === status;
