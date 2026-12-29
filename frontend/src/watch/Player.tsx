import {
  useCallback,
  useEffect,
  useEffectEvent,
  useRef,
  useState,
  type ComponentProps,
  type PointerEvent,
} from 'react';
import type { Video } from '../api/client.ts';
import { useMessages } from '../i18n/context.ts';
import { Icon, type IconName } from '../ui/Icon.tsx';
import { EndScreen, type NextVideo } from './EndScreen.tsx';
import { commandOf, jumpStep, type Command } from './keys.ts';
import { automatic, initialState, play, type Playback } from './playback.ts';
import { PlayerSettings } from './PlayerSettings.tsx';
import { QualityChoice } from './QualityChoice.tsx';
import { Timeline } from './Timeline.tsx';
import { useMedia } from './useMedia.ts';
import { useSubtitles } from './useSubtitles.ts';
import { useWatchEvents } from './useWatchEvents.ts';

type PlayerProps = {
  videoId: string;
  title: string;
  poster: string | null;
  startMs: number;
  durationMs: number | null;
  subtitles?: Video['subtitles'];
  next?: NextVideo;
  isWide: boolean;
  onWide: (isWide: boolean) => void;
};

/** The panel stays this long after the last movement. */
const activeFor = 3000;
/** Two taps that are closer than this are a double one. */
const doubleTap = 350;

/** On iPhone only the video element itself can fill the screen, with the controls of
 * the system, so the page does not add its own. */
const hasSystemControls = () =>
  !document.fullscreenEnabled && 'webkitEnterFullscreen' in HTMLVideoElement.prototype;

