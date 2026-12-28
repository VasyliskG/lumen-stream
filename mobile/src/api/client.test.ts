import * as SecureStore from 'expo-secure-store';
import { closeSession, getSession, openSession, setServer } from '../session/session.ts';
import { signIn, signOut } from '../session/signIn.ts';
import { fakeServer, server } from '../test/server.ts';
import { api, unwrap } from './client.ts';

beforeEach(() => {
  setServer(server);
  closeSession({ hasEnded: false });
});

const user = { id: 'u', email: 'a@example.com', displayName: 'A', roles: [], channelId: null };

test('the key goes to the secure storage and into the next requests', async () => {
  const { calls } = fakeServer({
    'POST /auth/token': { body: { token: 'key-1', expiresAt: '', user } },
    'GET /me': { body: user },
  });
  await signIn({ email: 'a@example.com', password: 'long password' });
  await unwrap(api.GET('/me'));
  expect(calls.map(({ authorization }) => authorization)).toEqual([null, 'Bearer key-1']);
  expect(SecureStore.getItem('session')).toBe(JSON.stringify({ server, token: 'key-1' }));
});

test('a session that was closed on the site ends here too', async () => {
  openSession('key-1');
  fakeServer({ 'GET /me': { status: 401, body: { error: 'no session' } } });
  await expect(unwrap(api.GET('/me'))).rejects.toMatchObject({ status: 401 });
  expect(getSession()).toMatchObject({ token: null, hasEnded: true });
});

test('a late answer to an old key does not end the new session', async () => {
  openSession('old');
  let answer: (value: object) => void = () => {};
  fakeServer({ 'GET /me': () => new Promise((resolve) => (answer = resolve)) });
  const request = api.GET('/me');
  await new Promise(process.nextTick);
  openSession('new');
  answer({ status: 401, body: { error: 'no session' } });
  await request;
  expect(getSession()).toMatchObject({ token: 'new', hasEnded: false });
});

test('a wrong password is not an ended session', async () => {
  fakeServer({ 'POST /auth/token': { status: 401, body: { error: 'wrong' } } });
  await expect(signIn({ email: 'a@example.com', password: 'x' })).rejects.toMatchObject({
    status: 401,
  });
  expect(getSession().hasEnded).toBe(false);
});

test('another server does not get the key', async () => {
  openSession('key-1');
  setServer('https://other.test');
  const { calls } = fakeServer({ 'GET /me': { status: 401, body: { error: '' } } });
  await api.GET('/me');
  expect(calls[0]?.authorization).toBeNull();
});

test('signing out without the network keeps the session', async () => {
  openSession('key-1');
  fakeServer({});
  await expect(signOut()).rejects.toThrow();
  expect(getSession().token).toBe('key-1');
});

test('signing out of a closed session is not an error', async () => {
  openSession('key-1');
  fakeServer({ 'POST /auth/logout': { status: 401, body: { error: '' } } });
  await signOut();
  expect(getSession()).toMatchObject({ token: null, hasEnded: false });
});

test('a silent network is an error after a while', async () => {
  jest.useFakeTimers();
  fakeServer({ 'GET /me': () => new Promise(() => {}) });
  const request = expect(unwrap(api.GET('/me'))).rejects.toThrow('No answer');
  await jest.advanceTimersByTimeAsync(20_000);
  await request;
  jest.useRealTimers();
});
