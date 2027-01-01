import { useInfiniteQuery, useQueryClient } from '@tanstack/react-query';
import { useEffect, useEffectEvent, useLayoutEffect, useRef, useState } from 'react';
import { Link } from 'react-router';
import { ApiError } from '../api/client.ts';
import { shortsQuery } from '../api/queries.ts';
import { catalogUrl } from '../catalog/filter.ts';
import { HiddenNote } from '../feed/HiddenNote.tsx';
import { useFeedMarks } from '../feed/useFeedMarks.ts';
import { useMessages } from '../i18n/context.ts';
import { useVisible } from '../live/useLive.ts';
import { NotFoundPage } from '../pages/ErrorPage.tsx';
import { Comments } from '../social/Comments.tsx';
import { EmptyState } from '../ui/EmptyState.tsx';
import { errorMessage } from '../ui/errorMessage.ts';
import { Icon, type IconName } from '../ui/Icon.tsx';
import { pageTitle } from '../ui/title.ts';
import type { Origin } from '../watch/origin.ts';
import { useSavingMode } from './network.ts';
import { changeShorts } from './shortCache.ts';
import { ShortDetails } from './ShortDetails.tsx';
import { shortCommandOf } from './shortKeys.ts';
import { ShortPlayer } from './ShortPlayer.tsx';
import { useSound } from './useSound.ts';
import { useWheel } from './useWheel.ts';

type Props = {
  /** The video to begin with. */
  start: string | undefined;
  /** From where the viewer has come to that video. The others come from the feed. */
  origin: Origin;
  onShow: (videoId: string) => void;
  /** The server has forgotten the order; the feed goes on from this video. */
  onExpired: (videoId: string | undefined) => void;
};

/** The next page loads when this many videos are left. */
const reserve = 4;
const slots = [0, 1, 2];
const inFeed: Origin = { source: 'shorts' };