export function Player(props: PlayerProps) {
  const { videoId, title, poster, startMs, durationMs, subtitles, next, isWide, onWide } = props;
  const t = useMessages();
  const screen = useRef<HTMLDivElement>(null);
  const video = useRef<HTMLVideoElement>(null);
  const playback = useRef<Playback>(null);
  const position = useRef(startMs / 1000);
  const [state, setState] = useState(initialState);
  const [chosen, setChosen] = useState(automatic);
  const [attempt, setAttempt] = useState(0);
  const [isSystem] = useState(hasSystemControls);
  const [dragged, setDragged] = useState<number | null>(null);
  const [jump, setJump] = useState<{ seconds: number; id: number }>();
  const media = useMedia(video, { time: startMs / 1000, duration: (durationMs ?? 0) / 1000 });
  const { isActive, wake, rest } = useActivity();
  const isFullscreen = useFullscreen(screen);
  const track = useRef<HTMLTrackElement>(null);
  const captions = useSubtitles(video, track, { hasSubtitles: Boolean(subtitles), isSystem });
  const lastTap = useRef({ side: 0, at: 0 });
  const pointerType = useRef('mouse');
  const { failed } = state;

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

  function togglePlay() {
    const element = video.current;
    if (!element) return;
    wake();
    if (!element.paused) return element.pause();
    // It is refused when a pause comes before the first frame.
    element.play().catch(() => undefined);
  }

  function seek(seconds: number) {
    const element = video.current;
    // Before that the player would go to the start position anyway.
    if (!element || !media.isReady) return;
    wake();
    element.currentTime = Math.min(Math.max(seconds, 0), media.duration);
  }

  function setVolume(volume: number) {
    const element = video.current;
    if (!element) return;
    element.volume = Math.round(Math.min(Math.max(volume, 0), 1) * 100) / 100;
    element.muted = false;
  }

  function toggleMute() {
    const element = video.current;
    if (!element) return;
    if (!media.isMuted) {
      element.muted = true;
    } else {
      element.muted = false;
      if (element.volume === 0) element.volume = 0.5;
    }
  }

  function toggleFullscreen() {
    if (!document.fullscreenEnabled) return;
    const change = isFullscreen ? document.exitFullscreen() : screen.current?.requestFullscreen();
    change?.catch(() => undefined);
  }

  function run(command: Command) {
    wake();
    switch (command.kind) {
      case 'play':
        return togglePlay();
      case 'mute':
        return toggleMute();
      case 'fullscreen':
        return toggleFullscreen();
      case 'subtitles':
        return captions.toggle();
      case 'seekBy':
        return seek((video.current?.currentTime ?? 0) + command.seconds);
      case 'seekTo':
        return seek(command.share * media.duration);
      case 'volumeBy':
        return setVolume((media.isMuted ? 0 : media.volume) + command.change);
    }
  }

  const onKey = useEffectEvent((event: KeyboardEvent) => {
    if (failed || isSystem || !screen.current) return;
    const command = commandOf(event, screen.current);
    if (!command) return;
    event.preventDefault();
    const canRepeat = command.kind === 'seekBy' || command.kind === 'volumeBy';
    if (!event.repeat || canRepeat) run(command);
  });
  useEffect(() => {
    const listener = (event: KeyboardEvent) => onKey(event);
    document.addEventListener('keydown', listener);
    return () => document.removeEventListener('keydown', listener);
  }, []);

  function onTap(x: number, at: number) {
    const { left = 0, width = 0 } = screen.current?.getBoundingClientRect() ?? {};
    const side = x < left + width / 3 ? -1 : x > left + (width * 2) / 3 ? 1 : 0;
    const isDouble =
      side !== 0 && side === lastTap.current.side && at - lastTap.current.at < doubleTap;
    lastTap.current = { side, at };
    if (isDouble) {
      run({ kind: 'seekBy', seconds: side * jumpStep });
      setJump({ seconds: side * jumpStep, id: at });
    } else if (isActive) {
      rest();
    } else {
      wake();
    }
  }

  const quality = (
    <QualityChoice
      playback={state}
      chosen={chosen}
      onChoose={(index) => {
        setChosen(index);
        playback.current?.setQuality(index);
      }}
    />
  );
  const time = dragged ?? media.time;
  const subtitlesName = subtitles?.isAutomatic ? t.watch.subtitlesAutomatic : t.watch.subtitles;
  const isShown = isActive || media.isPaused || dragged !== null;

  return (
    <div className="player">
      <div
        ref={screen}
        className="player-screen"
        role="group"
        aria-label={t.watch.player}
        // After a click on the picture the arrows change the volume.
        tabIndex={-1}
        data-idle={!isShown || undefined}
        onPointerDown={(event) => (pointerType.current = event.pointerType)}
        onPointerMove={(event: PointerEvent) => {
          if (event.pointerType !== 'touch') wake();
        }}
        onFocus={({ target, currentTarget }) => {
          // A tap on the picture brings the focus here and decides about the panel itself.
          if (target !== currentTarget) wake();
        }}
      >
        {/* A video without speech has no subtitles. */}
        {/* eslint-disable-next-line jsx-a11y-x/media-has-caption */}
        <video
          ref={video}
          controls={isSystem}
          playsInline
          poster={poster ?? undefined}
          aria-label={title}
          onClick={(event) => {
            if (isSystem) return;
            if (pointerType.current === 'touch') onTap(event.clientX, event.timeStamp);
            else togglePlay();
          }}
          onDoubleClick={() => {
            if (!isSystem && pointerType.current !== 'touch') toggleFullscreen();
          }}
        >
          {subtitles && (
            <track
              key={captions.attempt}
              ref={track}
              kind="captions"
              label={subtitlesName}
              src={`/api/v1/videos/${videoId}/subtitles.vtt`}
            />
          )}
        </video>
        {!isSystem && !failed && (
          <>
            {media.isWaiting && (
              <div className="player-waiting" role="status">
                <span className="visually-hidden">{t.common.loadingVideo}</span>
              </div>
            )}
            {!media.isEnded && !media.isWaiting && (
              // The same button stands in the panel, so screen readers skip this one.
              <button
                type="button"
                className="player-big"
                data-started={media.hasPlayed || undefined}
                aria-hidden="true"
                tabIndex={-1}
                onClick={togglePlay}
              >
                <Icon name={media.isPaused ? 'play' : 'pause'} />
              </button>
            )}
            {jump && (
              <span
                key={jump.id}
                className={`player-jump player-jump-${jump.seconds < 0 ? 'back' : 'forward'}`}
                aria-hidden="true"
                onAnimationEnd={() => setJump(undefined)}
              >
                {t.watch.jump(jump.seconds)}
              </span>
            )}
          </>
        )}
        {!isSystem && !failed && subtitles && (
          <>
            <p role="status" className="player-note">
              {captions.hasFailed
                ? t.watch.subtitlesFailed
                : captions.isNoteShown && subtitles.isAutomatic && t.watch.subtitlesAutomaticNote}
            </p>
            {captions.text && !media.isEnded && <p className="player-subtitles">{captions.text}</p>}
          </>
        )}
        {media.isEnded && !failed && (
          <EndScreen
            next={next}
            onReplay={() => {
              // The button disappears.
              screen.current?.focus();
              togglePlay();
            }}
          />
        )}
        {!isSystem && !failed && (
          <div className="player-controls" onPointerDown={wake}>
            <Timeline
              time={time}
              duration={media.duration}
              buffered={media.buffered}
              onDrag={setDragged}
              onSeek={seek}
            />
            <div className="player-buttons">
              <Control
                icon={media.isPaused ? 'play' : 'pause'}
                label={media.isPaused ? t.watch.play : t.watch.pause}
                onClick={togglePlay}
              />
              <Control
                icon={media.isMuted ? 'muted' : 'volume'}
                label={media.isMuted ? t.watch.unmute : t.watch.mute}
                onClick={toggleMute}
              />
              <input
                type="range"
                className="player-range player-volume"
                aria-label={t.watch.volume}
                aria-valuetext={t.format.percent(media.isMuted ? 0 : media.volume)}
                min={0}
                max={1}
                step={0.05}
                value={media.isMuted ? 0 : media.volume}
                style={{ '--played': `${media.isMuted ? 0 : media.volume * 100}%` } as object}
                onChange={({ target }) => setVolume(Number(target.value))}
              />
              <span className="player-time">
                {t.format.duration(Math.floor(time) * 1000)} /{' '}
                {t.format.duration(Math.floor(media.duration) * 1000)}
              </span>
              {subtitles && (
                <Control
                  icon="subtitles"
                  label={subtitlesName}
                  aria-pressed={captions.isOn}
                  onClick={captions.toggle}
                />
              )}
              <PlayerSettings
                rate={media.rate}
                onRate={(rate) => {
                  if (!video.current) return;
                  // The browser returns to the default one when the links load again.
                  video.current.defaultPlaybackRate = rate;
                  video.current.playbackRate = rate;
                }}
              >
                {quality}
              </PlayerSettings>
              {document.pictureInPictureEnabled && (
                <Control
                  icon="pictureInPicture"
                  label={t.watch.pictureInPicture}
                  disabled={!media.isReady}
                  onClick={() => {
                    const change = document.pictureInPictureElement
                      ? document.exitPictureInPicture()
                      : video.current?.requestPictureInPicture();
                    change?.catch(() => undefined);
                  }}
                />
              )}
              {!isFullscreen && (
                <Control
                  icon="wide"
                  label={t.watch.wide}
                  className="icon-button player-wide"
                  aria-pressed={isWide}
                  onClick={() => onWide(!isWide)}
                />
              )}
              {document.fullscreenEnabled && (
                <Control
                  icon={isFullscreen ? 'exitFullscreen' : 'fullscreen'}
                  label={isFullscreen ? t.watch.exitFullscreen : t.watch.fullscreen}
                  onClick={toggleFullscreen}
                />
              )}
            </div>
          </div>
        )}
        {failed && (
          <div className="player-error" role="alert">
            <p>{t.watch.playbackFailed}</p>
            <button
              type="button"
              className="button"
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
      {isSystem && <div className="player-bar">{quality}</div>}
    </div>
  );
}

type ControlProps = ComponentProps<'button'> & { icon: IconName; label: string };

function Control({ icon, label, ...props }: ControlProps) {
  return (
    <button
      type="button"
      className="icon-button"
      aria-label={label}
      title={label}
      // After a click the keys belong to the player: on a focused button the space bar
      // would press that button again.
      onMouseDown={(event) => {
        event.preventDefault();
        event.currentTarget.closest<HTMLElement>('.player-screen')?.focus();
      }}
      {...props}
    >
      <Icon name={icon} />
    </button>
  );
}

/** Whether the viewer has just moved, tapped or pressed something. */
function useActivity() {
  const [isActive, setActive] = useState(true);
  const timer = useRef<number>(undefined);
  const rest = useCallback(() => {
    window.clearTimeout(timer.current);
    setActive(false);
  }, []);
  const wake = useCallback(() => {
    window.clearTimeout(timer.current);
    timer.current = window.setTimeout(() => setActive(false), activeFor);
    setActive(true);
  }, []);
  useEffect(() => () => window.clearTimeout(timer.current), []);
  return { isActive, wake, rest };
}

function useFullscreen(screen: { current: Element | null }) {
  const [isFullscreen, setFullscreen] = useState(false);
  useEffect(() => {
    const update = () =>
      setFullscreen(screen.current !== null && document.fullscreenElement === screen.current);
    document.addEventListener('fullscreenchange', update);
    return () => document.removeEventListener('fullscreenchange', update);
  }, [screen]);
  return isFullscreen;
}
