import { act, fireEvent, screen, waitFor } from '@testing-library/react-native';
import { router } from 'expo-router';
import { renderRouter } from 'expo-router/testing-library';
import { AccessibilityInfo, AppState, FlatList, Share, type AppStateStatus } from 'react-native';
import { uk } from '../i18n/uk.ts';
import { closeSession, openSession, setServer } from '../session/session.ts';
import { isSavingData } from '../shorts/dataSaver.ts';
import { players } from './player.tsx';
import { card, fakeServer, page, server, short } from './server.ts';

jest.mock('expo-localization', () => ({ useLocales: () => [{ languageCode: 'uk' }] }));
jest.mock('../shorts/dataSaver.ts', () => ({ isSavingData: jest.fn(() => false) }));

const height = 800;
const titles = ['Перше', 'Друге', 'Третє', 'Четверте', 'П’яте'];
const idOf = (index: number) => `0000000${index}-1111-4111-8111-111111111111`;
const feed = titles.map((title, index) => short(idOf(index), title));
const noContent = { status: 204 };
const me = { id: 'u', email: 'a@example.com', displayName: 'Іван', roles: [], channelId: null };

const routes = {
  'GET /shorts': page(...feed),
  'GET /me': { body: me },
  'GET /history': page({
    video: feed[1]?.video,
    positionMs: 1000,
    isFinished: false,
    watchedAt: '2026-12-20T10:00:00Z',
  }),
  'GET /feed': page({ video: card('regular', 'Звичайне'), source: 'popular' }),
  'GET /categories': { body: [] },
  ...Object.fromEntries(
    feed.flatMap(({ video: { id } }) => [
      [`POST /videos/${id}/watch-events`, noContent],
      [`PUT /videos/${id}/like`, noContent],
      [`GET /videos/${id}/comments`, page()],
    ]),
  ),
};

async function open(initialUrl = '/shorts') {
  await renderRouter('src/app', { initialUrl });
  await layOut();
}
async function layOut() {
  const layout = { nativeEvent: { layout: { x: 0, y: 0, width: 400, height } } };
  await fireEvent(await screen.findByTestId('shorts'), 'layout', layout);
  const list = screen.getByTestId('shorts-list');
  await fireEvent(list, 'layout', layout);
  await fireEvent(list, 'contentSizeChange', 400, height * (titles.length + 1));
}
async function scrollTo(index: number) {
  await fireEvent.scroll(screen.getByTestId('shorts-list'), {
    nativeEvent: {
      contentOffset: { x: 0, y: index * height },
      contentSize: { width: 400, height: height * (titles.length + 1) },
      layoutMeasurement: { width: 400, height },
    },
  });
  // The list draws the new pages a little later.
  await waitFor(() => expect(playerOf(index).playing).toBe(true));
}
const button = (name: string | RegExp) => screen.findByRole('button', { name });
const alive = () => players.filter(({ isReleased }) => !isReleased);
/** The player of a video that is not released. */
function playerOf(index: number) {
  const found = alive().find(({ sources }) => JSON.stringify(sources[0]).includes(idOf(index)));
  if (!found) throw new Error(`No player of ${index}`);
  return found;
}
const eventsOf = (calls: ReturnType<typeof fakeServer>['calls']) =>
  calls
    .filter(({ route }) => route.endsWith('/watch-events'))
    .map(({ route, body }) => {
      const { kind, positionMs } = body as { kind: string; positionMs: number };
      return `${titles[Number(route.charAt('POST /videos/0000000'.length))]} ${kind} ${positionMs}`;
    });

beforeEach(() => {
  players.length = 0;
  jest.mocked(isSavingData).mockReturnValue(false);
  setServer(server);
  closeSession({ hasEnded: false });
});

test('only the video on the screen plays, in a circle, and the next one is ready', async () => {
  fakeServer(routes);
  await open();
  expect(alive()).toHaveLength(2);
  expect(playerOf(0)).toMatchObject({ playing: true, loop: true });
  expect(playerOf(1).playing).toBe(false);

  const next = playerOf(1);
  await scrollTo(1);
  expect(playerOf(1)).toBe(next);
  expect(next.playing).toBe(true);
  expect(playerOf(0).playing).toBe(false);

  await scrollTo(2);
  await waitFor(() => expect(alive()).toHaveLength(3));
  expect(playerOf(3).playing).toBe(false);
});

test('while the phone saves data only the current video is loaded', async () => {
  jest.mocked(isSavingData).mockReturnValue(true);
  fakeServer(routes);
  await open();
  await scrollTo(1);
  expect(alive()).toHaveLength(1);
  expect(playerOf(1).playing).toBe(true);
});

