import { act, fireEvent, screen, waitFor } from '@testing-library/react-native';
import { renderRouter } from 'expo-router/testing-library';
import * as SecureStore from 'expo-secure-store';
import { Appearance } from 'react-native';
import { en } from '../i18n/en.ts';
import { uk } from '../i18n/uk.ts';
import { closeSession, getSession, openSession, setServer } from '../session/session.ts';
import { players } from './player.tsx';
import { card, fakeServer, page, server, video } from './server.ts';

jest.mock('expo-localization', () => ({ useLocales: () => [{ languageCode: 'uk' }] }));

const id = '11111111-1111-4111-8111-111111111111';
const watch = `/videos/${id}`;
const noContent = { status: 204 };
const unauthorized = { status: 401, body: { error: 'no session' } };
const master = {
  text: '#EXT-X-STREAM-INF:NAME="720p"\n720.m3u8\n#EXT-X-STREAM-INF:NAME="360p"\n360.m3u8',
};
const channel = {
  id: 'channel-1',
  handle: 'olena',
  title: 'Канал Олени',
  description: '',
  subscriberCount: 1,
  isSubscribed: false,
  check: null,
};
const me = { id: 'u', email: 'a@example.com', displayName: 'Іван', roles: [], channelId: null };

const videoRoutes = {
  [`GET ${watch}`]: { body: video(id, 'Нічний потяг') },
  [`GET ${watch}/hls/master.m3u8`]: master,
  [`GET ${watch}/similar`]: { body: [] },
  [`GET ${watch}/comments`]: page(),
  [`POST ${watch}/watch-events`]: noContent,
  'GET /channels/channel-1': { body: channel },
  'GET /me': { body: me },
  'GET /history': page(),
  'GET /feed': page({ video: card(id, 'Нічний потяг'), source: 'popular' }),
  'GET /categories': { body: [] },
};

const open = (initialUrl: string) => renderRouter('src/app', { initialUrl });
const button = (name: string | RegExp) => screen.findByRole('button', { name });
const lastPlayer = () => {
  const player = players.at(-1);
  if (!player) throw new Error('No player');
  return player;
};

beforeEach(() => {
  players.length = 0;
  setServer(server);
  closeSession({ hasEnded: false });
});

test('without the network the home page explains it and loads after a retry', async () => {
  const { routes } = fakeServer({});
  await open('/');
  expect(await screen.findByText(uk.common.offline, {}, { timeout: 4000 })).toBeOnTheScreen();
  Object.assign(routes, videoRoutes);
  await fireEvent.press(await button(uk.common.tryAgain));
  expect(await screen.findByRole('link', { name: /Нічний потяг/ })).toBeOnTheScreen();
});

test('a video that is hidden while it plays gives way to an explanation', async () => {
  const { routes } = fakeServer(videoRoutes);
  await open(watch);
  expect(await screen.findByTestId('player')).toBeOnTheScreen();
  routes[`GET ${watch}`] = { status: 404, body: { error: 'not found' } };
  await act(async () => lastPlayer().emit('statusChange', { status: 'error' }));
  expect(await screen.findByText(uk.mobile.goneTitle)).toBeOnTheScreen();
  expect(screen.queryByTestId('player')).toBeNull();
});

test('a broken video is loaded again twice, and then the viewer decides', async () => {
  fakeServer(videoRoutes);
  await open(watch);
  await screen.findByTestId('player');
  const player = lastPlayer();
  await act(async () => player.emit('statusChange', { status: 'error' }));
  await act(async () => player.emit('statusChange', { status: 'error' }));
  expect(player.sources).toHaveLength(3);
  expect(player.currentTime).toBe(30);
  await act(async () => player.emit('statusChange', { status: 'error' }));
  expect(await screen.findByText(uk.watch.playbackFailed)).toBeOnTheScreen();
  await fireEvent.press(await button(uk.common.tryAgain));
  expect(player.sources).toHaveLength(4);
});

test('the video starts from the saved place, and the events go to the server', async () => {
  openSession('key-1');
  const { calls } = fakeServer(videoRoutes);
  await open(watch);
  await screen.findByTestId('player');
  const player = lastPlayer();
  expect(player.currentTime).toBe(30);
  await act(async () => player.emit('playingChange', { isPlaying: true }));
  player.currentTime = 34;
  await act(async () => player.emit('playingChange', { isPlaying: false }));
  await waitFor(() => {
    const events = calls.filter(({ route }) => route.endsWith('/watch-events'));
    expect(events.map(({ body }) => body)).toMatchObject([
      { kind: 'start', positionMs: 30_000 },
      { kind: 'progress', positionMs: 34_000 },
    ]);
  });
});

test('a guest sends no events, and the player gets no key', async () => {
  const { calls } = fakeServer(videoRoutes);
  await open(watch);
  await screen.findByTestId('player');
  await act(async () => lastPlayer().emit('playingChange', { isPlaying: true }));
  expect(calls.some(({ route }) => route.endsWith('/watch-events'))).toBe(false);
  expect(lastPlayer().sources[0]).toMatchObject({ headers: undefined });
});

