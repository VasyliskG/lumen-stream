import Constants from 'expo-constants';
import * as SecureStore from 'expo-secure-store';
import { useSyncExternalStore } from 'react';

type Session = {
  /** The address of the platform without a path, or null until the user enters it. */
  server: string | null;
  /** The key of the session, or null for a guest. */
  token: string | null;
  /** The server has closed the session, for example after a sign-out on the site. */
  hasEnded: boolean;
};

const serverKey = 'server';
const tokenKey = 'session';

const settings = (Constants.expoConfig?.extra ?? {}) as {
  isDevelopment?: boolean;
  serverUrl?: string | null;
};
/** Only this version may use HTTP without encryption. */
export const isDevelopment = settings.isDevelopment === true;

let session = load();
const listeners = new Set<() => void>();

function read(key: string): string | null {
  try {
    return SecureStore.getItem(key);
  } catch {
    return null; // for example, the phone was restored from a copy without its keys
  }
}

/** The phone encrypts the value. If it cannot, the value works until the application stops. */
function write(key: string, value: string | null) {
  const saved = value === null ? SecureStore.deleteItemAsync(key) : save(key, value);
  saved.catch(() => undefined);
}

async function save(key: string, value: string) {
  SecureStore.setItem(key, value);
}

function load(): Session {
  const server = read(serverKey) ?? settings.serverUrl ?? null;
  return { server, token: server && readToken(server), hasEnded: false };
}

/** A key is saved with its server, so another server never gets it. */
function readToken(server: string): string | null {
  try {
    const saved: unknown = JSON.parse(read(tokenKey) ?? 'null');
    if (typeof saved !== 'object' || saved === null) return null;
    const { server: owner, token } = saved as { server?: unknown; token?: unknown };
    return owner === server && typeof token === 'string' ? token : null;
  } catch {
    return null;
  }
}

function change(next: Session) {
  session = next;
  for (const listener of listeners) listener();
}

export const getSession = () => session;

export function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

export const useSession = () => useSyncExternalStore(subscribe, getSession);

export function setServer(server: string) {
  if (server === session.server) return;
  write(serverKey, server);
  write(tokenKey, null);
  change({ server, token: null, hasEnded: false });
}

export function openSession(token: string) {
  write(tokenKey, JSON.stringify({ server: session.server, token }));
  change({ ...session, token, hasEnded: false });
}

/** Forgets the key. `hasEnded` tells that it was not the choice of the user. */
export function closeSession({ hasEnded }: { hasEnded: boolean }) {
  write(tokenKey, null);
  change({ ...session, token: null, hasEnded });
}

export function hideEnded() {
  change({ ...session, hasEnded: false });
}