test('a touch stops the video and the next touch starts it again', async () => {
  fakeServer(routes);
  await open();
  await fireEvent.press(screen.getByTestId('short'));
  expect(await screen.findByTestId('short-paused')).toBeOnTheScreen();
  expect(playerOf(0).playing).toBe(false);
  await fireEvent.press(screen.getByTestId('short'));
  await waitFor(() => expect(playerOf(0).playing).toBe(true));
  expect(screen.queryByTestId('short-paused')).toBeNull();
});

test('two touches like the video and never take the like back', async () => {
  openSession('key-1');
  const { calls } = fakeServer(routes);
  await open();
  const touchTwice = async () => {
    await fireEvent.press(screen.getByTestId('short'));
    await fireEvent.press(screen.getByTestId('short'));
  };
  await touchTwice();
  expect(await button(uk.social.likes(5))).toBeSelected();
  await touchTwice();
  expect(await button(uk.social.likes(5))).toBeSelected();
  expect(calls.filter(({ route }) => route.endsWith('/like'))).toHaveLength(1);
  expect(playerOf(0).playing).toBe(true);
});

test('every round is a new viewing, and a quick move on is a skip', async () => {
  openSession('key-1');
  const { calls } = fakeServer(routes);
  await open();
  const first = playerOf(0);
  first.duration = 20;
  await act(async () => first.emit('playingChange', { isPlaying: true }));
  await act(async () => first.emit('playToEnd'));
  await scrollTo(1);
  const second = playerOf(1);
  await act(async () => second.emit('playingChange', { isPlaying: true }));
  await scrollTo(2);
  // A late event of the player that has just stopped opens no viewing.
  await act(async () => second.emit('playingChange', { isPlaying: true }));
  await waitFor(() =>
    expect(eventsOf(calls)).toEqual([
      'Перше start 0',
      'Перше finish 20000',
      'Перше start 0',
      'Друге start 0',
      'Друге skip 0',
    ]),
  );
  const views = calls
    .filter(({ route }) => route.includes(idOf(0)) && route.endsWith('/watch-events'))
    .map(({ body }) => (body as { viewId: string }).viewId);
  expect(views[0]).toBe(views[1]);
  expect(views[2]).not.toBe(views[1]);
});

test('another tab releases the players, and the video goes on from the same place', async () => {
  fakeServer(routes);
  await open();
  const player = playerOf(0);
  await act(async () => {
    player.currentTime = 7;
    player.emit('timeUpdate', {
      currentTime: 7,
      bufferedPosition: 9,
      currentLiveTimestamp: null,
      currentOffsetFromLive: null,
    });
  });
  await act(async () => router.navigate('/'));
  expect(alive()).toHaveLength(0);
  await act(async () => router.navigate('/shorts'));
  expect(playerOf(0)).toMatchObject({ currentTime: 7, playing: true });
});

test('in the background the video stops even while it loads', async () => {
  const listen = jest.mocked(AppState.addEventListener);
  listen.mockClear();
  const change = (state: AppStateStatus) =>
    act(async () => listen.mock.calls.forEach(([, listener]) => listener(state)));
  fakeServer(routes);
  await open();
  playerOf(0).status = 'loading';
  await change('background');
  expect(playerOf(0).playing).toBe(false);
  await change('active');
  expect(playerOf(0).playing).toBe(true);
});

test('a short video from the history opens in the feed that begins with it', async () => {
  openSession('key-1');
  const asked: (string | null)[] = [];
  fakeServer({
    ...routes,
    'GET /shorts': ({ url }) => {
      asked.push(new URL(url).searchParams.get('start'));
      return page(...feed.slice(1));
    },
  });
  await renderRouter('src/app', { initialUrl: '/history' });
  await fireEvent.press(await screen.findByRole('link', { name: /Друге/ }));
  await layOut();
  expect(asked).toEqual([idOf(1)]);
  expect(playerOf(1).playing).toBe(true);
  await fireEvent.press(await button(uk.mobile.shorts.back));
  expect(await screen.findByRole('link', { name: /Друге/ })).toBeOnTheScreen();
  expect(alive()).toHaveLength(0);
});

test('a short video that is gone is explained', async () => {
  fakeServer({ ...routes, 'GET /shorts': { status: 404, body: { error: 'not found' } } });
  await renderRouter('src/app', { initialUrl: `/shorts/${idOf(0)}` });
  expect(await screen.findByText(uk.mobile.goneTitle)).toBeOnTheScreen();
});

