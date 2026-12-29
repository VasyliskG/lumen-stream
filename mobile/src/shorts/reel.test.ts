import { fitOf, hasPlayer, pageAfter, pageAt } from './reel.ts';

test('a page is reached only when the list stands on it', () => {
  expect(pageAt(0, 800)).toBe(0);
  expect(pageAt(1599, 800)).toBe(2);
  expect(pageAt(400, 800)).toBeNull();
  expect(pageAt(700, 800)).toBeNull();
  expect(pageAt(-10, 800)).toBe(0);
  expect(pageAt(0, 0)).toBeNull();
});

test('a flick leads to one page further, and a slow finger to the nearest one', () => {
  expect(pageAfter(900, 800, -2)).toBe(2);
  expect(pageAfter(1500, 800, 2)).toBe(1);
  expect(pageAfter(100, 800, 2)).toBe(0);
  expect(pageAfter(900, 800, 0)).toBe(1);
  expect(pageAfter(1300, 800, 0.1)).toBe(2);
});

test('a video fills the screen unless too much of it would be lost', () => {
  const screen = { width: 412, height: 830 };
  expect(fitOf({ width: 720, height: 1280 }, screen)).toBe('cover');
  expect(fitOf({ width: 720, height: 800 }, screen)).toBe('contain');
});

const withPlayer = (current: number, settled: number, isSavingData = false) =>
  [0, 1, 2, 3, 4, 5].filter((index) => hasPlayer({ index, current, settled, isSavingData }));

test('the video and its neighbours have players', () => {
  expect(withPlayer(0, 0)).toEqual([0, 1]);
  expect(withPlayer(3, 3)).toEqual([2, 3, 4]);
});

test('during a move no new player comes before an old one goes', () => {
  expect(withPlayer(3, 2)).toEqual([2, 3]);
  expect(withPlayer(5, 2)).toEqual([]);
});

test('nothing is loaded in advance while the phone saves data', () => {
  expect(withPlayer(3, 3, true)).toEqual([3]);
});
