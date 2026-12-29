/** How far from its place a page may be, as a part of its height, to count as reached. */
const tolerance = 0.05;

/** The page that the list stands on, or null while it is between two pages. */
export function pageAt(offset: number, height: number): number | null {
  if (height <= 0) return null;
  const page = Math.round(offset / height);
  return Math.abs(offset / height - page) <= tolerance ? Math.max(0, page) : null;
}

/** Pixels in a millisecond. A slower finger does not flick, it lets the page go. */
const flickSpeed = 0.15;

/** The page where a movement has to end after the finger has left the screen. */
export function pageAfter(offset: number, height: number, fingerSpeed: number): number {
  const place = offset / height;
  // A finger that goes up moves the list down.
  if (fingerSpeed < -flickSpeed) return Math.floor(place) + 1;
  if (fingerSpeed > flickSpeed) return Math.max(0, Math.ceil(place) - 1);
  return Math.max(0, Math.round(place));
}

/** The part of a picture that may be cut off to fill the screen. */
const maxLoss = 0.25;

type Size = { width: number; height: number };

/** Most short videos fill the screen; a nearly square one would lose too much. */
export function fitOf(video: Size, screen: Size): 'cover' | 'contain' {
  const ratio = (video.width * screen.height) / (video.height * screen.width);
  return 1 - Math.min(ratio, 1 / ratio) <= maxLoss ? 'cover' : 'contain';
}

type PlayerPlace = {
  index: number;
  current: number;
  /** The current page of the previous drawing. */
  settled: number;
  isSavingData: boolean;
};

/**
 * The video on the screen has a player, and so do its neighbours, to start at once. After
 * a move the old player goes away before the new one comes: a phone decodes only a few
 * videos at a time, so there are never more than three.
 */
export function hasPlayer({ index, current, settled, isSavingData }: PlayerPlace): boolean {
  if (index === current) return Math.abs(index - settled) <= 1;
  return !isSavingData && Math.abs(index - current) <= 1 && Math.abs(index - settled) <= 1;
}
