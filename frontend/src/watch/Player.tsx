import { useEffect, useRef, useState } from 'react';
import { useMessages } from '../i18n/context.ts';
import { automatic, initialState, play, type Playback } from './playback.ts';
import { useWatchEvents } from './useWatchEvents.ts';

type PlayerProps = {
  videoId: string;
  title: string;
  poster: string | null;
  startMs: number;
};

export function Player({ videoId, title, poster, startMs }: PlayerProps) {
  const t = useMessages();
  const video = useRef<HTMLVideoElement>(null);
  const playback = useRef<Playback>(null);
  const position = useRef(startMs / 1000);
  const [state, setState] = useState(initialState);
  const [chosen, setChosen] = useState(automatic);
  const [attempt, setAttempt] = useState(0);
  const { qualities, current, failed } = state;

  // Stands before playback, because leaving the page empties the element.
  useWatchEvents(video, videoId);

  useEffect(() => {
    if (!video.current) return;
    const source = `/api/v1/videos/${videoId}/hls/master.m3u8`;
    const started = play(video.current, source, position.current, setState);
    playback.current = started;
    return () => {
      position.current = started.stop();
    };
  }, [videoId, attempt]);

  const playing = qualities.find(({ index }) => index === current)?.label;

  return (
    <div className="player">
      <div className="player-screen">
        {/* Uploaded videos have no subtitle files. */}
        {/* eslint-disable-next-line jsx-a11y-x/media-has-caption */}
        <video ref={video} controls playsInline poster={poster ?? undefined} aria-label={title} />
        {failed && (
          <div className="player-error" role="alert">
            <p>{t.watch.playbackFailed}</p>
            <button
              type="button"
              className="button button-light"
              onClick={() => {
                setState(initialState);
                setChosen(automatic);
                setAttempt(attempt + 1);
              }}
            >
              {t.common.tryAgain}
            </button>
          </div>
        )}
      </div>
      <div className="player-bar">
        {qualities.length > 1 && (
          <div className="filter">
            <label htmlFor="quality">{t.watch.quality}</label>
            <select
              id="quality"
              value={chosen}
              onChange={({ target }) => {
                const index = Number(target.value);
                setChosen(index);
                playback.current?.setQuality(index);
              }}
            >
              <option value={automatic}>
                {chosen === automatic && playing
                  ? t.watch.automaticNow(playing)
                  : t.watch.automatic}
              </option>
              {qualities.map(({ index, label }) => (
                <option key={index} value={index}>
                  {label}
                </option>
              ))}
            </select>
          </div>
        )}
      </div>
    </div>
  );
}
