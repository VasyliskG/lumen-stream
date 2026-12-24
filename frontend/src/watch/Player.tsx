import { useEffect, useRef, useState } from 'react';
import { automatic, initialState, play, type Playback } from './playback.ts';
import { useWatchEvents } from './useWatchEvents.ts';

type PlayerProps = {
  videoId: string;
  title: string;
  poster: string | null;
  startMs: number;
};

export function Player({ videoId, title, poster, startMs }: PlayerProps) {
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
            <p>Відео не вдалося відтворити.</p>
            <button
              type="button"
              className="button button-light"
              onClick={() => {
                setState(initialState);
                setChosen(automatic);
                setAttempt(attempt + 1);
              }}
            >
              Спробувати ще раз
            </button>
          </div>
        )}
      </div>
      <div className="player-bar">
        {qualities.length > 1 && (
          <div className="filter">
            <label htmlFor="quality">Якість</label>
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
                {chosen === automatic && playing ? `Автоматично (${playing})` : 'Автоматично'}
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