export function ShortsFeed({ start, origin, onShow, onExpired }: Props) {
  const t = useMessages();
  const queryClient = useQueryClient();
  const list = useInfiniteQuery(shortsQuery(start));
  const { data, error, isPending, hasNextPage, isFetching, isFetchNextPageError } = list;
  const { fetchNextPage, refetch } = list;
  const { marks, restored, hide, undo } = useFeedMarks();
  const markOf = (id: string | undefined) => marks.find(({ video }) => video.id === id);
  const hiddenChannels = new Set<string>();
  // The other videos of a hidden channel are gone only after the place where it was
  // hidden, so the video on the screen keeps its number.
  const items = (data?.pages.flatMap((page) => page.items) ?? []).filter(({ video }) => {
    const mark = markOf(video.id);
    if (mark?.kind === 'channel') hiddenChannels.add(video.channel.id);
    return mark !== undefined || !hiddenChannels.has(video.channel.id);
  });
  const [current, setCurrent] = useState(0);
  const [isPaused, setPaused] = useState(false);
  const [areCommentsOpen, setCommentsOpen] = useState(false);
  const isHidden = !useVisible();
  const isSaving = useSavingMode();
  const sound = useSound();
  const scroller = useRef<HTMLDivElement>(null);
  const commentsButton = useRef<HTMLButtonElement>(null);
  const watched = useRef(new Set<string>());

  const item = items[current];
  const videoId = item?.video.id;
  const isMarked = markOf(videoId) !== undefined;

  const show = useEffectEvent(onShow);
  useEffect(() => {
    if (videoId) show(videoId);
  }, [videoId]);

  const isExpired = isFetchNextPageError && error instanceof ApiError && error.status === 400;
  const expire = useEffectEvent(() =>
    onExpired(isMarked ? undefined : (videoId ?? items.at(-1)?.video.id)),
  );
  useEffect(() => {
    if (isExpired) expire();
  }, [isExpired]);

  const needsMore = hasNextPage && !isFetching && !isFetchNextPageError;
  const isNearEnd = current >= items.length - reserve;
  useEffect(() => {
    if (needsMore && isNearEnd) void fetchNextPage();
  }, [needsMore, isNearEnd, fetchNextPage]);

  // The buttons of the previous video stop working, so the focus must not stay there.
  useLayoutEffect(() => {
    const focused = document.activeElement;
    if (focused?.closest('.short')) scroller.current?.focus({ preventScroll: true });
  }, [current]);

  function follow() {
    const box = scroller.current;
    if (!box?.clientHeight) return;
    const place = Math.min(Math.round(box.scrollTop / box.clientHeight), items.length);
    if (place === current) return;
    setCurrent(place);
    setPaused(false);
  }

  function go(step: 1 | -1) {
    const box = scroller.current;
    const place = current + step;
    if (!box || place < 0 || place > items.length) return;
    const isCalm = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    box.scrollTo({ top: place * box.clientHeight, behavior: isCalm ? 'instant' : 'smooth' });
  }

  useWheel(scroller, items.length > 0, go);

  function closeComments() {
    setCommentsOpen(false);
    commentsButton.current?.focus({ preventScroll: true });
  }

  const onKey = useEffectEvent((event: KeyboardEvent) => {
    const command = shortCommandOf(event);
    if (!command || items.length === 0) return;
    if (command === 'close') {
      if (areCommentsOpen) closeComments();
      return;
    }
    event.preventDefault();
    if (event.repeat) return;
    if (command === 'next') go(1);
    else if (command === 'previous') go(-1);
    else if (command === 'sound') sound.toggle();
    else setPaused(!isPaused);
  });
  useEffect(() => {
    const listener = (event: KeyboardEvent) => onKey(event);
    document.addEventListener('keydown', listener);
    return () => document.removeEventListener('keydown', listener);
  }, []);

  if (!data && error instanceof ApiError && [400, 404].includes(error.status)) {
    return <NotFoundPage />;
  }
  const toCatalog = (text: string) => <Link to={catalogUrl({})}>{text}</Link>;
  return (
    <main className="shorts" data-comments={(areCommentsOpen && item !== undefined) || undefined}>
      <title>{pageTitle(item?.video.title ?? t.shorts.title)}</title>
      <h1 className="visually-hidden">{t.shorts.title}</h1>
      {/* Screen readers do not see that another video has come. */}
      <p className="visually-hidden" role="status">
        {item?.video.title}
      </p>
      {isPending && (
        <div className="shorts-message" role="status">
          <span className="visually-hidden">{t.common.loadingVideos}</span>
          <div className="player-waiting" />
        </div>
      )}
      {!data && error && (
        <div className="shorts-message" role="alert">
          <p>{errorMessage(error)(t)}</p>
          <button type="button" className="button" onClick={() => void refetch()}>
            {t.common.tryAgain}
          </button>
        </div>
      )}
      {data && items.length === 0 && (
        <EmptyState icon="shorts">{t.shorts.empty(toCatalog)}</EmptyState>
      )}
      {items.length > 0 && (
        <div className="shorts-stage">
          <div ref={scroller} className="shorts-scroll" tabIndex={-1} onScroll={follow}>
            {slots.map((slot) => {
              // Of the three neighbours every player takes the one with its remainder.
              const place = [current - 1, current, current + 1].find((n) => (n + 3) % 3 === slot);
              const short = items[place ?? -1];
              return (
                <ShortPlayer
                  key={slot}
                  item={markOf(short?.video.id) ? undefined : short}
                  origin={short && short.video.id === start ? origin : inFeed}
                  place={place ?? -1}
                  current={current}
                  canPreload={!isSaving}
                  isPaused={isPaused}
                  isHidden={isHidden}
                  isMuted={sound.isMuted}
                  watched={watched}
                  onPaused={setPaused}
                  onRefused={() => (sound.isMuted ? setPaused(true) : sound.block())}
                />
              );
            })}
            {items.map((short, place) => {
              const mark = markOf(short.video.id);
              if (mark) {
                return (
                  <div key={short.video.id} className="short short-end" inert={place !== current}>
                    {place === current && <HiddenNote mark={mark} onUndo={undo} />}
                  </div>
                );
              }
              return (
                <div key={short.video.id} className="short" inert={place !== current}>
                  {Math.abs(place - current) <= 1 && (
                    <ShortDetails
                      item={short}
                      commentsButton={place === current ? commentsButton : undefined}
                      areCommentsOpen={areCommentsOpen}
                      onComments={() =>
                        areCommentsOpen ? setCommentsOpen(false) : setCommentsOpen(true)
                      }
                      isRestored={place === current && restored === short.video.id}
                      onHide={(kind, video) => {
                        setCommentsOpen(false);
                        hide(kind, video);
                      }}
                    />
                  )}
                </div>
              );
            })}
            <div className="short short-end" inert={item !== undefined}>
              {isFetchNextPageError ? (
                <>
                  <p>{errorMessage(error)(t)}</p>
                  <button type="button" className="button" onClick={() => void fetchNextPage()}>
                    {t.common.tryAgain}
                  </button>
                </>
              ) : hasNextPage ? (
                <p role={item ? undefined : 'status'}>{t.common.loadingVideos}</p>
              ) : (
                <p className="lead">{t.shorts.end(toCatalog)}</p>
              )}
            </div>
          </div>
          {item && !isMarked && (
            <div className="shorts-controls">
              <Control
                icon={isPaused ? 'play' : 'pause'}
                label={isPaused ? t.watch.play : t.watch.pause}
                onClick={() => setPaused(!isPaused)}
              />
              <Control
                icon={sound.isMuted ? 'muted' : 'volume'}
                label={sound.isMuted ? t.watch.unmute : t.watch.mute}
                isWide={sound.isBlocked}
                onClick={sound.toggle}
              />
            </div>
          )}
          <div className="shorts-moves">
            <Control
              icon="up"
              label={t.shorts.previous}
              isDisabled={current === 0}
              onClick={() => go(-1)}
            />
            <Control icon="down" label={t.shorts.next} isDisabled={!item} onClick={() => go(1)} />
          </div>
        </div>
      )}
      {areCommentsOpen && videoId && (
        <div className="shorts-comments">
          <button
            type="button"
            className="icon-button shorts-close"
            aria-label={t.shorts.closeComments}
            // The button that has opened the comments is far from them.
            ref={focusOnce}
            onClick={closeComments}
          >
            <Icon name="close" />
          </button>
          <Comments
            key={videoId}
            subject={{ kind: 'video', id: videoId }}
            onAdded={() =>
              changeShorts(queryClient, (short) =>
                short.video.id === videoId
                  ? { ...short, commentCount: short.commentCount + 1 }
                  : short,
              )
            }
          />
        </div>
      )}
    </main>
  );
}

const focusOnce = (button: HTMLButtonElement | null) => button?.focus({ preventScroll: true });

type ControlProps = {
  icon: IconName;
  label: string;
  /** The label is on the screen too. */
  isWide?: boolean;
  /** Keeps the focus, unlike a disabled button. */
  isDisabled?: boolean;
  onClick: () => void;
};

function Control({ icon, label, isWide, isDisabled, onClick }: ControlProps) {
  return (
    <button
      type="button"
      className={isWide ? 'button shorts-sound' : 'icon-button'}
      aria-label={isWide ? undefined : label}
      aria-disabled={isDisabled}
      title={isWide ? undefined : label}
      // After a click the space bar must stop the video, not press the button again.
      onMouseDown={(event) => event.preventDefault()}
      onClick={onClick}
    >
      <Icon name={icon} />
      {isWide && label}
    </button>
  );
}
