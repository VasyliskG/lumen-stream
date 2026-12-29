import type { Messages } from '../messages.ts';
import { count, format } from './format.ts';

/** Whole hours, minutes and seconds in words, for screen readers. */
function time(seconds: number): string {
  const parts = [
    { n: Math.floor(seconds / 3600), forms: { one: 'hour', other: 'hours' } },
    { n: Math.floor(seconds / 60) % 60, forms: { one: 'minute', other: 'minutes' } },
    { n: seconds % 60, forms: { one: 'second', other: 'seconds' } },
  ].filter(({ n }) => n > 0);
  return parts.map(({ n, forms }) => count(n, forms)).join(' ') || '0 seconds';
}

export const watch: Messages['watch'] = {
  playbackFailed: 'The video could not be played.',
  quality: 'Quality',
  automatic: 'Automatic',
  automaticNow: (quality) => `Automatic (${quality})`,
  position: 'Seek',
  positionOf: (seconds, total) => `${time(seconds)}, total ${time(total)}`,
  player: 'Video player',
  play: 'Play',
  pause: 'Pause',
  mute: 'Mute',
  unmute: 'Unmute',
  volume: 'Volume',
  subtitles: 'Subtitles',
  subtitlesAutomatic: 'Subtitles (automatic)',
  subtitlesAutomaticNote: 'These subtitles are automatic and can have mistakes',
  subtitlesFailed: 'The subtitles could not be loaded',
  settings: 'Speed and quality',
  speed: 'Speed',
  speedOf: (rate) => (rate === 1 ? 'Normal' : `${format.number(rate)}×`),
  pictureInPicture: 'Picture in picture',
  wide: 'Wide mode',
  fullscreen: 'Full screen',
  exitFullscreen: 'Exit full screen',
  jump: (seconds) => `${seconds > 0 ? '+' : '−'}${format.number(Math.abs(seconds))} s`,
  keys: 'Keys of the player',
  keyList: [
    { keys: 'Space, K', action: 'Play and pause' },
    { keys: '← →', action: '5 seconds back and forward' },
    { keys: 'J, L', action: '10 seconds back and forward' },
    { keys: '0–9', action: 'From the start to 90% of the video' },
    { keys: '↑ ↓', action: 'Volume, when the player is selected' },
    { keys: 'M', action: 'Mute and unmute' },
    { keys: 'F', action: 'Full screen' },
    { keys: 'C', action: 'Turn the subtitles on or off' },
  ],
  next: 'Next',
  replay: 'Watch again',
  showDescription: 'Show the whole description',
  hideDescription: 'Fold the description',
  actions: 'Actions with the video',
  playlistPlace: (place, total) => `${format.number(place)} of ${format.number(total)}`,
  notPublished: 'The video is not published yet: only the author and moderators can see it.',
  editVideo: 'Edit',
  similar: 'Similar videos',
  similarFailed: 'Similar videos could not be loaded.',
};
