import type Hls from 'hls.js/light';

type Quality = { index: number; label: string };

export type PlaybackState = {
  /** Best first. Empty when the browser plays HLS by itself and hides them. */
  qualities: Quality[];
  /** The quality on the screen now, or -1. */
  current: number;
  failed: boolean;
};

export const initialState: PlaybackState = { qualities: [], current: -1, failed: false };

/** Lets the player choose by the speed of the connection. */
export const automatic = -1;

export type Playback = {
  setQuality: (index: number) => void;
  /** Whether to load only the first segment, for a video that may be watched next. */
  setPreview: (isPreview: boolean) => void;
  /** The measured speed of the network in bits a second, if it is known. */
  bandwidth: () => number | undefined;
  /** Frees the element and returns the position in seconds. */
  stop: () => number;
};

type Options = {
  isPreview?: boolean;
  /** The speed that another video has measured, so this one does not measure it again. */
  bandwidth?: number;
};

/** Seconds. The player loads whole segments until it has this much. */
const previewBuffer = 1;

/** Enough to survive a short outage, but not to repeat a broken video forever. */
const maxRecoveries = 2;

/**
 * Plays an HLS video in the element. The links in a playlist expire, so after a
 * failed request the playlist is loaded again and playback goes on.
 */
export function play(
  element: HTMLVideoElement,
  source: string,
  startSeconds: number,
  onChange: (state: PlaybackState) => void,
  options: Options = {},
): Playback {
  let player: Hls | undefined;
  let state = initialState;
  let stopped = false;
  let recoveries = 0;
  let hasLoaded = false;
  let quality = automatic;
  let playing = -1;
  let isPreview = options.isPreview ?? false;
  let fullBuffer: number | undefined;

  function update(change: Partial<PlaybackState>) {
    if (stopped) return;
    state = { ...state, ...change };
    onChange(state);
  }
  function limitBuffer() {
    if (!player) return;
    if (isPreview) {
      fullBuffer ??= player.config.maxMaxBufferLength;
      player.config.maxMaxBufferLength = previewBuffer;
    } else if (fullBuffer !== undefined) {
      player.config.maxMaxBufferLength = fullBuffer;
    }
  }
  /**
   * A quality may exist in two codecs. The list shows it once, and the choice keeps the
   * codec that plays now, because the library has found it suitable for the device.
   */
  function levelOf(index: number) {
    const levels = player?.levels ?? [];
    const wanted = levels[index];
    const codec = levels[playing]?.codecSet;
    const same = levels.findIndex(
      (level) => level.name === wanted?.name && level.codecSet === codec,
    );
    return same < 0 ? index : same;
  }
  const fail = () => update({ ...initialState, failed: true });

  async function start() {
    // The library is large and only the video page needs it.
    const { default: Hls } = await import('hls.js/light');
    if (stopped) return;
    if (!Hls.isSupported()) {
      element.onerror = fail;
      element.src = source; // Safari on older iPhones
      element.currentTime = startSeconds;
      return;
    }

    const hls = new Hls({
      startPosition: startSeconds || -1,
      // By default the first segment has the first quality of the playlist, the best one,
      // and a slow network loads it for many seconds. With -1 the player loads the lowest
      // one only to measure the speed and then starts with the quality that fits it.
      startLevel: -1,
      ...(options.bandwidth && {
        abrEwmaDefaultEstimate: options.bandwidth,
        testBandwidth: false,
      }),
      // By default the player waits up to a minute before it reports a problem.
      fragLoadPolicy: {
        default: {
          maxTimeToFirstByteMs: 10_000,
          maxLoadTimeMs: 60_000,
          timeoutRetry: { maxNumRetry: 2, retryDelayMs: 0, maxRetryDelayMs: 0 },
          errorRetry: { maxNumRetry: 3, retryDelayMs: 500, maxRetryDelayMs: 2000 },
        },
      },
    });
    player = hls;
    limitBuffer();

    /** Loads the playlist with new links and goes on from the same moment. */
    function reload() {
      const position = element.currentTime || startSeconds;
      const wasPlaying = !element.paused;
      hls.once(Hls.Events.MANIFEST_PARSED, () => {
        // The browser pauses the element when its source changes.
        if (wasPlaying) element.play().catch(() => undefined);
      });
      hls.loadSource(source);
      hls.startLoad(position);
    }

    hls.on(Hls.Events.MANIFEST_PARSED, (_event, { levels }) => {
      if (quality !== automatic) hls.nextLevel = levelOf(quality);
      const qualities = levels
        .map((level, index) => ({ index, label: level.name }))
        .filter(({ label }, index, all) => all.findIndex((q) => q.label === label) === index);
      update({ qualities: qualities.reverse() });
    });
    hls.on(Hls.Events.LEVEL_SWITCHED, (_event, { level }) => {
      playing = level;
      const label = hls.levels[level]?.name;
      update({ current: state.qualities.find((q) => q.label === label)?.index ?? level });
    });
    hls.on(Hls.Events.FRAG_BUFFERED, () => {
      recoveries = 0;
      hasLoaded = true;
    });
    hls.on(Hls.Events.ERROR, (_event, { fatal, type, details, response }) => {
      const expired = details === Hls.ErrorDetails.FRAG_LOAD_ERROR && response?.code === 403;
      if (!fatal && !expired) return;
      recoveries += 1;
      if (recoveries > maxRecoveries) {
        hls.stopLoad();
        fail();
      } else if (type === Hls.ErrorTypes.MEDIA_ERROR) {
        hls.recoverMediaError();
      } else {
        reload();
      }
    });
    hls.loadSource(source);
    hls.attachMedia(element);
  }
  start().catch(fail);

  return {
    setQuality(index) {
      quality = index;
      if (player) player.nextLevel = index === automatic ? automatic : levelOf(index);
    },
    setPreview(next) {
      isPreview = next;
      limitBuffer();
    },
    bandwidth() {
      // Before the first segment it is only a guess.
      return player && hasLoaded ? player.bandwidthEstimate : options.bandwidth;
    },
    stop() {
      const position = element.currentTime || startSeconds;
      stopped = true;
      player?.destroy();
      element.onerror = null;
      return position;
    },
  };
}
