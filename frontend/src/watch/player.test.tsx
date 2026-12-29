import { act, fireEvent, screen, waitFor, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Video, VideoCard } from '../api/client.ts';
import { mockServer, openPage, user } from '../test/app.tsx';

/** Stands for hls.js: jsdom cannot play videos. */
const { FakeHls } = vi.hoisted(() => {
  class FakeHls {
    static Events = {};
    static isSupported = () => true;
    on = vi.fn();
    once = vi.fn();
    loadSource = vi.fn();
    attachMedia = vi.fn();
    destroy = vi.fn();
  }
  return { FakeHls };
});
vi.mock('hls.js/light', () => ({ default: FakeHls }));

const video: Video = {
  id: 'v1',
  title: 'Похід на Говерлу',
  description: '',
  status: 'published',
  channel: { id: 'c1', handle: 'karpaty', title: 'Карпати щодня' },
  category: { id: 7, slug: 'travel', name: 'Подорожі', nameEn: 'Travel' },
  tags: [],
  thumbnailUrl: null,
  durationMs: 200_000,
  viewCount: 1,
  likeCount: 0,
  isLiked: false,
  resumeAtMs: null,
  publishedAt: '2026-12-24T09:00:00Z',
};
const card = (id: string, title: string): VideoCard => ({
  id,
  title,
  channel: video.channel,
  thumbnailUrl: null,
  durationMs: 60_000,
  isShort: false,
  viewCount: 5,
  publishedAt: '2026-12-20T09:00:00Z',
});

/** Gives the element the state that a browser would keep for it. */
function mockMedia(element: HTMLVideoElement) {
  const media = {
    paused: true,
    ended: false,
    seeking: false,
    readyState: 4,
    duration: 200,
    currentTime: 100,
    volume: 1,
    muted: false,
    buffered: { length: 0 },
  };
  const seeks: number[] = [];
  for (const key of Object.keys(media) as (keyof typeof media)[]) {
    Object.defineProperty(element, key, {
      get: () => media[key],
      set: (value: never) => {
        media[key] = value;
        if (key === 'currentTime') seeks.push(value);
        fireEvent(element, new Event(key === 'currentTime' ? 'seeking' : 'volumechange'));
      },
    });
  }
  const change = (event: string, next: Partial<typeof media> = {}) => {
    Object.assign(media, next);
    fireEvent(element, new Event(event));
  };
  element.play = () => {
    change('play', { paused: false });
    return Promise.resolve();
  };
  element.pause = () => change('pause', { paused: true });
  change('loadedmetadata');
  return { media, seeks, change };
}

async function open(address = '/videos/v1', extra: Parameters<typeof mockServer>[0] = {}) {
  mockServer({
    'GET /me': { status: 200, body: user },
    'GET /videos/v1': { status: 200, body: video },
    'GET /videos/v1/similar': { status: 200, body: [card('s1', 'Озеро Синевир')] },
    'GET /videos/v1/comments': { status: 200, body: { items: [], nextCursor: null } },
    'GET /channels/c1': { status: 200, body: { ...video.channel, isSubscribed: false } },
    'POST /videos/v1/watch-events': { status: 204 },
    ...extra,
  });
  const page = openPage(address);
  const element = await screen.findByLabelText<HTMLVideoElement>(video.title);
  await screen.findByLabelText('Ваш коментар');
  const player = screen.getByRole('group', { name: 'Відеоплеєр' });
  return { ...page, element, player, ...mockMedia(element) };
}