test('a deleted comment that holds replies is shown as deleted', async () => {
  const comment = {
    id: 'comment-1',
    threadId: null,
    author: { id: '00000000-0000-0000-0000-000000000000', displayName: '' },
    body: '',
    status: 'published',
    isDeleted: true,
    replyToName: null,
    replyCount: 1,
    hasOwnHiddenReplies: false,
    createdAt: '2026-12-20T10:00:00Z',
    updatedAt: '2026-12-20T10:00:00Z',
  };
  fakeServer({ ...videoRoutes, [`GET ${watch}/comments`]: page(comment) });
  await open(`/videos/${id}`);
  expect(await screen.findByText('Коментар видалено')).toBeVisible();
});

test('another quality goes on from the same moment', async () => {
  fakeServer(videoRoutes);
  await open(watch);
  await fireEvent.press(await screen.findByRole('radio', { name: `${uk.watch.quality}: 360p` }));
  const player = lastPlayer();
  expect(player.sources.at(-1)).toMatchObject({ uri: `${server}/api/v1${watch}/hls/360.m3u8` });
  expect(player.currentTime).toBe(30);
});

test('a like is shown at once and taken back when the server refuses', async () => {
  openSession('key-1');
  let refuse = () => {};
  fakeServer({
    ...videoRoutes,
    [`PUT ${watch}/like`]: () =>
      new Promise((resolve) => (refuse = () => resolve({ status: 500, body: { error: '' } }))),
  });
  await open(watch);
  await fireEvent.press(await button(uk.social.likes(4)));
  expect(await button(uk.social.likes(5))).toBeSelected();
  await act(async () => refuse());
  expect(await button(uk.social.likes(4))).not.toBeSelected();
  expect(await screen.findByText(uk.common.serverDown)).toBeOnTheScreen();
});

test('a guest who likes a video is asked to sign in', async () => {
  fakeServer(videoRoutes);
  await open(watch);
  await fireEvent.press(await button(uk.social.likes(4)));
  expect(await screen.findByLabelText(uk.auth.email)).toBeOnTheScreen();
});

test('a session that was closed on the site is explained', async () => {
  openSession('key-1');
  fakeServer({ ...videoRoutes, [`PUT ${watch}/like`]: unauthorized });
  await open(watch);
  await fireEvent.press(await button(uk.social.likes(4)));
  expect(await screen.findByText(uk.common.sessionExpired)).toBeOnTheScreen();
  expect(getSession().token).toBeNull();
});

test('signing out leaves nothing of the user on the screen', async () => {
  openSession('key-1');
  fakeServer({ ...videoRoutes, 'POST /auth/logout': noContent });
  await open('/account');
  expect(await screen.findByText('Іван')).toBeOnTheScreen();
  await fireEvent.press(await button(uk.common.signOut));
  expect(await screen.findByText(uk.mobile.guest)).toBeOnTheScreen();
  expect(screen.queryByText('Іван')).toBeNull();
});

test('a new address is checked without the key of the present server', async () => {
  openSession('key-1');
  const { calls } = fakeServer({
    ...videoRoutes,
    'GET /version': { status: 401, body: { error: '' } },
  });
  await open('/server');
  await fireEvent.changeText(await screen.findByLabelText(uk.mobile.server), 'other.test');
  await fireEvent.press(await button(uk.mobile.connect));
  expect(await screen.findByText(uk.mobile.serverUnknown)).toBeOnTheScreen();
  const check = calls.find(({ route }) => route === 'GET /version');
  expect(check).toMatchObject({ authorization: null });
  // The refusal of another server does not end the session either.
  expect(getSession()).toMatchObject({ server, token: 'key-1', hasEnded: false });
});

test('a guest chooses the language and the theme, and can follow the phone again', async () => {
  const setColorScheme = jest.spyOn(Appearance, 'setColorScheme');
  fakeServer(videoRoutes);
  await open('/account');
  const choose = async (name: string) =>
    fireEvent.press(await screen.findByRole('radio', { name }));

  await choose(`${uk.mobile.language}: English`);
  expect(await screen.findByText(en.mobile.guest)).toBeOnTheScreen();
  expect(SecureStore.getItem('language')).toBe('en');
  await choose(`${en.common.theme}: ${en.common.themes.dark}`);
  expect(setColorScheme).toHaveBeenLastCalledWith('dark');
  expect(SecureStore.getItem('theme')).toBe('dark');

  await choose(`${en.common.theme}: ${en.common.themes.system}`);
  expect(setColorScheme).toHaveBeenLastCalledWith('auto');
  await choose(`${en.mobile.language}: ${en.common.themes.system}`);
  expect(await screen.findByText(uk.mobile.guest)).toBeOnTheScreen();
  expect(SecureStore.getItem('language')).toBeNull();
  expect(SecureStore.getItem('theme')).toBeNull();
});

test('the saved theme is applied after a restart', () => {
  jest.isolateModules(() => {
    // A new start of the application: its modules, with the storage, are new too.
    const storage = jest.requireMock<typeof SecureStore>('expo-secure-store');
    const phone = jest.requireActual<{ Appearance: typeof Appearance }>('react-native');
    const setColorScheme = jest.spyOn(phone.Appearance, 'setColorScheme');
    storage.setItem('theme', 'dark');
    jest.requireActual('../settings/settings.ts');
    expect(setColorScheme.mock.calls).toEqual([['dark']]);
  });
});