test('the comments open over the video, which goes on', async () => {
  fakeServer(routes);
  await open();
  await fireEvent.press(await button(uk.mobile.shorts.comments(2)));
  expect(await screen.findByText(uk.social.noComments)).toBeOnTheScreen();
  expect(playerOf(0).playing).toBe(true);
  await fireEvent.press(await button(uk.common.close));
  expect(screen.queryByTestId('comments')).toBeNull();
});

test('sharing gives the address of the video on the site', async () => {
  const share = jest
    .spyOn(Share, 'share')
    .mockResolvedValue({ action: 'sharedAction', activityType: undefined });
  fakeServer(routes);
  await open();
  await fireEvent.press(await button(uk.mobile.shorts.share));
  expect(share).toHaveBeenCalledWith({
    message: `${server}/videos/${idOf(0)}`,
    title: 'Перше',
  });
});

test('with a screen reader buttons lead to the other videos, and only one is read', async () => {
  jest.mocked(AccessibilityInfo.isScreenReaderEnabled).mockResolvedValueOnce(true);
  fakeServer(routes);
  await open();
  expect(screen.queryByRole('button', { name: uk.mobile.shorts.previous })).toBeNull();
  // The next slide is drawn, but it is hidden from the reader.
  expect(screen.getAllByRole('button', { name: uk.mobile.shorts.next })).toHaveLength(1);
  await fireEvent.press(await button(uk.mobile.shorts.next));
  expect(await button(/^Друге/)).toBeOnTheScreen();
  expect(screen.queryByRole('button', { name: /^Перше/ })).toBeNull();
  expect(playerOf(1).playing).toBe(true);
  await fireEvent.press(await button(uk.mobile.shorts.previous));
  expect(await button(/^Перше/)).toBeOnTheScreen();
});

test('a broken video is loaded again twice, and then the viewer decides', async () => {
  fakeServer(routes);
  await open();
  const player = playerOf(0);
  for (let count = 0; count < 3; count++) {
    await act(async () => player.emit('statusChange', { status: 'error' }));
  }
  expect(player.sources).toHaveLength(3);
  expect(await screen.findByText(uk.watch.playbackFailed)).toBeOnTheScreen();
  await fireEvent.press(await button(uk.common.tryAgain));
  expect(player.sources).toHaveLength(4);
  expect(player.playing).toBe(true);
});

test('a like during the loading of the next page is not lost with it', async () => {
  openSession('key-1');
  const answers: (() => void)[] = [];
  fakeServer({
    ...routes,
    'GET /shorts': ({ url }) =>
      new URL(url).searchParams.has('cursor')
        ? new Promise((resolve) => answers.push(() => resolve(page(...feed.slice(2)))))
        : { body: { items: feed.slice(0, 2), nextCursor: 'next' } },
  });
  await open();
  await waitFor(() => expect(answers).toHaveLength(1));
  await fireEvent.press(await button(uk.social.likes(4)));
  expect(await button(uk.social.likes(5))).toBeSelected();
  // The first answer is dropped, and the page is asked for again.
  await waitFor(() => expect(answers).toHaveLength(2));
  await act(async () => answers.forEach((answer) => answer()));
  expect(await button(uk.social.likes(5))).toBeSelected();
  await scrollTo(1);
  await scrollTo(2);
  expect(await button(/^Третє/)).toBeOnTheScreen();
});

test('a flick that the phone took back is brought to the next video', async () => {
  const scroll = jest.spyOn(FlatList.prototype, 'scrollToOffset').mockImplementation(() => {});
  fakeServer(routes);
  await open();
  scroll.mockClear();
  const list = screen.getByTestId('shorts-list');
  const event = (y: number, speed = 0) => ({
    nativeEvent: {
      contentOffset: { x: 0, y },
      velocity: { x: 0, y: speed },
      contentSize: { width: 400, height: height * (titles.length + 1) },
      layoutMeasurement: { width: 400, height },
    },
  });
  await fireEvent(list, 'scrollBeginDrag', event(0));
  await fireEvent(list, 'scrollEndDrag', event(200, -2));
  await fireEvent(list, 'momentumScrollEnd', event(0));
  expect(scroll).toHaveBeenCalledWith({ offset: height, animated: true });

  scroll.mockClear();
  await fireEvent(list, 'scrollEndDrag', event(200, -2));
  await fireEvent(list, 'momentumScrollEnd', event(height));
  expect(scroll).not.toHaveBeenCalled();
  scroll.mockRestore();
});
