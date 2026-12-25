import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { FakeEventSource, mockStreams, removeStreams } from '../test/live.ts';
import { openStream, shareStream } from './stream.ts';

const path = '/notifications/stream';
const closers: (() => void)[] = [];

/** One tab of the browser and everything it has learned. */
function openTab() {
  const log: string[] = [];
  const close = shareStream(path, {
    onEvent: (event) => log.push(event),
    onLive: (isLive) => log.push(isLive ? 'live' : 'off'),
  });
  closers.push(close);
  return { log, close };
}

beforeEach(mockStreams);
afterEach(() => {
  for (const close of closers.splice(0)) close();
  vi.useRealTimers();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  removeStreams();
});

it('has one stream for six tabs', async () => {
  const tabs = Array.from({ length: 6 }, openTab);
  await vi.waitUntil(() => FakeEventSource.opened(path).length > 0);
  const [source] = FakeEventSource.opened(path);
  source?.open();
  source?.say('notification');
  for (const { log } of tabs) {
    await vi.waitFor(() => expect(log).toEqual(['live', 'notification']));
  }
  expect(FakeEventSource.all).toHaveLength(1);

  const late = openTab();
  await vi.waitFor(() => expect(late.log).toEqual(['live']));
});

it('moves the stream to another tab when the first one is closed', async () => {
  const first = openTab();
  const second = openTab();
  await vi.waitUntil(() => FakeEventSource.opened(path).length > 0);
  FakeEventSource.opened(path)[0]?.open();
  await vi.waitFor(() => expect(second.log).toEqual(['live']));

  first.close();
  await vi.waitUntil(() => FakeEventSource.all.length === 2);
  expect(FakeEventSource.opened(path)).toHaveLength(1);
  FakeEventSource.opened(path)[0]?.say('video_status');
  expect(second.log).toContain('video_status');
});

it('opens nothing when the tab is closed before it gets the lock', async () => {
  const request = vi.spyOn(navigator.locks, 'request');
  request.mockImplementationOnce(((_name: string, _options: object, hold: () => unknown) =>
    Promise.resolve().then(hold)) as typeof navigator.locks.request);
  openTab().close();
  await new Promise((resolve) => setTimeout(resolve, 20));
  expect(FakeEventSource.all).toHaveLength(0);
});

it('takes the stream away from a silent tab', async () => {
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
  // The holder of the lock is a tab that is frozen and says nothing.
  void navigator.locks
    .request(`live${path}`, {}, () => new Promise<void>(() => undefined))
    .catch(() => undefined);
  const tab = openTab();
  expect(FakeEventSource.all).toHaveLength(0);
  await vi.advanceTimersByTimeAsync(70_000);
  expect(FakeEventSource.opened(path)).toHaveLength(1);
  FakeEventSource.opened(path)[0]?.open();
  expect(tab.log).toEqual(['live']);
});

it('connects again after a refusal and after a silence', async () => {
  vi.useFakeTimers();
  const log: string[] = [];
  const onRefused = vi.fn();
  closers.push(
    openStream(path, {
      onEvent: (event) => log.push(event),
      onLive: (isLive) => log.push(isLive ? 'live' : 'off'),
      onRefused,
    }),
  );
  FakeEventSource.all[0]?.open();
  FakeEventSource.all[0]?.fail({ refused: false }); // the browser goes on itself
  await vi.advanceTimersByTimeAsync(20_000);
  expect(FakeEventSource.all).toHaveLength(1);
  FakeEventSource.all[0]?.open();

  FakeEventSource.all[0]?.fail({ refused: true });
  expect(onRefused).toHaveBeenCalledOnce();
  await vi.advanceTimersByTimeAsync(8_000);
  expect(FakeEventSource.all).toHaveLength(2);
  FakeEventSource.all[1]?.open();
  expect(log).toEqual(['live', 'off', 'live', 'off', 'live']);

  await vi.advanceTimersByTimeAsync(66_000);
  expect(FakeEventSource.all).toHaveLength(3);
  expect(FakeEventSource.opened(path)).toHaveLength(1);
});
