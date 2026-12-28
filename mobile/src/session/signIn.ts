import { Platform } from 'react-native';
import { api, hasStatus, unwrap, type Credentials, type Registration } from '../api/client.ts';
import { closeSession, openSession } from './session.ts';

/** Tells the sessions of one user apart. */
function deviceName(): string {
  const { constants } = Platform;
  const model = 'Model' in constants ? String(constants.Model) : '';
  return (model || Platform.OS).slice(0, 100);
}

export async function signIn({ email, password }: Credentials) {
  const { token } = await unwrap(
    api.POST('/auth/token', { body: { email, password, deviceName: deviceName() } }),
  );
  openSession(token);
}

export async function register(body: Registration) {
  await unwrap(api.POST('/auth/register', { body }));
}

export async function signOut() {
  try {
    await unwrap(api.POST('/auth/logout'));
  } catch (error) {
    // The session is already closed, which is what the user wants.
    if (!hasStatus(error, 401)) throw error;
  }
  closeSession({ hasEnded: false });
}
