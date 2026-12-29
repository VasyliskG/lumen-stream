import { useEffect, useState, type RefObject } from 'react';

const storageKey = 'subtitles';
/** How long the player tells which subtitles are on. */
const noteFor = 4000;

function isSavedOn(): boolean {
  try {
    return localStorage.getItem(storageKey) === 'on';
  } catch {
    return false;
  }
}

function save(isOn: boolean) {
  try {
    localStorage.setItem(storageKey, isOn ? 'on' : 'off');
  } catch {
    // The choice works until the page is closed.
  }
}

/** The text of a cue without its marks. */
const textOf = (cue: TextTrackCue) => (cue as VTTCue).getCueAsHTML().textContent;

function setMode(track: TextTrack, mode: TextTrackMode) {
  track.mode = mode;
}

type Options = {
  hasSubtitles: boolean;
  /** The system shows the subtitles and the button itself. */
  isSystem: boolean;
};

/** Subtitles of the player. The page draws them itself, because the browser would put
 * them under the panel. The choice stays for the other videos. */
export function useSubtitles(
  video: RefObject<HTMLVideoElement | null>,
  element: RefObject<HTMLTrackElement | null>,
  { hasSubtitles, isSystem }: Options,
) {
  const [isOn, setOn] = useState(isSavedOn);
  const [text, setText] = useState('');
  const [hasFailed, setFailed] = useState(false);
  const [isNoteShown, setNoteShown] = useState(false);
  // An element that has failed does not load again.
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    const track = element.current?.track;
    if (!track) return undefined;
    setMode(track, !isOn ? 'disabled' : isSystem ? 'showing' : 'hidden');
    if (!isOn || isSystem) return undefined;
    const update = () => setText(Array.from(track.activeCues ?? [], textOf).join('\n'));
    update();
    track.addEventListener('cuechange', update);
    return () => track.removeEventListener('cuechange', update);
  }, [element, isOn, isSystem, hasSubtitles, attempt]);

  // The event does not bubble, and React does not listen to it on this element.
  useEffect(() => {
    const file = element.current;
    const fail = () => setFailed(true);
    file?.addEventListener('error', fail);
    return () => file?.removeEventListener('error', fail);
  }, [element, hasSubtitles, attempt]);

  // The menu of the system changes the tracks without the page.
  useEffect(() => {
    const tracks = video.current?.textTracks;
    if (!isSystem || !hasSubtitles || !tracks) return undefined;
    const update = () => {
      const track = element.current?.track;
      if (!track) return;
      const isShowing = track.mode === 'showing';
      setOn(isShowing);
      save(isShowing);
    };
    tracks.addEventListener('change', update);
    return () => tracks.removeEventListener('change', update);
  }, [video, element, isSystem, hasSubtitles]);

  useEffect(() => {
    if (!isNoteShown) return undefined;
    const timer = window.setTimeout(() => setNoteShown(false), noteFor);
    return () => window.clearTimeout(timer);
  }, [isNoteShown]);

  function toggle() {
    if (!hasSubtitles) return;
    const isNowOn = !isOn || hasFailed;
    if (hasFailed) setAttempt(attempt + 1);
    setFailed(false);
    setOn(isNowOn);
    save(isNowOn);
    setNoteShown(isNowOn);
  }

  return {
    isOn: isOn && !hasFailed,
    text: isOn ? text : '',
    hasFailed: isOn && hasFailed,
    isNoteShown,
    toggle,
    attempt,
  };
}
