import type { WatchEvent } from '../api/client.ts';
import { trackWatching } from './trackWatching.ts';

function watch() {
  const events: WatchEvent[] = [];
  let clock = 0;
  let views = 0;
  const tracker = trackWatching(
    (event) => events.push(event),
    () => `view-${++views}`,
    () => clock,
  );
  return { events, tracker, wait: (ms: number) => (clock += ms) };
}

const summary = (events: WatchEvent[]) =>
  events.map(({ viewId, kind, positionMs }) => `${viewId} ${kind} ${positionMs}`);

test('reports the start once and the position every ten seconds', () => {
  const { events, tracker, wait } = watch();
  tracker.playing(0);
  for (let second = 1; second <= 21; second++) {
    wait(1000);
    tracker.moved(second * 1000);
  }
  expect(summary(events)).toEqual([
    'view-1 start 0',
    'view-1 progress 10000',
    'view-1 progress 20000',
  ]);
});

test('a wait for the network goes on with the same viewing', () => {
  const { events, tracker } = watch();
  tracker.playing(0);
  tracker.paused(4000);
  tracker.playing(4000);
  expect(new Set(events.map(({ viewId }) => viewId))).toEqual(new Set(['view-1']));
  expect(events.filter(({ kind }) => kind === 'start')).toHaveLength(1);
});

test('the same position is not sent twice when the application closes after a pause', () => {
  const { events, tracker } = watch();
  tracker.playing(0);
  tracker.paused(3200.4);
  tracker.flush();
  expect(summary(events)).toEqual(['view-1 start 0', 'view-1 progress 3200']);
});

test('closing the application sends the last known position', () => {
  const { events, tracker, wait } = watch();
  tracker.playing(0);
  wait(4000);
  tracker.moved(4000);
  tracker.flush();
  expect(summary(events).at(-1)).toBe('view-1 progress 4000');
});

test('playing again after the end is a new viewing', () => {
  const { events, tracker } = watch();
  tracker.playing(0);
  tracker.ended(60_000);
  tracker.paused(60_000);
  tracker.playing(0);
  expect(summary(events)).toEqual(['view-1 start 0', 'view-1 finish 60000', 'view-2 start 0']);
});

test('a video that never played reports nothing', () => {
  const { events, tracker } = watch();
  tracker.moved(30_000);
  tracker.paused(30_000);
  tracker.flush();
  expect(events).toEqual([]);
});

test('going on right after the start is a skip, and coming back is a new viewing', () => {
  const { events, tracker } = watch();
  tracker.playing(0);
  tracker.moved(1500);
  tracker.left(true);
  tracker.playing(0);
  expect(summary(events)).toEqual(['view-1 start 0', 'view-1 skip 1500', 'view-2 start 0']);
});

test('only going on to the next video in the first three seconds is a skip', () => {
  const later = watch();
  later.tracker.playing(0);
  later.tracker.moved(3000);
  later.tracker.left(true);
  expect(summary(later.events).at(-1)).toBe('view-1 progress 3000');

  const back = watch();
  back.tracker.playing(0);
  back.tracker.moved(1500);
  back.tracker.left(false);
  expect(summary(back.events).at(-1)).toBe('view-1 progress 1500');
});

test('a video that was watched to the end is not skipped in its next round', () => {
  const { events, tracker } = watch();
  tracker.playing(0);
  tracker.ended(20_000);
  tracker.playing(0);
  tracker.moved(1000);
  tracker.left(true);
  expect(summary(events)).toEqual([
    'view-1 start 0',
    'view-1 finish 20000',
    'view-2 start 0',
    'view-2 progress 1000',
  ]);
});

test('passing a video again is not a skip, also after the list has freed its page', () => {
  const events: WatchEvent[] = [];
  const memory = { isWatched: false };
  const visit = (positionMs: number) => {
    const tracker = trackWatching(
      (event) => events.push(event),
      () => 'view',
      Date.now,
      memory,
    );
    tracker.playing(0);
    tracker.moved(positionMs);
    tracker.left(true);
  };
  visit(10_000);
  visit(1000);
  expect(events.map(({ kind }) => kind)).toEqual(['start', 'progress', 'start', 'progress']);
});

test('a short video that did not start before the viewer left reports nothing', () => {
  const { events, tracker } = watch();
  tracker.left(true);
  tracker.flush();
  expect(events).toEqual([]);
});