beforeEach(() => vi.stubGlobal('scrollTo', vi.fn()));
afterEach(() => {
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

it('listens to the keys anywhere on the page and with any layout', async () => {
  const { media } = await open();
  const press = (key: string, code = '') => fireEvent.keyDown(document.body, { key, code });

  press(' ');
  expect(media.paused).toBe(false);
  press('л', 'KeyK');
  expect(media.paused).toBe(true);
  press('ArrowRight');
  expect(media.currentTime).toBe(105);
  press('ArrowLeft');
  press('j', 'KeyJ');
  expect(media.currentTime).toBe(90);
  press('д', 'KeyL');
  expect(media.currentTime).toBe(100);
  press('3', 'Digit3');
  expect(media.currentTime).toBe(60);
  press('0', 'Numpad0');
  press('ArrowLeft');
  expect(media.currentTime).toBe(0);
  press('m', 'KeyM');
  expect(media.muted).toBe(true);
  expect(screen.getByRole('button', { name: 'Увімкнути звук' })).toBeInTheDocument();
});

it('changes the volume with the arrows only inside the player', async () => {
  const { media, player } = await open();
  expect(fireEvent.keyDown(document.body, { key: 'ArrowDown' })).toBe(true);
  expect(media.volume).toBe(1);
  expect(fireEvent.keyDown(player, { key: 'ArrowDown' })).toBe(false);
  expect(media.volume).toBe(0.95);
});

it('leaves the keys to a comment, to buttons and to the browser', async () => {
  const { media, seeks, actions } = await open();
  const comment = screen.getByLabelText('Ваш коментар');
  await actions.type(comment, 'km 5 fjl{ArrowLeft}');
  expect(comment).toHaveValue('km 5 fjl');
  fireEvent.keyDown(document.body, { key: 'k', code: 'KeyK', ctrlKey: true });
  // The space bar presses the focused button, so the player must not hear it.
  fireEvent.keyDown(screen.getByRole('button', { name: 'Подобається · 0' }), { key: ' ' });
  expect(media).toMatchObject({ paused: true, muted: false });
  expect(seeks).toEqual([]);
});

it('does not repeat a switch while its key is held', async () => {
  const { media } = await open();
  fireEvent.keyDown(document.body, { key: 'k' });
  fireEvent.keyDown(document.body, { key: 'k', repeat: true });
  expect(media.paused).toBe(false);
});

it('has a timeline that says the time in words and moves with the keys', async () => {
  const { media } = await open();
  const timeline = screen.getByRole('slider', { name: 'Перемотування' });
  expect(timeline).toHaveAttribute('max', '200');
  expect(timeline).toHaveValue('100');
  expect(timeline).toHaveAttribute(
    'aria-valuetext',
    '1 хвилина 40 секунд, усього 3 хвилини 20 секунд',
  );
  fireEvent.keyDown(timeline, { key: 'ArrowRight' });
  expect(media.currentTime).toBe(105);
  fireEvent.keyDown(timeline, { key: 'ArrowDown' });
  expect(media.currentTime).toBe(100);
  fireEvent.change(timeline, { target: { value: '0' } }); // the key Home
  expect(media.currentTime).toBe(0);
  expect(timeline).toHaveAttribute('aria-valuetext', '0 секунд, усього 3 хвилини 20 секунд');
});

it('moves the video once, when the timeline is released', async () => {
  const { seeks } = await open();
  const timeline = screen.getByRole('slider', { name: 'Перемотування' });
  fireEvent.pointerDown(timeline);
  fireEvent.change(timeline, { target: { value: '20' } });
  fireEvent.change(timeline, { target: { value: '30' } });
  expect(screen.getByText('0:30 / 3:20')).toBeInTheDocument();
  expect(seeks).toEqual([]);
  fireEvent.pointerUp(window);
  expect(seeks).toEqual([30]);
  fireEvent.pointerUp(window);
  expect(seeks).toEqual([30]);
});

it('hides the panel while the video plays and shows it again', async () => {
  const { player } = await open();
  vi.useFakeTimers();
  const wait = (ms: number) => act(() => vi.advanceTimersByTime(ms));
  fireEvent.keyDown(document.body, { key: 'k' });
  wait(2900);
  expect(player).not.toHaveAttribute('data-idle');
  wait(200);
  expect(player).toHaveAttribute('data-idle');
  fireEvent.pointerMove(player);
  expect(player).not.toHaveAttribute('data-idle');
  wait(3100);
  fireEvent.keyDown(document.body, { key: 'k' });
  wait(10_000);
  expect(player).not.toHaveAttribute('data-idle'); // paused
});

it('shows the panel after a tap and jumps after a double one at the edge', async () => {
  const { player, element, media } = await open();
  vi.spyOn(player, 'getBoundingClientRect').mockReturnValue({ left: 0, width: 300 } as DOMRect);
  const tap = (clientX: number) => {
    // jsdom has no PointerEvent with a type.
    const down = new Event('pointerdown', { bubbles: true });
    fireEvent(element, Object.assign(down, { pointerType: 'touch' }));
    fireEvent.click(element, { clientX });
  };
  fireEvent.keyDown(document.body, { key: 'k' });
  tap(150);
  expect(player).toHaveAttribute('data-idle');
  tap(150);
  expect(player).not.toHaveAttribute('data-idle');
  expect(media).toMatchObject({ paused: false, currentTime: 100 });
  tap(290);
  tap(290);
  expect(media.currentTime).toBe(110);
  expect(screen.getByText('+10 с')).toBeInTheDocument();
  tap(10);
  tap(10);
  expect(media.currentTime).toBe(100);
});

it('offers a similar video at the end and plays again', async () => {
  const { media, change, actions } = await open();
  change('ended', { ended: true, paused: true });
  const next = screen.getAllByRole('link', { name: 'Озеро Синевир' })[0];
  expect(next).toHaveAttribute('href', '/videos/s1');
  expect(screen.getByText('Далі')).toBeInTheDocument();
  media.ended = false;
  await actions.click(screen.getByRole('button', { name: 'Дивитися ще раз' }));
  expect(media.paused).toBe(false);
  expect(screen.queryByText('Далі')).not.toBeInTheDocument();
});

it('goes through the playlist that the video was opened from', async () => {
  const { change } = await open('/videos/v1?list=p1', {
    'GET /playlists/p1': {
      status: 200,
      body: { id: 'p1', title: 'Гори', videos: [card('v1', video.title), card('v2', 'Петрос')] },
    },
  });
  const queue = await screen.findByRole('region', { name: 'Гори' });
  expect(within(queue).getByText('1 з 2')).toBeInTheDocument();
  expect(within(queue).getByRole('link', { name: video.title })).toHaveAttribute('aria-current');
  change('ended', { ended: true });
  const links = screen.getAllByRole('link', { name: 'Петрос' });
  expect(links.map((link) => link.getAttribute('href'))).toEqual(
    Array(2).fill('/videos/v2?list=p1'),
  );
});

it('shows the usual page when the playlist is not available', async () => {
  await open('/videos/v1?list=p1', {
    'GET /playlists/p1': { status: 404, body: { error: 'playlist not found' } },
  });
  expect(await screen.findByRole('link', { name: 'Озеро Синевир' })).toBeInTheDocument();
  expect(screen.queryByText(/ з /)).not.toBeInTheDocument();
});

it('leaves the controls of the system on iPhone', async () => {
  Object.assign(HTMLVideoElement.prototype, { webkitEnterFullscreen: vi.fn() });
  try {
    const { element, player } = await open();
    expect(element.controls).toBe(true);
    expect(within(player).queryByRole('button')).not.toBeInTheDocument();
    expect(within(player).queryByRole('slider')).not.toBeInTheDocument();
  } finally {
    Reflect.deleteProperty(HTMLVideoElement.prototype, 'webkitEnterFullscreen');
  }
});

it('has only the buttons that the browser can serve', async () => {
  const { player, actions } = await open();
  const none = /На весь екран|Картинка/;
  expect(within(player).queryByRole('button', { name: none })).not.toBeInTheDocument();

  const request = vi.fn(() => Promise.resolve());
  player.requestFullscreen = request;
  Object.defineProperty(document, 'fullscreenEnabled', { value: true, configurable: true });
  try {
    await actions.click(within(player).getByRole('button', { name: 'Широкий режим' }));
    expect(screen.getByRole('main')).toHaveAttribute('data-wide');
    await actions.click(within(player).getByRole('button', { name: 'На весь екран' }));
    await waitFor(() => expect(request).toHaveBeenCalledOnce());
  } finally {
    Reflect.deleteProperty(document, 'fullscreenEnabled');
  }
});

describe('subtitles', () => {
  /** jsdom has no text tracks. */
  class FakeTrack extends EventTarget {
    mode = 'disabled';
    activeCues: { getCueAsHTML: () => { textContent: string } }[] = [];
    say(...texts: string[]) {
      this.activeCues = texts.map((textContent) => ({ getCueAsHTML: () => ({ textContent }) }));
      act(() => void this.dispatchEvent(new Event('cuechange')));
    }
  }
  let track: FakeTrack;
  const withSubtitles = (isAutomatic: boolean) => ({
    'GET /videos/v1': { status: 200, body: { ...video, subtitles: { isAutomatic } } },
  });

  beforeEach(() => {
    track = new FakeTrack();
    Object.defineProperty(HTMLTrackElement.prototype, 'track', {
      configurable: true,
      get: () => track,
    });
    localStorage.clear();
  });
  afterEach(() => {
    Reflect.deleteProperty(HTMLTrackElement.prototype, 'track');
    localStorage.clear();
  });

  it('shows what is said and remembers the choice', async () => {
    const { actions, player, element } = await open('/videos/v1', withSubtitles(true));
    const button = within(player).getByRole('button', { name: 'Субтитри (автоматичні)' });
    expect(button).toHaveAttribute('aria-pressed', 'false');
    expect(track.mode).toBe('disabled');
    expect(element.querySelector('track')).toHaveAttribute(
      'src',
      '/api/v1/videos/v1/subtitles.vtt',
    );

    await actions.click(button);
    expect(button).toHaveAttribute('aria-pressed', 'true');
    // The browser must not draw the text a second time.
    expect(track.mode).toBe('hidden');
    expect(localStorage.getItem('subtitles')).toBe('on');
    expect(within(player).getByText(/автоматичні, у них можуть бути помилки/)).toBeInTheDocument();
    track.say('Ми вийшли о п’ятій ранку');
    expect(within(player).getByText('Ми вийшли о п’ятій ранку')).toBeInTheDocument();
    track.say();
    expect(within(player).queryByText('Ми вийшли о п’ятій ранку')).not.toBeInTheDocument();

    fireEvent.keyDown(document.body, { key: 'с', code: 'KeyC' });
    expect(track.mode).toBe('disabled');
    expect(localStorage.getItem('subtitles')).toBe('off');
  });

  it('turns them on for the next video and names corrected ones without "automatic"', async () => {
    localStorage.setItem('subtitles', 'on');
    const { player } = await open('/videos/v1', withSubtitles(false));
    expect(within(player).getByRole('button', { name: 'Субтитри' })).toHaveAttribute(
      'aria-pressed',
      'true',
    );
    expect(track.mode).toBe('hidden');
  });

  it('has no button and no key when nobody speaks', async () => {
    const { player, element } = await open();
    expect(within(player).queryByRole('button', { name: /Субтитри/ })).not.toBeInTheDocument();
    expect(element.querySelector('track')).toBeNull();
    fireEvent.keyDown(document.body, { key: 'c', code: 'KeyC' });
    expect(localStorage.getItem('subtitles')).toBeNull();
  });

  it('says that the file did not load and tries again', async () => {
    const { actions, player, element } = await open('/videos/v1', withSubtitles(true));
    const button = within(player).getByRole('button', { name: 'Субтитри (автоматичні)' });
    await actions.click(button);
    const failed = element.querySelector('track');
    if (!failed) throw new Error('The video has no track');
    fireEvent.error(failed);
    expect(within(player).getByText('Субтитри не вдалося завантажити')).toBeInTheDocument();
    expect(button).toHaveAttribute('aria-pressed', 'false');
    await actions.click(button);
    expect(button).toHaveAttribute('aria-pressed', 'true');
    expect(element.querySelector('track')).not.toBe(failed);
  });
});
